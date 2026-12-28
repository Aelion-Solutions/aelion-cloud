package nodes

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/config"
	applog "github.com/Aelion-Solutions/aelion-cloud/backend/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/events"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/sessionregistry"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

func scanNodeCRUDStruct(v any, dest []any) error {
	rv := reflect.ValueOf(v)
	if rv.Kind() == reflect.Ptr {
		rv = rv.Elem()
	}
	for i := 0; i < rv.NumField() && i < len(dest); i++ {
		reflect.ValueOf(dest[i]).Elem().Set(rv.Field(i))
	}
	return nil
}

type nodeCRUDRow struct{ scan func(...any) error }

func (r nodeCRUDRow) Scan(dest ...any) error { return r.scan(dest...) }

type nodeCRUDRows struct {
	items []any
	idx   int
}

func (r *nodeCRUDRows) Close()                                       {}
func (r *nodeCRUDRows) Err() error                                   { return nil }
func (r *nodeCRUDRows) CommandTag() pgconn.CommandTag                { return pgconn.CommandTag{} }
func (r *nodeCRUDRows) FieldDescriptions() []pgconn.FieldDescription { return nil }
func (r *nodeCRUDRows) Next() bool {
	if r.idx < len(r.items) {
		r.idx++
		return true
	}
	return false
}
func (r *nodeCRUDRows) Scan(dest ...any) error {
	return scanNodeCRUDStruct(r.items[r.idx-1], dest)
}
func (r *nodeCRUDRows) Values() ([]any, error) { return nil, nil }
func (r *nodeCRUDRows) RawValues() [][]byte    { return nil }
func (r *nodeCRUDRows) Conn() *pgx.Conn        { return nil }

type nodeCRUDStubDB struct {
	nodes         map[string]db.Node
	resources     map[string]db.NodeResource
	security      map[string]db.NodeSecurity
	hardware      map[string]db.NodeHardware
	configs       map[string]db.NodeConfig
	serverCount   int64
	nameConflict  bool
	failListNodes bool
	failListRes   bool
	failListSec   bool
	failListHw    bool
	failListCfg   bool
	failDelete    bool
	syncedAlloc   bool
}

func (d *nodeCRUDStubDB) Exec(_ context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	switch {
	case strings.Contains(sql, "DeleteNode"):
		if d.failDelete {
			return pgconn.CommandTag{}, errors.New("delete failed")
		}
		delete(d.nodes, args[0].(string))
	case strings.Contains(sql, "UpdateNodeAllocatedResources"):
		d.syncedAlloc = true
		id := args[0].(string)
		if r, ok := d.resources[id]; ok {
			r.AllocatedMemoryMb = 0
			r.AllocatedDiskMb = 0
			r.AllocatedCpuCores = 0
			d.resources[id] = r
		}
	}
	return pgconn.NewCommandTag("UPDATE 1"), nil
}

func (d *nodeCRUDStubDB) Query(_ context.Context, sql string, _ ...any) (pgx.Rows, error) {
	switch {
	case strings.Contains(sql, "ListNodeResources"):
		if d.failListRes {
			return nil, errors.New("res err")
		}
		var items []any
		for _, v := range d.resources {
			items = append(items, v)
		}
		return &nodeCRUDRows{items: items}, nil
	case strings.Contains(sql, "ListNodeSecurity"):
		if d.failListSec {
			return nil, errors.New("sec err")
		}
		var items []any
		for _, v := range d.security {
			items = append(items, v)
		}
		return &nodeCRUDRows{items: items}, nil
	case strings.Contains(sql, "ListNodeHardware"):
		if d.failListHw {
			return nil, errors.New("hw err")
		}
		var items []any
		for _, v := range d.hardware {
			items = append(items, v)
		}
		return &nodeCRUDRows{items: items}, nil
	case strings.Contains(sql, "ListNodeConfigs"):
		if d.failListCfg {
			return nil, errors.New("cfg err")
		}
		var items []any
		for _, v := range d.configs {
			items = append(items, v)
		}
		return &nodeCRUDRows{items: items}, nil
	case strings.Contains(sql, "ListNodes"):
		if d.failListNodes {
			return nil, errors.New("nodes err")
		}
		var items []any
		for _, v := range d.nodes {
			items = append(items, v)
		}
		return &nodeCRUDRows{items: items}, nil
	default:
		return &nodeCRUDRows{}, nil
	}
}

