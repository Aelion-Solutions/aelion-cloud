package metrics

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	applog "github.com/Aelion-Solutions/aelion-cloud/backend/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/heartbeats"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/sessionregistry"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/nodes"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/servers"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
	types "github.com/Aelion-Solutions/aelion-cloud/gen/go/aelion/cloud/v2/types"
)

type mockMetricsDB struct {
	mu                 sync.Mutex
	servers            []db.Server
	nodes              []db.Node
	nodeResources      []db.NodeResource
	groups             []db.ListServerGroupsRow
	jobStatusCounts    []db.JobStatusCountsRow
	serverSamples      []db.ServerMetricsSample
	serverHourly       []db.ServerMetricsHourly
	nodeSamples        []db.NodeMetricsSample
	nodeHourly         []db.NodeMetricsHourly
	fleetSamples       []db.ListFleetMetricsSamplesRow
	fleetHourly        []db.ListFleetMetricsHourlyRow
	lastServerBatch    []byte
	lastNodeBatch      []byte
	serverRollupCalled bool
	nodeRollupCalled   bool
	prunedCutoffs      map[string]time.Time
	failQuery          string
}

func newMockMetricsDB() *mockMetricsDB {
	return &mockMetricsDB{prunedCutoffs: make(map[string]time.Time)}
}

func extractQName(sql string) string {
	line := sql
	if i := strings.IndexByte(sql, '\n'); i >= 0 {
		line = sql[:i]
	}
	line = strings.TrimSpace(strings.TrimPrefix(line, "-- name: "))
	if i := strings.IndexByte(line, ' '); i >= 0 {
		return line[:i]
	}
	return line
}

type mRow struct{ fn func(...any) error }

func (r mRow) Scan(dest ...any) error { return r.fn(dest...) }

type mRows struct {
	idx   int
	items []func(...any) error
}

func (r *mRows) Close()                                       {}
func (r *mRows) Err() error                                   { return nil }
func (r *mRows) CommandTag() pgconn.CommandTag                { return pgconn.CommandTag{} }
func (r *mRows) FieldDescriptions() []pgconn.FieldDescription { return nil }
func (r *mRows) Values() ([]any, error)                       { return nil, nil }
func (r *mRows) RawValues() [][]byte                          { return nil }
func (r *mRows) Conn() *pgx.Conn                              { return nil }
func (r *mRows) Next() bool {
	if r.idx < len(r.items) {
		r.idx++
		return true
	}
	return false
}
func (r *mRows) Scan(dest ...any) error { return r.items[r.idx-1](dest...) }

func (m *mockMetricsDB) Exec(_ context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	name := extractQName(sql)
	if m.failQuery == name {
		return pgconn.CommandTag{}, errors.New("db error")
	}
	switch name {
	case "BatchUpsertServerMetricsSamples":
		m.lastServerBatch = append([]byte(nil), args[1].([]byte)...)
	case "BatchUpsertNodeMetricsSamples":
		m.lastNodeBatch = append([]byte(nil), args[1].([]byte)...)
	case "RollupServerMetricsHourly":
		m.serverRollupCalled = true
	case "RollupNodeMetricsHourly":
		m.nodeRollupCalled = true
	case "PruneServerMetricsSamplesBefore",
		"PruneNodeMetricsSamplesBefore",
		"PruneServerMetricsHourlyBefore",
		"PruneNodeMetricsHourlyBefore":
		m.prunedCutoffs[name] = args[0].(time.Time)
	}
	return pgconn.NewCommandTag("OK 1"), nil
}

func scanStruct(val any) func(...any) error {
	return func(dest ...any) error {
		rv := reflect.ValueOf(val)
		for i := 0; i < rv.NumField() && i < len(dest); i++ {
			dv := reflect.ValueOf(dest[i]).Elem()
			fv := rv.Field(i)
			if fv.Type().AssignableTo(dv.Type()) {
				dv.Set(fv)
			}
		}
		return nil
	}
}

