package groups

import (
	"context"
	"testing"
	"time"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

func TestReleaseServersKeepsTheGroupEmpty(t *testing.T) {
	for name, deploy := range map[string]string{
		"no rollout":      `{"templateId":"tpl","revision":1}`,
		"during rollout":  fullRolloutJSON,
		"servers missing": `{"templateId":"tpl","revision":1,"refill":{"servers":2}}`,
	} {
		t.Run(name, func(t *testing.T) {
			f := newGraceFixture(t, db.GroupStatusACTIVE, graceScaling, deploy,
				db.ListGroupServersForScalerRow{ID: "s-near", NodeID: "n-on", Status: db.ServerStatusRUNNING})
			released, err := f.scaler.svc.ReleaseServers(context.Background(), "g1")
			if err != nil || released != 1 {
				t.Fatalf("ReleaseServers = %d, %+v", released, err)
			}

			group := f.stub.groups["g1"]
			if sc := parseScalingJSON(group.Scaling); sc.Enabled || group.Status != db.GroupStatusPAUSED {
				t.Fatalf("scaling must be paused, got enabled=%v status=%s", sc.Enabled, group.Status)
			}
			if d := f.deploy(); d.Rollout != nil || d.Refill != nil || d.Revision != 1 {
				t.Fatalf("the rollout must end without counting as done, got %+v", d)
			}
			f.reload()
			before := f.evaluate(t)
			if before.Message != "All servers released, scaling is paused" {
				t.Fatalf("the scaler must leave the group alone, got %+v", before)
			}
		})
	}
}

func TestReleaseDuringFullRolloutStopsTheJob(t *testing.T) {
	f := newGraceFixture(t, db.GroupStatusPAUSED, manualScaling, fullRolloutJSON,
		db.ListGroupServersForScalerRow{ID: "s-near", NodeID: "n-on", Status: db.ServerStatusRUNNING},
		db.ListGroupServersForScalerRow{ID: "s-2", NodeID: "n-on", Status: db.ServerStatusRUNNING},
		db.ListGroupServersForScalerRow{ID: "s-3", NodeID: "n-on", Status: db.ServerStatusRUNNING})
	f.setMembers("s-near", "s-2", "s-3")
	revision, checksum := int32(2), "sha"
	group := f.stub.groups["g1"]
	group.TemplateRevision, group.TemplateChecksum = &revision, &checksum
	f.stub.groups["g1"] = group
	f.stub.onBeforeDelete = func(string) {
		f.stub.onBeforeDelete = nil
		if _, err := f.scaler.svc.ReleaseServers(context.Background(), "g1"); err != nil {
			t.Errorf("ReleaseServers: %+v", err)
		}
	}

	res, err := f.scaler.svc.ExecuteFullRollout(context.Background(), "g1")
	if err != nil || res["cancelled"] != true {
		t.Fatalf("the job must see that the rollout is over, got %+v, %+v", res, err)
	}
	if len(f.stub.deletedServerIDs) != 1 {
		t.Fatalf("released servers must stay, deleted %v", f.stub.deletedServerIDs)
	}
	if d := f.deploy(); d.Refill != nil {
		t.Fatalf("a released group must stay empty, got %+v", d.Refill)
	}
}

func TestReleaseAfterCancelledFullRolloutKeepsTheGroupEmpty(t *testing.T) {
	f := newGraceFixture(t, db.GroupStatusPAUSED, manualScaling, `{"templateId":"tpl","revision":1}`,
		db.ListGroupServersForScalerRow{ID: "s-near", NodeID: "n-on", Status: db.ServerStatusRUNNING})
	if _, err := f.scaler.svc.ReleaseServers(context.Background(), "g1"); err != nil {
		t.Fatalf("ReleaseServers: %+v", err)
	}
	// The job of the rollout that was cancelled before notices it only now.
	rollout := ParseTemplateDeploy([]byte(fullRolloutJSON)).Rollout
	f.scaler.svc.requestRefill(context.Background(), "g1", *rollout)
	if d := f.deploy(); d.Refill != nil {
		t.Fatalf("a released group must stay empty, got %+v", d.Refill)
	}

	later := *rollout
	later.StartedAt = "2999-01-01T00:00:00Z"
	f.scaler.svc.requestRefill(context.Background(), "g1", later)
	if d := f.deploy(); d.Refill == nil || d.Refill.Servers != 2 {
		t.Fatalf("a later rollout must bring its servers back, got %+v", d.Refill)
	}
}

func TestFullRolloutSparesServerReleasedWhilePlayersMove(t *testing.T) {
	f := newGraceFixture(t, db.GroupStatusPAUSED, manualScaling, fullRolloutJSON,
		db.ListGroupServersForScalerRow{ID: "s-away", NodeID: "n-away", Status: db.ServerStatusRUNNING})
	f.setMembers("s-away")
	svc := f.scaler.svc
	row := f.stub.groups["g1"]
	rollout := f.deploy().Rollout
	target := GroupTemplateRolloutTarget{TemplateID: "tpl", Revision: 2}
	wait := fullRolloutNodeWait
	fullRolloutNodeWait = 300 * time.Millisecond
	defer func() { fullRolloutNodeWait = wait }()
	go func() {
		time.Sleep(50 * time.Millisecond)
		_, _ = svc.ReleaseServers(context.Background(), "g1")
	}()
	deleted, _, cancelled, err := svc.deleteServersForFullRollout(context.Background(), row, rollout, target, f.stub.summaries["g1"])
	if err != nil || deleted != 0 || !cancelled {
		t.Fatalf("deleted=%d cancelled=%v err=%+v", deleted, cancelled, err)
	}
}

func TestReleaseDoesNotCountTheRemovedReplacement(t *testing.T) {
	f := newGraceFixture(t, db.GroupStatusACTIVE, graceScaling,
		`{"templateId":"tpl","revision":1,"rollout":{"mode":"gradual","startedAt":"2026-01-01T00:00:00Z","targetTemplateId":"tpl","targetRevision":2,"surgeServerId":"s-new"}}`,
		db.ListGroupServersForScalerRow{ID: "s-near", NodeID: "n-on", Status: db.ServerStatusRUNNING},
		db.ListGroupServersForScalerRow{ID: "s-new", NodeID: "n-on", Status: db.ServerStatusSTARTING})
	released, err := f.scaler.svc.ReleaseServers(context.Background(), "g1")
	if err != nil || released != 1 || len(f.stub.deletedServerIDs) != 1 || f.stub.deletedServerIDs[0] != "s-new" {
		t.Fatalf("released=%d deleted=%v err=%+v", released, f.stub.deletedServerIDs, err)
	}
}

func TestReleaseServersLeavesAnEmptyGroupAsItIs(t *testing.T) {
	f := newGraceFixture(t, db.GroupStatusACTIVE, graceScaling, "")
	if released, err := f.scaler.svc.ReleaseServers(context.Background(), "g1"); err != nil || released != 0 {
		t.Fatalf("ReleaseServers = %d, %+v", released, err)
	}
	if group := f.stub.groups["g1"]; group.Status != db.GroupStatusACTIVE || !parseScalingJSON(group.Scaling).Enabled {
		t.Fatalf("nothing was released, so scaling must stay on, got %s", group.Status)
	}
}

func TestScaleDownGivesUpStartingServersFirst(t *testing.T) {
	f := newGraceFixture(t, db.GroupStatusACTIVE, graceScaling, "",
		db.ListGroupServersForScalerRow{ID: "s-near", NodeID: "n-on", Status: db.ServerStatusRUNNING},
		db.ListGroupServersForScalerRow{ID: "s-new", NodeID: "n-on", Status: db.ServerStatusSTARTING})
	f.evaluate(t)
	if len(f.stub.statusUpdates) != 1 || f.stub.statusUpdates[0].ID != "s-new" || f.stub.statusUpdates[0].Status != db.ServerStatusSTOPPING {
		t.Fatalf("expected only the starting server to stop, got %+v", f.stub.statusUpdates)
	}
}

func TestGroupLimitsAreValidated(t *testing.T) {
	valid := ScalingConfig{MinInstances: 1, MaxInstances: 3, CooldownPeriod: 60, ScaleUpThreshold: 75, ScaleDownThreshold: 25}
	if err := ValidateScalingConfig(valid); err != nil {
		t.Fatalf("valid scaling rejected: %+v", err)
	}
	for name, change := range map[string]func(*ScalingConfig){
		"negative minimum": func(s *ScalingConfig) { s.MinInstances = -3 },
		"huge maximum":     func(s *ScalingConfig) { s.MaxInstances = 999999 },
		"negative step":    func(s *ScalingConfig) { s.ScaleUpIncrement = -1 },
	} {
		sc := valid
		change(&sc)
		if err := ValidateScalingConfig(sc); err == nil || err.Code != "VALIDATION_ERROR" {
			t.Errorf("%s: expected a validation error, got %+v", name, err)
		}
	}

	if err := validateServerConfigNumbers(ServerConfig{"memory": 2048.0, "maxPlayers": 20.0, "cores": 0.0, "disk": nil}); err != nil {
		t.Fatalf("valid server config rejected: %+v", err)
	}
	for _, cfg := range []ServerConfig{{"memory": -1.0}, {"memory": 0.0}, {"memory": "two"}, {"cores": -1.0}} {
		if err := validateServerConfigNumbers(cfg); err == nil || err.Code != "VALIDATION_ERROR" {
			t.Errorf("%v: expected a validation error, got %+v", cfg, err)
		}
	}
}

func TestUpdateRejectsBlankGroupName(t *testing.T) {
	f := newGraceFixture(t, db.GroupStatusACTIVE, graceScaling, "")
	blank := "  "
	if _, err := f.scaler.svc.Update(context.Background(), "g1", UpdateInput{Name: &blank}); err == nil || err.Code != "VALIDATION_ERROR" {
		t.Fatalf("expected a validation error, got %+v", err)
	}
}