func (d *nodeCRUDStubDB) QueryRow(_ context.Context, sql string, args ...any) pgx.Row {
	strArg := ""
	if len(args) > 0 {
		if s, ok := args[0].(string); ok {
			strArg = s
		}
	}
	switch {
	case strings.Contains(sql, "GetNodeByID"):
		n, ok := d.nodes[strArg]
		if !ok {
			return nodeCRUDRow{scan: func(...any) error { return pgx.ErrNoRows }}
		}
		return nodeCRUDRow{scan: func(dest ...any) error { return scanNodeCRUDStruct(n, dest) }}
	case strings.Contains(sql, "GetNodeResourcesByNodeID"):
		r, ok := d.resources[strArg]
		if !ok {
			return nodeCRUDRow{scan: func(...any) error { return pgx.ErrNoRows }}
		}
		return nodeCRUDRow{scan: func(dest ...any) error { return scanNodeCRUDStruct(r, dest) }}
	case strings.Contains(sql, "GetNodeSecurityByNodeID"):
		s, ok := d.security[strArg]
		if !ok {
			return nodeCRUDRow{scan: func(...any) error { return pgx.ErrNoRows }}
		}
		return nodeCRUDRow{scan: func(dest ...any) error { return scanNodeCRUDStruct(s, dest) }}
	case strings.Contains(sql, "GetNodeHardwareByNodeID"):
		h, ok := d.hardware[strArg]
		if !ok {
			return nodeCRUDRow{scan: func(...any) error { return pgx.ErrNoRows }}
		}
		return nodeCRUDRow{scan: func(dest ...any) error { return scanNodeCRUDStruct(h, dest) }}
	case strings.Contains(sql, "GetNodeConfigByNodeID"):
		c, ok := d.configs[strArg]
		if !ok {
			return nodeCRUDRow{scan: func(...any) error { return pgx.ErrNoRows }}
		}
		return nodeCRUDRow{scan: func(dest ...any) error { return scanNodeCRUDStruct(c, dest) }}
	case strings.Contains(sql, "SumServerResourcesForNode"):
		return nodeCRUDRow{scan: func(dest ...any) error {
			*dest[0].(*int64) = 0
			*dest[1].(*int64) = 0
			*dest[2].(*float64) = 0
			return nil
		}}
	case strings.Contains(sql, "FindNodeIDByName"), strings.Contains(sql, "FindNodeNameConflict"):
		if d.nameConflict {
			return nodeCRUDRow{scan: func(dest ...any) error { *dest[0].(*string) = "other-node"; return nil }}
		}
		return nodeCRUDRow{scan: func(...any) error { return pgx.ErrNoRows }}
	case strings.Contains(sql, "CountServersOnNode"):
		return nodeCRUDRow{scan: func(dest ...any) error { *dest[0].(*int64) = d.serverCount; return nil }}
	case strings.Contains(sql, "UpdateNodeDrain"):
		id := args[0].(string)
		n := d.nodes[id]
		if args[1] != nil {
			n.Status = args[1].(*db.PersistedNodeStatus)
		} else {
			n.Status = nil
		}
		n.IsDraining = args[2].(bool)
		if args[3] != nil {
			n.DrainStartedAt = args[3].(*time.Time)
		} else {
			n.DrainStartedAt = nil
		}
		if args[4] != nil {
			n.DrainReason = args[4].(*string)
		} else {
			n.DrainReason = nil
		}
		d.nodes[id] = n
		return nodeCRUDRow{scan: func(dest ...any) error { return scanNodeCRUDStruct(n, dest) }}
	default:
		return nodeCRUDRow{scan: func(...any) error { return pgx.ErrNoRows }}
	}
}

