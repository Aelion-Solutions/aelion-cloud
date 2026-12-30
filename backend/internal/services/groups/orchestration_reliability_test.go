package groups

import (
	"context"
	"encoding/json"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/jobs"
	applog "github.com/Aelion-Solutions/aelion-cloud/backend/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/events"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/heartbeats"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/sessionregistry"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/nodes"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/servers"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
	servicespb "github.com/Aelion-Solutions/aelion-cloud/gen/go/aelion/cloud/v2/services"
)

type orchStubDB struct {
	mu                     sync.Mutex
	groups                 map[string]db.GetServerGroupByIDRow
	listGroups             []db.ListServerGroupsRow
	scalerGroups           []db.ListServerGroupsForScalerRow
	scalerSrvsByGroup      map[string][]db.ListGroupServersForScalerRow
	templates              map[string]db.Template
	nodesBasic             []db.ListNodesBasicRow
	syncRowsByTpl          map[string][]db.ListTemplateNodeSyncRowsRow
	groupServerIDsOnNode   map[string][]string
	serversByID            map[string]db.Server
	statusUpdates          []db.UpdateServerStatusOnlyParams
	getServerByIDCount     int
	listNodesBasicCount    int
	listSyncRowsCount      int
	listMembersCount       int
	listScalerGroupsCount  int
	onListScalerGroupsHook func(pass int)
}

func (d *orchStubDB) Exec(_ context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	switch {
	case strings.Contains(sql, "UpdateServerStatusOnly"):
		p := db.UpdateServerStatusOnlyParams{ID: args[0].(string), Status: args[1].(db.ServerStatus)}
		d.statusUpdates = append(d.statusUpdates, p)
		if s, ok := d.serversByID[p.ID]; ok {
			s.Status = p.Status
			d.serversByID[p.ID] = s
		}
	case strings.Contains(sql, "UpdateServerGroupScaling"):
		id := args[0].(string)
		if g, ok := d.groups[id]; ok {
			g.Scaling = append([]byte(nil), args[1].([]byte)...)
			d.groups[id] = g
		}
	case strings.Contains(sql, "UpdateServerGroupTemplateDeploy"):
		id := args[0].(string)
		if g, ok := d.groups[id]; ok {
			g.TemplateDeploy = append([]byte(nil), args[1].([]byte)...)
			d.groups[id] = g
		}
	case strings.Contains(sql, "UpdateServerGroupStatus"):
		id := args[0].(string)
		if g, ok := d.groups[id]; ok {
			g.Status = args[1].(db.GroupStatus)
			d.groups[id] = g
		}
	case strings.Contains(sql, "DeleteServer") && !strings.Contains(sql, "Group"):
		id := args[0].(string)
		delete(d.serversByID, id)
	}
	return pgconn.NewCommandTag("OK 1"), nil
}

