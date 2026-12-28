package aero

import (
	"fmt"
	"testing"
)

func TestNormalizeBroadcastInputCapsTargetPlayers(t *testing.T) {
	players := make([]string, maxBroadcastTargetPlayers+1)
	for i := range players {
		players[i] = fmt.Sprintf("player_%d", i)
	}
	_, err := NormalizeBroadcastInput(BroadcastInput{
		Type:          BroadcastTypeChat,
		Message:       "Hello",
		TargetPlayers: players,
	})
	if err == nil || err.Code != "VALIDATION_ERROR" {
		t.Fatalf("expected VALIDATION_ERROR for %d players, got %+v", len(players), err)
	}
}
