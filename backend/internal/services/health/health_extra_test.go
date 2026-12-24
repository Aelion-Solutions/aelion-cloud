package health

import (
	"context"
	"reflect"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	services "github.com/Aelion-Solutions/aelion-cloud/backend/gen/go/aelion/cloud/v2/services"
	applog "github.com/Aelion-Solutions/aelion-cloud/backend/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/sessionregistry"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/nodes"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

type healthRows struct {
	items []db.ListNodesHealthRow
	idx   int
}

func (r *healthRows) Close()                                       {}
func (r *healthRows) Err() error                                   { return nil }
func (r *healthRows) CommandTag() pgconn.CommandTag                { return pgconn.CommandTag{} }
func (r *healthRows) FieldDescriptions() []pgconn.FieldDescription { return nil }
func (r *healthRows) Next() bool {
	if r.idx < len(r.items) {
		r.idx++
		return true
	}
	return false
}
func (r *healthRows) Scan(dest ...any) error {
	rv := reflect.ValueOf(r.items[r.idx-1])
	for i := 0; i < rv.NumField() && i < len(dest); i++ {
		reflect.ValueOf(dest[i]).Elem().Set(rv.Field(i))
	}
	return nil
}
func (r *healthRows) Values() ([]any, error) { return nil, nil }
func (r *healthRows) RawValues() [][]byte    { return nil }
func (r *healthRows) Conn() *pgx.Conn        { return nil }

type healthStubDB struct {
	rows []db.ListNodesHealthRow
}

func (d *healthStubDB) Exec(context.Context, string, ...any) (pgconn.CommandTag, error) {
	return pgconn.CommandTag{}, nil
}
func (d *healthStubDB) Query(context.Context, string, ...any) (pgx.Rows, error) {
	return &healthRows{items: d.rows}, nil
}
func (d *healthStubDB) QueryRow(context.Context, string, ...any) pgx.Row {
	return healthRow{}
}

type healthRow struct{}

func (healthRow) Scan(...any) error { return pgx.ErrNoRows }

func TestHealthCheckerHelpersAndNodeHealth(t *testing.T) {
	applog.InitTest()
	if StartTime().IsZero() {
		t.Fatal("StartTime should be set")
	}
	ClearCache()

	now := time.Now().UTC()
	freshHB := now.Add(-10 * time.Second)
	staleHB := now.Add(-10 * time.Minute)
	overdue := now.Add(-24 * time.Hour)
	maint := db.PersistedNodeStatusMAINTENANCE
	errStatus := db.PersistedNodeStatusERROR

	stub := &healthStubDB{
		rows: []db.ListNodesHealthRow{
			{ID: "n-online", Name: "Online", LastHeartbeat: &freshHB, IsRegistered: true},
			{ID: "n-maint", Name: "Maint", Status: &maint, LastHeartbeat: &staleHB, KeyRotationDue: &overdue},
			{ID: "n-err", Name: "Err", Status: &errStatus, IsDraining: true},
			{ID: "n-off", Name: "Offline"},
		},
	}
	q := db.New(stub)
	reg := sessionregistry.New()
	mgr := nodes.NewManager(reg, q, nil, 0)
	reg.Register("n-online", func(*services.ControlEvent) error { return nil }, func() {})
	mgr.RegisterNode("n-online")

	checker := New(nil, q, nil, mgr)
	nh, err := checker.NodeHealth(context.Background())
	if err != nil {
		t.Fatalf("NodeHealth failed: %v", err)
	}
	if nh["total"] != 4 || nh["connected"] != 1 || nh["staleHeartbeats"] != 3 {
		t.Fatalf("NodeHealth summary mismatch: %+v", nh)
	}
	nodeList := nh["nodes"].([]map[string]any)
	if nodeList[0]["status"] != "online" || nodeList[1]["status"] != "MAINTENANCE" || nodeList[1]["keyRotationOverdue"] != true || nodeList[2]["status"] != "ERROR" || nodeList[3]["status"] != "offline" {
		t.Fatalf("NodeHealth statuses mismatch: %+v", nodeList)
	}

	// Host info, memory, interfaces, cache stats
	info := serverInfo()
	if info["platform"] == "" || info["cpus"].(int) <= 0 {
		t.Fatalf("serverInfo: %+v", info)
	}
	mem := buildMemoryUsage(512, 1024, systemMemory{Used: 4000, Total: 8000, Percentage: 50})
	if mem["process"].(map[string]any)["percentage"] != float64(50) {
		t.Fatalf("buildMemoryUsage: %+v", mem)
	}
	_ = listNetworkInterfaces()
	cs := CacheStats()
	if len(cs) != 5 {
		t.Fatalf("CacheStats len = %d, want 5", len(cs))
	}
}