func TestValidateResources(t *testing.T) {
	f := func(v float64) *float64 { return &v }
	cases := []struct {
		name string
		res  ResourceSettings
		want bool
	}{
		{"valid empty", ResourceSettings{}, true},
		{"valid positive", ResourceSettings{Memory: f(4096), Disk: f(10000), CpuWarningThreshold: f(80)}, true},
		{"cpu cores rejected", ResourceSettings{CpuCores: f(4)}, false},
		{"cpu rejected", ResourceSettings{Cpu: f(4)}, false},
		{"neg memory", ResourceSettings{Memory: f(-1)}, false},
		{"neg disk", ResourceSettings{Disk: f(-1)}, false},
		{"neg threshold", ResourceSettings{MemoryWarningThreshold: f(-5)}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := validateResources(&tc.res)
			if (err == nil) != tc.want {
				t.Fatalf("validateResources(%+v) err=%+v wantOK=%v", tc.res, err, tc.want)
			}
		})
	}
}

func TestNodeServiceCRUDQueriesDrainAndDelete(t *testing.T) {
	applog.InitTest()
	now := time.Now().UTC()
	stub := &nodeCRUDStubDB{
		nodes: map[string]db.Node{
			"n1": {ID: "n1", Name: "eu-west-1", Hostname: "node1.example.com", Tags: []byte(`["eu"]`), CreatedAt: now, UpdatedAt: now},
		},
		resources: map[string]db.NodeResource{
			"n1": {ID: "r1", NodeID: "n1", TotalCpuCores: 8, TotalMemoryMb: 16384, TotalDiskMb: 100000, AllocatedMemoryMb: -512, PortRangeStart: 25565, PortRangeEnd: 25600},
		},
		security: map[string]db.NodeSecurity{"n1": {ID: "s1", NodeID: "n1"}},
		hardware: map[string]db.NodeHardware{"n1": {ID: "h1", NodeID: "n1"}},
		configs:  map[string]db.NodeConfig{"n1": {ID: "c1", NodeID: "n1"}},
	}

	q := db.New(stub)
	st := &store.Store{Queries: q}
	reg := sessionregistry.New()
	mgr := NewManager(reg, q, nil, 0)
	mgr.RegisterNode("n1")

	svc := NewService(st, mgr, nil, nil, &config.Config{}, nil, nil)
	svc.SetEvents(events.Nop{})
	if svc.Manager() != mgr {
		t.Fatal("Manager() getter mismatch")
	}
	ctx := context.Background()

	// ConnectionsStatus
	cs, svcErr := svc.ConnectionsStatus()
	if svcErr != nil || cs.TotalConnected != 1 || len(cs.ConnectedNodeIDs) != 1 {
		t.Fatalf("ConnectionsStatus: %+v err=%+v", cs, svcErr)
	}

	// FindAll happy path + satellite query error paths
	all, svcErr := svc.FindAll(ctx)
	if svcErr != nil || len(all) != 1 || all[0].ID != "n1" {
		t.Fatalf("FindAll: %+v err=%+v", all, svcErr)
	}
	for _, flag := range []*bool{&stub.failListNodes, &stub.failListRes, &stub.failListSec, &stub.failListHw, &stub.failListCfg} {
		*flag = true
		if _, err := svc.FindAll(ctx); err == nil || err.Code != "FETCH_ERROR" {
			t.Fatalf("expected FETCH_ERROR on FindAll failure: %+v", err)
		}
		*flag = false
	}

	// FindByID triggers negative-allocation self-heal!
	got, svcErr := svc.FindByID(ctx, "n1")
	if svcErr != nil || got.ID != "n1" || !stub.syncedAlloc {
		t.Fatalf("FindByID self-heal: got=%+v err=%+v synced=%v", got, svcErr, stub.syncedAlloc)
	}
	if _, err := svc.FindByID(ctx, "missing"); err == nil || err.Code != "NOT_FOUND" {
		t.Fatalf("FindByID missing: %+v", err)
	}

	// Create validation & conflict checks
	if _, err := svc.Create(ctx, CreateNodeInput{Name: "", Hostname: "node2.example.com"}); err == nil || err.Code != "INVALID_NAME" {
		t.Fatalf("Create invalid name: %+v", err)
	}
	if _, err := svc.Create(ctx, CreateNodeInput{Name: "eu-2", Hostname: "bad host !"}); err == nil || err.Code != "INVALID_HOSTNAME" {
		t.Fatalf("Create invalid hostname: %+v", err)
	}
	neg := -1.0
	if _, err := svc.Create(ctx, CreateNodeInput{Name: "eu-2", Hostname: "node2.example.com", Resources: ResourceSettings{Memory: &neg}}); err == nil || err.Code != "INVALID_RESOURCES" {
		t.Fatalf("Create invalid resources: %+v", err)
	}
	stub.nameConflict = true
	if _, err := svc.Create(ctx, CreateNodeInput{Name: "eu-west-1", Hostname: "node2.example.com"}); err == nil || err.Code != "CONFLICT" {
		t.Fatalf("Create conflict: %+v", err)
	}
	stub.nameConflict = false

	// Update validation & pre-tx error paths
	if _, err := svc.Update(ctx, "n1", map[string]any{"name": ""}); err == nil || err.Code != "INVALID_NAME" {
		t.Fatalf("Update invalid name: %+v", err)
	}
	if _, err := svc.Update(ctx, "n1", map[string]any{"hostname": "bad host !"}); err == nil || err.Code != "INVALID_HOSTNAME" {
		t.Fatalf("Update invalid hostname: %+v", err)
	}
	if _, err := svc.Update(ctx, "missing", map[string]any{"name": "ok-name"}); err == nil || err.Code != "NOT_FOUND" {
		t.Fatalf("Update missing: %+v", err)
	}
	stub.nameConflict = true
	if _, err := svc.Update(ctx, "n1", map[string]any{"name": "other-name"}); err == nil || err.Code != "CONFLICT" {
		t.Fatalf("Update conflict: %+v", err)
	}
	stub.nameConflict = false
	if _, err := svc.Update(ctx, "n1", map[string]any{"resources": map[string]any{"cpuCores": 4}}); err == nil || err.Code != "INVALID_RESOURCES" {
		t.Fatalf("Update invalid resources: %+v", err)
	}
	if _, err := svc.Update(ctx, "n1", map[string]any{"portRangeStart": float64(30000), "portRangeEnd": float64(25000)}); err == nil || err.Code != "INVALID_PORT_RANGE" {
		t.Fatalf("Update invalid port range: %+v", err)
	}
	if _, err := svc.Update(ctx, "n1", map[string]any{}); err == nil || err.Code != "NO_UPDATES" {
		t.Fatalf("Update no updates: %+v", err)
	}

	// StartDrain & StopDrain
	if _, err := svc.StartDrain(ctx, "missing", "maint"); err == nil || err.Code != "NOT_FOUND" {
		t.Fatalf("StartDrain missing: %+v", err)
	}
	dr, svcErr := svc.StartDrain(ctx, "n1", "kernel upgrade")
	if svcErr != nil || !dr.IsDraining || dr.DrainReason != "kernel upgrade" {
		t.Fatalf("StartDrain: %+v err=%+v", dr, svcErr)
	}
	if _, err := svc.StopDrain(ctx, "missing"); err == nil || err.Code != "NOT_FOUND" {
		t.Fatalf("StopDrain missing: %+v", err)
	}
	stopped, svcErr := svc.StopDrain(ctx, "n1")
	if svcErr != nil || stopped.IsDraining || stopped.DrainReason != nil {
		t.Fatalf("StopDrain: %+v err=%+v", stopped, svcErr)
	}

	// Delete: not found, in use, DB failure, success
	if err := svc.Delete(ctx, "missing"); err == nil || err.Code != "NOT_FOUND" {
		t.Fatalf("Delete missing: %+v", err)
	}
	stub.serverCount = 2
	if err := svc.Delete(ctx, "n1"); err == nil || err.Code != "NODE_IN_USE" {
		t.Fatalf("Delete in use: %+v", err)
	}
	stub.serverCount = 0
	stub.failDelete = true
	if err := svc.Delete(ctx, "n1"); err == nil || err.Code != "DELETE_ERROR" {
		t.Fatalf("Delete db error: %+v", err)
	}
	stub.failDelete = false
	if err := svc.Delete(ctx, "n1"); err != nil {
		t.Fatalf("Delete success: %+v", err)
	}
}
