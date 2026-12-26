package aero

import (
	"context"
	"strings"
	"testing"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/servers"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/servers/livestatus"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

func TestSanitizeCustomState(t *testing.T) {
	if got := sanitizeCustomState("  INGAME\r\n\t "); got != "INGAME" {
		t.Fatalf("sanitizeCustomState = %q, want INGAME", got)
	}
	long := strings.Repeat("A", 100)
	if got := sanitizeCustomState(long); len(got) != maxCustomStateLen {
		t.Fatalf("len(sanitizeCustomState(long)) = %d, want %d", len(got), maxCustomStateLen)
	}
	if got := sanitizeCustomState("\x00\x1f  "); got != "" {
		t.Fatalf("expected empty string, got %q", got)
	}
}

func TestToServerPayload_CustomStateAndLocalJoinable(t *testing.T) {
	svc := &Service{stats: servers.NewStatsCache()}
	runtimeMap := livestatus.RuntimeMap{
		"node-1": {
			NodeConnected:    true,
			RunningServerIDs: []string{"srv-1"},
			HeartbeatCount:   5,
		},
	}

	falseVal := false
	trueVal := true
	tps := 19.85
	mspt := 12.4

	// Running, under max players, not draining, but localJoinable=false -> joinable=false.
	p1 := svc.toServerPayload(context.Background(), serverPayloadInput{
		ID:               "srv-1",
		Name:             "bw-1",
		Status:           db.ServerStatusRUNNING,
		Software:         db.ServerSoftwarePAPER,
		NodeID:           "node-1",
		MaxPlayers:       16,
		CurrentPlayers:   4,
		Draining:         false,
		SelfStatusLoaded: true,
		SelfStatus: aeroSelfStatus{
			Motd:          "BedWars Arena 1",
			Tps:           &tps,
			Mspt:          &mspt,
			CustomState:   "INGAME",
			LocalJoinable: &falseVal,
		},
		RuntimeMap: runtimeMap,
	})
	if p1.Joinable {
		t.Fatal("expected joinable=false when localJoinable=false")
	}
	if p1.CustomState == nil || *p1.CustomState != "INGAME" {
		t.Fatalf("customState = %v, want INGAME", p1.CustomState)
	}
	if p1.Tps == nil || *p1.Tps != 19.85 || p1.Mspt == nil || *p1.Mspt != 12.4 {
		t.Fatalf("unexpected tps/mspt: tps=%v mspt=%v", p1.Tps, p1.Mspt)
	}

	// Group member propagates customState and joinable=false.
	m1 := toGroupMember(p1)
	if m1.Joinable || m1.CustomState == nil || *m1.CustomState != "INGAME" {
		t.Fatalf("unexpected group member: %+v", m1)
	}

	// localJoinable=true allows joinable=true when not draining.
	p2 := svc.toServerPayload(context.Background(), serverPayloadInput{
		ID:               "srv-1",
		Name:             "bw-1",
		Status:           db.ServerStatusRUNNING,
		Software:         db.ServerSoftwarePAPER,
		NodeID:           "node-1",
		MaxPlayers:       16,
		CurrentPlayers:   4,
		Draining:         false,
		SelfStatusLoaded: true,
		SelfStatus: aeroSelfStatus{
			CustomState:   "LOBBY",
			LocalJoinable: &trueVal,
		},
		RuntimeMap: runtimeMap,
	})
	if !p2.Joinable {
		t.Fatal("expected joinable=true when localJoinable=true and not draining")
	}
	if p2.CustomState == nil || *p2.CustomState != "LOBBY" {
		t.Fatalf("customState = %v, want LOBBY", p2.CustomState)
	}

	// Draining still wins over localJoinable=true.
	p3 := svc.toServerPayload(context.Background(), serverPayloadInput{
		ID:               "srv-1",
		Name:             "bw-1",
		Status:           db.ServerStatusRUNNING,
		Software:         db.ServerSoftwarePAPER,
		NodeID:           "node-1",
		MaxPlayers:       16,
		CurrentPlayers:   4,
		Draining:         true,
		SelfStatusLoaded: true,
		SelfStatus: aeroSelfStatus{
			CustomState:   "LOBBY",
			LocalJoinable: &trueVal,
		},
		RuntimeMap: runtimeMap,
	})
	if p3.Joinable {
		t.Fatal("expected draining=true to override localJoinable=true")
	}
}
