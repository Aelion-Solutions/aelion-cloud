package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"runtime"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"

	applog "github.com/Aelion-Solutions/aelion-cloud/backend/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

type recordedExec struct {
	sql  string
	args []any
}

type fakeDBTX struct {
	mu      sync.Mutex
	execs   []recordedExec
	execFn  func(ctx context.Context, call int, sql string, args ...any) error
	execErr error
}

func (f *fakeDBTX) Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	f.mu.Lock()
	call := len(f.execs) + 1
	cp := append([]any(nil), args...)
	f.execs = append(f.execs, recordedExec{sql: sql, args: cp})
	fn := f.execFn
	err := f.execErr
	f.mu.Unlock()

	if fn != nil {
		if fnErr := fn(ctx, call, sql, args...); fnErr != nil {
			return pgconn.CommandTag{}, fnErr
		}
		return pgconn.NewCommandTag("INSERT 0 1"), nil
	}
	if err != nil {
		return pgconn.CommandTag{}, err
	}
	return pgconn.NewCommandTag("INSERT 0 1"), nil
}

func (f *fakeDBTX) Query(context.Context, string, ...any) (pgx.Rows, error) {
	return nil, errors.New("unexpected Query call")
}

func (f *fakeDBTX) QueryRow(context.Context, string, ...any) pgx.Row {
	return errRow{err: errors.New("unexpected QueryRow call")}
}

func (f *fakeDBTX) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.execs)
}

func (f *fakeDBTX) snapshot() []recordedExec {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]recordedExec, len(f.execs))
	copy(out, f.execs)
	return out
}

type errRow struct{ err error }

func (r errRow) Scan(...any) error { return r.err }

type fakeLogPublisher struct {
	mu      sync.Mutex
	records []SystemLogRecord
	onPub   func(count int, rec SystemLogRecord)
}

func (p *fakeLogPublisher) PublishSystemLog(rec SystemLogRecord) {
	p.mu.Lock()
	p.records = append(p.records, rec)
	n := len(p.records)
	cb := p.onPub
	p.mu.Unlock()
	if cb != nil {
		cb(n, rec)
	}
}

func (p *fakeLogPublisher) snapshot() []SystemLogRecord {
	p.mu.Lock()
	defer p.mu.Unlock()
	out := make([]SystemLogRecord, len(p.records))
	copy(out, p.records)
	return out
}

func newTestOfflinePool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	cfg, err := pgxpool.ParseConfig("postgres://user:pass@localhost:1/testdb")
	require.NoError(t, err)
	cfg.ConnConfig.DialFunc = func(context.Context, string, string) (net.Conn, error) {
		return nil, errors.New("offline store test pool")
	}
	pool, err := pgxpool.NewWithConfig(context.Background(), cfg)
	require.NoError(t, err)
	t.Cleanup(pool.Close)
	return pool
}

func waitChannelDrained(t *testing.T, ch chan applog.Record) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for len(ch) > 0 {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for log sink channel to drain (remaining=%d)", len(ch))
		}
		runtime.Gosched()
	}
}

func TestNewIDUniquenessAndFormat(t *testing.T) {
	seen := make(map[string]struct{}, 128)
	for i := 0; i < 128; i++ {
		id := NewID()
		require.NotEmpty(t, id)
		require.GreaterOrEqual(t, len(id), 10)
		_, dup := seen[id]
		require.False(t, dup, "duplicate ID generated: %s", id)
		seen[id] = struct{}{}
	}
}

func TestConnectErrors(t *testing.T) {
	t.Run("invalid database url", func(t *testing.T) {
		st, err := Connect(context.Background(), "://not-a-valid-url")
		require.Nil(t, st)
		require.Error(t, err)
		require.Contains(t, err.Error(), "parse DATABASE_URL")
	})

	t.Run("ping failure against immediately closed tcp listener", func(t *testing.T) {
		ln, err := net.Listen("tcp", "localhost:0")
		require.NoError(t, err)
		defer func() { _ = ln.Close() }()

		// Accept connections and immediately close them so pgx fails handshake
		// cleanly without waiting on TCP SYN retransmission timeouts.
		go func() {
			for {
				conn, acceptErr := ln.Accept()
				if acceptErr != nil {
					return
				}
				_ = conn.Close()
			}
		}()

		_, port, err := net.SplitHostPort(ln.Addr().String())
		require.NoError(t, err)

		dsn := fmt.Sprintf("postgres://user:pass@localhost:%s/testdb?sslmode=disable", port)
		st, err := Connect(context.Background(), dsn)
		require.Nil(t, st)
		require.Error(t, err)
		require.Contains(t, err.Error(), "ping database")
	})
}

func TestStoreMigrateAndCloseWithOfflinePool(t *testing.T) {
	ctx := context.Background()

	t.Run("migrate surfaces connection error after wiring embedded fs", func(t *testing.T) {
		st := &Store{Pool: newTestOfflinePool(t)}
		err := st.Migrate(ctx)
		require.Error(t, err)
	})

	t.Run("migrate down surfaces connection error after wiring embedded fs", func(t *testing.T) {
		st := &Store{Pool: newTestOfflinePool(t)}
		err := st.MigrateDown(ctx)
		require.Error(t, err)
	})

	t.Run("close releases pool", func(t *testing.T) {
		st := &Store{Pool: newTestOfflinePool(t)}
		st.Close()
		require.Error(t, st.Pool.Ping(ctx))
	})
}

