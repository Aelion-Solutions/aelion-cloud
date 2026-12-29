package groups

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/heartbeats"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

const (
	manualScaling   = `{"enabled":false,"minInstances":0,"maxInstances":5}`
	fullRolloutJSON = `{"templateId":"tpl","revision":1,"rollout":{"mode":"full","startedAt":"2026-01-01T00:00:00Z","targetTemplateId":"tpl","targetRevision":2,"serversBefore":2}}`
)

func (f *graceFixture) deploy() GroupTemplateDeploy {
	return ParseTemplateDeploy(f.stub.groups["g1"].TemplateDeploy)
}

func (f *graceFixture) halted() bool {
	return parseScalingJSON(f.stub.groups["g1"].Scaling).HealCircuitOpen
}

func (f *graceFixture) setMembers(ids ...string) {
	f.stub.summaries = map[string][]db.ListGroupServerSummariesRow{}
	for _, id := range ids {
		f.stub.summaries["g1"] = append(f.stub.summaries["g1"], db.ListGroupServerSummariesRow{ID: id, ManagementType: db.ServerManagementTypeGROUP})
	}
}

func TestInterruptedFullRolloutOwesTheMissingServers(t *testing.T) {
	ended, cancel := context.WithCancel(context.Background())
	cancel()
	for name, end := range map[string]func(*testing.T, *Service){
		"cancelled between two attempts": func(t *testing.T, s *Service) {
			if _, err := s.CancelRollout(context.Background(), "g1"); err != nil {
				t.Fatalf("CancelRollout: %+v", err)
			}
		},
		"failed for good after its context ended": func(_ *testing.T, s *Service) { s.AbandonFullRollout(ended, "g1") },
	} {
		t.Run(name, func(t *testing.T) {
			f := newGraceFixture(t, db.GroupStatusPAUSED, manualScaling, fullRolloutJSON)
			f.setMembers("s1")
			end(t, f.scaler.svc)
			if d := f.deploy(); d.Rollout != nil || d.Refill == nil || d.Refill.Servers != 2 {
				t.Fatalf("expected the group to wait for 2 servers, got %+v", d)
			}

			// This fixture has no free node, so the group keeps waiting and says so.
			f.reload()
			if ev := f.evaluate(t); ev.Action != "warning" || !strings.HasPrefix(ev.Message, "1 server(s) are missing") {
				t.Fatalf("expected a warning about 1 server, got %+v", ev)
			}
			if f.deploy().Refill == nil {
				t.Fatal("the group must keep waiting while no node has room")
			}

			f.setMembers("s1", "s2")
			f.evaluate(t)
			if d := f.deploy(); d.Refill != nil {
				t.Fatalf("expected the refill to end with 2 servers, got %+v", d.Refill)
			}
		})
	}
}

func TestRefillLeavesTheWorkToOthers(t *testing.T) {
	owed := `{"templateId":"tpl","revision":1,"refill":{"servers":2}}`
	for name, tc := range map[string]struct {
		status          db.GroupStatus
		scaling, deploy string
	}{
		"auto-scaling is on":                    {db.GroupStatusACTIVE, graceScaling, owed},
		"the group is being emptied":            {db.GroupStatusPAUSED, graceDrain, owed},
		"the servers were created and are gone": {db.GroupStatusACTIVE, manualScaling, `{"templateId":"tpl","revision":1,"refill":{"servers":2,"created":2}}`},
	} {
		t.Run(name, func(t *testing.T) {
			f := newGraceFixture(t, tc.status, tc.scaling, tc.deploy)
			f.setMembers()
			f.reload()
			f.evaluate(t)
			if d := f.deploy(); d.Refill != nil {
				t.Fatalf("expected no refill, got %+v", d.Refill)
			}
		})
	}
}