func (m *mockMetricsDB) QueryRow(_ context.Context, sql string, args ...any) pgx.Row {
	m.mu.Lock()
	defer m.mu.Unlock()
	name := extractQName(sql)
	if m.failQuery == name {
		return mRow{fn: func(...any) error { return errors.New("db error") }}
	}
	switch name {
	case "GetServerByID":
		id := args[0].(string)
		for _, s := range m.servers {
			if s.ID == id {
				return mRow{fn: scanStruct(s)}
			}
		}
		return mRow{fn: func(...any) error { return pgx.ErrNoRows }}
	case "GetNodeByID":
		id := args[0].(string)
		for _, n := range m.nodes {
			if n.ID == id {
				return mRow{fn: scanStruct(n)}
			}
		}
		return mRow{fn: func(...any) error { return pgx.ErrNoRows }}
	}
	return mRow{fn: func(...any) error { return pgx.ErrNoRows }}
}

func (m *mockMetricsDB) Query(_ context.Context, sql string, args ...any) (pgx.Rows, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	name := extractQName(sql)
	if m.failQuery == name {
		return nil, errors.New("db error")
	}
	switch name {
	case "ListServerMetricsSamples":
		items := make([]func(...any) error, 0, len(m.serverSamples))
		for _, r := range m.serverSamples {
			items = append(items, scanStruct(r))
		}
		return &mRows{items: items}, nil
	case "ListServerMetricsHourly":
		items := make([]func(...any) error, 0, len(m.serverHourly))
		for _, r := range m.serverHourly {
			items = append(items, scanStruct(r))
		}
		return &mRows{items: items}, nil
	case "ListNodeMetricsSamples":
		items := make([]func(...any) error, 0, len(m.nodeSamples))
		for _, r := range m.nodeSamples {
			items = append(items, scanStruct(r))
		}
		return &mRows{items: items}, nil
	case "ListNodeMetricsHourly":
		items := make([]func(...any) error, 0, len(m.nodeHourly))
		for _, r := range m.nodeHourly {
			items = append(items, scanStruct(r))
		}
		return &mRows{items: items}, nil
	case "ListFleetMetricsSamples":
		items := make([]func(...any) error, 0, len(m.fleetSamples))
		for _, r := range m.fleetSamples {
			items = append(items, scanStruct(r))
		}
		return &mRows{items: items}, nil
	case "ListFleetMetricsHourly":
		items := make([]func(...any) error, 0, len(m.fleetHourly))
		for _, r := range m.fleetHourly {
			items = append(items, scanStruct(r))
		}
		return &mRows{items: items}, nil
	case "ListNodes":
		items := make([]func(...any) error, 0, len(m.nodes))
		for _, n := range m.nodes {
			items = append(items, scanStruct(n))
		}
		return &mRows{items: items}, nil
	case "ListNodeResources":
		items := make([]func(...any) error, 0, len(m.nodeResources))
		for _, r := range m.nodeResources {
			items = append(items, scanStruct(r))
		}
		return &mRows{items: items}, nil
	case "ListServers":
		items := make([]func(...any) error, 0, len(m.servers))
		for _, s := range m.servers {
			items = append(items, scanStruct(s))
		}
		return &mRows{items: items}, nil
	case "ListServerGroups":
		items := make([]func(...any) error, 0, len(m.groups))
		for _, g := range m.groups {
			items = append(items, scanStruct(g))
		}
		return &mRows{items: items}, nil
	case "JobStatusCounts":
		items := make([]func(...any) error, 0, len(m.jobStatusCounts))
		for _, jc := range m.jobStatusCounts {
			items = append(items, scanStruct(jc))
		}
		return &mRows{items: items}, nil
	}
	return &mRows{}, nil
}