func (d *orchStubDB) Query(_ context.Context, sql string, args ...any) (pgx.Rows, error) {
	d.mu.Lock()
	switch {
	case strings.Contains(sql, "ListServerGroupsForScaler"):
		d.listScalerGroupsCount++
		pass := d.listScalerGroupsCount
		hook := d.onListScalerGroupsHook
		items := make([]any, len(d.scalerGroups))
		for i, g := range d.scalerGroups {
			items[i] = g
		}
		d.mu.Unlock()
		if hook != nil {
			hook(pass)
		}
		return &grpRows{items: items}, nil
	case strings.Contains(sql, "ListServerGroups"):
		items := make([]any, len(d.listGroups))
		for i, g := range d.listGroups {
			items[i] = g
		}
		d.mu.Unlock()
		return &grpRows{items: items}, nil
	case strings.Contains(sql, "ListGroupServersForScaler"):
		gid := ""
		if len(args) > 0 {
			if p, ok := args[0].(*string); ok && p != nil {
				gid = *p
			}
		}
		rows := d.scalerSrvsByGroup[gid]
		items := make([]any, len(rows))
		for i, s := range rows {
			items[i] = s
		}
		d.mu.Unlock()
		return &grpRows{items: items}, nil
	case strings.Contains(sql, "ListNodesBasic"):
		d.listNodesBasicCount++
		items := make([]any, len(d.nodesBasic))
		for i, n := range d.nodesBasic {
			items[i] = n
		}
		d.mu.Unlock()
		return &grpRows{items: items}, nil
	case strings.Contains(sql, "ListServerSummariesOfGroups"):
		d.listMembersCount++
		var items []any
		for _, gid := range args[0].([]string) {
			for _, s := range d.scalerSrvsByGroup[gid] {
				items = append(items, db.ListServerSummariesOfGroupsRow{
					GroupID: &gid, NodeID: s.NodeID, ID: s.ID, Status: s.Status, ManagementType: s.ManagementType,
				})
			}
		}
		d.mu.Unlock()
		return &grpRows{items: items}, nil
	case strings.Contains(sql, "ListAllTemplateNodeSyncRows"):
		d.listSyncRowsCount++
		var items []any
		for tplID, rows := range d.syncRowsByTpl {
			for _, r := range rows {
				r.TemplateID = tplID
				items = append(items, db.ListAllTemplateNodeSyncRowsRow(r))
			}
		}
		d.mu.Unlock()
		return &grpRows{items: items}, nil
	case strings.Contains(sql, "ListTemplateNodeSyncRows"):
		d.listSyncRowsCount++
		tplID, _ := args[0].(string)
		rows := d.syncRowsByTpl[tplID]
		items := make([]any, len(rows))
		for i, r := range rows {
			items[i] = r
		}
		d.mu.Unlock()
		return &grpRows{items: items}, nil
	case strings.Contains(sql, "ListGroupManagedServerIDsOnNode"):
		nid, _ := args[0].(string)
		ids := d.groupServerIDsOnNode[nid]
		items := make([]any, len(ids))
		for i, id := range ids {
			items[i] = id
		}
		d.mu.Unlock()
		return &grpRows{items: items}, nil
	default:
		d.mu.Unlock()
		return &grpRows{}, nil
	}
}

func (d *orchStubDB) QueryRow(_ context.Context, sql string, args ...any) pgx.Row {
	d.mu.Lock()
	defer d.mu.Unlock()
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
	case strings.Contains(sql, "GetServerGroupScaling"):
		g, ok := d.groups[strArg]
		if !ok {
			return roRow{scan: func(...any) error { return pgx.ErrNoRows }}
		}
		raw := append([]byte(nil), g.Scaling...)
		return roRow{scan: func(dest ...any) error { *dest[0].(*[]byte) = raw; return nil }}
	case strings.Contains(sql, "GetServerByID"):
		d.getServerByIDCount++
		s, ok := d.serversByID[strArg]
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
	case strings.Contains(sql, "IsNodeRecentlyActive"):
		return roRow{scan: func(dest ...any) error { *dest[0].(*bool) = false; return nil }}
	case strings.Contains(sql, "SumServerResourcesForNode"):
		return roRow{scan: func(dest ...any) error { return scanGroupStruct(db.SumServerResourcesForNodeRow{}, dest) }}
	default:
		return roRow{scan: func(...any) error { return pgx.ErrNoRows }}
	}
}

func TestAutoScalerLostWakeupNotDropped(t *testing.T) {
	applog.InitTest()
	stub := &orchStubDB{
		groups:       map[string]db.GetServerGroupByIDRow{},
		scalerGroups: []db.ListServerGroupsForScalerRow{{ID: "g1", Name: "G1", Status: db.GroupStatusPAUSED}},
	}
	q := db.New(stub)
	mgr := nodes.NewManager(sessionregistry.New(), q, nil, 0)
	svc := NewService(q, mgr, nil, nil, nil, nil, nil, nil, events.NopPublisher{}, nil)
	scaler := svc.Scaler()
	scaler.lastEvaluatedAt = map[string]time.Time{"g1": time.Now()}
	scaler.groupsInProgress = map[string]struct{}{}
	scaler.pendingRetryAfterInProgress = map[string]struct{}{}

	stub.onListScalerGroupsHook = func(pass int) {
		if pass == 1 {
			// Mid-pass node connect arrives while evaluateAllGroups is running.
			scaler.TriggerOnNodeConnect()
		}
	}

	scaler.evaluateAllGroups(context.Background())

	stub.mu.Lock()
	passes := stub.listScalerGroupsCount
	stub.mu.Unlock()
	if passes != 2 {
		t.Fatalf("expected 2 scaler passes (initial + wakeup rerun), got %d", passes)
	}
}