func TestScalerEndsFullRolloutWithoutJob(t *testing.T) {
	for name, tc := range map[string]struct {
		queued bool
		err    error
		ends   bool
	}{
		"job is gone":           {ends: true},
		"job will run again":    {queued: true},
		"job lookup has failed": {err: errors.New("no database")},
	} {
		t.Run(name, func(t *testing.T) {
			f := newGraceFixture(t, db.GroupStatusSCALING, graceScaling, fullRolloutJSON)
			f.setMembers()
			f.scaler.svc.fullRolloutQueued = func(context.Context, string) (bool, error) { return tc.queued, tc.err }
			f.reload()
			f.evaluate(t)
			if got := f.rollout() == nil; got != tc.ends {
				t.Fatalf("ended=%v, want %v", got, tc.ends)
			}
		})
	}
}

func TestGradualRolloutStopsWhenNewServersCrashLater(t *testing.T) {
	t.Run("auto-scaling on", func(t *testing.T) { testCrashesAfterTakeover(t, db.GroupStatusSCALING, graceScaling) })
	t.Run("auto-scaling off", func(t *testing.T) { testCrashesAfterTakeover(t, db.GroupStatusPAUSED, manualScaling) })
}

func testCrashesAfterTakeover(t *testing.T, status db.GroupStatus, scaling string) {
	t.Helper()
	f := newGraceFixture(t, status, scaling, "", rolloutMember("o1", 1, db.ServerStatusRUNNING))
	f.connect("n-on", "o1")
	f.endGrace()
	pass := func(deploy string, members ...db.ListGroupServersForScalerRow) {
		t.Helper()
		var running []string
		for _, m := range members {
			f.stub.serversByID[m.ID] = db.Server{ID: m.ID, NodeID: "n-on", ManagementType: db.ServerManagementTypeGROUP}
			if m.Status == db.ServerStatusRUNNING {
				running = append(running, m.ID)
			}
		}
		if deploy != "" {
			g := f.stub.groups["g1"]
			g.TemplateDeploy = []byte(deploy)
			f.stub.groups["g1"] = g
		}
		f.stub.scalerSrvs["g1"] = members
		f.mgr.UpdateHeartbeat("n-on", &heartbeats.Snapshot{NodeID: "n-on", Timestamp: time.Now(), RunningServers: running})
		f.reload()
		f.evaluate(t)
	}
	o1, o2 := rolloutMember("o1", 1, db.ServerStatusRUNNING), rolloutMember("o2", 1, db.ServerStatusRUNNING)
	n2 := rolloutMember("n2", 2, db.ServerStatusRUNNING)

	// n1 took over some time ago and crashes while n2 is about to take over for o1.
	// The failure count of a halted rollout starts again after a reset.
	pass(rolloutDeploy(`,"consecutiveSurgeFailures":3,"crashedReplacements":3`), o1, o2, rolloutMember("n0", 2, db.ServerStatusCRASHED), rolloutMember("n00", 2, db.ServerStatusCRASHED))
	if r := f.rollout(); r == nil || r.CrashedReplacements != 1 || r.MissingServers != 2 || f.halted() {
		t.Fatalf("expected two crashes at once to count as one failure, got %+v", r)
	}
	f.stub.deletedServerIDs = nil
	pass(rolloutDeploy(`,"drainingServerId":"o1","drainingStartedAt":"2026-01-01T00:00:00Z","consecutiveSurgeFailures":1,"crashedReplacements":1`),
		o1, o2, n2, rolloutMember("n1", 2, db.ServerStatusCRASHED))
	r := f.rollout()
	if r == nil || r.DrainingServerID != "" || r.CrashedReplacements != 2 || r.MissingServers != 0 {
		t.Fatalf("expected o1 to stay in place of n1, got %+v", r)
	}

	// The third crash stops the rollout while the old servers are still there.
	pass("", o1, o2, rolloutMember("n2", 2, db.ServerStatusCRASHED))
	if got := strings.Join(f.stub.deletedServerIDs, ","); got != "n1,n2" {
		t.Fatalf("expected only crashed servers to be removed, got %s", got)
	}
	if !f.halted() {
		t.Fatal("expected the rollout to stop")
	}

	// Cancelling brings back the server that is still missing.
	f.setMembers("o1", "o2")
	if _, err := f.scaler.svc.CancelRollout(context.Background(), "g1"); err != nil {
		t.Fatalf("CancelRollout: %+v", err)
	}
	if d := f.deploy(); d.Refill == nil || d.Refill.Servers != 3 {
		t.Fatalf("expected 3 servers after the cancel, got %+v", d.Refill)
	}
}

