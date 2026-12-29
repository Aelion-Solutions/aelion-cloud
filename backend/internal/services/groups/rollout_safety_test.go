package groups

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/config"
	applog "github.com/Aelion-Solutions/aelion-cloud/backend/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/events"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/heartbeats"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/sessionregistry"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/aero"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/nodes"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/servers"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/settings"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
	servicespb "github.com/Aelion-Solutions/aelion-cloud/gen/go/aelion/cloud/v2/services"
)

// No test here has a node that connects later.
func init() { fullRolloutNodeWait = 0 }

func rolloutDeploy(extra string) string {
	return `{"templateId":"tpl","revision":1,"rollout":{"mode":"gradual","startedAt":"2026-01-01T00:00:00Z","targetTemplateId":"tpl","targetRevision":2` + extra + `}}`
}

func rolloutMember(id string, revision int32, status db.ServerStatus) db.ListGroupServersForScalerRow {
	tpl := "tpl"
	return db.ListGroupServersForScalerRow{ID: id, Name: id, NodeID: "n-on", Status: status, ManagementType: db.ServerManagementTypeGROUP, TemplateID: &tpl, TemplateRevision: &revision}
}

func (f *graceFixture) rollout() *GroupTemplateRolloutActive {
	return ParseTemplateDeploy(f.stub.groups["g1"].TemplateDeploy).Rollout
}

// reload gives the scaler the stored group, as the next pass would.
func (f *graceFixture) reload() {
	f.group.TemplateDeploy = f.stub.groups["g1"].TemplateDeploy
	f.group.Scaling = f.stub.groups["g1"].Scaling
	f.group.Status = f.stub.groups["g1"].Status
}

func TestGradualRolloutKeepsOldServerUntilReplacementHasStarted(t *testing.T) {
	f := newGraceFixture(t, db.GroupStatusSCALING, graceScaling, rolloutDeploy(`,"surgeServerId":"s-new"`),
		rolloutMember("s-new", 2, db.ServerStatusSTARTING), rolloutMember("s-old", 1, db.ServerStatusRUNNING))
	// Both processes exist, but the new server has not finished its start.
	f.connect("n-on", "s-new", "s-old")
	f.endGrace()

	f.evaluate(t)
	f.wantUntouched(t)
	if r := f.rollout(); r == nil || r.SurgeServerID != "s-new" || r.DrainingServerID != "" {
		t.Fatalf("expected the rollout to wait for the new server, got %+v", r)
	}

	f.stub.scalerSrvs["g1"][0].Status = db.ServerStatusRUNNING
	f.reload()
	f.evaluate(t)
	if r := f.rollout(); r == nil || r.DrainingServerID != "s-old" {
		t.Fatalf("expected the old server to be drained now, got %+v", r)
	}
	if len(f.stub.statusUpdates) != 1 || f.stub.statusUpdates[0].ID != "s-old" {
		t.Fatalf("expected only the old server to stop, got %+v", f.stub.statusUpdates)
	}
}

func TestGradualRolloutReplacesServerThatNeverFinishesStarting(t *testing.T) {
	f := newGraceFixture(t, db.GroupStatusSCALING, graceScaling, rolloutDeploy(`,"surgeServerId":"s-new"`),
		rolloutMember("s-new", 2, db.ServerStatusSTARTING), rolloutMember("s-old", 1, db.ServerStatusRUNNING))
	f.connect("n-on", "s-new", "s-old")
	f.endGrace()
	now := time.Now()
	f.scaler.nowFn = func() time.Time { return now }
	f.evaluate(t)
	f.wantUntouched(t)

	now = now.Add(surgeStartTimeout)
	f.evaluate(t)
	if len(f.stub.deletedServerIDs) != 1 || f.stub.deletedServerIDs[0] != "s-new" {
		t.Fatalf("expected only the hanging server to be removed, got %v", f.stub.deletedServerIDs)
	}
	if r := f.rollout(); r == nil || r.ConsecutiveSurgeFailures != 1 || r.SurgeServerID != "" {
		t.Fatalf("expected a counted failure, got %+v", r)
	}
}