func TestCollectOncePruneAndQueries(t *testing.T) {
	applog.InitTest()
	mdb := newMockMetricsDB()
	q := db.New(mdb)
	stats := servers.NewStatsCache()
	tps := 19.8
	stats.Remember(&types.ServerStats{
		ServerId: "srv_1",
		Cpu:      42.5,
		Memory:   2048,
		Players:  12,
		Tps:      &tps,
	})

	reg := sessionregistry.New()
	nodeMgr := nodes.NewManager(reg, q, nil, 0)
	nodeMgr.RegisterNode("node_1")
	nodeMgr.UpdateHeartbeat("node_1", &heartbeats.Snapshot{
		NodeID:         "node_1",
		RunningServers: []string{"srv_1"},
		Allocated:      heartbeats.Resources{Cpu: 33.2, Memory: 4096, Disk: 20000},
		Total:          heartbeats.Resources{Cpu: 8, Memory: 16384, Disk: 100000},
	})

	now := time.Date(2026, 6, 1, 14, 23, 45, 0, time.UTC)
	mdb.servers = []db.Server{{ID: "srv_1", Name: "lobby-1", NodeID: "node_1", Status: db.ServerStatusRUNNING, CurrentPlayers: 12}}
	mdb.nodes = []db.Node{{ID: "node_1", Name: "eu-node-1"}}

	svc := NewService(q, stats, nodeMgr, nil)
	svc.SetNow(func() time.Time { return now })

	if err := svc.CollectOnce(context.Background()); err != nil {
		t.Fatalf("CollectOnce: %v", err)
	}
	if !mdb.serverRollupCalled || !mdb.nodeRollupCalled {
		t.Fatalf("expected hourly rollups called, got server=%v node=%v", mdb.serverRollupCalled, mdb.nodeRollupCalled)
	}
	var srvSamples []serverSampleJSON
	if err := json.Unmarshal(mdb.lastServerBatch, &srvSamples); err != nil || len(srvSamples) != 1 {
		t.Fatalf("server batch = %s, err=%v", string(mdb.lastServerBatch), err)
	}
	if srvSamples[0].MemoryBytes != 2048*1024*1024 || srvSamples[0].Players != 12 || srvSamples[0].TPS == nil || *srvSamples[0].TPS != 19.8 {
		t.Fatalf("unexpected server sample: %+v", srvSamples[0])
	}
	var nodeSamples []nodeSampleJSON
	if err := json.Unmarshal(mdb.lastNodeBatch, &nodeSamples); err != nil || len(nodeSamples) != 1 {
		t.Fatalf("node batch = %s, err=%v", string(mdb.lastNodeBatch), err)
	}
	if nodeSamples[0].MemoryUsedMB != 4096 || nodeSamples[0].PlayerCount != 12 || nodeSamples[0].ServerCount != 1 {
		t.Fatalf("unexpected node sample: %+v", nodeSamples[0])
	}

	// PruneOldMetrics checks both 24h raw and 30d hourly cutoffs.
	if err := svc.PruneOldMetrics(context.Background()); err != nil {
		t.Fatalf("PruneOldMetrics: %v", err)
	}
	if got := mdb.prunedCutoffs["PruneServerMetricsSamplesBefore"]; !got.Equal(now.Add(-RawRetention)) {
		t.Fatalf("raw cutoff = %v, want %v", got, now.Add(-RawRetention))
	}
	if got := mdb.prunedCutoffs["PruneNodeMetricsHourlyBefore"]; !got.Equal(now.Add(-HourlyRetention)) {
		t.Fatalf("hourly cutoff = %v, want %v", got, now.Add(-HourlyRetention))
	}

	// Query server/node metrics for 1h (1m resolution) and 7d (1h resolution).
	mspt := 18.4
	mdb.serverSamples = []db.ServerMetricsSample{{
		ServerID: "srv_1", SampledAt: now.Truncate(time.Minute), CpuPercent: 42.5, MemoryBytes: 2048 * 1024 * 1024, Players: 12, Tps: &tps, Mspt: &mspt,
	}}
	mdb.serverHourly = []db.ServerMetricsHourly{{
		ServerID: "srv_1", BucketHour: now.Truncate(time.Hour), CpuAvg: 40.0, MemoryAvgBytes: 2000 * 1024 * 1024, PlayersMax: 15, TpsAvg: &tps, MsptAvg: &mspt,
	}}
	mdb.nodeSamples = []db.NodeMetricsSample{{
		NodeID: "node_1", SampledAt: now.Truncate(time.Minute), CpuPercent: 33.2, MemoryUsedMb: 4096, MemoryTotalMb: 16384, DiskUsedMb: 20000, DiskTotalMb: 100000, ServerCount: 1, PlayerCount: 12,
	}}
	mdb.nodeHourly = []db.NodeMetricsHourly{{
		NodeID: "node_1", BucketHour: now.Truncate(time.Hour), CpuAvg: 30.0, MemoryUsedAvgMb: 4000, MemoryTotalMb: 16384, DiskUsedAvgMb: 20000, DiskTotalMb: 100000, ServerCountMax: 2, PlayerCountMax: 20,
	}}

	s1h, svcErr := svc.GetServerMetrics(context.Background(), "srv_1", "1h")
	if svcErr != nil || s1h.Resolution != "1m" || len(s1h.Points) != 1 || s1h.Points[0].MSPT == nil {
		t.Fatalf("GetServerMetrics(1h) = (%+v, %+v)", s1h, svcErr)
	}
	s7d, svcErr := svc.GetServerMetrics(context.Background(), "srv_1", "7d")
	if svcErr != nil || s7d.Resolution != "1h" || len(s7d.Points) != 1 || s7d.Points[0].Players != 15 {
		t.Fatalf("GetServerMetrics(7d) = (%+v, %+v)", s7d, svcErr)
	}
	if _, svcErr := svc.GetServerMetrics(context.Background(), "srv_1", "bad"); svcErr == nil || svcErr.Code != "VALIDATION_ERROR" {
		t.Fatalf("expected VALIDATION_ERROR, got %+v", svcErr)
	}
	if _, svcErr := svc.GetServerMetrics(context.Background(), "missing", "1h"); svcErr == nil || svcErr.Code != "NOT_FOUND" {
		t.Fatalf("expected NOT_FOUND, got %+v", svcErr)
	}

	n24h, svcErr := svc.GetNodeMetrics(context.Background(), "node_1", "24h")
	if svcErr != nil || n24h.Resolution != "1m" || len(n24h.Points) != 1 {
		t.Fatalf("GetNodeMetrics(24h) = (%+v, %+v)", n24h, svcErr)
	}
	n30d, svcErr := svc.GetNodeMetrics(context.Background(), "node_1", "30d")
	if svcErr != nil || n30d.Resolution != "1h" || len(n30d.Points) != 1 || n30d.Points[0].PlayerCount != 20 {
		t.Fatalf("GetNodeMetrics(30d) = (%+v, %+v)", n30d, svcErr)
	}
	if _, svcErr := svc.GetNodeMetrics(context.Background(), "missing", "1h"); svcErr == nil || svcErr.Code != "NOT_FOUND" {
		t.Fatalf("expected NOT_FOUND for node, got %+v", svcErr)
	}
}

