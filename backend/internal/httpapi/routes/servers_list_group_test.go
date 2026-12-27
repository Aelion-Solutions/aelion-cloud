package routes

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

type groupRefStubRows struct {
	items []db.ListServerGroupsRow
	idx   int
}

func (r *groupRefStubRows) Close()                                       {}
func (r *groupRefStubRows) Err() error                                   { return nil }
func (r *groupRefStubRows) CommandTag() pgconn.CommandTag                { return pgconn.CommandTag{} }
func (r *groupRefStubRows) FieldDescriptions() []pgconn.FieldDescription { return nil }
func (r *groupRefStubRows) Values() ([]any, error)                       { return nil, nil }
func (r *groupRefStubRows) RawValues() [][]byte                          { return nil }
func (r *groupRefStubRows) Conn() *pgx.Conn                              { return nil }
func (r *groupRefStubRows) Next() bool {
	if r.idx < len(r.items) {
		r.idx++
		return true
	}
	return false
}
func (r *groupRefStubRows) Scan(dest ...any) error {
	rv := reflect.ValueOf(r.items[r.idx-1])
	for i := 0; i < rv.NumField() && i < len(dest); i++ {
		reflect.ValueOf(dest[i]).Elem().Set(rv.Field(i))
	}
	return nil
}

type groupRefStubDB struct {
	groups   []db.ListServerGroupsRow
	queryErr error
	lastIDs  []string
}

func (d *groupRefStubDB) Exec(context.Context, string, ...any) (pgconn.CommandTag, error) {
	return pgconn.CommandTag{}, nil
}
func (d *groupRefStubDB) QueryRow(context.Context, string, ...any) pgx.Row {
	return nil
}
func (d *groupRefStubDB) Query(_ context.Context, _ string, args ...any) (pgx.Rows, error) {
	if len(args) > 0 {
		if ids, ok := args[0].([]string); ok {
			d.lastIDs = append([]string(nil), ids...)
		}
	}
	if d.queryErr != nil {
		return nil, d.queryErr
	}
	return &groupRefStubRows{items: d.groups}, nil
}

func TestResolveServerGroupRefs(t *testing.T) {
	t.Parallel()

	g1 := "grp-1"
	g2 := "grp-2"
	empty := ""
	rows := []db.Server{
		{ID: "s1", GroupID: &g1},
		{ID: "s2", GroupID: &g1}, // duplicate group id deduplicated
		{ID: "s3", GroupID: &g2},
		{ID: "s4", GroupID: nil},
		{ID: "s5", GroupID: &empty},
	}

	if got := resolveServerGroupRefs(context.Background(), nil, rows); got != nil {
		t.Fatalf("expected nil for nil queries, got %+v", got)
	}
	if got := resolveServerGroupRefs(context.Background(), db.New(&groupRefStubDB{}), []db.Server{{ID: "standalone"}}); got != nil {
		t.Fatalf("expected nil when no rows have group IDs, got %+v", got)
	}

	stub := &groupRefStubDB{
		groups: []db.ListServerGroupsRow{
			{ID: g1, Name: "lobby"},
			{ID: g2, Name: "bedwars"},
		},
	}
	got := resolveServerGroupRefs(context.Background(), db.New(stub), rows)
	if len(stub.lastIDs) != 2 {
		t.Fatalf("expected 2 deduplicated group IDs queried, got %v", stub.lastIDs)
	}
	if got[g1] == nil || got[g1].Name != "lobby" || got[g2] == nil || got[g2].Name != "bedwars" {
		t.Fatalf("unexpected resolved group refs: %+v", got)
	}

	stub.queryErr = errors.New("db err")
	if errRes := resolveServerGroupRefs(context.Background(), db.New(stub), rows); errRes != nil {
		t.Fatalf("expected nil on query error, got %+v", errRes)
	}
}