func TestPersistScaleEventPreservesConcurrentConfigAndDrain(t *testing.T) {
	applog.InitTest()
	stub := &orchStubDB{
		groups: map[string]db.GetServerGroupByIDRow{
			"g1": {
				ID:      "g1",
				Name:    "Lobbies",
				Status:  db.GroupStatusPAUSED,
				Scaling: []byte(`{"enabled":false,"minInstances":2,"maxInstances":8,"capacityDrain":{"startedAt":"2026-01-01T00:00:00Z","kickMessage":"Draining"}}`),
			},
		},
	}
	q := db.New(stub)
	mgr := nodes.NewManager(sessionregistry.New(), q, nil, 0)
	svc := NewService(q, mgr, nil, nil, nil, nil, nil, nil, events.NopPublisher{}, nil)
	scaler := svc.Scaler()

	// Scaler holds a STALE snapshot parsed before operator updated maxInstances=8 and started capacityDrain.
	stale := ScalingConfig{Enabled: true, MinInstances: 1, MaxInstances: 3}
	scaler.persistScaleEvent(context.Background(), "g1", stale, GroupScaleEvent{
		At:      "2026-01-01T00:01:00Z",
		Action:  "hold",
		Message: "Within thresholds",
	})

	var after ScalingConfig
	if err := json.Unmarshal(stub.groups["g1"].Scaling, &after); err != nil {
		t.Fatalf("unmarshal updated scaling: %v", err)
	}
	if after.MaxInstances != 8 || after.Enabled {
		t.Fatalf("stale snapshot clobbered concurrent operator config: %+v", after)
	}
	if after.CapacityDrain == nil || after.CapacityDrain.StartedAt != "2026-01-01T00:00:00Z" {
		t.Fatalf("stale snapshot clobbered capacityDrain: %+v", after.CapacityDrain)
	}
	if after.LastScaleEvent == nil || after.LastScaleEvent.Action != "hold" {
		t.Fatalf("expected lastScaleEvent updated, got %+v", after.LastScaleEvent)
	}
}