func TestRenderPrometheusExposition(t *testing.T) {
	applog.InitTest()
	mdb := newMockMetricsDB()
	q := db.New(mdb)
	stats := servers.NewStatsCache()
	tps := 19.9
	stats.Remember(&types.ServerStats{ServerId: "srv_1", Cpu: 25.5, Memory: 1024, Players: 7, Tps: &tps})

	gid := "grp_1"
	tplID := "tpl_1"
	rev1 := int32(1)
	rev2 := int32(2)
	crashErr := "crash_loop_circuit_open"
	mdb.nodes = []db.Node{{ID: "node_1", Name: `node-"alpha"`}}
	mdb.nodeResources = []db.NodeResource{{ID: "nr_1", NodeID: "node_1", TotalMemoryMb: 16384, AllocatedMemoryMb: 4096}}
	mdb.servers = []db.Server{
		{ID: "srv_1", Name: "lobby-1", NodeID: "node_1", GroupID: &gid, Status: db.ServerStatusRUNNING, ManagementType: db.ServerManagementTypeGROUP, CurrentPlayers: 7, TemplateID: &tplID, TemplateRevision: &rev1},
		{ID: "srv_2", Name: "crashed-1", NodeID: "node_1", Status: db.ServerStatusCRASHED, ManagementType: db.ServerManagementTypeSTANDALONE, LastError: &crashErr},
	}
	mdb.groups = []db.ListServerGroupsRow{{
		ID:               gid,
		Name:             "Lobby",
		TemplateID:       tplID,
		TemplateRevision: &rev2,
		Scaling:          []byte(`{"enabled":true,"minInstances":3,"healCircuitOpen":true}`),
	}}
	mdb.jobStatusCounts = []db.JobStatusCountsRow{
		{Status: db.JobStatusCOMPLETED, Count: 14},
		{Status: db.JobStatusFAILED, Count: 2},
	}

	svc := NewService(q, stats, nil, nil)
	out, err := svc.RenderPrometheus(context.Background())
	if err != nil {
		t.Fatalf("RenderPrometheus: %v", err)
	}

	requiredSnippets := []string{
		"aelion_nodes_connected 0",
		`aelion_node_memory_bytes{node_id="node_1",node_name="node-\"alpha\"",kind="used"} 4294967296`,
		`aelion_node_memory_bytes{node_id="node_1",node_name="node-\"alpha\"",kind="total"} 17179869184`,
		`aelion_server_up{server_id="srv_1",server_name="lobby-1",node_id="node_1"} 1`,
		`aelion_server_players{server_id="srv_1",server_name="lobby-1",node_id="node_1"} 7`,
		`aelion_server_cpu_percent{server_id="srv_1",server_name="lobby-1",node_id="node_1"} 25.5`,
		`aelion_server_memory_bytes{server_id="srv_1",server_name="lobby-1",node_id="node_1"} 1073741824`,
		`aelion_server_tps{server_id="srv_1",server_name="lobby-1",node_id="node_1"} 19.9`,
		`# TYPE aelion_server_mspt gauge`,
		`aelion_group_instances{group_id="grp_1",group_name="Lobby",state="desired"} 3`,
		`aelion_group_instances{group_id="grp_1",group_name="Lobby",state="stale"} 1`,
		`aelion_jobs_total{status="completed"} 14`,
		`aelion_jobs_total{status="failed"} 2`,
		`aelion_crash_loop_circuits_open 2`,
	}
	for _, want := range requiredSnippets {
		if !strings.Contains(out, want) {
			t.Errorf("Prometheus output missing %q\nFull output:\n%s", want, out)
		}
	}
}

