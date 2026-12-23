package groups

import "testing"

func TestParseCapacityDrainFromScaling(t *testing.T) {
	msg := "bye"
	scaling := &ScalingConfig{
		CapacityDrain: &CapacityDrainState{StartedAt: "2026-01-01T00:00:00Z", KickMessage: &msg},
	}
	got := ParseCapacityDrainFromScaling(scaling)
	if got == nil || got.StartedAt != scaling.CapacityDrain.StartedAt {
		t.Fatalf("unexpected %v", got)
	}
	if ParseCapacityDrainFromScaling(&ScalingConfig{}) != nil {
		t.Fatal("empty should be nil")
	}
}

func TestHasActiveCapacityDrain(t *testing.T) {
	raw := []byte(`{"minInstances":1,"maxInstances":5,"capacityDrain":{"startedAt":"x"}}`)
	if !HasActiveCapacityDrain(raw) {
		t.Fatal("expected active drain")
	}
	if HasActiveCapacityDrain([]byte(`{"minInstances":1}`)) {
		t.Fatal("expected no drain")
	}
}

func TestResolveCapacityDrainKickMessage(t *testing.T) {
	custom := "custom"
	if ResolveCapacityDrainKickMessage(&CapacityDrainState{KickMessage: &custom}) != "custom" {
		t.Fatal("custom message")
	}
	if ResolveCapacityDrainKickMessage(nil) != DefaultCapacityDrainKickMessage {
		t.Fatal("default message")
	}
}
