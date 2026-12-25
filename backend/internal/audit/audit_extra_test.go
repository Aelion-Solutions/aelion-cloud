package audit

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	applog "github.com/Aelion-Solutions/aelion-cloud/backend/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

type auditExecCall struct {
	sql  string
	args []any
}

type auditStubDB struct {
	mu      sync.Mutex
	calls   []auditExecCall
	execErr error
	called  chan struct{}
}

func (d *auditStubDB) Exec(_ context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	d.mu.Lock()
	d.calls = append(d.calls, auditExecCall{sql: sql, args: append([]any(nil), args...)})
	err := d.execErr
	d.mu.Unlock()
	if d.called != nil {
		select {
		case d.called <- struct{}{}:
		default:
		}
	}
	return pgconn.NewCommandTag("INSERT 0 1"), err
}

func (d *auditStubDB) Query(context.Context, string, ...any) (pgx.Rows, error) {
	return nil, errors.New("unexpected query")
}

func (d *auditStubDB) QueryRow(context.Context, string, ...any) pgx.Row {
	return nil
}

func TestWriteInsertsNormalizedAuditRow(t *testing.T) {
	applog.InitTest()
	stub := &auditStubDB{}
	l := New(&store.Store{Queries: db.New(stub)})

	t.Run("nil details marshals empty object and empty strings become nil", func(t *testing.T) {
		if err := l.write(context.Background(), Entry{
			Action:   "LOGIN",
			Resource: "auth",
		}); err != nil {
			t.Fatalf("write failed: %v", err)
		}
		if len(stub.calls) != 1 {
			t.Fatalf("expected 1 exec call, got %d", len(stub.calls))
		}
		args := stub.calls[0].args
		if args[0].(string) == "" {
			t.Fatal("expected generated audit ID")
		}
		if args[1].(*string) != nil || args[2].(*string) != nil || args[5].(*string) != nil || args[7].(*string) != nil || args[8].(*string) != nil {
			t.Fatalf("expected nil pointers for empty optional fields, got %#v", args)
		}
		if args[3] != "LOGIN" || args[4] != "auth" {
			t.Fatalf("action/resource mismatch: %v %v", args[3], args[4])
		}
		if string(args[6].([]byte)) != "{}" {
			t.Fatalf("details = %q, want {}", string(args[6].([]byte)))
		}
	})

	t.Run("populated entry and unmarshalable details fallback", func(t *testing.T) {
		if err := l.write(context.Background(), Entry{
			UserID:     "u-1",
			Username:   "alice",
			Action:     "DELETE",
			Resource:   "server",
			ResourceID: "srv-9",
			Details:    map[string]any{"bad": make(chan int)},
			IPAddress:  "203.0.113.10",
			UserAgent:  "aelion-test/1.0",
		}); err != nil {
			t.Fatalf("write failed: %v", err)
		}
		args := stub.calls[1].args
		if *args[1].(*string) != "u-1" || *args[2].(*string) != "alice" || *args[5].(*string) != "srv-9" ||
			*args[7].(*string) != "203.0.113.10" || *args[8].(*string) != "aelion-test/1.0" {
			t.Fatalf("optional fields mismatch: %#v", args)
		}
		if string(args[6].([]byte)) != "{}" {
			t.Fatalf("unmarshalable details should fall back to {}, got %q", string(args[6].([]byte)))
		}
	})

	t.Run("propagates database error", func(t *testing.T) {
		boom := errors.New("db unavailable")
		stub.execErr = boom
		t.Cleanup(func() { stub.execErr = nil })
		err := l.write(context.Background(), Entry{Action: "CREATE", Resource: "node"})
		if !errors.Is(err, boom) {
			t.Fatalf("expected error %v, got %v", boom, err)
		}
	})
}

func TestLogAsyncSuccessAndErrorAndFromRequest(t *testing.T) {
	applog.InitTest()

	t.Run("FromRequest populates IPv4/User-Agent and writes asynchronously", func(t *testing.T) {
		stub := &auditStubDB{called: make(chan struct{}, 1)}
		l := New(&store.Store{Queries: db.New(stub)})

		req := httptest.NewRequest(http.MethodPost, "/api/nodes", nil)
		req.RemoteAddr = "203.0.113.42:54321"
		req.Header.Set("User-Agent", "test-agent/2.0")

		l.FromRequest(req, "u-42", "bob", "NODE_CREATE", "node", "n-1", map[string]any{"region": "eu"})

		select {
		case <-stub.called:
		case <-time.After(2 * time.Second):
			t.Fatal("timed out waiting for async audit write")
		}

		stub.mu.Lock()
		defer stub.mu.Unlock()
		if len(stub.calls) != 1 {
			t.Fatalf("expected 1 call, got %d", len(stub.calls))
		}
		args := stub.calls[0].args
		if *args[7].(*string) != "203.0.113.42" {
			t.Fatalf("ip = %q, want 203.0.113.42", *args[7].(*string))
		}
		if *args[8].(*string) != "test-agent/2.0" {
			t.Fatalf("user agent = %q", *args[8].(*string))
		}
		var details map[string]any
		if err := json.Unmarshal(args[6].([]byte), &details); err != nil || details["region"] != "eu" {
			t.Fatalf("details = %s, err = %v", args[6], err)
		}
	})

	t.Run("async error is swallowed and logged", func(t *testing.T) {
		stub := &auditStubDB{execErr: errors.New("insert failed"), called: make(chan struct{}, 1)}
		l := New(&store.Store{Queries: db.New(stub)})
		l.Log(Entry{Action: "FAIL_CASE", Resource: "system"})

		select {
		case <-stub.called:
		case <-time.After(2 * time.Second):
			t.Fatal("timed out waiting for async error path")
		}
	})

	t.Run("ClientIP handles IPv6 with port", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.RemoteAddr = "[::1]:8443"
		if got := ClientIP(req); got != "::1" {
			t.Fatalf("ClientIP(IPv6) = %q, want ::1", got)
		}
	})
}

