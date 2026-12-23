package groups

import "testing"

func TestEvacuateStateTransitions(t *testing.T) {
	if got := IsLobbyGroupType("LOBBY"); !got {
		t.Fatal("LOBBY should be lobby type")
	}
	if got := IsLobbyGroupType("GAME"); got {
		t.Fatal("GAME should not be lobby type")
	}
	msg := ResolveCapacityDrainKickMessage(&CapacityDrainState{KickMessage: strPtr("bye")})
	if msg != "bye" {
		t.Fatalf("expected custom kick message, got %q", msg)
	}
}

func strPtr(s string) *string { return &s }