func TestMetricsEdgeCasesAndErrors(t *testing.T) {
	applog.InitTest()
	mdb := newMockMetricsDB()
	q := db.New(mdb)
	svc := NewService(q, servers.NewStatsCache(), nil, nil)
	ctx := context.Background()

	// Empty collect is a no-op.
	if err := svc.CollectOnce(ctx); err != nil {
		t.Fatalf("empty CollectOnce: %v", err)
	}

	// Prune error propagation.
	mdb.failQuery = "PruneServerMetricsSamplesBefore"
	if err := svc.PruneOldMetrics(ctx); err == nil {
		t.Fatal("expected prune error")
	}
	mdb.failQuery = "PruneNodeMetricsSamplesBefore"
	if err := svc.PruneOldMetrics(ctx); err == nil {
		t.Fatal("expected node raw prune error")
	}
	mdb.failQuery = "PruneServerMetricsHourlyBefore"
	if err := svc.PruneOldMetrics(ctx); err == nil {
		t.Fatal("expected server hourly prune error")
	}
	mdb.failQuery = "PruneNodeMetricsHourlyBefore"
	if err := svc.PruneOldMetrics(ctx); err == nil {
		t.Fatal("expected node hourly prune error")
	}

	// RenderPrometheus error branches.
	for _, fq := range []string{"ListNodes", "ListNodeResources", "ListServers", "ListServerGroups", "JobStatusCounts"} {
		mdb.failQuery = fq
		if _, err := svc.RenderPrometheus(ctx); err == nil {
			t.Errorf("expected RenderPrometheus error when %s fails", fq)
		}
	}

	// GetServerMetrics & GetNodeMetrics DB error branches.
	mdb.servers = []db.Server{{ID: "srv_1", Name: "s1", NodeID: "node_1"}}
	mdb.nodes = []db.Node{{ID: "node_1", Name: "n1"}}
	mdb.failQuery = "ListServerMetricsSamples"
	if _, err := svc.GetServerMetrics(ctx, "srv_1", "1h"); err == nil {
		t.Fatal("expected server samples fetch error")
	}
	mdb.failQuery = "ListServerMetricsHourly"
	if _, err := svc.GetServerMetrics(ctx, "srv_1", "7d"); err == nil {
		t.Fatal("expected server hourly fetch error")
	}
	mdb.failQuery = "ListNodeMetricsSamples"
	if _, err := svc.GetNodeMetrics(ctx, "node_1", "1h"); err == nil {
		t.Fatal("expected node samples fetch error")
	}
	mdb.failQuery = "ListNodeMetricsHourly"
	if _, err := svc.GetNodeMetrics(ctx, "node_1", "30d"); err == nil {
		t.Fatal("expected node hourly fetch error")
	}
	mdb.failQuery = ""

	// Batch upsert error branch.
	stats := servers.NewStatsCache()
	stats.Remember(&types.ServerStats{ServerId: "srv_1", Cpu: 10, Memory: 512})
	svc2 := NewService(q, stats, nil, nil)
	mdb.failQuery = "BatchUpsertServerMetricsSamples"
	if err := svc2.CollectOnce(ctx); err == nil {
		t.Fatal("expected batch server upsert error")
	}
	mdb.failQuery = ""

	// StartLoop starts & cancels cleanly.
	loopCtx, cancel := context.WithCancel(ctx)
	cancel()
	svc.StartLoop(loopCtx)

	// Label escaping covers backslash, quote, newline, CR.
	if got := escapePromLabel("a\\b\"c\nd\re"); got != `a\\b\"c\nde` {
		t.Fatalf("escapePromLabel = %q", got)
	}
}

