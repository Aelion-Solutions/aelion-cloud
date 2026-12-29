package groups

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/config"
	applog "github.com/Aelion-Solutions/aelion-cloud/backend/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/events"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/heartbeats"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/sessionregistry"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/ha"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/nodes"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/servers"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/settings"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
	servicespb "github.com/Aelion-Solutions/aelion-cloud/gen/go/aelion/cloud/v2/services"
)

const (
	graceScaling = `{"enabled":true,"minInstances":1,"maxInstances":3,"scaleUpThreshold":80,"scaleDownThreshold":20,"cooldownPeriod":60,"evaluationPeriod":1,"scaleDownIncrement":1}`
	graceDrain   = `{"enabled":false,"capacityDrain":{"startedAt":"2026-01-01T00:00:00Z"}}`
)

type graceFixture struct {
	stub   *r1r2StubDB
	reg    sessionregistry.Registry
	mgr    *nodes.Manager
	scaler *AutoScaler
	group  db.ListServerGroupsForScalerRow
}

// newGraceFixture starts a panel where only node "n-on" is connected.
func newGraceFixture(t *testing.T, status db.GroupStatus, scaling, deploy string, members ...db.ListGroupServersForScalerRow) *graceFixture {
	t.Helper()
	applog.InitTest()
	stub := &r1r2StubDB{
		groups: map[string]db.GetServerGroupByIDRow{
			"g1": {ID: "g1", Name: "bedwars", Status: status, TemplateID: "tpl", Scaling: []byte(scaling), TemplateDeploy: []byte(deploy)},
		},
		templates:   map[string]db.Template{"tpl": {ID: "tpl", Revision: 2, DefaultRam: 1024, DefaultDisk: 1024, DefaultCores: 1}},
		serversByID: map[string]db.Server{},
	}
	for i := range members {
		members[i].ManagementType = db.ServerManagementTypeGROUP
		members[i].MaxPlayers = 20
		stub.serversByID[members[i].ID] = db.Server{
			ID: members[i].ID, NodeID: members[i].NodeID, Status: members[i].Status, ManagementType: db.ServerManagementTypeGROUP,
		}
	}
	stub.scalerSrvs = map[string][]db.ListGroupServersForScalerRow{"g1": members}

	q := db.New(stub)
	reg := sessionregistry.New()
	mgr := nodes.NewManager(reg, q, nil, 0)
	f := &graceFixture{
		stub: stub, reg: reg, mgr: mgr,
		group: db.ListServerGroupsForScalerRow{
			ID: "g1", Name: "bedwars", Type: db.ServerTypeGAME, Status: status,
			TemplateID: "tpl", Scaling: []byte(scaling), TemplateDeploy: []byte(deploy),
		},
	}
	f.connect("n-on", "s-near")
	st := &store.Store{Queries: q}
	srvSvc := servers.NewService(st, mgr, nil, nil, nil, events.NopPublisher{})
	f.scaler = NewService(q, mgr, srvSvc, nil, settings.NewService(st, &config.Config{}), nil, nil, nil, events.NopPublisher{}, nil).Scaler()
	f.scaler.lastScaleActionAt = map[string]time.Time{}
	f.scaler.lastEvacuateAt = map[string]time.Time{}
	f.scaler.lastEvaluatedAt = map[string]time.Time{}
	f.scaler.groupsInProgress = map[string]struct{}{}
	f.scaler.consecutiveCreateFailures = map[string]int{}
	f.scaler.pendingRetryAfterInProgress = map[string]struct{}{}
	return f
}

func (f *graceFixture) connect(nodeID string, running ...string) {
	f.reg.Register(nodeID, func(ev *servicespb.ControlEvent) error {
		go f.reg.HandleDaemonEvent(nodeID, &servicespb.DaemonEvent{
			Event: &servicespb.DaemonEvent_ControlResponse{
				ControlResponse: &servicespb.ControlResponse{CorrelationId: ev.GetCorrelationId(), Success: true},
			},
		})
		return nil
	}, func() {})
	f.mgr.RegisterNode(nodeID)
	snap := &heartbeats.Snapshot{NodeID: nodeID, Timestamp: time.Now(), RunningServers: running}
	f.mgr.UpdateHeartbeat(nodeID, snap)
	f.mgr.UpdateHeartbeat(nodeID, snap)
}

