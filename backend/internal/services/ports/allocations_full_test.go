package ports

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

func scanPortStruct(v any, dest []any) error {
	rv := reflect.ValueOf(v)
	if rv.Kind() == reflect.Ptr {
		rv = rv.Elem()
	}
	for i := 0; i < rv.NumField() && i < len(dest); i++ {
		reflect.ValueOf(dest[i]).Elem().Set(rv.Field(i))
	}
	return nil
}

type pRow struct{ scan func(...any) error }

func (r pRow) Scan(dest ...any) error { return r.scan(dest...) }

type pRows struct {
	items []any
	idx   int
}

func (r *pRows) Close()                                       {}
func (r *pRows) Err() error                                   { return nil }
func (r *pRows) CommandTag() pgconn.CommandTag                { return pgconn.CommandTag{} }
func (r *pRows) FieldDescriptions() []pgconn.FieldDescription { return nil }
func (r *pRows) Next() bool {
	if r.idx < len(r.items) {
		r.idx++
		return true
	}
	return false
}
func (r *pRows) Scan(dest ...any) error {
	if len(dest) == 1 {
		reflect.ValueOf(dest[0]).Elem().Set(reflect.ValueOf(r.items[r.idx-1]))
		return nil
	}
	return scanPortStruct(r.items[r.idx-1], dest)
}
func (r *pRows) Values() ([]any, error) { return nil, nil }
func (r *pRows) RawValues() [][]byte    { return nil }
func (r *pRows) Conn() *pgx.Conn        { return nil }

type portStubDB struct {
	res         *db.NodeResource
	serverPorts []int32
	allocPorts  []int32
	servers     map[string]db.Server
	visible     []db.ServerPortAllocation
	extraAlloc  *db.ServerPortAllocation
	execErr     error
}

func (d *portStubDB) Exec(context.Context, string, ...any) (pgconn.CommandTag, error) {
	return pgconn.CommandTag{}, d.execErr
}

func (d *portStubDB) Query(_ context.Context, sql string, _ ...any) (pgx.Rows, error) {
	switch {
	case strings.Contains(sql, "ListServerPortsForNode"):
		items := make([]any, len(d.serverPorts))
		for i, p := range d.serverPorts {
			items[i] = p
		}
		return &pRows{items: items}, nil
	case strings.Contains(sql, "ListAllocatedPortsForNode"):
		items := make([]any, len(d.allocPorts))
		for i, p := range d.allocPorts {
			items[i] = p
		}
		return &pRows{items: items}, nil
	case strings.Contains(sql, "ListVisiblePortAllocations"):
		items := make([]any, len(d.visible))
		for i, v := range d.visible {
			items[i] = v
		}
		return &pRows{items: items}, nil
	default:
		return &pRows{}, nil
	}
}

func (d *portStubDB) QueryRow(_ context.Context, sql string, args ...any) pgx.Row {
	switch {
	case strings.Contains(sql, "GetNodeResourcesByNodeID"):
		if d.res == nil {
			return pRow{scan: func(...any) error { return pgx.ErrNoRows }}
		}
		return pRow{scan: func(dest ...any) error { return scanPortStruct(*d.res, dest) }}
	case strings.Contains(sql, "GetServerByID"):
		s, ok := d.servers[args[0].(string)]
		if !ok {
			return pRow{scan: func(...any) error { return pgx.ErrNoRows }}
		}
		return pRow{scan: func(dest ...any) error { return scanPortStruct(s, dest) }}
	case strings.Contains(sql, "CreateExtraPortAllocation"):
		row := db.ServerPortAllocation{ID: args[0].(string), ServerID: args[1].(string), NodeID: args[2].(string), Port: args[3].(int32), Label: args[4].(string)}
		return pRow{scan: func(dest ...any) error { return scanPortStruct(row, dest) }}
	case strings.Contains(sql, "GetExtraPortAllocation"):
		if d.extraAlloc == nil {
			return pRow{scan: func(...any) error { return pgx.ErrNoRows }}
		}
		return pRow{scan: func(dest ...any) error { return scanPortStruct(*d.extraAlloc, dest) }}
	default:
		return pRow{scan: func(...any) error { return pgx.ErrNoRows }}
	}
}

func TestPortAllocationsEndToEnd(t *testing.T) {
	stub := &portStubDB{
		res:         &db.NodeResource{NodeID: "n1", PortRangeStart: 25565, PortRangeEnd: 25568, ReservedPorts: []byte("[25565]")},
		serverPorts: []int32{25566},
		allocPorts:  []int32{25567},
		servers:     map[string]db.Server{"srv-1": {ID: "srv-1", NodeID: "n1"}},
		visible:     []db.ServerPortAllocation{{ID: "a1", ServerID: "srv-1", Port: 25566}},
		extraAlloc:  &db.ServerPortAllocation{ID: "a2", ServerID: "srv-1", Port: 25568},
	}
	q := db.New(stub)
	ctx := context.Background()

	// FindAvailablePortForNode picks 25568 (only free port in 25565-25568)
	p, err := FindAvailablePortForNode(ctx, q, "n1")
	if err != nil || p != 25568 {
		t.Fatalf("FindAvailablePortForNode = %d err=%v, want 25568", p, err)
	}
	// Passing 25568 as extraUsed exhausts range
	if _, err := FindAvailablePortForNode(ctx, q, "n1", 25568); err == nil {
		t.Fatal("expected exhausted port range error")
	}

	if err := EnsurePrimaryPortAllocation(ctx, q, "srv-1", "n1", 25566); err != nil {
		t.Fatalf("EnsurePrimaryPortAllocation: %v", err)
	}

	longLabel := strings.Repeat("x", 80)
	alloc, svcErr := AllocateExtraPort(ctx, q, "srv-1", &longLabel)
	if svcErr != nil || alloc.Port != 25568 || len(alloc.Label) != 64 {
		t.Fatalf("AllocateExtraPort: %+v err=%+v", alloc, svcErr)
	}
	if _, err := AllocateExtraPort(ctx, q, "missing", nil); err == nil || err.Code != "NOT_FOUND" {
		t.Fatalf("AllocateExtraPort missing server: %+v", err)
	}

	if list, err := ListVisiblePortAllocations(ctx, q, "srv-1"); err != nil || len(list) != 1 {
		t.Fatalf("ListVisiblePortAllocations: %+v err=%+v", list, err)
	}
	if err := ReleaseExtraPort(ctx, q, "srv-1", "a2"); err != nil {
		t.Fatalf("ReleaseExtraPort: %+v", err)
	}
	stub.execErr = errors.New("del fail")
	if err := ReleaseExtraPort(ctx, q, "srv-1", "a2"); err == nil || err.Code != "PORT_RELEASE_ERROR" {
		t.Fatalf("ReleaseExtraPort db err: %+v", err)
	}
	stub.extraAlloc = nil
	if err := ReleaseExtraPort(ctx, q, "srv-1", "missing"); err == nil || err.Code != "NOT_FOUND" {
		t.Fatalf("ReleaseExtraPort missing: %+v", err)
	}
}