type fakeAeroReader struct {
	data map[string]any
	err  error
}

func (f fakeAeroReader) MGetStrings(_ context.Context, keys []string) ([]any, error) {
	if f.err != nil {
		return nil, f.err
	}
	out := make([]any, len(keys))
	for i, k := range keys {
		out[i] = f.data[k]
	}
	return out, nil
}

func TestAeroTelemetryAndLiveNodePrometheus(t *testing.T) {
	applog.InitTest()
	mdb := newMockMetricsDB()
	q := db.New(mdb)
	stats := servers.NewStatsCache()
	stats.Remember(&types.ServerStats{ServerId: "srv_1", Cpu: 15.0, Memory: -1, Players: 0})
	stats.Remember(&types.ServerStats{ServerId: "srv_2", Cpu: 20.0, Memory: 512, Players: 3})

	reg := sessionregistry.New()
	nodeMgr := nodes.NewManager(reg, q, nil, 0)
	nodeMgr.RegisterNode("node_1")
	nodeMgr.UpdateHeartbeat("node_1", &heartbeats.Snapshot{
		NodeID:         "node_1",
		RunningServers: []string{"srv_1"},
		Allocated:      heartbeats.Resources{Cpu: 40, Memory: 6144, Disk: 10000},
		Total:          heartbeats.Resources{Cpu: 8, Memory: 16384, Disk: 100000},
	})
	mdb.nodes = []db.Node{{ID: "node_1", Name: "eu-1"}}
	mdb.servers = []db.Server{
		{ID: "srv_1", Name: "lobby-1", NodeID: "node_1", Status: db.ServerStatusRUNNING},
		{ID: "srv_2", Name: "game-1", NodeID: "node_1", Status: db.ServerStatusSTOPPED},
	}

	svc := NewService(q, stats, nodeMgr, nil)
	svc.SetAeroReader(fakeAeroReader{
		data: map[string]any{
			"aero:selfstatus:srv_1": `{"currentPlayers":9,"tps":19.6,"mspt":21.5}`,
			"aero:selfstatus:srv_2": []byte(`{"tps":20.0,"mspt":12.0}`),
		},
	})

	if err := svc.CollectOnce(context.Background()); err != nil {
		t.Fatalf("CollectOnce with aero telemetry: %v", err)
	}
	if !strings.Contains(string(mdb.lastServerBatch), `"mspt":21.5`) || !strings.Contains(string(mdb.lastServerBatch), `"players":9`) {
		t.Fatalf("expected aero telemetry merged into server batch, got %s", string(mdb.lastServerBatch))
	}

	out, err := svc.RenderPrometheus(context.Background())
	if err != nil {
		t.Fatalf("RenderPrometheus with live nodeMgr: %v", err)
	}
	if !strings.Contains(out, `aelion_server_mspt{server_id="srv_1",server_name="lobby-1",node_id="node_1"} 21.5`) {
		t.Fatalf("missing aelion_server_mspt in Prometheus output:\n%s", out)
	}
	if !strings.Contains(out, `aelion_node_memory_bytes{node_id="node_1",node_name="eu-1",kind="used"} 6442450944`) {
		t.Fatalf("expected heartbeat used memory override in Prometheus output:\n%s", out)
	}

	// Aero MGet error gracefully returns empty map.
	svc.SetAeroReader(fakeAeroReader{err: errors.New("redis down")})
	if m := svc.loadAeroTelemetry(context.Background(), []string{"srv_1"}); len(m) != 0 {
		t.Fatalf("expected empty map on redis error, got %+v", m)
	}

	// Node batch upsert error branch + default empty range.
	mdb.failQuery = "BatchUpsertNodeMetricsSamples"
	if err := svc.CollectOnce(context.Background()); err == nil {
		t.Fatal("expected node batch upsert error")
	}
	mdb.failQuery = ""
	if resp, svcErr := svc.GetNodeMetrics(context.Background(), "node_1", ""); svcErr != nil || resp.Range != "1h" {
		t.Fatalf("GetNodeMetrics('') = (%+v, %+v)", resp, svcErr)
	}

	// StartLoop executes initial tick when context is active, then exits on cancel.
	lCtx, lCancel := context.WithCancel(context.Background())
	svc.StartLoop(lCtx)
	time.Sleep(25 * time.Millisecond)
	lCancel()
}

