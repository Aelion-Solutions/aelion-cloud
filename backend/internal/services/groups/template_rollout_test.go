package groups

import "testing"

func TestIsServerStale(t *testing.T) {
	tid := "t1"
	rev := int32(2)
	target := GroupTemplateRolloutTarget{TemplateID: "t1", Revision: 3}

	if !IsServerStale(GroupServerRolloutRecord{TemplateID: &tid, TemplateRevision: &rev}, target) {
		t.Fatal("older revision should be stale")
	}
	rev3 := int32(3)
	if IsServerStale(GroupServerRolloutRecord{TemplateID: &tid, TemplateRevision: &rev3}, target) {
		t.Fatal("same revision should not be stale")
	}
}

func TestComputeTemplateDrift_revision(t *testing.T) {
	tid := "t1"
	rev := int32(1)
	servers := []GroupServerRolloutRecord{
		{TemplateID: &tid, TemplateRevision: &rev},
	}
	deploy := GroupTemplateDeploy{TemplateID: "t1", Revision: 1}
	drift := ComputeTemplateDrift("t1", 2, 5, deploy, servers)
	if !drift.Detected || drift.Reason != "revision" {
		t.Fatalf("expected revision drift, got %+v", drift)
	}
}

func TestRolloutOrdering_staleCount(t *testing.T) {
	tid := "t1"
	r1, r2 := int32(1), int32(2)
	servers := []GroupServerRolloutRecord{
		{TemplateID: &tid, TemplateRevision: &r1},
		{TemplateID: &tid, TemplateRevision: &r2},
	}
	deploy := GroupTemplateDeploy{
		TemplateID: "t1",
		Revision:   1,
		Rollout:    &GroupTemplateRolloutActive{Mode: "gradual", TargetTemplateID: "t1", TargetRevision: 2},
	}
	drift := ComputeTemplateDrift("t1", 2, 5, deploy, servers)
	if drift.StaleServerCount != 1 {
		t.Fatalf("stale count = %d want 1", drift.StaleServerCount)
	}
	if !drift.RolloutActive {
		t.Fatal("expected rollout active flag")
	}
	if drift.Detected {
		t.Fatal("active rollout suppresses drift detection")
	}
}
