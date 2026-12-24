package clienthealth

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

func scanCHStruct(v any, dest []any) error {
	rv := reflect.ValueOf(v)
	if rv.Kind() == reflect.Ptr {
		rv = rv.Elem()
	}
	for i := 0; i < rv.NumField() && i < len(dest); i++ {
		reflect.ValueOf(dest[i]).Elem().Set(rv.Field(i))
	}
	return nil
}

type chRow struct{ scan func(...any) error }

func (r chRow) Scan(dest ...any) error { return r.scan(dest...) }

type chRows struct {
	items []any
	idx   int
}

func (r *chRows) Close()                                       {}
func (r *chRows) Err() error                                   { return nil }
func (r *chRows) CommandTag() pgconn.CommandTag                { return pgconn.CommandTag{} }
func (r *chRows) FieldDescriptions() []pgconn.FieldDescription { return nil }
func (r *chRows) Next() bool {
	if r.idx < len(r.items) {
		r.idx++
		return true
	}
	return false
}
func (r *chRows) Scan(dest ...any) error { return scanCHStruct(r.items[r.idx-1], dest) }
func (r *chRows) Values() ([]any, error) { return nil, nil }
func (r *chRows) RawValues() [][]byte    { return nil }
func (r *chRows) Conn() *pgx.Conn        { return nil }

type chStubDB struct {
	execErr      error
	total        int64
	errCount     int64
	warnCount    int64
	uniqueCount  int64
	breakdown    []db.ClientHealthStatusCodeBreakdownRow
	topEndpoints []db.ClientHealthTopErrorEndpointsRow
	recent       []db.ListRecentClientHealthEventsRow
	trends       []db.ListClientHealthEventsForTrendRow
}

func (d *chStubDB) Exec(context.Context, string, ...any) (pgconn.CommandTag, error) {
	if d.execErr != nil {
		return pgconn.CommandTag{}, d.execErr
	}
	return pgconn.NewCommandTag("DELETE 3"), nil
}

func (d *chStubDB) Query(_ context.Context, sql string, _ ...any) (pgx.Rows, error) {
	toAny := func(slice any) []any {
		rv := reflect.ValueOf(slice)
		out := make([]any, rv.Len())
		for i := 0; i < rv.Len(); i++ {
			out[i] = rv.Index(i).Interface()
		}
		return out
	}
	switch {
	case strings.Contains(sql, "ClientHealthStatusCodeBreakdown"):
		return &chRows{items: toAny(d.breakdown)}, nil
	case strings.Contains(sql, "ClientHealthTopErrorEndpoints"):
		return &chRows{items: toAny(d.topEndpoints)}, nil
	case strings.Contains(sql, "ListRecentClientHealthEvents"):
		return &chRows{items: toAny(d.recent)}, nil
	case strings.Contains(sql, "ListClientHealthEventsForTrend"):
		return &chRows{items: toAny(d.trends)}, nil
	default:
		return &chRows{}, nil
	}
}

func (d *chStubDB) QueryRow(_ context.Context, sql string, args ...any) pgx.Row {
	switch {
	case strings.Contains(sql, "CountClientHealthEventsSinceByType"):
		val := d.errCount
		if len(args) > 1 && args[1] == "warning" {
			val = d.warnCount
		}
		return chRow{scan: func(dest ...any) error {
			if p, ok := dest[0].(*int32); ok {
				*p = int32(val)
				return nil
			}
			*dest[0].(*int64) = val
			return nil
		}}
	case strings.Contains(sql, "CountClientHealthEventsSince"):
		return chRow{scan: func(dest ...any) error {
			if p, ok := dest[0].(*int32); ok {
				*p = int32(d.total)
				return nil
			}
			*dest[0].(*int64) = d.total
			return nil
		}}
	case strings.Contains(sql, "CountDistinctClientHealthClientsSince"):
		return chRow{scan: func(dest ...any) error {
			if p, ok := dest[0].(*int32); ok {
				*p = int32(d.uniqueCount)
				return nil
			}
			*dest[0].(*int64) = d.uniqueCount
			return nil
		}}
	default:
		return chRow{scan: func(...any) error { return pgx.ErrNoRows }}
	}
}