func TestDeriveTPSFromMSPTAndHostHardwareMetrics(t *testing.T) {
	applog.InitTest()

	floatPtr := func(v float64) *float64 { return &v }
	if got := deriveTPSFromMSPT(nil); got != nil {
		t.Fatalf("nil mspt should return nil, got %v", *got)
	}
	if got := deriveTPSFromMSPT(floatPtr(0)); got != nil {
		t.Fatalf("zero mspt should return nil, got %v", *got)
	}
	if got := deriveTPSFromMSPT(floatPtr(-5)); got != nil {
		t.Fatalf("negative mspt should return nil, got %v", *got)
	}
	if got := deriveTPSFromMSPT(floatPtr(math.NaN())); got != nil {
		t.Fatalf("NaN mspt should return nil, got %v", *got)
	}
	if got := deriveTPSFromMSPT(floatPtr(0.16)); got == nil || *got != 20.0 {
		t.Fatalf("0.16 mspt should cap at 20.0 TPS, got %v", got)
	}
	if got := deriveTPSFromMSPT(floatPtr(62.5)); got == nil || *got != 16.0 {
		t.Fatalf("62.5 mspt should derive 16.0 TPS, got %v", got)
	}
	if got := deriveTPSFromMSPT(floatPtr(75.0)); got == nil || *got != 13.33 {
		t.Fatalf("75.0 mspt should derive 13.33 TPS, got %v", got)
	}

	mdb := newMockMetricsDB()
	q := db.New(mdb)
	stats := servers.NewStatsCache()
	stats.Remember(&types.ServerStats{ServerId: "srv_mspt_only", Cpu: 80.0, Memory: 1024, Players: 4})
	explicitTPS := 18.5
	stats.Remember(&types.ServerStats{ServerId: "srv_explicit", Cpu: 40.0, Memory: 1024, Players: 2, Tps: &explicitTPS})

	reg := sessionregistry.New()
	nodeMgr := nodes.NewManager(reg, q, nil, 0)
	nodeMgr.RegisterNode("node_hw")
	nodeMgr.UpdateHeartbeat("node_hw", &heartbeats.Snapshot{
		NodeID:         "node_hw",
		RunningServers: []string{"srv_mspt_only", "srv_explicit"},
		Allocated:      heartbeats.Resources{Cpu: 0, Memory: 2048, Disk: 0},
		Total:          heartbeats.Resources{Cpu: 4, Memory: 30720, Disk: 92160},
	})
	nodeMgr.UpdateHardwareSnapshot("node_hw", &types.DetectedHardware{
		Cpu:     &types.CpuInfo{Cores: 4},
		Memory:  &types.MemoryInfo{Total: 32000, Available: 8000},
		Storage: &types.StorageInfo{Total: 100000, Available: 51000},
	})

	mdb.nodes = []db.Node{{ID: "node_hw", Name: "staging-01"}}
	mdb.servers = []db.Server{
		{ID: "srv_mspt_only", Name: "lobby-1", NodeID: "node_hw", Status: db.ServerStatusRUNNING},
		{ID: "srv_explicit", Name: "bedwars-1", NodeID: "node_hw", Status: db.ServerStatusRUNNING},
	}

	svc := NewService(q, stats, nodeMgr, nil)
	svc.SetAeroReader(fakeAeroReader{
		data: map[string]any{
			"aero:selfstatus:srv_mspt_only": `{"mspt":62.5}`,
			"aero:selfstatus:srv_explicit":  `{"mspt":10.0}`,
		},
	})

	if err := svc.CollectOnce(context.Background()); err != nil {
		t.Fatalf("CollectOnce: %v", err)
	}

	var srvSamples []serverSampleJSON
	if err := json.Unmarshal(mdb.lastServerBatch, &srvSamples); err != nil {
		t.Fatalf("unmarshal server samples: %v", err)
	}
	byID := map[string]serverSampleJSON{}
	for _, sm := range srvSamples {
		byID[sm.ServerID] = sm
	}
	if s := byID["srv_mspt_only"]; s.TPS == nil || *s.TPS != 16.0 {
		t.Fatalf("expected derived TPS=16.0 for srv_mspt_only, got %+v", s)
	}
	if s := byID["srv_explicit"]; s.TPS == nil || *s.TPS != 18.5 {
		t.Fatalf("expected real TPS=18.5 preserved for srv_explicit, got %+v", s)
	}

	var nodeSamples []nodeSampleJSON
	if err := json.Unmarshal(mdb.lastNodeBatch, &nodeSamples); err != nil || len(nodeSamples) != 1 {
		t.Fatalf("unmarshal node samples: %s err=%v", string(mdb.lastNodeBatch), err)
	}
	ns := nodeSamples[0]
	if ns.CPUPercent != 30.0 {
		t.Fatalf("CPUPercent = %v, want 30.0", ns.CPUPercent)
	}
	if ns.MemoryUsedMB != 24000 || ns.MemoryTotalMB != 32000 {
		t.Fatalf("Memory = %d/%d, want 24000/32000", ns.MemoryUsedMB, ns.MemoryTotalMB)
	}
	if ns.DiskUsedMB != 49000 || ns.DiskTotalMB != 100000 {
		t.Fatalf("Disk = %d/%d, want 49000/100000", ns.DiskUsedMB, ns.DiskTotalMB)
	}

	out, err := svc.RenderPrometheus(context.Background())
	if err != nil {
		t.Fatalf("RenderPrometheus: %v", err)
	}
	if !strings.Contains(out, `aelion_node_memory_bytes{node_id="node_hw",node_name="staging-01",kind="used"} 25165824000`) {
		t.Fatalf("expected hardware snapshot used RAM in Prometheus:\n%s", out)
	}
	if !strings.Contains(out, `aelion_server_tps{server_id="srv_mspt_only",server_name="lobby-1",node_id="node_hw"} 16`) {
		t.Fatalf("expected derived TPS=16 in Prometheus:\n%s", out)
	}
	if clampPercent(-5) != 0 || clampPercent(150) != 100 || clampPercent(math.NaN()) != 0 {
		t.Fatal("clampPercent edge cases failed")
	}
}