func TestGradualRolloutStopsAfterRepeatedCrashes(t *testing.T) {
	f := newGraceFixture(t, db.GroupStatusSCALING, graceScaling, rolloutDeploy(`,"surgeServerId":"s-new-1"`),
		rolloutMember("s-old", 1, db.ServerStatusRUNNING))
	f.connect("n-on", "s-old")
	f.endGrace()

	for i := 1; i <= maxConsecutiveCreateFailures; i++ {
		id := fmt.Sprintf("s-new-%d", i)
		f.stub.scalerSrvs["g1"] = []db.ListGroupServersForScalerRow{
			rolloutMember(id, 2, db.ServerStatusCRASHED), rolloutMember("s-old", 1, db.ServerStatusRUNNING),
		}
		f.stub.serversByID[id] = db.Server{ID: id, NodeID: "n-on", ManagementType: db.ServerManagementTypeGROUP}
		g := f.stub.groups["g1"]
		g.TemplateDeploy = []byte(rolloutDeploy(fmt.Sprintf(`,"surgeServerId":%q,"consecutiveSurgeFailures":%d`, id, i-1)))
		f.stub.groups["g1"] = g
		f.reload()
		f.evaluate(t)
	}
	if got := strings.Join(f.stub.deletedServerIDs, ","); got != "s-new-1,s-new-2,s-new-3" {
		t.Fatalf("expected only the crashed servers to be removed, got %s", got)
	}
	scaling := parseScalingJSON(f.stub.groups["g1"].Scaling)
	if !scaling.HealCircuitOpen || scaling.LastScaleEvent == nil || !strings.Contains(scaling.LastScaleEvent.Message, "Rollout stopped") {
		t.Fatalf("expected the rollout to stop with a reason, got %+v", scaling)
	}

	// Nothing more happens until a person acts.
	f.stub.scalerSrvs["g1"] = []db.ListGroupServersForScalerRow{rolloutMember("s-old", 1, db.ServerStatusRUNNING)}
	f.reload()
	f.evaluate(t)
	if len(f.stub.deletedServerIDs) != 3 || len(f.stub.statusUpdates) != 0 {
		t.Fatalf("the old server must keep running, got deleted=%v status=%+v", f.stub.deletedServerIDs, f.stub.statusUpdates)
	}
}

func TestGradualRolloutKeepsDrainedServerWhenReplacementDies(t *testing.T) {
	f := newGraceFixture(t, db.GroupStatusSCALING, graceScaling,
		rolloutDeploy(`,"drainingServerId":"s-old","drainingStartedAt":"2026-01-01T00:00:00Z"`),
		rolloutMember("s-old", 1, db.ServerStatusRUNNING))
	f.connect("n-on", "s-old")
	f.endGrace()

	f.evaluate(t)
	f.wantUntouched(t)
	if r := f.rollout(); r == nil || r.DrainingServerID != "" || r.ConsecutiveSurgeFailures != 1 {
		t.Fatalf("expected the old server to be kept, got %+v", r)
	}
}

func TestScalerRespectsPauseSetDuringEvaluation(t *testing.T) {
	f := newGraceFixture(t, db.GroupStatusACTIVE, graceScaling, "")
	g := f.stub.groups["g1"]
	g.Status = db.GroupStatusPAUSED
	f.stub.groups["g1"] = g

	f.evaluate(t)
	if got := f.stub.groups["g1"].Status; got != db.GroupStatusPAUSED {
		t.Fatalf("the scaler must not end a pause, got %s", got)
	}
	if f.scaler.mayStillScale(context.Background(), "g1") {
		t.Fatal("a paused group must not get new servers")
	}
}

func TestScalerKeepsReplacementDuringNodeDrain(t *testing.T) {
	f := newGraceFixture(t, db.GroupStatusACTIVE, graceScaling, "",
		db.ListGroupServersForScalerRow{ID: "s-leaving", NodeID: "n-drain", Status: db.ServerStatusRUNNING},
		db.ListGroupServersForScalerRow{ID: "s-near", NodeID: "n-on", Status: db.ServerStatusRUNNING})
	f.connect("n-drain", "s-leaving")
	f.endGrace()
	f.stub.evacuatingNodeIDs = []string{"n-drain"}

	f.evaluate(t)
	f.wantUntouched(t)

	// Without the drain one of the two is surplus.
	f.stub.evacuatingNodeIDs = nil
	if ev := f.evaluate(t); ev.Action != "scale_down" {
		t.Fatalf("expected scale_down, got %+v", ev)
	}
}

