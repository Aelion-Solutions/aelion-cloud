package groups

import "testing"

func TestComputeGroupDesiredCount_scaleUp(t *testing.T) {
	scaling := ScalingConfig{
		Enabled:            true,
		MinInstances:       1,
		MaxInstances:       10,
		ScaleUpThreshold:   75,
		ScaleDownThreshold: 25,
		ScaleUpIncrement:   2,
		ScaleDownIncrement: 1,
		ScalingMetric:      "utilization",
	}
	// 80/100 = 80% utilization -> scale up by 2
	got := ComputeGroupDesiredCount(scaling, 3, 80, 100, 2, nil)
	if got != 5 {
		t.Fatalf("got %d want 5", got)
	}
}

func TestComputeGroupDesiredCount_scaleDownRespectsNonEmpty(t *testing.T) {
	scaling := ScalingConfig{
		MinInstances:       0,
		MaxInstances:       10,
		ScaleUpThreshold:   75,
		ScaleDownThreshold: 25,
		ScaleDownIncrement: 3,
		ScalingMetric:      "utilization",
	}
	// low utilization would drop to 0, but 2 non-empty servers floor it
	got := ComputeGroupDesiredCount(scaling, 5, 5, 100, 2, nil)
	if got != 2 {
		t.Fatalf("got %d want 2 (non-empty floor)", got)
	}
}

func TestComputeGroupDesiredCount_targetPlayersPerServer(t *testing.T) {
	target := 10
	scaling := ScalingConfig{
		MinInstances:           1,
		MaxInstances:           20,
		ScaleUpThreshold:       99,
		ScaleDownThreshold:     1,
		TargetPlayersPerServer: &target,
		ScalingMetric:          "utilization",
	}
	got := ComputeGroupDesiredCount(scaling, 1, 25, 100, 1, nil)
	if got != 3 {
		t.Fatalf("got %d want 3 (ceil(25/10))", got)
	}
}

func TestGetScheduledTarget(t *testing.T) {
	schedule := []ScalingScheduleEntry{
		{Time: "08:00", Instances: 2},
		{Time: "18:00", Instances: 5},
	}
	v := GetScheduledTarget(schedule, 12, 30)
	if v == nil || *v != 2 {
		t.Fatalf("midday should match 08:00 slot, got %v", v)
	}
	v = GetScheduledTarget(schedule, 20, 0)
	if v == nil || *v != 5 {
		t.Fatalf("evening should match 18:00 slot, got %v", v)
	}
}
