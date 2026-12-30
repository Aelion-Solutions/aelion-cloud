package console

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
	types "github.com/Aelion-Solutions/aelion-cloud/gen/go/aelion/cloud/v2/types"
)

func scanConsoleStruct(v any, dest []any) error {
	rv := reflect.ValueOf(v)
	if rv.Kind() == reflect.Ptr {
		rv = rv.Elem()
	}
	for i := 0; i < rv.NumField() && i < len(dest); i++ {
		reflect.ValueOf(dest[i]).Elem().Set(rv.Field(i))
	}
	return nil
}

type conRow struct{ scan func(...any) error }

func (r conRow) Scan(dest ...any) error { return r.scan(dest...) }

type conRows struct {
	items []db.ConsoleLog
	idx   int
}

func (r *conRows) Close()                                       {}
func (r *conRows) Err() error                                   { return nil }
func (r *conRows) CommandTag() pgconn.CommandTag                { return pgconn.CommandTag{} }
func (r *conRows) FieldDescriptions() []pgconn.FieldDescription { return nil }
func (r *conRows) Next() bool {
	if r.idx < len(r.items) {
		r.idx++
		return true
	}
	return false
}
func (r *conRows) Scan(dest ...any) error { return scanConsoleStruct(r.items[r.idx-1], dest) }
func (r *conRows) Values() ([]any, error) { return nil, nil }
func (r *conRows) RawValues() [][]byte    { return nil }
func (r *conRows) Conn() *pgx.Conn        { return nil }

type conStubDB struct {
	logs      []db.ConsoleLog
	maxID     int64
	maxIDErr  error
	queryErr  error
	execErr   error
	lastLimit int32

	exec func(sql string, args []any) error
}

func (d *conStubDB) Exec(_ context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	if d.exec != nil {
		return pgconn.CommandTag{}, d.exec(sql, args)
	}
	return pgconn.CommandTag{}, d.execErr
}

func (d *conStubDB) Query(_ context.Context, _ string, args ...any) (pgx.Rows, error) {
	if d.queryErr != nil {
		return nil, d.queryErr
	}
	for _, a := range args {
		if n, ok := a.(int32); ok {
			d.lastLimit = n
		}
	}
	return &conRows{items: d.logs}, nil
}

func (d *conStubDB) QueryRow(_ context.Context, sql string, _ ...any) pgx.Row {
	if strings.Contains(sql, "GetMaxConsoleLogID") {
		return conRow{scan: func(dest ...any) error {
			if d.maxIDErr != nil {
				return d.maxIDErr
			}
			*dest[0].(*int64) = d.maxID
			return nil
		}}
	}
	return conRow{scan: func(...any) error { return pgx.ErrNoRows }}
}