func TestCapacityDrainReportsPlayersItCannotMove(t *testing.T) {
	f := newGraceFixture(t, db.GroupStatusPAUSED, graceDrain, "",
		db.ListGroupServersForScalerRow{ID: "s-1", Name: "one", NodeID: "n-on", Status: db.ServerStatusRUNNING, CurrentPlayers: 1},
		db.ListGroupServersForScalerRow{ID: "s-2", Name: "two", NodeID: "n-on", Status: db.ServerStatusRUNNING, CurrentPlayers: 1})
	f.connect("n-on", "s-1", "s-2")
	f.endGrace()
	q := db.New(f.stub)
	f.scaler.svc.aero = aero.NewService(q, f.mgr, settings.NewService(&store.Store{Queries: q}, &config.Config{}), nil, nil, nil)

	f.reg.Register("n-on", func(ev *servicespb.ControlEvent) error {
		go f.reg.HandleDaemonEvent("n-on", &servicespb.DaemonEvent{
			Event: &servicespb.DaemonEvent_ControlResponse{ControlResponse: &servicespb.ControlResponse{
				CorrelationId: ev.GetCorrelationId(), Success: true, PayloadJson: []byte(`{"players":[{"uuid":"p1"}]}`),
			}},
		})
		return nil
	}, func() {})

	ev := f.evaluate(t)
	if ev.Action != "warning" || !strings.Contains(ev.Message, "one: no lobby group") || !strings.Contains(ev.Message, "and 1 more") {
		t.Fatalf("expected a warning for both servers, got %+v", ev)
	}
}

func TestScalerRemovesOnlyStartsTheNodeReportsAsStuck(t *testing.T) {
	member := db.ListGroupServersForScalerRow{ID: "s-1", Name: "one", NodeID: "n-on", Status: db.ServerStatusSTARTING, ManagementType: db.ServerManagementTypeGROUP}
	for name, reported := range map[string]bool{"node without the report": false, "node says it is still starting": true} {
		t.Run(name, func(t *testing.T) {
			f := newGraceFixture(t, db.GroupStatusACTIVE, graceScaling, "", member)
			f.connect("n-on", "s-1")
			f.endGrace()
			if reported {
				f.mgr.UpdateHeartbeat("n-on", &heartbeats.Snapshot{
					NodeID: "n-on", Timestamp: time.Now(), RunningServers: []string{"s-1"}, StartingServers: []string{"s-1"},
				})
			}
			now := time.Now()
			f.scaler.nowFn = func() time.Time { return now }
			f.evaluate(t)
			f.wantUntouched(t)

			now = now.Add(stuckStartingWithProcessThreshold)
			f.evaluate(t)
			if got := len(f.stub.deletedServerIDs) > 0; got != reported {
				t.Fatalf("removed=%v, want %v", got, reported)
			}
		})
	}
}

func TestGradualRolloutStopsWhenReplacementsKeepDying(t *testing.T) {
	f := newGraceFixture(t, db.GroupStatusSCALING, graceScaling, "", rolloutMember("s-old", 1, db.ServerStatusRUNNING))
	f.connect("n-on", "s-old")
	f.endGrace()

	// Each replacement gets ready and dies while the old server is being emptied.
	for i := 1; i <= maxConsecutiveCreateFailures; i++ {
		id := fmt.Sprintf("s-new-%d", i)
		occupied := rolloutMember("s-old", 1, db.ServerStatusRUNNING)
		occupied.CurrentPlayers = 1
		f.stub.serversByID[id] = db.Server{ID: id, NodeID: "n-on", ManagementType: db.ServerManagementTypeGROUP}
		failures := 0
		if r := f.rollout(); r != nil {
			failures = r.ConsecutiveSurgeFailures
		}
		g := f.stub.groups["g1"]
		g.TemplateDeploy = []byte(rolloutDeploy(fmt.Sprintf(`,"surgeServerId":%q,"consecutiveSurgeFailures":%d`, id, failures)))
		f.stub.groups["g1"] = g
		f.stub.scalerSrvs["g1"] = []db.ListGroupServersForScalerRow{rolloutMember(id, 2, db.ServerStatusRUNNING), occupied}
		f.mgr.UpdateHeartbeat("n-on", &heartbeats.Snapshot{NodeID: "n-on", Timestamp: time.Now(), RunningServers: []string{"s-old", id}})
		f.reload()
		f.evaluate(t)
		if r := f.rollout(); r == nil || r.DrainingServerID != "s-old" {
			t.Fatalf("round %d: expected s-old to be emptied, got %+v", i, r)
		}

		f.stub.scalerSrvs["g1"] = []db.ListGroupServersForScalerRow{rolloutMember(id, 2, db.ServerStatusCRASHED), rolloutMember("s-old", 1, db.ServerStatusRUNNING)}
		f.mgr.UpdateHeartbeat("n-on", &heartbeats.Snapshot{NodeID: "n-on", Timestamp: time.Now(), RunningServers: []string{"s-old"}})
		f.reload()
		f.evaluate(t)
	}
	if got := strings.Join(f.stub.deletedServerIDs, ","); got != "s-new-1,s-new-2,s-new-3" {
		t.Fatalf("expected only the dead replacements to be removed, got %s", got)
	}
	if scaling := parseScalingJSON(f.stub.groups["g1"].Scaling); !scaling.HealCircuitOpen {
		t.Fatalf("expected the rollout to stop, got %+v", scaling)
	}
}

