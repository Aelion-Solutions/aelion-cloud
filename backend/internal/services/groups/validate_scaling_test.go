package groups

import "testing"

func TestValidateScalingConfig(t *testing.T) {
	valid := ScalingConfig{
		MinInstances:       1,
		MaxInstances:       5,
		CooldownPeriod:     60,
		ScaleUpThreshold:   75,
		ScaleDownThreshold: 25,
	}
	if err := ValidateScalingConfig(valid); err != nil {
		t.Fatalf("valid config: %v", err)
	}

	if err := ValidateScalingConfig(ScalingConfig{
		MinInstances: 10, MaxInstances: 5, CooldownPeriod: 60,
		ScaleUpThreshold: 75, ScaleDownThreshold: 25,
	}); err == nil || err.Code != "VALIDATION_ERROR" {
		t.Fatalf("min > max should fail")
	}

	if err := ValidateScalingConfig(ScalingConfig{
		MinInstances: 1, MaxInstances: 5, CooldownPeriod: 10,
		ScaleUpThreshold: 75, ScaleDownThreshold: 25,
	}); err == nil {
		t.Fatalf("cooldown < 30 should fail")
	}

	if err := ValidateScalingConfig(ScalingConfig{
		MinInstances: 1, MaxInstances: 5, CooldownPeriod: 60,
		ScaleUpThreshold: 50, ScaleDownThreshold: 50,
	}); err == nil {
		t.Fatalf("down >= up should fail")
	}
}