// evaluate runs one scaler pass and returns the last recorded scale event.
func (f *graceFixture) evaluate(t *testing.T) GroupScaleEvent {
	t.Helper()
	f.scaler.lastEvaluatedAt = map[string]time.Time{}
	f.scaler.evaluateGroup(context.Background(), f.group)
	var sc ScalingConfig
	if err := json.Unmarshal(f.stub.groups["g1"].Scaling, &sc); err != nil {
		t.Fatalf("unmarshal scaling: %v", err)
	}
	if sc.LastScaleEvent == nil {
		return GroupScaleEvent{}
	}
	return *sc.LastScaleEvent
}

func (f *graceFixture) endGrace() {
	f.mgr.StartReconnectGrace(time.Now().Add(-nodes.ReconnectGrace))
}

func (f *graceFixture) wantUntouched(t *testing.T) {
	t.Helper()
	if len(f.stub.deletedServerIDs) != 0 || len(f.stub.statusUpdates) != 0 {
		t.Fatalf("expected no server changes, got deleted=%v status=%+v", f.stub.deletedServerIDs, f.stub.statusUpdates)
	}
}

func TestScalerKeepsMemberWhileNodeReconnectsAfterPanelStart(t *testing.T) {
	f := newGraceFixture(t, db.GroupStatusACTIVE, graceScaling, "",
		db.ListGroupServersForScalerRow{ID: "s-away", NodeID: "n-away", Status: db.ServerStatusRUNNING})

	if ev := f.evaluate(t); ev.Action != "hold" {
		t.Fatalf("expected hold while node may reconnect, got %+v", ev)
	}
	for _, st := range f.stub.groupStatusHistory {
		if st != db.GroupStatusACTIVE {
			t.Fatalf("group must stay ACTIVE during the grace, got %v", f.stub.groupStatusHistory)
		}
	}
	f.wantUntouched(t)

	// Node returns with its server still running: nothing to do.
	f.connect("n-away", "s-away")
	f.endGrace()
	if ev := f.evaluate(t); ev.Action != "hold" {
		t.Fatalf("expected hold after reconnect, got %+v", ev)
	}
	f.wantUntouched(t)
}

func TestScalerReplacesMemberWhenNodeStaysAway(t *testing.T) {
	f := newGraceFixture(t, db.GroupStatusACTIVE, graceScaling, "",
		db.ListGroupServersForScalerRow{ID: "s-away", NodeID: "n-away", Status: db.ServerStatusRUNNING})
	f.endGrace()

	// No node has free resources in the stub, so the replacement attempt shows
	// up as a placement error for 0 healthy members.
	ev := f.evaluate(t)
	if ev.Action != "error" || ev.Message != "No eligible node for group member" || ev.CurrentInstances == nil || *ev.CurrentInstances != 0 {
		t.Fatalf("expected a replacement attempt after the grace, got %+v", ev)
	}
}

func TestScalerReplacesStoppedMemberOnOfflineNodeRightAway(t *testing.T) {
	f := newGraceFixture(t, db.GroupStatusACTIVE, graceScaling, "",
		db.ListGroupServersForScalerRow{ID: "s-away", NodeID: "n-away", Status: db.ServerStatusSTOPPED})

	if ev := f.evaluate(t); ev.Message != "No eligible node for group member" {
		t.Fatalf("a member known to be stopped must be replaced without waiting, got %+v", ev)
	}
}

func TestScalerKeepsLastReachableMemberWhileNodeIsAway(t *testing.T) {
	for _, awayStatus := range []db.ServerStatus{db.ServerStatusRUNNING, db.ServerStatusSTARTING} {
		t.Run(string(awayStatus), func(t *testing.T) {
			f := newGraceFixture(t, db.GroupStatusACTIVE, graceScaling, "",
				db.ListGroupServersForScalerRow{ID: "s-away", NodeID: "n-away", Status: awayStatus},
				db.ListGroupServersForScalerRow{ID: "s-near", NodeID: "n-on", Status: db.ServerStatusRUNNING})

			f.evaluate(t)
			f.wantUntouched(t)

			// Both reachable and empty: now one of them is surplus.
			f.connect("n-away", "s-away")
			if ev := f.evaluate(t); ev.Action != "scale_down" {
				t.Fatalf("expected scale_down once both members are reachable, got %+v", ev)
			}
		})
	}
}

