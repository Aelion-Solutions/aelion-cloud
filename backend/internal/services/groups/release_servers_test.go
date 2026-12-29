package groups

import (
	"context"
	"testing"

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