func TestConsoleService(t *testing.T) {
	t1 := time.Date(2026, 6, 1, 10, 0, 0, 0, time.UTC)
	t2 := t1.Add(time.Second)
	stub := &conStubDB{
		maxID: 2,
		logs: []db.ConsoleLog{
			{ID: 2, ServerID: "srv-1", Type: "STDOUT", Content: "second", Timestamp: t2},
			{ID: 1, ServerID: "srv-1", Type: "COMMAND", Content: "> say hi", Timestamp: t1},
		},
	}
	svc := New(db.New(stub))
	ctx := context.Background()

	if err := svc.AddMessage(ctx, "srv-1", types.ConsoleLineType_CONSOLE_LINE_STDOUT, "hello"); err != nil {
		t.Fatalf("AddMessage: %v", err)
	}

	hist, err := svc.GetHistory(ctx, "srv-1", HistoryOptions{Limit: 0})
	if err != nil || len(hist) != 2 || stub.lastLimit != HistoryLimit {
		t.Fatalf("GetHistory: len=%d limit=%d err=%v", len(hist), stub.lastLimit, err)
	}
	if _, err := svc.GetHistory(ctx, "srv-1", HistoryOptions{Limit: HistoryLimit + 50}); err != nil || stub.lastLimit != HistoryLimit {
		t.Fatalf("GetHistory clamp: limit=%d err=%v", stub.lastLimit, err)
	}

	// GetLatestMessages reverses DESC rows into chronological order
	latest, err := svc.GetLatestMessages(ctx, "srv-1", 0)
	if err != nil || latest.LatestID == nil || *latest.LatestID != 2 || len(latest.Messages) != 2 {
		t.Fatalf("GetLatestMessages: %+v err=%v", latest, err)
	}
	if latest.Messages[0].Content != "> say hi" || latest.Messages[1].Content != "second" {
		t.Fatalf("expected chronological order, got %+v", latest.Messages)
	}

	// No rows on maxID leaves LatestID nil
	stub.maxIDErr = pgx.ErrNoRows
	latestNoMax, err := svc.GetLatestMessages(ctx, "srv-1", 50)
	if err != nil || latestNoMax.LatestID != nil {
		t.Fatalf("no maxID: %+v err=%v", latestNoMax, err)
	}

	// Real DB error on maxID propagates
	stub.maxIDErr = errors.New("db fail")
	if _, err := svc.GetLatestMessages(ctx, "srv-1", 50); err == nil {
		t.Fatal("expected maxID error")
	}

	stub.queryErr = errors.New("query fail")
	if _, err := svc.GetHistory(ctx, "srv-1", HistoryOptions{Limit: 10}); err == nil {
		t.Fatal("expected GetHistory error")
	}

	if err := svc.DeleteServerHistory(ctx, "srv-1"); err != nil {
		t.Fatalf("DeleteServerHistory: %v", err)
	}

	// PruneOldMessages uses DefaultRetention when maxAge <= 0 and handles nil safely.
	if _, err := svc.PruneOldMessages(ctx, 0); err != nil {
		t.Fatalf("PruneOldMessages(0): %v", err)
	}
	if _, err := svc.PruneOldMessages(ctx, 24*time.Hour); err != nil {
		t.Fatalf("PruneOldMessages(24h): %v", err)
	}
	var nilSvc *Service
	if n, err := nilSvc.PruneOldMessages(ctx, 0); err != nil || n != 0 {
		t.Fatalf("nil PruneOldMessages: n=%d err=%v", n, err)
	}
}

func TestAddMessagesStoresABatchWithOneStatement(t *testing.T) {
	var batches, singles int
	var stored []string
	svc := New(db.New(&conStubDB{exec: func(sql string, args []any) error {
		if strings.Contains(sql, "name: InsertConsoleLogs ") {
			batches++
			stored = args[2].([]string)
			return nil
		}
		singles++
		return nil
	}}))
	lines := []Line{
		{ServerID: "srv-1", Type: types.ConsoleLineType_CONSOLE_LINE_STDOUT, Content: "a"},
		{ServerID: "srv-1", Type: types.ConsoleLineType_CONSOLE_LINE_STDERR, Content: "b"},
		{ServerID: "srv-2", Type: types.ConsoleLineType_CONSOLE_LINE_STDOUT, Content: "c"},
	}
	if err := svc.AddMessages(context.Background(), lines); err != nil {
		t.Fatal(err)
	}
	if batches != 1 || singles != 0 || !reflect.DeepEqual(stored, []string{"a", "b", "c"}) {
		t.Fatalf("batches=%d singles=%d stored=%v", batches, singles, stored)
	}
}

func TestAddMessagesKeepsGoodLinesWhenOneIsRejected(t *testing.T) {
	rejected := &pgconn.PgError{Code: "22021", Message: "invalid byte sequence"}
	var stored []string
	svc := New(db.New(&conStubDB{exec: func(sql string, args []any) error {
		if strings.Contains(sql, "name: InsertConsoleLogs ") {
			return rejected
		}
		content := args[2].(string)
		if content == "bad" {
			return rejected
		}
		stored = append(stored, content)
		return nil
	}}))
	err := svc.AddMessages(context.Background(), []Line{{ServerID: "s", Content: "a"}, {ServerID: "s", Content: "bad"}, {ServerID: "s", Content: "b"}})
	if !errors.Is(err, rejected) {
		t.Fatalf("the rejected line must be reported, got %v", err)
	}
	if !reflect.DeepEqual(stored, []string{"a", "b"}) {
		t.Fatalf("stored %v, want the two good lines", stored)
	}
}

func TestAddMessagesDoesNotRepeatABatchOfUnknownOutcome(t *testing.T) {
	lost := errors.New("connection lost")
	calls := 0
	svc := New(db.New(&conStubDB{exec: func(string, []any) error {
		calls++
		return lost
	}}))
	if err := svc.AddMessages(context.Background(), []Line{{ServerID: "s"}, {ServerID: "s"}}); !errors.Is(err, lost) {
		t.Fatalf("got %v", err)
	}
	if calls != 1 {
		t.Fatalf("%d statements after a lost connection, want 1", calls)
	}
}
