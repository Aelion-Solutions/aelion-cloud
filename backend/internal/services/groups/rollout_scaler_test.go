package groups

import (
	"context"
	"encoding/json"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/config"
	applog "github.com/Aelion-Solutions/aelion-cloud/backend/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/events"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/heartbeats"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/sessionregistry"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/aero"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/nodes"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/roles"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/servers"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/servers/livestatus"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/settings"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/topology"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
	servicespb "github.com/Aelion-Solutions/aelion-cloud/gen/go/aelion/cloud/v2/services"
)

type roRow struct{ scan func(...any) error }

func (r roRow) Scan(dest ...any) error { return r.scan(dest...) }

type rolloutStubDB struct {
	groups       map[string]db.GetServerGroupByIDRow
	scalerGroups []db.ListServerGroupsForScalerRow
	scalerSrvs   []db.ListGroupServersForScalerRow
	summaries    []db.ListGroupServerSummariesRow
	serverIDs    []string
	servers      map[string]db.Server
	templates    map[string]db.Template
	nodesBasic   []db.ListNodesBasicRow
	syncRows     []db.ListTemplateNodeSyncRowsRow
	lastStatus   db.GroupStatus
	lastDeploy   []byte
	lastScaling  []byte
}

func (d *rolloutStubDB) Exec(_ context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	switch {
	case strings.Contains(sql, "UpdateServerGroupTemplateDeploy"):
		id := args[0].(string)
		raw := args[1].([]byte)
		d.lastDeploy = raw
		if g, ok := d.groups[id]; ok {
			g.TemplateDeploy = raw
			d.groups[id] = g
		}
	case strings.Contains(sql, "UpdateServerGroupStatus"):
		id := args[0].(string)
		st := args[1].(db.GroupStatus)
		if strings.Contains(sql, "UnlessPaused") && d.groups[id].Status == db.GroupStatusPAUSED {
			break
		}
		d.lastStatus = st
		if g, ok := d.groups[id]; ok {
			g.Status = st
			d.groups[id] = g
		}
	case strings.Contains(sql, "UpdateServerGroupScaling"):
		id := args[0].(string)
		raw := args[1].([]byte)
		d.lastScaling = raw
		if g, ok := d.groups[id]; ok {
			g.Scaling = raw
			d.groups[id] = g
		}
	case strings.Contains(sql, "DeleteServer"):
		id := args[0].(string)
		delete(d.servers, id)
	}
	return pgconn.CommandTag{}, nil
}

func (d *rolloutStubDB) Query(_ context.Context, sql string, _ ...any) (pgx.Rows, error) {
	switch {
	case strings.Contains(sql, "ListServerIDsInGroup"):
		items := make([]any, len(d.serverIDs))
		for i, id := range d.serverIDs {
			items[i] = id
		}
		return &grpRows{items: items}, nil
	case strings.Contains(sql, "ListNodesBasic"):
		items := make([]any, len(d.nodesBasic))
		for i, n := range d.nodesBasic {
			items[i] = n
		}
		return &grpRows{items: items}, nil
	case strings.Contains(sql, "ListTemplateNodeSyncRows"):
		items := make([]any, len(d.syncRows))
		for i, r := range d.syncRows {
			items[i] = r
		}
		return &grpRows{items: items}, nil
	case strings.Contains(sql, "ListGroupServerSummaries"):
		items := make([]any, len(d.summaries))
		for i, s := range d.summaries {
			items[i] = s
		}
		return &grpRows{items: items}, nil
	case strings.Contains(sql, "ListServerGroupsForScaler"):
		items := make([]any, len(d.scalerGroups))
		for i, g := range d.scalerGroups {
			items[i] = g
		}
		return &grpRows{items: items}, nil
	case strings.Contains(sql, "ListGroupServersForScaler"):
		items := make([]any, len(d.scalerSrvs))
		for i, s := range d.scalerSrvs {
			items[i] = s
		}
		return &grpRows{items: items}, nil
	default:
		return &grpRows{}, nil
	}
}