func TestClientHealthHelpersAndService(t *testing.T) {
	// Pure helpers
	if got := AnonymizeIP(""); got != "" {
		t.Fatalf("empty IP = %q", got)
	}
	if got := AnonymizeIP("203.0.113.42"); got != "203.0.xxx.xxx" {
		t.Fatalf("IPv4 anonymize = %q", got)
	}
	if got := AnonymizeIP("2001:db8:85a3:0:0:8a2e:370:7334"); got != "2001:db8:85a3:0:xxxx:xxxx:xxxx:xxxx" {
		t.Fatalf("IPv6 anonymize = %q", got)
	}
	if got := AnonymizeIP("not-an-ip"); got != "" {
		t.Fatalf("unknown IP = %q", got)
	}
	if got := HashClientID("Mozilla", "203.0.113.1"); len(got) != 16 {
		t.Fatalf("HashClientID len = %d", len(got))
	}
	if got := Clip("abcdef", 3); got != "abc" {
		t.Fatalf("Clip = %q", got)
	}
	if got := Clip("abc", 10); got != "abc" {
		t.Fatalf("Clip short = %q", got)
	}

	meta := MetaFromRequest("Agent/1.0", "usr-1", "203.0.113.5:54321")
	if meta.IPAddress != "203.0.xxx.xxx" || meta.UserID != "usr-1" || len(meta.ClientID) != 16 {
		t.Fatalf("MetaFromRequest: %+v", meta)
	}
	metaNoPort := MetaFromRequest("Agent/1.0", "usr-1", "203.0.113.5")
	if metaNoPort.IPAddress != "203.0.xxx.xxx" {
		t.Fatalf("MetaFromRequest no port: %+v", metaNoPort)
	}

	code500 := int32(502)
	code404 := int32(404)
	ep := "/api/servers"
	now := time.Now().UTC()
	stub := &chStubDB{
		total:       10,
		errCount:    4,
		warnCount:   2,
		uniqueCount: 3,
		breakdown: []db.ClientHealthStatusCodeBreakdownRow{
			{StatusCode: &code500, Count: 3},
			{StatusCode: &code404, Count: 2},
			{StatusCode: nil, Count: 1},
		},
		topEndpoints: []db.ClientHealthTopErrorEndpointsRow{
			{Endpoint: &ep, Count: 4},
		},
		recent: []db.ListRecentClientHealthEventsRow{
			{ID: "e1", EventType: "error", StatusCode: &code500, Endpoint: &ep, Timestamp: now},
		},
		trends: []db.ListClientHealthEventsForTrendRow{
			{EventType: "error", Timestamp: now.Add(-time.Hour)},
			{EventType: "warning", Timestamp: now},
			{EventType: "error", Timestamp: now},
		},
	}

	svc := New(db.New(stub))
	ctx := context.Background()

	// RecordEvent validation & success & DB error
	if err := svc.RecordEvent(ctx, EventInput{EventType: "invalid"}, meta); err == nil || err.Code != "VALIDATION_ERROR" {
		t.Fatalf("invalid event type: %+v", err)
	}
	dur := int32(120)
	if err := svc.RecordEvent(ctx, EventInput{
		EventType: "error", Endpoint: ep, ErrorCode: "E500", ErrorMessage: "boom",
		PageURL: "/servers", SessionID: "sess-1", StatusCode: &code500, Duration: &dur,
	}, meta); err != nil {
		t.Fatalf("RecordEvent valid failed: %+v", err)
	}
	stub.execErr = errors.New("insert fail")
	if err := svc.RecordEvent(ctx, EventInput{EventType: "network"}, meta); err == nil || err.Code != "HEALTH_EVENT_ERROR" {
		t.Fatalf("RecordEvent db err: %+v", err)
	}
	stub.execErr = nil

	// Stats across all period options
	for _, p := range []string{"", "1h", "7d", "30d"} {
		stats, err := svc.Stats(ctx, p)
		if err != nil {
			t.Fatalf("Stats(%q) err: %v", p, err)
		}
		summary := stats["summary"].(map[string]any)
		if summary["serverErrors"] != 3 || summary["clientErrors"] != 2 || summary["errorRate"] != 40.0 {
			t.Fatalf("Stats(%q) summary: %+v", p, summary)
		}
		trend := stats["hourlyTrend"].([]map[string]any)
		if len(trend) != 2 {
			t.Fatalf("Stats(%q) trend len = %d", p, len(trend))
		}
	}

	// Cleanup across retention options
	for _, window := range []string{"7d", "30d", "90d"} {
		if n, err := svc.Cleanup(ctx, window); err != nil || n != 3 {
			t.Fatalf("Cleanup(%q): n=%d err=%v", window, n, err)
		}
	}
}
