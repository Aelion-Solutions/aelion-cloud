package logs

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
)

func scanLogStruct(v any, dest []any) error {
	rv := reflect.ValueOf(v)
	if rv.Kind() == reflect.Ptr {
		rv = rv.Elem()
	}
	for i := 0; i < rv.NumField() && i < len(dest); i++ {
		reflect.ValueOf(dest[i]).Elem().Set(rv.Field(i))
	}
	return nil
}

type logRow struct{ scan func(...any) error }

func (r logRow) Scan(dest ...any) error { return r.scan(dest...) }

type logRows struct {
	items []any
	idx   int
}

func (r *logRows) Close()                                       {}
func (r *logRows) Err() error                                   { return nil }
func (r *logRows) CommandTag() pgconn.CommandTag                { return pgconn.CommandTag{} }
func (r *logRows) FieldDescriptions() []pgconn.FieldDescription { return nil }
func (r *logRows) Next() bool {
	if r.idx < len(r.items) {
		r.idx++
		return true
	}
	return false
}
func (r *logRows) Scan(dest ...any) error { return scanLogStruct(r.items[r.idx-1], dest) }
func (r *logRows) Values() ([]any, error) { return nil, nil }
func (r *logRows) RawValues() [][]byte    { return nil }
func (r *logRows) Conn() *pgx.Conn        { return nil }

type logStubDB struct {
	auditRows    []db.AuditLog
	sysRows      []db.SystemLog
	actionCounts []db.AuditLogActionCountsRow
	userCounts   []db.AuditLogUserCountsRow
	levelCounts  []db.SystemLogLevelCountsRow
	sourceCounts []db.SystemLogSourceCountsRow
	total        int64
	execErr      error
	queryErr     error
}

func (d *logStubDB) Exec(context.Context, string, ...any) (pgconn.CommandTag, error) {
	if d.execErr != nil {
		return pgconn.CommandTag{}, d.execErr
	}
	return pgconn.NewCommandTag("DELETE 4"), nil
}

func (d *logStubDB) Query(_ context.Context, sql string, _ ...any) (pgx.Rows, error) {
	if d.queryErr != nil {
		return nil, d.queryErr
	}
	toAny := func(slice any) []any {
		rv := reflect.ValueOf(slice)
		out := make([]any, rv.Len())
		for i := 0; i < rv.Len(); i++ {
			out[i] = rv.Index(i).Interface()
		}
		return out
	}
	switch {
	case strings.Contains(sql, "ListAuditLogs"):
		return &logRows{items: toAny(d.auditRows)}, nil
	case strings.Contains(sql, "AuditLogActionCounts"):
		return &logRows{items: toAny(d.actionCounts)}, nil
	case strings.Contains(sql, "AuditLogUserCounts"):
		return &logRows{items: toAny(d.userCounts)}, nil
	case strings.Contains(sql, "ListSystemLogs"):
		return &logRows{items: toAny(d.sysRows)}, nil
	case strings.Contains(sql, "SystemLogLevelCounts"):
		return &logRows{items: toAny(d.levelCounts)}, nil
	case strings.Contains(sql, "SystemLogSourceCounts"):
		return &logRows{items: toAny(d.sourceCounts)}, nil
	default:
		return &logRows{}, nil
	}
}

func (d *logStubDB) QueryRow(_ context.Context, sql string, _ ...any) pgx.Row {
	return logRow{scan: func(dest ...any) error {
		if d.queryErr != nil {
			return d.queryErr
		}
		if p, ok := dest[0].(*int64); ok {
			*p = d.total
			return nil
		}
		if p, ok := dest[0].(*int32); ok {
			*p = int32(d.total)
			return nil
		}
		return pgx.ErrNoRows
	}}
}