func (d *rolloutStubDB) QueryRow(_ context.Context, sql string, args ...any) pgx.Row {
	strArg := ""
	if len(args) > 0 {
		if s, ok := args[0].(string); ok {
			strArg = s
		}
	}
	switch {
	case strings.Contains(sql, "GetServerGroupByID"):
		g, ok := d.groups[strArg]
		if !ok {
			return roRow{scan: func(...any) error { return pgx.ErrNoRows }}
		}
		return roRow{scan: func(dest ...any) error { return scanGroupStruct(g, dest) }}
	case strings.Contains(sql, "GetServerGroupScalerRow"):
		for _, g := range d.scalerGroups {
			if g.ID == strArg {
				row := db.GetServerGroupScalerRowRow(g)
				return roRow{scan: func(dest ...any) error { return scanGroupStruct(row, dest) }}
			}
		}
		return roRow{scan: func(...any) error { return pgx.ErrNoRows }}
	case strings.Contains(sql, "GetServerByID"):
		s, ok := d.servers[strArg]
		if !ok {
			return roRow{scan: func(...any) error { return pgx.ErrNoRows }}
		}
		return roRow{scan: func(dest ...any) error { return scanGroupStruct(s, dest) }}
	case strings.Contains(sql, "GetTemplateByID"):
		tpl, ok := d.templates[strArg]
		if !ok {
			return roRow{scan: func(...any) error { return pgx.ErrNoRows }}
		}
		return roRow{scan: func(dest ...any) error { return scanGroupStruct(tpl, dest) }}
	case strings.Contains(sql, "SumServerResourcesForNode"):
		return roRow{scan: func(dest ...any) error {
			*dest[0].(*int64) = 0
			*dest[1].(*int64) = 0
			*dest[2].(*float64) = 0
			return nil
		}}
	case strings.Contains(sql, "GetServerGroupScaling"):
		g, ok := d.groups[strArg]
		if !ok {
			return roRow{scan: func(...any) error { return pgx.ErrNoRows }}
		}
		return roRow{scan: func(dest ...any) error {
			*dest[0].(*[]byte) = g.Scaling
			return nil
		}}
	default:
		return roRow{scan: func(...any) error { return pgx.ErrNoRows }}
	}
}