func TestScaleDownAndDrainRevertStoppingOnRPCFailure(t *testing.T) {
	applog.InitTest()
	stub := &orchStubDB{
		groups: map[string]db.GetServerGroupByIDRow{
			"g1": {
				ID:      "g1",
				Name:    "Lobbies",
				Status:  db.GroupStatusPAUSED,
				Scaling: []byte(`{"enabled":false,"capacityDrain":{"startedAt":"2026-01-01T00:00:00Z"}}`),
			},
		},
		serversByID: map[string]db.Server{
			"s1": {ID: "s1", NodeID: "n1", Status: db.ServerStatusRUNNING},
		},
	}
	q := db.New(stub)
	reg := sessionregistry.New()
	// Daemon rejects StopServer with Success=false.
	errMsg := "stop refused"
	reg.Register("n1", func(ev *servicespb.ControlEvent) error {
		go reg.HandleDaemonEvent("n1", &servicespb.DaemonEvent{
			Event: &servicespb.DaemonEvent_ControlResponse{
				ControlResponse: &servicespb.ControlResponse{
					CorrelationId: ev.GetCorrelationId(),
					Success:       false,
					Error:         &errMsg,
				},
			},
		})
		return nil
	}, func() {})
	mgr := nodes.NewManager(reg, q, nil, 0)
	mgr.RegisterNode("n1")
	snap := &heartbeats.Snapshot{NodeID: "n1", Timestamp: time.Now(), RunningServers: []string{"s1"}}
	mgr.UpdateHeartbeat("n1", snap)
	mgr.UpdateHeartbeat("n1", snap)

	svc := NewService(q, mgr, nil, nil, nil, nil, nil, nil, events.NopPublisher{}, nil)
	scaler := svc.Scaler()
	rt := servers.BuildRuntimeMap(mgr)
	grp := db.ListServerGroupsForScalerRow{ID: "g1", Name: "Lobbies", Status: db.GroupStatusACTIVE}
	rows := []db.ListGroupServersForScalerRow{
		{ID: "s1", NodeID: "n1", Status: db.ServerStatusRUNNING, CurrentPlayers: 0, ManagementType: db.ServerManagementTypeGROUP},
	}

	scaler.scaleDownGroup(context.Background(), grp, ScalingConfig{Enabled: true, MinInstances: 0, MaxInstances: 2}, rows, rt, 1, 0, 0)
	if stub.serversByID["s1"].Status != db.ServerStatusRUNNING {
		t.Fatalf("expected scaleDownGroup to revert status to RUNNING on RPC failure, got %s", stub.serversByID["s1"].Status)
	}

	stub.statusUpdates = nil
	scaler.handleCapacityDrain(context.Background(), grp, CapacityDrainState{StartedAt: "2026-01-01T00:00:00Z"}, rows, nil, rt)
	if stub.serversByID["s1"].Status != db.ServerStatusRUNNING {
		t.Fatalf("expected handleCapacityDrain to revert status to RUNNING on RPC failure, got %s", stub.serversByID["s1"].Status)
	}
}

