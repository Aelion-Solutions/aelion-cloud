package ports

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"sync"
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
	mu               sync.Mutex
	res              *db.NodeResource
	serverPorts      []int32
	allocPorts       []int32
	servers          map[string]db.Server
	visible          []db.ServerPortAllocation
	extraAlloc       *db.ServerPortAllocation
	execErr          error
	createErrFn      func(port int32, label string) error
	getNodeResCalled int
}

func (d *portStubDB) Exec(context.Context, string, ...any) (pgconn.CommandTag, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	return pgconn.CommandTag{}, d.execErr
}

func (d *portStubDB) Query(_ context.Context, sql string, _ ...any) (pgx.Rows, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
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
	d.mu.Lock()
	defer d.mu.Unlock()
	switch {
	case strings.Contains(sql, "GetNodeResourcesByNodeID"):
		d.getNodeResCalled++
		if d.res == nil {
			return pRow{scan: func(...any) error { return pgx.ErrNoRows }}
		}
		res := *d.res
		return pRow{scan: func(dest ...any) error { return scanPortStruct(res, dest) }}
	case strings.Contains(sql, "GetServerByID"):
		s, ok := d.servers[args[0].(string)]
		if !ok {
			return pRow{scan: func(...any) error { return pgx.ErrNoRows }}
		}
		return pRow{scan: func(dest ...any) error { return scanPortStruct(s, dest) }}
	case strings.Contains(sql, "CreateExtraPortAllocation"):
		port := args[3].(int32)
		label := args[4].(string)
		if d.createErrFn != nil {
			if err := d.createErrFn(port, label); err != nil {
				return pRow{scan: func(...any) error { return err }}
			}
		}
		d.allocPorts = append(d.allocPorts, port)
		row := db.ServerPortAllocation{ID: args[0].(string), ServerID: args[1].(string), NodeID: args[2].(string), Port: port, Label: label}
		return pRow{scan: func(dest ...any) error { return scanPortStruct(row, dest) }}
	case strings.Contains(sql, "GetExtraPortAllocation"):
		if d.extraAlloc == nil {
			return pRow{scan: func(...any) error { return pgx.ErrNoRows }}
		}
		ea := *d.extraAlloc
		return pRow{scan: func(dest ...any) error { return scanPortStruct(ea, dest) }}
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

func TestAllocateExtraPortRaceSafetyAndConflictRetry(t *testing.T) {
	ctx := context.Background()

	// 1. Concurrent AllocateExtraPort calls on the same node get distinct ports and clean up nodePortLocks.
	stub := &portStubDB{
		res:     &db.NodeResource{NodeID: "n-race", PortRangeStart: 25600, PortRangeEnd: 25620, ReservedPorts: []byte("[]")},
		servers: map[string]db.Server{"srv-1": {ID: "srv-1", NodeID: "n-race"}},
	}
	q := db.New(stub)
	const workers = 6
	var wg sync.WaitGroup
	portsCh := make(chan int32, workers)
	labelsCh := make(chan string, workers)
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			row, svcErr := AllocateExtraPort(ctx, q, "srv-1", nil)
			if svcErr != nil {
				t.Errorf("concurrent AllocateExtraPort failed: %+v", svcErr)
				return
			}
			portsCh <- row.Port
			labelsCh <- row.Label
		}()
	}
	wg.Wait()
	close(portsCh)
	close(labelsCh)

	seenPorts := map[int32]bool{}
	for p := range portsCh {
		if seenPorts[p] {
			t.Fatalf("duplicate port allocated concurrently: %d", p)
		}
		seenPorts[p] = true
	}
	if len(seenPorts) != workers {
		t.Fatalf("allocated %d unique ports, want %d", len(seenPorts), workers)
	}
	seenLabels := map[string]bool{}
	for l := range labelsCh {
		if seenLabels[l] {
			t.Fatalf("duplicate default label generated concurrently: %q", l)
		}
		seenLabels[l] = true
	}
	nodePortLocksMu.Lock()
	remainingLocks := len(nodePortLocks)
	nodePortLocksMu.Unlock()
	if remainingLocks != 0 {
		t.Fatalf("expected nodePortLocks cleaned up to 0, got %d", remainingLocks)
	}

	// 2. Retry on external Postgres 23505 (node_id, port) collision allocates the next free port.
	stubRetry := &portStubDB{
		res:     &db.NodeResource{NodeID: "n-retry", PortRangeStart: 25700, PortRangeEnd: 25705, ReservedPorts: []byte("[]")},
		servers: map[string]db.Server{"srv-1": {ID: "srv-1", NodeID: "n-retry"}},
		createErrFn: func(port int32, _ string) error {
			if port == 25700 || port == 25701 {
				return &pgconn.PgError{Code: pgUniqueViolationCode, ConstraintName: "server_port_allocations_node_id_port_key"}
			}
			return nil
		},
	}
	qRetry := db.New(stubRetry)
	alloc, svcErr := AllocateExtraPort(ctx, qRetry, "srv-1", nil)
	if svcErr != nil || alloc.Port != 25702 {
		t.Fatalf("expected retry to skip 25700/25701 and pick 25702, got %+v err=%+v", alloc, svcErr)
	}

	// 3. Label unique violation fails immediately without retrying.
	attempts := 0
	stubLabel := &portStubDB{
		res:     &db.NodeResource{NodeID: "n-label", PortRangeStart: 25800, PortRangeEnd: 25810, ReservedPorts: []byte("[]")},
		servers: map[string]db.Server{"srv-1": {ID: "srv-1", NodeID: "n-label"}},
		createErrFn: func(int32, string) error {
			attempts++
			return &pgconn.PgError{Code: pgUniqueViolationCode, ConstraintName: "server_port_allocations_server_id_kind_label_key"}
		},
	}
	lbl := "voice"
	if _, err := AllocateExtraPort(ctx, db.New(stubLabel), "srv-1", &lbl); err == nil || attempts != 1 {
		t.Fatalf("expected immediate failure on label conflict (attempts=%d), got err=%+v", attempts, err)
	}

	// 4. FindAvailablePortForNode queries GetNodeResourcesByNodeID only once (no duplicate read).
	stubSingle := &portStubDB{
		res: &db.NodeResource{NodeID: "n-once", PortRangeStart: 25900, PortRangeEnd: 25905, ReservedPorts: []byte("[]")},
	}
	if p, err := FindAvailablePortForNode(ctx, db.New(stubSingle), "n-once"); err != nil || p != 25900 {
		t.Fatalf("FindAvailablePortForNode = %d err=%v", p, err)
	}
	if stubSingle.getNodeResCalled != 1 {
		t.Fatalf("expected 1 GetNodeResourcesByNodeID query, got %d", stubSingle.getNodeResCalled)
	}

	// 5. Non-unique DB error fails immediately without retrying; repeated 23505 exhausts attempts cleanly.
	dbFailAttempts := 0
	stubDBErr := &portStubDB{
		res:     &db.NodeResource{NodeID: "n-err", PortRangeStart: 25910, PortRangeEnd: 25920, ReservedPorts: []byte("[]")},
		servers: map[string]db.Server{"srv-1": {ID: "srv-1", NodeID: "n-err"}},
		createErrFn: func(int32, string) error {
			dbFailAttempts++
			return errors.New("connection lost")
		},
	}
	if _, err := AllocateExtraPort(ctx, db.New(stubDBErr), "srv-1", nil); err == nil || dbFailAttempts != 1 {
		t.Fatalf("expected immediate failure on non-unique DB error (attempts=%d), got %+v", dbFailAttempts, err)
	}

	exhaustAttempts := 0
	stubExhaust := &portStubDB{
		res:     &db.NodeResource{NodeID: "n-exh", PortRangeStart: 25930, PortRangeEnd: 25960, ReservedPorts: []byte("[]")},
		servers: map[string]db.Server{"srv-1": {ID: "srv-1", NodeID: "n-exh"}},
		createErrFn: func(int32, string) error {
			exhaustAttempts++
			return &pgconn.PgError{Code: pgUniqueViolationCode, ConstraintName: "server_port_allocations_node_id_port_key"}
		},
	}
	if _, err := AllocateExtraPort(ctx, db.New(stubExhaust), "srv-1", nil); err == nil || exhaustAttempts != maxPortAllocAttempts {
		t.Fatalf("expected %d attempts on repeated port conflict, got %d err=%+v", maxPortAllocAttempts, exhaustAttempts, err)
	}

	// 6. Cancelled context returns error cleanly.
	cCtx, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := AllocateExtraPort(cCtx, q, "srv-1", nil); err == nil || err.Code != "PORT_ALLOC_ERROR" {
		t.Fatalf("expected PORT_ALLOC_ERROR on cancelled ctx, got %+v", err)
	}
}