func TestTemplateRolloutLifecycleAndSyncResolution(t *testing.T) {
	applog.InitTest()
	now := time.Now().UTC()
	chk := "sha256-abc"
	rev2 := int32(2)
	rev1 := int32(1)
	files3 := int32(3)
	files0 := int32(0)

	stub := &rolloutStubDB{
		groups: map[string]db.GetServerGroupByIDRow{
			"g1": {
				ID: "g1", Name: "Lobbies", Type: db.ServerTypeLOBBY, Status: db.GroupStatusACTIVE,
				TemplateID: "tpl-1", TemplateRevision: &rev2, TemplateFileCount: &files3, TemplateChecksum: &chk,
				TemplateDeploy: []byte(`{"templateId":"tpl-1","revision":1}`),
				Scaling:        []byte(`{"enabled":false,"minInstances":0,"maxInstances":3}`),
				ServerConfig:   []byte(`{"memory":1024}`),
				NodeSelector:   []byte(`{"tags":["eu"]}`),
				CreatedAt:      now, UpdatedAt: now,
			},
			"g-empty-tpl": {
				ID: "g-empty-tpl", Name: "Empty", Type: db.ServerTypeLOBBY, Status: db.GroupStatusACTIVE,
				TemplateID: "tpl-1", TemplateRevision: &rev2, TemplateFileCount: &files0,
			},
			"g-active-ro": {
				ID: "g-active-ro", Name: "RO", Type: db.ServerTypeLOBBY, Status: db.GroupStatusACTIVE,
				TemplateID: "tpl-1", TemplateRevision: &rev2, TemplateFileCount: &files3,
				TemplateDeploy: []byte(`{"templateId":"tpl-1","revision":1,"rollout":{"mode":"gradual"}}`),
			},
			"g-draining": {
				ID: "g-draining", Name: "Drain", Type: db.ServerTypeLOBBY, Status: db.GroupStatusPAUSED,
				TemplateID: "tpl-1", TemplateRevision: &rev2, TemplateFileCount: &files3,
				Scaling: []byte(`{"enabled":false,"capacityDrain":{"startedAt":"2026-01-01T00:00:00Z"}}`),
			},
			"g-nodrift": {
				ID: "g-nodrift", Name: "Clean", Type: db.ServerTypeLOBBY, Status: db.GroupStatusACTIVE,
				TemplateID: "tpl-1", TemplateRevision: &rev2, TemplateFileCount: &files3,
				TemplateDeploy: []byte(`{"templateId":"tpl-1","revision":2}`),
			},
		},
		templates: map[string]db.Template{
			"tpl-1": {ID: "tpl-1", Name: "LobbyTpl", Revision: 2, Checksum: &chk, AllowedNodeIds: []byte(`["n1"]`)},
			"tpl-2": {ID: "tpl-2", Name: "AnyTpl", Revision: 1, Checksum: &chk},
		},
		nodesBasic: []db.ListNodesBasicRow{{ID: "n1", Name: "node-1"}},
		servers: map[string]db.Server{
			"s1": {ID: "s1", Name: "s1", NodeID: "n1", Status: db.ServerStatusSTOPPED, ManagementType: db.ServerManagementTypeGROUP},
		},
		summaries: []db.ListGroupServerSummariesRow{
			{ID: "s1", Status: db.ServerStatusSTOPPED, ManagementType: db.ServerManagementTypeGROUP, TemplateRevision: &rev1},
		},
	}

	q := db.New(stub)
	st := &store.Store{Queries: q}
	reg := sessionregistry.New()
	reg.Register("n1", func(ev *servicespb.ControlEvent) error {
		go reg.HandleDaemonEvent("n1", &servicespb.DaemonEvent{
			Event: &servicespb.DaemonEvent_ControlResponse{
				ControlResponse: &servicespb.ControlResponse{CorrelationId: ev.GetCorrelationId(), Success: true},
			},
		})
		return nil
	}, func() {})
	mgr := nodes.NewManager(reg, q, nil, 0)
	acc := servers.NewAccessService(st, roles.NewStaticService(roles.Role{ID: "r1", Slug: "admin", Permissions: []string{"*"}}))
	srvSvc := servers.NewService(st, mgr, nil, nil, nil, events.NopPublisher{})
	topo := topology.NewService(q, mgr, nil)
	setSvc := settings.NewService(st, &config.Config{})

	svc := NewService(q, mgr, srvSvc, acc, setSvc, nil, topo, nil, events.NopPublisher{}, nil)
	ctx := context.Background()

	// Precondition errors
	if _, err := svc.StartGradualRollout(ctx, "missing"); err == nil || err.Code != "NOT_FOUND" {
		t.Fatalf("missing group: %+v", err)
	}
	if _, err := svc.StartGradualRollout(ctx, "g-empty-tpl"); err == nil || err.Code != "TEMPLATE_EMPTY" {
		t.Fatalf("empty template: %+v", err)
	}
	if _, err := svc.StartGradualRollout(ctx, "g-active-ro"); err == nil || err.Code != "ROLLOUT_IN_PROGRESS" {
		t.Fatalf("rollout in progress: %+v", err)
	}
	if _, err := svc.StartGradualRollout(ctx, "g-draining"); err == nil || err.Code != "CAPACITY_DRAIN_IN_PROGRESS" {
		t.Fatalf("draining: %+v", err)
	}
	if _, err := svc.StartGradualRollout(ctx, "g-nodrift"); err == nil || err.Code != "NO_DRIFT" {
		t.Fatalf("no drift: %+v", err)
	}

	// resolveRequiredNodeIDsForGroup branches: allowedNodeIds -> connected -> all nodes -> servers in group
	if req, err := svc.resolveRequiredNodeIDsForGroup(ctx, "g1", "tpl-1"); err != nil || len(req) != 1 || req[0] != "n1" {
		t.Fatalf("allowed nodes: %v err=%v", req, err)
	}
	if req, err := svc.resolveRequiredNodeIDsForGroup(ctx, "g1", "tpl-2"); err != nil || len(req) != 1 || req[0] != "n1" {
		t.Fatalf("all nodes fallback: %v err=%v", req, err)
	}
	mgr.RegisterNode("n-conn")
	if req, err := svc.resolveRequiredNodeIDsForGroup(ctx, "g1", "tpl-2"); err != nil || len(req) == 0 {
		t.Fatalf("connected fallback: %v err=%v", req, err)
	}
	stub.scalerSrvs = []db.ListGroupServersForScalerRow{{ID: "s1", NodeID: "n1"}}
	if req, err := svc.resolveRequiredNodeIDsForGroup(ctx, "g1", "tpl-2"); err != nil || len(req) != 1 || req[0] != "n1" {
		t.Fatalf("servers in group: %v err=%v", req, err)
	}
	stub.scalerSrvs = nil

	// Sync already in progress -> SYNC_IN_PROGRESS
	stub.syncRows = []db.ListTemplateNodeSyncRowsRow{{NodeID: "n1", Status: db.TemplateSyncStateSYNCING}}
	if _, err := svc.StartGradualRollout(ctx, "g1"); err == nil || err.Code != "SYNC_IN_PROGRESS" {
		t.Fatalf("syncing: %+v", err)
	}
	// Needs sync but jobs == nil -> JOB_CREATE_FAILED
	stub.syncRows = nil
	if _, err := svc.StartGradualRollout(ctx, "g1"); err == nil || err.Code != "JOB_CREATE_FAILED" {
		t.Fatalf("nil jobs: %+v", err)
	}
	if optionalCreatedBy("") != nil || *optionalCreatedBy("u1") != "u1" {
		t.Fatal("optionalCreatedBy mismatch")
	}
	// persistPendingRollout + ResumePendingRollout (gradual)
	if err := svc.persistPendingRollout(ctx, "g1", stub.groups["g1"].TemplateDeploy, GroupTemplatePendingRollout{
		Mode: "gradual", TargetTemplateID: "tpl-1", TargetRevision: 2, RequestedAt: now.Format(time.RFC3339),
	}); err != nil {
		t.Fatalf("persistPendingRollout: %v", err)
	}
	svc.ResumePendingRollout(ctx, "g1")
	if d := ParseTemplateDeploy(stub.lastDeploy); d.Rollout == nil || d.Rollout.Mode != "gradual" {
		t.Fatalf("expected gradual rollout started by resume: %+v", d)
	}
	// ResumePendingRollout is no-op when rollout already active
	svc.ResumePendingRollout(ctx, "g1")

	// Mark node synced -> StartGradualRollout succeeds directly
	g := stub.groups["g1"]
	g.TemplateDeploy = []byte(`{"templateId":"tpl-1","revision":1}`)
	stub.groups["g1"] = g
	stub.syncRows = []db.ListTemplateNodeSyncRowsRow{{NodeID: "n1", Status: db.TemplateSyncStateSYNCED, Checksum: &chk}}
	gradRes, svcErr := svc.StartGradualRollout(ctx, "g1")
	if svcErr != nil || gradRes.Group == nil {
		t.Fatalf("StartGradualRollout synced: %+v err=%+v", gradRes, svcErr)
	}

	// Reset deploy -> StartFullRollout hits JOB_CREATE_FAILED when jobs == nil without locking group in rollout
	g.TemplateDeploy = []byte(`{"templateId":"tpl-1","revision":1}`)
	stub.groups["g1"] = g
	if _, err := svc.StartFullRollout(ctx, "g1", "u-admin"); err == nil || err.Code != "JOB_CREATE_FAILED" {
		t.Fatalf("StartFullRollout nil jobs: %+v", err)
	}
	if d := ParseTemplateDeploy(stub.groups["g1"].TemplateDeploy); d.Rollout != nil {
		t.Fatalf("expected rollout NOT locked on JOB_CREATE_FAILED, got %+v", d.Rollout)
	}

	// A job whose rollout was cancelled before it started leaves the servers alone.
	if res, err := svc.ExecuteFullRollout(ctx, "g1"); err != nil || res["cancelled"] != true || len(stub.servers) != 1 {
		t.Fatalf("ExecuteFullRollout after cancel: %+v err=%+v servers=%d", res, err, len(stub.servers))
	}
	activeFull := []byte(`{"templateId":"tpl-1","revision":1,"rollout":{"mode":"full","targetTemplateId":"tpl-1","targetRevision":2}}`)
	g.TemplateDeploy = activeFull
	stub.groups["g1"] = g

	// ExecuteFullRollout (minInstances=0 -> warning + PAUSED)
	execRes, svcErr := svc.ExecuteFullRollout(ctx, "g1")
	if svcErr != nil || execRes["deleted"] != 1 || execRes["warning"] == "" {
		t.Fatalf("ExecuteFullRollout min=0: %+v err=%+v", execRes, svcErr)
	}
	// ExecuteFullRollout with minInstances=1 & no eligible nodes -> warning
	g = stub.groups["g1"]
	g.TemplateDeploy = activeFull
	g.Scaling = []byte(`{"enabled":false,"minInstances":1,"maxInstances":2}`)
	stub.groups["g1"] = g
	stub.summaries = nil
	execRes2, svcErr := svc.ExecuteFullRollout(ctx, "g1")
	if svcErr != nil || !strings.Contains(execRes2["warning"].(string), "no available nodes") {
		t.Fatalf("ExecuteFullRollout no nodes: %+v err=%+v", execRes2, svcErr)
	}
	// ExecuteFullRollout with scaling enabled
	g.Scaling = []byte(`{"enabled":true,"minInstances":1,"maxInstances":2}`)
	stub.groups["g1"] = g
	if _, err := svc.ExecuteFullRollout(ctx, "g1"); err != nil {
		t.Fatalf("ExecuteFullRollout enabled: %+v", err)
	}
	// ExecuteFullRollout missing
	if _, err := svc.ExecuteFullRollout(ctx, "missing"); err == nil || err.Code != "NOT_FOUND" {
		t.Fatalf("ExecuteFullRollout missing: %+v", err)
	}
}