func TestFullRolloutContinuesOnTheNextAttempt(t *testing.T) {
	applog.InitTest()
	rev2, chk := int32(2), "sha"
	member := func(id string) db.ListGroupServerSummariesRow {
		tpl, rev := "tpl", int32(1)
		return db.ListGroupServerSummariesRow{ID: id, ManagementType: db.ServerManagementTypeGROUP, Status: db.ServerStatusRUNNING, TemplateID: &tpl, TemplateRevision: &rev}
	}
	stub := &r1r2StubDB{
		groups: map[string]db.GetServerGroupByIDRow{"g1": {
			ID: "g1", Name: "Arena", Type: db.ServerTypeGAME, Status: db.GroupStatusSCALING,
			TemplateID: "tpl", TemplateRevision: &rev2, TemplateChecksum: &chk,
			TemplateDeploy: []byte(`{"templateId":"tpl","revision":1,"rollout":{"mode":"full","startedAt":"2026-01-01T00:00:00Z","targetTemplateId":"tpl","targetRevision":2}}`),
			Scaling:        []byte(`{"enabled":false,"minInstances":2,"maxInstances":2}`),
		}},
		templates: map[string]db.Template{"tpl": {ID: "tpl", Revision: 2}},
		summaries: map[string][]db.ListGroupServerSummariesRow{"g1": {member("s1"), member("s2")}},
		serversByID: map[string]db.Server{
			"s1": {ID: "s1", NodeID: "n1", ManagementType: db.ServerManagementTypeGROUP},
			"s2": {ID: "s2", NodeID: "n1", ManagementType: db.ServerManagementTypeGROUP},
		},
		failDeleteServerID: "s2",
	}
	q := db.New(stub)
	mgr := nodes.NewManager(sessionregistry.New(), q, nil, 0)
	srvSvc := servers.NewService(&store.Store{Queries: q}, mgr, nil, nil, nil, events.NopPublisher{})
	svc := NewService(q, mgr, srvSvc, nil, settings.NewService(&store.Store{Queries: q}, &config.Config{}), nil, nil, nil, events.NopPublisher{}, nil)

	if _, svcErr := svc.ExecuteFullRollout(context.Background(), "g1"); svcErr == nil {
		t.Fatal("expected the first attempt to fail")
	}
	stub.failDeleteServerID = ""
	stub.summaries["g1"] = []db.ListGroupServerSummariesRow{member("s2")}
	res, svcErr := svc.ExecuteFullRollout(context.Background(), "g1")
	if svcErr != nil || res["deleted"] != 1 || res["cancelled"] != nil {
		t.Fatalf("expected the second attempt to finish the rollout, got %+v err=%+v", res, svcErr)
	}
	// This fixture has no free node, so the warning shows that the refill ran.
	if !strings.Contains(res["warning"].(string), "0 of") {
		t.Fatalf("expected a refill, got %+v", res)
	}
	if d := ParseTemplateDeploy(stub.groups["g1"].TemplateDeploy); d.Rollout != nil || d.Revision != 2 {
		t.Fatalf("expected version 2 to be recorded, got %+v", d)
	}
}