func TestLogsServiceAuditAndSystem(t *testing.T) {
	now := time.Now().UTC()
	uid := "u1"
	uname := "alice"
	stack := "trace"
	stub := &logStubDB{
		total: 10,
		auditRows: []db.AuditLog{
			{ID: "a1", UserID: &uid, Username: &uname, Action: "login", Resource: "auth", Details: []byte(`{"ok":true}`), Timestamp: now},
		},
		actionCounts: []db.AuditLogActionCountsRow{{Action: "login", Count: 5}},
		userCounts:   []db.AuditLogUserCountsRow{{UserID: &uid, Username: &uname, Count: 5}},
		sysRows: []db.SystemLog{
			{ID: "s1", Source: db.LogSource("socket"), Level: db.LogLevelERROR, Message: "boom", Context: []byte(`{"k":"v"}`), StackTrace: &stack, Timestamp: now},
		},
		levelCounts:  []db.SystemLogLevelCountsRow{{Level: db.LogLevelERROR, Count: 2}},
		sourceCounts: []db.SystemLogSourceCountsRow{{Source: db.LogSource("socket"), Count: 3}},
	}

	svc := New(db.New(stub))
	ctx := context.Background()

	// Audit logs pagination, clamping, stats, cleanup
	aud, err := svc.GetAuditLogs(ctx, AuditFilters{Limit: 0, Offset: -5, StartDate: now.Format(time.RFC3339), EndDate: "bad-date", SortOrder: "asc"})
	if err != nil || len(aud.Logs) != 1 || aud.Limit != 50 || aud.Offset != 0 {
		t.Fatalf("GetAuditLogs: %+v err=%v", aud, err)
	}
	audMax, err := svc.GetAuditLogs(ctx, AuditFilters{Limit: 9999})
	if err != nil || audMax.Limit != 500 {
		t.Fatalf("GetAuditLogs clamp: %+v err=%v", audMax, err)
	}
	aStats, svcErr := svc.GetAuditStats(ctx)
	if svcErr != nil || aStats["byAction"].(map[string]int)["login"] != 5 {
		t.Fatalf("GetAuditStats: %+v err=%+v", aStats, svcErr)
	}
	if n, err := svc.DeleteOldAuditLogs(ctx, now); err != nil || n != 4 {
		t.Fatalf("DeleteOldAuditLogs: %d %v", n, err)
	}

	// System logs pagination, stats, create, client log, cleanup
	sys, err := svc.GetSystemLogs(ctx, SystemFilters{
		Sources: []string{"backend", "daemon", "database", "api", "socket", "rpc", "client", "node", "server", "jobs", "system", "other"},
		Levels:  []string{"debug", "info", "warn", "error", "fatal", "unknown"},
		Limit:   0, Offset: -1,
	})
	if err != nil || len(sys.Logs) != 1 || sys.Logs[0]["stack"] != "trace" || sys.Logs[0]["source"] != "rpc" {
		t.Fatalf("GetSystemLogs: %+v err=%v", sys, err)
	}
	if sysMax, err := svc.GetSystemLogs(ctx, SystemFilters{Limit: 999}); err != nil || sysMax.Limit != 500 {
		t.Fatalf("GetSystemLogs clamp: %+v err=%v", sysMax, err)
	}
	sStats, svcErr := svc.GetSystemLogStats(ctx)
	if svcErr != nil || sStats["bySource"].(map[string]int)["rpc"] != 3 {
		t.Fatalf("GetSystemLogStats: %+v err=%+v", sStats, svcErr)
	}
	created, svcErr := svc.CreateSystemLog(ctx, CreateSystemLogInput{
		Source: "node", Level: "warn", Message: "high cpu",
		Context: map[string]any{"cpu": 99}, StackTrace: "st", NodeID: "n1", ServerID: "s1", UserID: "u1", SessionID: "sess1",
	})
	if svcErr != nil || created["message"] != "high cpu" {
		t.Fatalf("CreateSystemLog: %+v err=%+v", created, svcErr)
	}
	if err := svc.CreateClientLog(ctx, "error", "ui crash", map[string]any{"page": "/"}, "st", "u1", "sess1"); err != nil {
		t.Fatalf("CreateClientLog: %+v", err)
	}
	if n, err := svc.DeleteOldSystemLogs(ctx, now); err != nil || n != 4 {
		t.Fatalf("DeleteOldSystemLogs: %d %v", n, err)
	}

	// Error paths
	stub.execErr = errors.New("write fail")
	if err := svc.CreateClientLog(ctx, "error", "fail", nil, "", "", ""); err == nil || err.Code != "LOG_ERROR" {
		t.Fatalf("CreateClientLog err: %+v", err)
	}
	stub.queryErr = errors.New("read fail")
	if _, err := svc.GetAuditStats(ctx); err == nil || err.Code != "FETCH_ERROR" {
		t.Fatalf("GetAuditStats err: %+v", err)
	}
	if _, err := svc.GetSystemLogStats(ctx); err == nil || err.Code != "FETCH_ERROR" {
		t.Fatalf("GetSystemLogStats err: %+v", err)
	}
}