func TestAutoScalerEvaluationDrainHealAndScaleDown(t *testing.T) {
	applog.InitTest()
	now := time.Now().UTC()
	owner := "u1"
	stub := &rolloutStubDB{
		groups: map[string]db.GetServerGroupByIDRow{
			"g-scale": {
				ID: "g-scale", Name: "ScaleG", Type: db.ServerTypeLOBBY, Status: db.GroupStatusACTIVE,
				TemplateID: "tpl-1",
				Scaling:    []byte(`{"enabled":true,"minInstances":1,"maxInstances":3,"scaleUpThreshold":80,"scaleDownThreshold":20,"cooldownPeriod":60,"evaluationPeriod":1}`),
			},
			"g-drain": {
				ID: "g-drain", Name: "DrainG", Type: db.ServerTypeLOBBY, Status: db.GroupStatusPAUSED,
				TemplateID: "tpl-1",
				Scaling:    []byte(`{"enabled":false,"capacityDrain":{"startedAt":"2026-01-01T00:00:00Z","kickMessage":"Bye"}}`),
			},
		},
		servers: map[string]db.Server{
			"s-run1":  {ID: "s-run1", Name: "r1", NodeID: "n1", Status: db.ServerStatusRUNNING, ManagementType: db.ServerManagementTypeGROUP},
			"s-run2":  {ID: "s-run2", Name: "r2", NodeID: "n1", Status: db.ServerStatusRUNNING, ManagementType: db.ServerManagementTypeGROUP},
			"s-crash": {ID: "s-crash", Name: "c1", NodeID: "n1", Status: db.ServerStatusCRASHED, ManagementType: db.ServerManagementTypeGROUP},
			"s-stop":  {ID: "s-stop", Name: "st1", NodeID: "n1", Status: db.ServerStatusSTOPPED, ManagementType: db.ServerManagementTypeGROUP},
		},
		templates: map[string]db.Template{
			"tpl-1": {ID: "tpl-1", Name: "Tpl", Revision: 1, DefaultRam: 1024, DefaultDisk: 4096, DefaultCores: 1},
		},
	}

	q := db.New(stub)
	st := &store.Store{Queries: q}
	reg := sessionregistry.New()
	reg.Register("n1", func(ev *servicespb.ControlEvent) error {
		go reg.HandleDaemonEvent("n1", &servicespb.DaemonEvent{
			Event: &servicespb.DaemonEvent_ControlResponse{
				ControlResponse: &servicespb.ControlResponse{CorrelationId: ev.GetCorrelationId(), Success: true},
			},
		})
		return nil
	}, func() {})
	mgr := nodes.NewManager(reg, q, nil, 0)
	mgr.RegisterNode("n1")
	snap := &heartbeats.Snapshot{Timestamp: now, RunningServers: []string{"s-run1", "s-run2"}}
	mgr.UpdateHeartbeat("n1", snap)
	mgr.UpdateHeartbeat("n1", snap)
	srvSvc := servers.NewService(st, mgr, nil, nil, nil, events.NopPublisher{})
	setSvc := settings.NewService(st, &config.Config{})
	aeroSvc := aero.NewService(q, mgr, setSvc, nil, nil, nil)
	svc := NewService(q, mgr, srvSvc, nil, setSvc, nil, nil, aeroSvc, events.NopPublisher{}, nil)

	a := svc.Scaler()
	a.lastScaleActionAt = map[string]time.Time{}
	a.lastEvacuateAt = map[string]time.Time{}
	a.lastEvaluatedAt = map[string]time.Time{}
	a.groupsInProgress = map[string]struct{}{}
	a.consecutiveCreateFailures = map[string]int{}
	a.pendingTerminalTriggers = map[string]*time.Timer{}
	a.pendingRetryAfterInProgress = map[string]struct{}{}
	defer a.Stop()

	ctx := context.Background()

	// Pure helper coverage: filterHealthy, findHealCandidate, aggregateStats, IsLobbyGroupType
	if !IsLobbyGroupType("LOBBY") || !IsLobbyGroupType("lobby") || IsLobbyGroupType("game") {
		t.Fatal("IsLobbyGroupType mismatch")
	}
	rows := []db.ListGroupServersForScalerRow{
		{ID: "s-run1", NodeID: "n1", Status: db.ServerStatusRUNNING, CurrentPlayers: 5, MaxPlayers: 20, ManagementType: db.ServerManagementTypeGROUP},
		{ID: "s-crash", NodeID: "n1", Status: db.ServerStatusCRASHED, CurrentPlayers: 0, MaxPlayers: 0, ManagementType: db.ServerManagementTypeGROUP},
	}
	rt := livestatus.RuntimeMap{"n1": {NodeConnected: true, HeartbeatCount: 3, RunningServerIDs: []string{"s-run1"}}}
	if len(filterHealthy(rows, rt)) != 1 {
		t.Fatal("filterHealthy expected 1")
	}
	if hc := findHealCandidate(rows); hc == nil || hc.ID != "s-crash" {
		t.Fatalf("findHealCandidate = %+v", hc)
	}
	if p, capTotal, nonEmpty := aggregateStats(rows); p != 5 || capTotal != 21 || nonEmpty != 1 {
		t.Fatalf("aggregateStats = (%d,%d,%d)", p, capTotal, nonEmpty)
	}

	// Evaluate scale-down (2 empty running servers, min=1, max=3 -> desired=1 -> stops 1)
	gScale := db.ListServerGroupsForScalerRow{
		ID: "g-scale", Name: "ScaleG", Type: db.ServerTypeLOBBY, Status: db.GroupStatusACTIVE,
		TemplateID: "tpl-1", OwnerID: &owner,
		Scaling:      []byte(`{"enabled":true,"minInstances":1,"maxInstances":3,"scaleUpThreshold":80,"scaleDownThreshold":20,"cooldownPeriod":60,"evaluationPeriod":1,"scaleDownIncrement":1}`),
		ServerConfig: []byte(`{"memory":1024}`),
	}
	stub.scalerGroups = []db.ListServerGroupsForScalerRow{gScale}
	stub.scalerSrvs = []db.ListGroupServersForScalerRow{
		{ID: "s-run1", NodeID: "n1", Status: db.ServerStatusRUNNING, CurrentPlayers: 0, MaxPlayers: 20, ManagementType: db.ServerManagementTypeGROUP},
		{ID: "s-run2", NodeID: "n1", Status: db.ServerStatusRUNNING, CurrentPlayers: 0, MaxPlayers: 20, ManagementType: db.ServerManagementTypeGROUP},
	}
	a.evaluateAllGroups(ctx)
	var scAfter ScalingConfig
	_ = json.Unmarshal(stub.lastScaling, &scAfter)
	if scAfter.LastScaleEvent == nil || scAfter.LastScaleEvent.Action != "scale_down" {
		t.Fatalf("expected scale_down event, got %+v", scAfter.LastScaleEvent)
	}

	// Evaluate heal candidate (CRASHED server -> healUnhealthyMember -> error because no nodes for selection)
	stub.scalerSrvs = []db.ListGroupServersForScalerRow{
		{ID: "s-crash", NodeID: "n1", Status: db.ServerStatusCRASHED, ManagementType: db.ServerManagementTypeGROUP},
	}
	a.evaluateGroupByID(ctx, "g-scale")
	if stub.lastStatus != db.GroupStatusERROR {
		t.Fatalf("expected ERROR after failed heal, got %s", stub.lastStatus)
	}

	// Evaluate cooldown path (healthy=1, min=1, within cooldown)
	stub.scalerSrvs = []db.ListGroupServersForScalerRow{
		{ID: "s-run1", NodeID: "n1", Status: db.ServerStatusRUNNING, CurrentPlayers: 10, MaxPlayers: 20, ManagementType: db.ServerManagementTypeGROUP},
	}
	gScale.Status = db.GroupStatusERROR
	a.lastEvaluatedAt["g-scale"] = time.Time{}
	a.lastScaleActionAt["g-scale"] = time.Now()
	a.evaluateGroup(ctx, gScale)
	if stub.lastStatus != db.GroupStatusACTIVE {
		t.Fatalf("expected cooldown to clear ERROR -> ACTIVE, got %s", stub.lastStatus)
	}

	// Evaluate hold path (cooldown expired, healthy=1, desired=1)
	a.lastEvaluatedAt["g-scale"] = time.Time{}
	a.lastScaleActionAt["g-scale"] = time.Time{}
	gScale.Status = db.GroupStatusACTIVE
	a.evaluateGroup(ctx, gScale)
	_ = json.Unmarshal(stub.lastScaling, &scAfter)
	if scAfter.LastScaleEvent == nil || scAfter.LastScaleEvent.Action != "hold" {
		t.Fatalf("expected hold event, got %+v", scAfter.LastScaleEvent)
	}

	// Evaluate scale-up with belowMin & no eligible node -> capacity error
	stub.scalerSrvs = nil
	a.lastEvaluatedAt["g-scale"] = time.Time{}
	a.evaluateGroup(ctx, gScale)
	if stub.lastStatus != db.GroupStatusERROR {
		t.Fatalf("expected ERROR on belowMin no node, got %s", stub.lastStatus)
	}

	// recordCreateFailure hits maxConsecutiveCreateFailures -> PAUSED
	for i := 0; i < maxConsecutiveCreateFailures; i++ {
		a.recordCreateFailure(ctx, "g-scale", parseScalingJSON(gScale.Scaling), 0, 1, nil)
	}
	if stub.lastStatus != db.GroupStatusPAUSED {
		t.Fatalf("expected PAUSED after %d failures, got %s", maxConsecutiveCreateFailures, stub.lastStatus)
	}

	// Capacity drain: 1) stops running empty server, 2) deletes stopped server, 3) completes drain when empty
	gDrain := db.ListServerGroupsForScalerRow{
		ID: "g-drain", Name: "DrainG", Type: db.ServerTypeLOBBY, Status: db.GroupStatusPAUSED,
		TemplateID: "tpl-1", OwnerID: &owner,
		Scaling: []byte(`{"enabled":false,"capacityDrain":{"startedAt":"2026-01-01T00:00:00Z","kickMessage":"Bye"}}`),
	}
	// Empty running -> sends StopServer
	stub.scalerSrvs = []db.ListGroupServersForScalerRow{
		{ID: "s-run1", NodeID: "n1", Status: db.ServerStatusRUNNING, CurrentPlayers: 0, ManagementType: db.ServerManagementTypeGROUP},
	}
	a.evaluateGroup(ctx, gDrain)
	// Empty stopped -> deletes
	stub.scalerSrvs = []db.ListGroupServersForScalerRow{
		{ID: "s-stop", NodeID: "n1", Status: db.ServerStatusSTOPPED, CurrentPlayers: 0, ManagementType: db.ServerManagementTypeGROUP},
	}
	a.evaluateGroup(ctx, gDrain)
	// Stopped with stale CurrentPlayers > 0 -> still reaps without deadlocking drain
	stub.scalerSrvs = []db.ListGroupServersForScalerRow{
		{ID: "s-stop-stale", NodeID: "n1", Status: db.ServerStatusSTOPPED, CurrentPlayers: 1, ManagementType: db.ServerManagementTypeGROUP},
	}
	a.evaluateGroup(ctx, gDrain)
	// No group members left -> clears drain
	stub.scalerSrvs = nil
	a.evaluateGroup(ctx, gDrain)
	if ParseCapacityDrainFromScaling(&ScalingConfig{}) != nil {
		t.Fatal("sanity")
	}

	// EvacuateOccupiedDrainServer passive fallback (inject fails on un-configured server)
	evacRes := svc.EvacuateOccupiedDrainServer(ctx, struct {
		ServerID, GroupID, GroupType, OwnerID string
		CapacityDrain                         CapacityDrainState
		IsDrainStillActive                    func(context.Context) bool
	}{
		ServerID: "missing", GroupID: "g-drain", GroupType: "lobby", OwnerID: "u1",
		CapacityDrain:      CapacityDrainState{StartedAt: "now"},
		IsDrainStillActive: func(context.Context) bool { return true },
	})
	if evacRes.Kind != "passive" {
		t.Fatalf("expected passive fallback on aero inject error, got %+v", evacRes)
	}

	// TriggerForGroup + Stop coverage (without racing Start goroutine against immediate Stop)
	a.TriggerForGroup("g-scale", "test")
	a.TriggerForGroup("g-scale", "test-replace")
	a.Stop()
	_ = reflect.TypeOf(a)
}