func TestStuckTransitionalMembersRecoveredByGuard(t *testing.T) {
	applog.InitTest()
	now := time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)
	stub := &orchStubDB{
		groups: map[string]db.GetServerGroupByIDRow{},
		serversByID: map[string]db.Server{
			"s-start":    {ID: "s-start", NodeID: "n1", Status: db.ServerStatusSTARTING},
			"s-live":     {ID: "s-live", NodeID: "n1", Status: db.ServerStatusSTARTING},
			"s-stop":     {ID: "s-stop", NodeID: "n1", Status: db.ServerStatusSTOPPING},
			"s-stop-occ": {ID: "s-stop-occ", NodeID: "n1", Status: db.ServerStatusSTOPPING},
			"s-prov":     {ID: "s-prov", NodeID: "n1", Status: db.ServerStatusPROVISIONING},
		},
	}
	q := db.New(stub)
	reg := sessionregistry.New()
	reg.Register("n1", func(*servicespb.ControlEvent) error { return nil }, func() {})
	mgr := nodes.NewManager(reg, q, nil, 0)
	mgr.RegisterNode("n1")
	snap := &heartbeats.Snapshot{NodeID: "n1", Timestamp: now, RunningServers: []string{"s-live", "s-stop", "s-stop-occ"}}
	mgr.UpdateHeartbeat("n1", snap)
	mgr.UpdateHeartbeat("n1", snap)

	svc := NewService(q, mgr, nil, nil, nil, nil, nil, nil, events.NopPublisher{}, nil)
	scaler := svc.Scaler()
	scaler.nowFn = func() time.Time { return now }
	rt := servers.BuildRuntimeMap(mgr)

	members := []db.ListGroupServersForScalerRow{
		{ID: "s-start", NodeID: "n1", Status: db.ServerStatusSTARTING, ManagementType: db.ServerManagementTypeGROUP},
		{ID: "s-live", NodeID: "n1", Status: db.ServerStatusSTARTING, ManagementType: db.ServerManagementTypeGROUP},
		{ID: "s-stop", NodeID: "n1", Status: db.ServerStatusSTOPPING, CurrentPlayers: 0, ManagementType: db.ServerManagementTypeGROUP},
		{ID: "s-stop-occ", NodeID: "n1", Status: db.ServerStatusSTOPPING, CurrentPlayers: 4, ManagementType: db.ServerManagementTypeGROUP},
		{ID: "s-prov", NodeID: "n1", Status: db.ServerStatusPROVISIONING, ManagementType: db.ServerManagementTypeGROUP},
	}

	// Pass 1 at t=0: records first observation, no transitions yet.
	scaler.recoverStuckTransitionalMembers(context.Background(), "g1", members, rt, now)
	if len(stub.statusUpdates) != 0 {
		t.Fatalf("expected no recovery at t=0, got %+v", stub.statusUpdates)
	}

	// Pass 2 at t+3m: s-stop (>2m, unoccupied) recovers to ERROR; occupied s-stop-occ & s-start (<5m) untouched.
	t3 := now.Add(3 * time.Minute)
	scaler.recoverStuckTransitionalMembers(context.Background(), "g1", members, rt, t3)
	if members[2].Status != db.ServerStatusERROR {
		t.Fatalf("expected stuck STOPPING server recovered to ERROR, got %s", members[2].Status)
	}
	if members[3].Status != db.ServerStatusSTOPPING {
		t.Fatalf("occupied STOPPING server must NOT be force-failed, got %s", members[3].Status)
	}
	if members[0].Status != db.ServerStatusSTARTING || members[4].Status != db.ServerStatusPROVISIONING {
		t.Fatalf("STARTING/PROVISIONING should not trip before 5m: %s / %s", members[0].Status, members[4].Status)
	}

	// Pass 3 at t+6m: stuck STARTING & PROVISIONING recover to ERROR; live-running s-live stays untouched.
	t6 := now.Add(6 * time.Minute)
	scaler.recoverStuckTransitionalMembers(context.Background(), "g1", members, rt, t6)
	if members[0].Status != db.ServerStatusERROR || members[4].Status != db.ServerStatusERROR {
		t.Fatalf("expected stuck STARTING & PROVISIONING recovered to ERROR, got %s / %s", members[0].Status, members[4].Status)
	}
	if members[1].Status != db.ServerStatusSTARTING {
		t.Fatalf("live-running server should NOT be marked ERROR, got %s", members[1].Status)
	}

	// Pass 4: live-stopped STOPPING server recovers to STOPPED, and stuck RESTARTING recovers to ERROR.
	extra := []db.ListGroupServersForScalerRow{
		{ID: "s-stop-dead", NodeID: "n1", Status: db.ServerStatusSTOPPING, CurrentPlayers: 0, ManagementType: db.ServerManagementTypeGROUP},
		{ID: "s-restart", NodeID: "n1", Status: db.ServerStatusRESTARTING, ManagementType: db.ServerManagementTypeGROUP},
		{ID: "s-run-ok", NodeID: "n1", Status: db.ServerStatusRUNNING, ManagementType: db.ServerManagementTypeGROUP},
	}
	scaler.recoverStuckTransitionalMembers(context.Background(), "g1", extra, rt, now)
	scaler.recoverStuckTransitionalMembers(context.Background(), "g1", extra, rt, now.Add(6*time.Minute))
	if extra[0].Status != db.ServerStatusSTOPPED {
		t.Fatalf("expected live-stopped STOPPING server recovered to STOPPED, got %s", extra[0].Status)
	}
	if extra[1].Status != db.ServerStatusERROR {
		t.Fatalf("expected stuck RESTARTING server recovered to ERROR, got %s", extra[1].Status)
	}
}