func TestDrainAndRolloutWaitForNodeToReconnect(t *testing.T) {
	rev := int32(1)
	for name, tc := range map[string]struct {
		status          db.GroupStatus
		scaling, deploy string
	}{
		"drain": {db.GroupStatusPAUSED, graceDrain, ""},
		"rollout": {
			db.GroupStatusACTIVE, graceScaling,
			`{"templateId":"tpl","revision":1,"rollout":{"mode":"gradual","targetTemplateId":"tpl","targetRevision":2,"drainingServerId":"s-away"}}`,
		},
	} {
		t.Run(name, func(t *testing.T) {
			f := newGraceFixture(t, tc.status, tc.scaling, tc.deploy,
				db.ListGroupServersForScalerRow{ID: "s-away", NodeID: "n-away", Status: db.ServerStatusRUNNING, TemplateRevision: &rev})
			f.evaluate(t)
			f.wantUntouched(t)

			f.endGrace()
			f.evaluate(t)
			if len(f.stub.deletedServerIDs) != 1 {
				t.Fatalf("expected the lost member to be removed after the grace, got %v", f.stub.deletedServerIDs)
			}
		})
	}
}

// peerHeartbeat makes nodeID look connected to another panel.
func (f *graceFixture) peerHeartbeat(nodeID string, age time.Duration) {
	f.stub.nodeHeartbeats = map[string]time.Time{nodeID: time.Now().Add(-age)}
}

func TestScalerCountsMemberOnPeerPanel(t *testing.T) {
	f := newGraceFixture(t, db.GroupStatusACTIVE, graceScaling, "",
		db.ListGroupServersForScalerRow{ID: "s-peer", NodeID: "n-peer", Status: db.ServerStatusRUNNING})
	f.endGrace()
	f.peerHeartbeat("n-peer", 20*time.Second)

	if ev := f.evaluate(t); ev.Action != "hold" {
		t.Fatalf("expected hold for a member on a peer panel, got %+v", ev)
	}
	for _, st := range f.stub.groupStatusHistory {
		if st != db.GroupStatusACTIVE {
			t.Fatalf("group must stay ACTIVE, got %v", f.stub.groupStatusHistory)
		}
	}
	f.wantUntouched(t)

	f.stub.nodeLookupErr = errors.New("db down")
	f.stub.groupStatusHistory = nil
	f.evaluate(t)
	f.wantUntouched(t)
	if len(f.stub.groupStatusHistory) != 0 {
		t.Fatalf("an unknown node state must not change the group, got %v", f.stub.groupStatusHistory)
	}
	f.stub.nodeLookupErr = nil

	f.peerHeartbeat("n-peer", nodes.ReconnectGrace)
	if ev := f.evaluate(t); ev.Message != "No eligible node for group member" {
		t.Fatalf("expected a replacement once the peer's heartbeats stop, got %+v", ev)
	}
}

func TestScalerStopsLocalSurplusNextToPeerMember(t *testing.T) {
	f := newGraceFixture(t, db.GroupStatusACTIVE, graceScaling, "",
		db.ListGroupServersForScalerRow{ID: "s-peer", NodeID: "n-peer", Status: db.ServerStatusRUNNING},
		db.ListGroupServersForScalerRow{ID: "s-near", NodeID: "n-on", Status: db.ServerStatusRUNNING},
		db.ListGroupServersForScalerRow{ID: "s-near-2", NodeID: "n-on", Status: db.ServerStatusRUNNING})
	f.connect("n-on", "s-near", "s-near-2")
	f.endGrace()
	f.peerHeartbeat("n-peer", 20*time.Second)

	if ev := f.evaluate(t); ev.Action != "scale_down" {
		t.Fatalf("expected scale_down, got %+v", ev)
	}
	if len(f.stub.statusUpdates) != 1 || f.stub.statusUpdates[0].ID != "s-near" {
		t.Fatalf("expected one local member to stop, got %+v", f.stub.statusUpdates)
	}
}