func TestMapLogSource(t *testing.T) {
	cases := []struct {
		input string
		want  db.LogSource
	}{
		{input: "rpc", want: db.LogSourceRPC},
		{input: "jobs", want: db.LogSourceJOBS},
		{input: "api", want: db.LogSourceAPI},
		{input: "http", want: db.LogSourceAPI},
		{input: "database", want: db.LogSourceDATABASE},
		{input: "store", want: db.LogSourceDATABASE},
		{input: "system", want: db.LogSourceSYSTEM},
		{input: "backend", want: db.LogSourceBACKEND},
		{input: "", want: db.LogSourceBACKEND},
		{input: "unknown-module", want: db.LogSourceBACKEND},
	}

	for _, tc := range cases {
		t.Run("source_"+tc.input, func(t *testing.T) {
			require.Equal(t, tc.want, mapLogSource(tc.input))
		})
	}
}

func TestLogSinkBatchFlushAndPublisher(t *testing.T) {
	t.Cleanup(func() { applog.SetSink(nil) })

	fdb := &fakeDBTX{}
	st := &Store{Queries: db.New(fdb)}

	flushed := make(chan struct{})
	var once sync.Once
	pub := &fakeLogPublisher{
		onPub: func(count int, _ SystemLogRecord) {
			if count == 100 {
				once.Do(func() { close(flushed) })
			}
		},
	}

	sink := NewLogSink(st, pub)
	defer sink.Close()

	sources := []string{"rpc", "jobs", "api", "http", "database", "store", "system", "other"}
	for i := 0; i < 100; i++ {
		var recCtx map[string]any
		if i%2 == 0 {
			recCtx = map[string]any{"idx": i, "component": "test"}
		}
		sink.Write(applog.Record{
			Level:   "INFO",
			Source:  sources[i%len(sources)],
			Message: fmt.Sprintf("msg-%d", i),
			Context: recCtx,
		})
	}

	select {
	case <-flushed:
	case <-time.After(3 * time.Second):
		t.Fatalf("timed out waiting for batch flush; execs=%d", fdb.count())
	}

	execs := fdb.snapshot()
	require.Len(t, execs, 100)

	recs := pub.snapshot()
	require.Len(t, recs, 100)
	require.Equal(t, db.LogSourceRPC, recs[0].Source)
	require.Equal(t, db.LogLevelINFO, recs[0].Level)
	require.Equal(t, "msg-0", recs[0].Message)
	require.NotEmpty(t, recs[0].ID)
	require.False(t, recs[0].Timestamp.IsZero())

	var decoded map[string]any
	require.NoError(t, json.Unmarshal(recs[0].Context, &decoded))
	require.Equal(t, "test", decoded["component"])
	require.Nil(t, recs[1].Context)
}

func TestLogSinkCloseFlushesPendingAndHandlesNilPublisherAndErrors(t *testing.T) {
	t.Run("close flushes buffered records with nil publisher", func(t *testing.T) {
		t.Cleanup(func() { applog.SetSink(nil) })

		fdb := &fakeDBTX{}
		st := &Store{Queries: db.New(fdb)}
		sink := NewLogSink(st, nil)

		sink.Write(applog.Record{
			Level:   "WARN",
			Source:  "http",
			Message: "pending-on-shutdown",
			Context: map[string]any{"ok": true},
		})
		waitChannelDrained(t, sink.ch)

		sink.Close()

		execs := fdb.snapshot()
		require.Len(t, execs, 1)
		require.Equal(t, db.LogSourceAPI, execs[0].args[1])
		require.Equal(t, db.LogLevelWARN, execs[0].args[2])
		require.Equal(t, "pending-on-shutdown", execs[0].args[3])
	})

	t.Run("db insert error suppresses publisher fanout", func(t *testing.T) {
		t.Cleanup(func() { applog.SetSink(nil) })

		fdb := &fakeDBTX{execErr: errors.New("insert failed")}
		st := &Store{Queries: db.New(fdb)}
		pub := &fakeLogPublisher{}
		sink := NewLogSink(st, pub)

		sink.Write(applog.Record{
			Level:   "ERROR",
			Source:  "database",
			Message: "failed-persist",
		})
		waitChannelDrained(t, sink.ch)

		sink.Close()

		require.Equal(t, 1, fdb.count())
		require.Empty(t, pub.snapshot())
	})
}

func TestLogSinkDropsWhenBufferFull(t *testing.T) {
	t.Cleanup(func() { applog.SetSink(nil) })

	inExec := make(chan struct{})
	unblock := make(chan struct{})
	reached1100 := make(chan struct{})
	var blockOnce sync.Once
	var doneOnce sync.Once

	fdb := &fakeDBTX{
		execFn: func(_ context.Context, call int, _ string, _ ...any) error {
			if call == 1 {
				blockOnce.Do(func() {
					close(inExec)
					<-unblock
				})
			}
			if call == 1100 {
				doneOnce.Do(func() { close(reached1100) })
			}
			return nil
		},
	}
	st := &Store{Queries: db.New(fdb)}
	sink := NewLogSink(st, nil)

	// Trigger the first batch flush so the worker goroutine blocks inside Exec.
	for i := 0; i < 100; i++ {
		sink.Write(applog.Record{Level: "INFO", Source: "system", Message: "prime"})
	}
	select {
	case <-inExec:
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for worker to enter Exec")
	}

	// Channel capacity is 1024; writing 1030 items while worker is blocked must
	// drop excess records immediately instead of blocking.
	for i := 0; i < 1030; i++ {
		sink.Write(applog.Record{Level: "INFO", Source: "system", Message: "overflow"})
	}
	close(unblock)

	select {
	case <-reached1100:
	case <-time.After(3 * time.Second):
		t.Fatalf("timed out waiting for queued batches to flush; execs=%d", fdb.count())
	}

	sink.Close()
	// At most 100 (initial batch) + 1024 (channel buffer) = 1124 records could be persisted.
	require.LessOrEqual(t, fdb.count(), 1124)
	require.GreaterOrEqual(t, fdb.count(), 1100)
}
