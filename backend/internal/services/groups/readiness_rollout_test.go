package groups

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	applog "github.com/Aelion-Solutions/aelion-cloud/backend/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/events"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/sessionregistry"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/aero"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/nodes"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/servers"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/servers/livestatus"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
	servicespb "github.com/Aelion-Solutions/aelion-cloud/gen/go/aelion/cloud/v2/services"
)

func TestGradualRolloutSurge_ReadinessGateEnforcement(t *testing.T) {
	applog.InitTest()
	now := time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)
	rev1 := int32(1)
	rev2 := int32(2)
	tplID := "tpl-1"
	groupID := "g-lobby"
	ownerID := "u1"

	gatedServerConfig := []byte(`{"memory":1024,"readinessGate":{"enabled":true,"requiredPlugins":["PluginA"],"timeoutSeconds":30,"actionOnFailure":"shutdown"}}`)
	initialDeploy := []byte(`{"templateId":"tpl-1","revision":1,"rollout":{"mode":"gradual","targetTemplateId":"tpl-1","targetRevision":2,"surgeServerId":"srv-surge"}}`)

	stub := &rolloutStubDB{
		groups: map[string]db.GetServerGroupByIDRow{
			groupID: {
				ID:             groupID,
				Name:           "lobby",
				Type:           db.ServerTypeLOBBY,
				Status:         db.GroupStatusSCALING,
				TemplateID:     tplID,
				TemplateDeploy: initialDeploy,
				Scaling:        []byte(`{"enabled":true,"minInstances":1,"maxInstances":3}`),
				ServerConfig:   gatedServerConfig,
			},
		},
		servers: map[string]db.Server{
			"srv-old":   {ID: "srv-old", Name: "lobby-1", NodeID: "n1", Status: db.ServerStatusRUNNING, ManagementType: db.ServerManagementTypeGROUP},
			"srv-surge": {ID: "srv-surge", Name: "lobby-2-rollout", NodeID: "n1", Status: db.ServerStatusRUNNING, ManagementType: db.ServerManagementTypeGROUP},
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
	srvSvc := servers.NewService(st, mgr, nil, nil, nil, events.NopPublisher{})
	svc := NewService(q, mgr, srvSvc, nil, nil, nil, nil, nil, events.NopPublisher{}, nil)

	readinessByServer := map[string]aero.ReadinessSnapshot{}
	svc.readinessLookup = func(_ context.Context, serverID string) (aero.ReadinessSnapshot, bool) {
		snap, ok := readinessByServer[serverID]
		return snap, ok
	}

	scaler := svc.Scaler()
	scaler.nowFn = func() time.Time { return now }
	scaler.consecutiveCreateFailures = map[string]int{}
	scaler.lastEvacuateAt = map[string]time.Time{}

	groupRow := db.ListServerGroupsForScalerRow{
		ID:             groupID,
		Name:           "lobby",
		Type:           db.ServerTypeLOBBY,
		Status:         db.GroupStatusSCALING,
		TemplateID:     tplID,
		TemplateDeploy: initialDeploy,
		Scaling:        []byte(`{"enabled":true,"minInstances":1,"maxInstances":3}`),
		ServerConfig:   gatedServerConfig,
		OwnerID:        &ownerID,
	}
	scaling := parseScalingJSON(groupRow.Scaling)
	rollout := GroupTemplateRolloutActive{
		Mode:             "gradual",
		TargetTemplateID: tplID,
		TargetRevision:   2,
		SurgeServerID:    "srv-surge",
	}
	stale := []db.ListGroupServersForScalerRow{
		{ID: "srv-old", Name: "lobby-1", NodeID: "n1", Status: db.ServerStatusRUNNING, TemplateID: &tplID, TemplateRevision: &rev1, ManagementType: db.ServerManagementTypeGROUP},
	}
	fresh := []db.ListGroupServersForScalerRow{
		{ID: "srv-surge", Name: "lobby-2-rollout", NodeID: "n1", Status: db.ServerStatusRUNNING, TemplateID: &tplID, TemplateRevision: &rev2, ManagementType: db.ServerManagementTypeGROUP},
	}
	rt := livestatus.RuntimeMap{
		"n1": {NodeConnected: true, HeartbeatCount: 5, RunningServerIDs: []string{"srv-old", "srv-surge"}},
	}

	ctx := context.Background()

	// 1. Surge is RUNNING but no readiness status reported yet -> must WAIT and NOT drain srv-old.
	if handled := scaler.checkGradualRolloutSurge(ctx, groupRow, scaling, rollout, stale, fresh, rt); !handled {
		t.Fatal("expected handled=true while waiting for initial readiness")
	}
	if d := ParseTemplateDeploy(stub.groups[groupID].TemplateDeploy); d.Rollout.DrainingServerID != "" {
		t.Fatalf("must NOT drain stale server before READY, got DrainingServerID=%q", d.Rollout.DrainingServerID)
	}

	// 2. Surge reports PENDING -> still waits, healthy srv-old remains untouched.
	readinessByServer["srv-surge"] = aero.ReadinessSnapshot{State: servers.ReadinessStatePending, Reason: "loading PluginA"}
	if handled := scaler.checkGradualRolloutSurge(ctx, groupRow, scaling, rollout, stale, fresh, rt); !handled {
		t.Fatal("expected handled=true while PENDING")
	}
	if d := ParseTemplateDeploy(stub.groups[groupID].TemplateDeploy); d.Rollout.DrainingServerID != "" {
		t.Fatalf("must NOT drain stale server while PENDING, got DrainingServerID=%q", d.Rollout.DrainingServerID)
	}

	// 3. Surge reports FAILED -> immediately deletes surge server, increments ConsecutiveSurgeFailures, protects srv-old!
	readinessByServer["srv-surge"] = aero.ReadinessSnapshot{State: servers.ReadinessStateFailed, Reason: "missing required plugin: PluginA"}
	if handled := scaler.checkGradualRolloutSurge(ctx, groupRow, scaling, rollout, stale, fresh, rt); !handled {
		t.Fatal("expected handled=true on FAILED")
	}
	if _, stillExists := stub.servers["srv-surge"]; stillExists {
		t.Fatal("expected failed surge server to be deleted immediately")
	}
	if _, oldExists := stub.servers["srv-old"]; !oldExists {
		t.Fatal("healthy stale server must remain protected on surge failure")
	}
	afterFail := ParseTemplateDeploy(stub.groups[groupID].TemplateDeploy)
	if afterFail.Rollout == nil || afterFail.Rollout.SurgeServerID != "" || afterFail.Rollout.ConsecutiveSurgeFailures != 1 {
		t.Fatalf("unexpected rollout state after readiness failure: %+v", afterFail.Rollout)
	}
	if afterFail.Rollout.DrainingServerID != "" {
		t.Fatalf("stale server must NOT be drained after readiness failure: %+v", afterFail.Rollout)
	}
	var scAfterFail ScalingConfig
	_ = json.Unmarshal(stub.lastScaling, &scAfterFail)
	if scAfterFail.LastScaleEvent == nil || !strings.Contains(scAfterFail.LastScaleEvent.Message, "missing required plugin: PluginA") {
		t.Fatalf("expected readiness failure reason in scale event, got %+v", scAfterFail.LastScaleEvent)
	}

	// 4. Surge exceeds readiness timeout -> fails surge cleanly without draining stale servers.
	stub.servers["srv-surge-to"] = db.Server{ID: "srv-surge-to", Name: "lobby-to", NodeID: "n1", Status: db.ServerStatusRUNNING, ManagementType: db.ServerManagementTypeGROUP}
	readinessByServer["srv-surge-to"] = aero.ReadinessSnapshot{State: servers.ReadinessStatePending}
	freshTimeout := []db.ListGroupServersForScalerRow{
		{ID: "srv-surge-to", Name: "lobby-to", NodeID: "n1", Status: db.ServerStatusRUNNING, TemplateID: &tplID, TemplateRevision: &rev2, ManagementType: db.ServerManagementTypeGROUP},
	}
	rtTimeout := livestatus.RuntimeMap{
		"n1": {NodeConnected: true, HeartbeatCount: 5, RunningServerIDs: []string{"srv-old", "srv-surge-to"}},
	}
	rolloutTO := GroupTemplateRolloutActive{Mode: "gradual", TargetTemplateID: tplID, TargetRevision: 2, SurgeServerID: "srv-surge-to", ConsecutiveSurgeFailures: 1}
	scaler.checkGradualRolloutSurge(ctx, groupRow, scaling, rolloutTO, stale, freshTimeout, rtTimeout)
	if _, exists := stub.servers["srv-surge-to"]; !exists {
		t.Fatal("surge server should not time out on first observation")
	}
	now = now.Add(65 * time.Second) // > 30s gate timeout + 30s grace
	scaler.checkGradualRolloutSurge(ctx, groupRow, scaling, rolloutTO, stale, freshTimeout, rtTimeout)
	if _, exists := stub.servers["srv-surge-to"]; exists {
		t.Fatal("expected timed-out surge server to be deleted")
	}
	afterTO := ParseTemplateDeploy(stub.groups[groupID].TemplateDeploy)
	if afterTO.Rollout.ConsecutiveSurgeFailures != 2 {
		t.Fatalf("expected ConsecutiveSurgeFailures=2 after timeout, got %d", afterTO.Rollout.ConsecutiveSurgeFailures)
	}

	// 5. Surge reports READY -> resets failures and starts draining srv-old!
	stub.servers["srv-surge-ok"] = db.Server{ID: "srv-surge-ok", Name: "lobby-ok", NodeID: "n1", Status: db.ServerStatusRUNNING, ManagementType: db.ServerManagementTypeGROUP}
	readinessByServer["srv-surge-ok"] = aero.ReadinessSnapshot{State: servers.ReadinessStateReady}
	freshOK := []db.ListGroupServersForScalerRow{
		{ID: "srv-surge-ok", Name: "lobby-ok", NodeID: "n1", Status: db.ServerStatusRUNNING, TemplateID: &tplID, TemplateRevision: &rev2, ManagementType: db.ServerManagementTypeGROUP},
	}
	rtOK := livestatus.RuntimeMap{
		"n1": {NodeConnected: true, HeartbeatCount: 5, RunningServerIDs: []string{"srv-old", "srv-surge-ok"}},
	}
	rolloutOK := GroupTemplateRolloutActive{Mode: "gradual", TargetTemplateID: tplID, TargetRevision: 2, SurgeServerID: "srv-surge-ok", ConsecutiveSurgeFailures: 2}
	scaler.checkGradualRolloutSurge(ctx, groupRow, scaling, rolloutOK, stale, freshOK, rtOK)
	afterReady := ParseTemplateDeploy(stub.groups[groupID].TemplateDeploy)
	if afterReady.Rollout.DrainingServerID != "srv-old" {
		t.Fatalf("expected READY surge to begin draining srv-old, got %+v", afterReady.Rollout)
	}
	if afterReady.Rollout.ConsecutiveSurgeFailures != 0 {
		t.Fatalf("expected ConsecutiveSurgeFailures reset to 0 on READY, got %d", afterReady.Rollout.ConsecutiveSurgeFailures)
	}

	// 6. filterHealthyWithReadiness excludes servers reporting FAILED readiness.
	readinessByServer["srv-bad"] = aero.ReadinessSnapshot{State: servers.ReadinessStateFailed}
	readinessByServer["srv-good"] = aero.ReadinessSnapshot{State: servers.ReadinessStateReady}
	rtMix := livestatus.RuntimeMap{
		"n1": {NodeConnected: true, HeartbeatCount: 5, RunningServerIDs: []string{"srv-bad", "srv-good"}},
	}
	mixed := []db.ListGroupServersForScalerRow{
		{ID: "srv-bad", NodeID: "n1", Status: db.ServerStatusRUNNING, ManagementType: db.ServerManagementTypeGROUP},
		{ID: "srv-good", NodeID: "n1", Status: db.ServerStatusRUNNING, ManagementType: db.ServerManagementTypeGROUP},
	}
	healthy := scaler.filterHealthyWithReadiness(ctx, mixed, rtMix)
	if len(healthy) != 1 || healthy[0].ID != "srv-good" {
		t.Fatalf("expected only srv-good healthy, got %+v", healthy)
	}
}

func TestGroupCRUD_ValidatesReadinessGate(t *testing.T) {
	applog.InitTest()
	stub := &rolloutStubDB{
		groups: map[string]db.GetServerGroupByIDRow{
			"g1": {ID: "g1", Name: "lobby", TemplateID: "tpl-1", Status: db.GroupStatusACTIVE},
		},
		templates: map[string]db.Template{
			"tpl-1": {ID: "tpl-1", Name: "LobbyTpl", Revision: 1},
		},
	}
	q := db.New(stub)
	mgr := nodes.NewManager(sessionregistry.New(), q, nil, 0)
	svc := NewService(q, mgr, nil, nil, nil, nil, nil, nil, events.NopPublisher{}, nil)

	_, err := svc.Create(context.Background(), CreateInput{
		Name:       "bad-lobby",
		Type:       "lobby",
		TemplateID: "tpl-1",
		ServerConfig: ServerConfig{
			"readinessGate": map[string]any{
				"enabled":         true,
				"actionOnFailure": "explode",
			},
		},
	})
	if err == nil || err.Code != "VALIDATION_ERROR" {
		t.Fatalf("expected VALIDATION_ERROR on Create with invalid readinessGate, got %+v", err)
	}

	_, err = svc.Update(context.Background(), "g1", UpdateInput{
		ServerConfig: ServerConfig{
			"readinessGate": map[string]any{
				"enabled":        true,
				"timeoutSeconds": float64(2),
			},
		},
	})
	if err == nil || err.Code != "VALIDATION_ERROR" {
		t.Fatalf("expected VALIDATION_ERROR on Update with invalid readinessGate, got %+v", err)
	}
}