func TestGradualRolloutMakesUpForCrashedServerFirst(t *testing.T) {
	n2 := rolloutMember("n2", 2, db.ServerStatusRUNNING)
	f := newGraceFixture(t, db.GroupStatusSCALING, graceScaling,
		rolloutDeploy(`,"surgeServerId":"n2","crashedReplacements":1,"missingServers":1`),
		rolloutMember("o1", 1, db.ServerStatusRUNNING), n2)
	f.connect("n-on", "o1", "n2")
	f.endGrace()
	f.evaluate(t)
	f.wantUntouched(t)
	if r := f.rollout(); r == nil || r.MissingServers != 0 || r.SurgeServerID != "" || r.DrainingServerID != "" {
		t.Fatalf("expected n2 to fill the gap, got %+v", r)
	}
}

func TestGradualRolloutWaitsForRestartingServer(t *testing.T) {
	for status, drains := range map[db.ServerStatus]bool{db.ServerStatusRESTARTING: false, db.ServerStatusRUNNING: true} {
		o1 := rolloutMember("o1", 1, db.ServerStatusRUNNING)
		o1.CurrentPlayers = 1
		f := newGraceFixture(t, db.GroupStatusSCALING, graceScaling, rolloutDeploy(`,"surgeServerId":"n2"`),
			o1, rolloutMember("n1", 2, status), rolloutMember("n2", 2, db.ServerStatusRUNNING))
		running := []string{"o1", "n2"}
		if status == db.ServerStatusRUNNING {
			running = append(running, "n1")
		}
		f.connect("n-on", running...)
		f.endGrace()
		f.evaluate(t)
		if r := f.rollout(); r == nil || (r.DrainingServerID == "o1") != drains {
			t.Fatalf("n1 is %s: expected draining=%v, got %+v", status, drains, r)
		}
		f.wantUntouched(t)
	}
}

func TestFinishedGradualRolloutOwesCrashedServers(t *testing.T) {
	f := newGraceFixture(t, db.GroupStatusPAUSED, manualScaling, rolloutDeploy(`,"crashedReplacements":1,"missingServers":1`),
		rolloutMember("n1", 2, db.ServerStatusRUNNING))
	f.connect("n-on", "n1")
	f.endGrace()
	f.setMembers("n1")
	f.evaluate(t)
	if d := f.deploy(); d.Rollout != nil || d.Revision != 2 || d.Refill == nil || d.Refill.Servers != 2 {
		t.Fatalf("expected version 2 and a refill to 2 servers, got %+v", d)
	}
}

func TestRefillStopsWhenAFullRolloutBegins(t *testing.T) {
	f := newGraceFixture(t, db.GroupStatusACTIVE, manualScaling, `{"templateId":"tpl","revision":1,"refill":{"servers":2}}`)
	f.setMembers()
	f.reload()
	g := f.stub.groups["g1"]
	g.TemplateDeploy = []byte(fullRolloutJSON)
	f.stub.groups["g1"] = g
	before := f.stub.scalingUpdateCount
	f.scaler.refillGroup(context.Background(), f.group, parseScalingJSON(f.group.Scaling), GroupRefill{Servers: 2})
	if f.stub.scalingUpdateCount != before {
		t.Fatal("the refill must leave the servers to the rollout")
	}
}