type gatedAuditDB struct {
	active    atomic.Int32
	maxActive atomic.Int32
	completed atomic.Int32
	gate      chan struct{}
	entered   chan struct{}
}

func (d *gatedAuditDB) Exec(context.Context, string, ...any) (pgconn.CommandTag, error) {
	cur := d.active.Add(1)
	for {
		prev := d.maxActive.Load()
		if cur <= prev || d.maxActive.CompareAndSwap(prev, cur) {
			break
		}
	}
	if d.entered != nil {
		select {
		case d.entered <- struct{}{}:
		default:
		}
	}
	if d.gate != nil {
		<-d.gate
	} else {
		time.Sleep(10 * time.Millisecond)
	}
	d.active.Add(-1)
	d.completed.Add(1)
	return pgconn.NewCommandTag("INSERT 0 1"), nil
}

func (d *gatedAuditDB) Query(context.Context, string, ...any) (pgx.Rows, error) {
	return nil, errors.New("unexpected query")
}

func (d *gatedAuditDB) QueryRow(context.Context, string, ...any) pgx.Row { return nil }

func TestAuditLoggerBoundedWorkersBackpressureAndDrain(t *testing.T) {
	applog.InitTest()

	// 1. Bounded concurrency: 12 events with maxWorkers=2 never exceed 2 concurrent workers and Close drains all 12.
	slowDB := &gatedAuditDB{}
	l := newWithLimits(db.New(slowDB), 32, 2)
	for i := 0; i < 12; i++ {
		l.Log(Entry{Action: "CREATE", Resource: "server"})
	}
	closeCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := l.Close(closeCtx); err != nil {
		t.Fatalf("Close failed: %v", err)
	}
	if got := slowDB.completed.Load(); got != 12 {
		t.Fatalf("expected 12 drained writes, got %d", got)
	}
	if peak := slowDB.maxActive.Load(); peak > 2 {
		t.Fatalf("peak concurrent audit workers = %d, want <= 2", peak)
	}
	// Post-close Log is ignored cleanly.
	l.Log(Entry{Action: "AFTER_CLOSE", Resource: "server"})
	if slowDB.completed.Load() != 12 {
		t.Fatal("expected post-close Log to be ignored")
	}

	// 2. Queue-full backpressure drops cleanly without blocking.
	gate := make(chan struct{})
	entered := make(chan struct{}, 1)
	blockedDB := &gatedAuditDB{gate: gate, entered: entered}
	bounded := newWithLimits(db.New(blockedDB), 2, 1)
	bounded.Log(Entry{Action: "FIRST", Resource: "server"})
	<-entered // worker 1 is now blocked inside Exec
	// Queue capacity is 2; enqueue 5 more -> 2 buffer, 3 drop cleanly without blocking.
	for i := 0; i < 5; i++ {
		bounded.Log(Entry{Action: "BURST", Resource: "server"})
	}
	close(gate)
	if err := bounded.Close(context.Background()); err != nil {
		t.Fatalf("Close after burst failed: %v", err)
	}
	if got := blockedDB.completed.Load(); got != 3 {
		t.Fatalf("expected 1 in-flight + 2 queued = 3 writes (3 dropped), got %d", got)
	}

	// 3. Close returns context error when workers do not drain before deadline.
	gate2 := make(chan struct{})
	entered2 := make(chan struct{}, 1)
	slowCloseDB := &gatedAuditDB{gate: gate2, entered: entered2}
	timeoutLogger := newWithLimits(db.New(slowCloseDB), 4, 1)
	timeoutLogger.Log(Entry{Action: "SLOW", Resource: "server"})
	<-entered2
	shortCtx, shortCancel := context.WithTimeout(context.Background(), 15*time.Millisecond)
	defer shortCancel()
	if err := timeoutLogger.Close(shortCtx); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("expected DeadlineExceeded on Close timeout, got %v", err)
	}
	close(gate2)

	// 4. Nil store / nil logger Close are safe no-ops.
	nilStoreLogger := New(nil)
	nilStoreLogger.Log(Entry{Action: "NOOP", Resource: "system"})
	if err := nilStoreLogger.Close(context.Background()); err != nil {
		t.Fatalf("nil-store Close error: %v", err)
	}
	var nilLogger *Logger
	if err := nilLogger.Close(context.Background()); err != nil {
		t.Fatalf("nil Close error: %v", err)
	}
}