func TestNodeLifecycleSkipsConnectedNodeAndChecksTimerIdentity(t *testing.T) {
	applog.InitTest()
	stub := &orchStubDB{
		groupServerIDsOnNode: map[string][]string{
			"n-online":  {"srv-online"},
			"n-offline": {"srv-offline"},
		},
		serversByID: map[string]db.Server{
			"srv-online":  {ID: "srv-online", NodeID: "n-online", ManagementType: db.ServerManagementTypeGROUP},
			"srv-offline": {ID: "srv-offline", NodeID: "n-offline", ManagementType: db.ServerManagementTypeGROUP},
		},
	}
	q := db.New(stub)
	st := &store.Store{Queries: q}
	reg := sessionregistry.New()
	reg.Register("n-online", func(*servicespb.ControlEvent) error { return nil }, func() {})
	mgr := nodes.NewManager(reg, q, nil, 0)
	srvSvc := servers.NewService(st, mgr, nil, nil, nil, events.NopPublisher{})
	svc := NewService(q, mgr, srvSvc, nil, nil, nil, nil, nil, events.NopPublisher{}, nil)

	// Connected node must NEVER be purged.
	res, err := svc.PurgeEphemeralGroupServersOnNode(context.Background(), "n-online")
	if err != nil || res.Purged != 0 {
		t.Fatalf("expected connected node purge skipped, got %+v err=%v", res, err)
	}
	if _, stillThere := stub.serversByID["srv-online"]; !stillThere {
		t.Fatal("server on connected node was deleted")
	}

	// Disconnected node IS purged when timer fires after short grace.
	nl := NewNodeLifecycle(svc)
	nl.purgeGrace = 15 * time.Millisecond
	nl.ScheduleEphemeralPurge("n-offline")
	// Re-arm immediately to verify timer identity check replaces cleanly.
	nl.ScheduleEphemeralPurge("n-offline")

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		stub.mu.Lock()
		_, exists := stub.serversByID["srv-offline"]
		stub.mu.Unlock()
		if !exists && !nl.HasPendingPurge("n-offline") {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("timed out waiting for offline node ephemeral purge timer")
}

func TestBeginFullRolloutRollsBackStateOnEnqueueFailure(t *testing.T) {
	applog.InitTest()
	initialDeploy := []byte(`{"templateId":"tpl-1","revision":1}`)
	stub := &orchStubDB{
		groups: map[string]db.GetServerGroupByIDRow{
			"g1": {
				ID:             "g1",
				Name:           "Lobbies",
				Status:         db.GroupStatusACTIVE,
				TemplateID:     "tpl-1",
				TemplateDeploy: initialDeploy,
			},
		},
	}
	// Fake pgxpool that errors on INSERT into jobs/river_job so jobs.Enqueue fails!
	pool := startW3GrpFakePgPool(t, func(sql string) w3GrpPgResult {
		return w3GrpPgResult{errMsg: "river unavailable"}
	})
	q := db.New(stub)
	st := &store.Store{Pool: pool, Queries: q}
	rc, err := jobs.NewClient(pool, jobs.RegisterWorkers(jobs.WorkerDeps{Log: slog.Default()}), nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	disp := jobs.NewDispatcher(st, rc)
	mgr := nodes.NewManager(sessionregistry.New(), q, nil, 0)
	svc := NewService(q, mgr, nil, nil, nil, nil, nil, nil, events.NopPublisher{}, disp)

	if _, svcErr := svc.beginFullRollout(context.Background(), "g1", db.GroupStatusACTIVE, initialDeploy, "tpl-1", 2, "u1"); svcErr == nil || svcErr.Code != "JOB_CREATE_FAILED" {
		t.Fatalf("expected JOB_CREATE_FAILED, got %+v", svcErr)
	}

	g := stub.groups["g1"]
	if g.Status != db.GroupStatusACTIVE {
		t.Fatalf("expected status rolled back to ACTIVE, got %s", g.Status)
	}
	if d := ParseTemplateDeploy(g.TemplateDeploy); d.Rollout != nil {
		t.Fatalf("expected rollout rolled back to nil, got %+v", d.Rollout)
	}
}

func TestFindAllEliminatesNPlusFourQueryStorm(t *testing.T) {
	applog.InitTest()
	now := time.Now().UTC()
	chk := "sha-xyz"
	rev := int32(2)
	fc := int32(5)
	stub := &orchStubDB{
		listGroups: []db.ListServerGroupsRow{
			{ID: "g1", Name: "G1", Type: db.ServerTypeGAME, TemplateID: "tpl-1", TemplateRevision: &rev, TemplateFileCount: &fc, TemplateChecksum: &chk, Scaling: []byte(`{}`), ServerConfig: []byte(`{}`), Status: db.GroupStatusACTIVE, CreatedAt: now, UpdatedAt: now},
			{ID: "g2", Name: "G2", Type: db.ServerTypeGAME, TemplateID: "tpl-1", TemplateRevision: &rev, TemplateFileCount: &fc, TemplateChecksum: &chk, Scaling: []byte(`{}`), ServerConfig: []byte(`{}`), Status: db.GroupStatusACTIVE, CreatedAt: now, UpdatedAt: now},
			{ID: "g3", Name: "G3", Type: db.ServerTypeGAME, TemplateID: "tpl-1", TemplateRevision: &rev, TemplateFileCount: &fc, TemplateChecksum: &chk, Scaling: []byte(`{}`), ServerConfig: []byte(`{}`), Status: db.GroupStatusACTIVE, CreatedAt: now, UpdatedAt: now},
		},
		scalerSrvsByGroup: map[string][]db.ListGroupServersForScalerRow{
			"g1": {
				{ID: "s1", NodeID: "n1", Status: db.ServerStatusRUNNING, ManagementType: db.ServerManagementTypeGROUP},
				{ID: "s2", NodeID: "n2", Status: db.ServerStatusRUNNING, ManagementType: db.ServerManagementTypeGROUP},
			},
			"g2": {
				{ID: "s3", NodeID: "n1", Status: db.ServerStatusRUNNING, ManagementType: db.ServerManagementTypeGROUP},
			},
			"g3": {
				{ID: "s4", NodeID: "n2", Status: db.ServerStatusRUNNING, ManagementType: db.ServerManagementTypeGROUP},
			},
		},
		nodesBasic: []db.ListNodesBasicRow{
			{ID: "n1", Name: "Node 1"},
			{ID: "n2", Name: "Node 2"},
		},
		syncRowsByTpl: map[string][]db.ListTemplateNodeSyncRowsRow{
			"tpl-1": {
				{NodeID: "n1", Status: db.TemplateSyncStateSYNCED, Checksum: &chk},
				{NodeID: "n2", Status: db.TemplateSyncStateSYNCED, Checksum: &chk},
			},
		},
	}
	q := db.New(stub)
	mgr := nodes.NewManager(sessionregistry.New(), q, nil, 0)
	svc := NewService(q, mgr, nil, nil, nil, nil, nil, nil, events.NopPublisher{}, nil)

	list, svcErr := svc.FindAll(context.Background(), "")
	if svcErr != nil || len(list) != 3 {
		t.Fatalf("FindAll failed: len=%d err=%+v", len(list), svcErr)
	}
	for _, g := range list {
		if g.TemplateSync == nil || !g.TemplateSync.Ready {
			t.Fatalf("expected group %s templateSync ready, got %+v", g.ID, g.TemplateSync)
		}
	}
	if len(list[0].TemplateSync.Nodes) != 2 || len(list[1].TemplateSync.Nodes) != 1 || list[1].TemplateSync.Nodes[0].NodeID != "n1" {
		t.Fatalf("groups got the members of another group: %+v / %+v", list[0].TemplateSync, list[1].TemplateSync)
	}
	if stub.listMembersCount != 1 {
		t.Fatalf("expected 1 query for the members of all groups, got %d", stub.listMembersCount)
	}
	if stub.getServerByIDCount != 0 {
		t.Fatalf("expected 0 GetServerByID N+1 queries, got %d", stub.getServerByIDCount)
	}
	if stub.listNodesBasicCount != 1 {
		t.Fatalf("expected 1 cached ListNodesBasic query across 3 groups, got %d", stub.listNodesBasicCount)
	}
	if stub.listSyncRowsCount != 1 {
		t.Fatalf("expected 1 query for the sync state of all templates, got %d", stub.listSyncRowsCount)
	}
}