func TestScalerKeepsLocalMinimumNextToPeerMember(t *testing.T) {
	f := newGraceFixture(t, db.GroupStatusACTIVE, graceScaling, "",
		db.ListGroupServersForScalerRow{ID: "s-peer", NodeID: "n-peer", Status: db.ServerStatusRUNNING},
		db.ListGroupServersForScalerRow{ID: "s-near", NodeID: "n-on", Status: db.ServerStatusRUNNING})
	f.endGrace()
	// The peer's node may already be dead at this heartbeat age.
	f.peerHeartbeat("n-peer", 80*time.Second)

	f.evaluate(t)
	f.wantUntouched(t)
}

func TestDrainWaitsForPlayersOnPeerPanel(t *testing.T) {
	f := newGraceFixture(t, db.GroupStatusPAUSED, graceDrain, "",
		db.ListGroupServersForScalerRow{ID: "s-peer", NodeID: "n-peer", Status: db.ServerStatusRUNNING, CurrentPlayers: 3})
	f.endGrace()
	f.peerHeartbeat("n-peer", 20*time.Second)

	f.evaluate(t)
	f.wantUntouched(t)

	f.stub.scalerSrvs["g1"][0].CurrentPlayers = 0
	f.evaluate(t)
	if len(f.stub.deletedServerIDs) != 1 {
		t.Fatalf("expected the empty member to be drained, got %v", f.stub.deletedServerIDs)
	}
}

// leaseBackend grants the lease only while free is true.
type leaseBackend struct{ free bool }

func (b *leaseBackend) SetNX(context.Context, string, string, time.Duration) (bool, error) {
	return b.free, nil
}

func (b *leaseBackend) Eval(context.Context, string, []string, ...any) (any, error) {
	return int64(1), nil
}

func TestScalerTakeoverGivesNodesTimeToReconnect(t *testing.T) {
	f := newGraceFixture(t, db.GroupStatusACTIVE, graceScaling, "")
	backend := &leaseBackend{}
	leader := ha.NewManagerWithBackend(backend)
	defer func() { _ = leader.Release(context.Background(), ha.LockAutoScaler) }()
	f.scaler.SetLeader(leader)
	f.endGrace()

	f.scaler.evaluateAllGroups(context.Background())
	if f.mgr.InReconnectGrace("n-other") {
		t.Fatal("a panel without the lease must not start a grace")
	}

	backend.free = true
	f.scaler.evaluateAllGroups(context.Background())
	if !f.mgr.InReconnectGrace("n-other") {
		t.Fatal("expected a new grace after taking over the lease")
	}

	f.endGrace()
	f.scaler.evaluateAllGroups(context.Background())
	if f.mgr.InReconnectGrace("n-other") {
		t.Fatal("keeping the lease must not renew the grace")
	}

	loseAndRetake := func() {
		backend.free = false
		_ = leader.Release(context.Background(), ha.LockAutoScaler)
		f.scaler.evaluateAllGroups(context.Background())
		backend.free = true
		f.scaler.evaluateAllGroups(context.Background())
	}
	loseAndRetake()
	if f.mgr.InReconnectGrace("n-other") {
		t.Fatal("a flapping lease must not renew the grace")
	}
	f.scaler.nowFn = func() time.Time { return time.Now().Add(takeoverGraceInterval) }
	loseAndRetake()
	if !f.mgr.InReconnectGrace("n-other") {
		t.Fatal("expected a new grace for a later takeover")
	}
}

func TestScalerPanelStartIsTheFirstGrace(t *testing.T) {
	f := newGraceFixture(t, db.GroupStatusACTIVE, graceScaling, "")
	leader := ha.NewManagerWithBackend(&leaseBackend{free: true})
	defer func() { _ = leader.Release(context.Background(), ha.LockAutoScaler) }()
	f.scaler.SetLeader(leader)
	f.endGrace()

	f.scaler.Start(context.Background(), time.Hour)
	defer f.scaler.Stop()
	f.scaler.evaluateAllGroups(context.Background())
	if f.mgr.InReconnectGrace("n-other") {
		t.Fatal("getting the lease shortly after the panel start must not open a second grace")
	}
}
