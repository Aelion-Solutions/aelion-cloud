// Ports the merge-patch + TTL semantics of
// backend/services/aero/self-status-cache.ts (DEBT FIX: Redis-backed
// TTL instead of an in-process Map - see selfstatus.go doc comment).
package aero

import (
	"context"
	"log/slog"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
)

func newTestSelfStatusService(t *testing.T) (*Service, *miniredis.Miniredis) {
	t.Helper()
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	return &Service{redis: rdb, log: slog.Default()}, mr
}

func TestRememberAeroSelfStatus_MergePatch(t *testing.T) {
	svc, _ := newTestSelfStatusService(t)
	ctx := context.Background()

	motd := "Welcome!"
	players := int32(5)
	maxPlayers := int32(20)
	svc.RememberAeroSelfStatus(ctx, AeroSelfStatusPatch{
		ServerID:       "srv-1",
		Motd:           &motd,
		CurrentPlayers: &players,
		MaxPlayers:     &maxPlayers,
	})

	entry, ok := svc.GetAeroSelfStatus(ctx, "srv-1")
	if !ok {
		t.Fatalf("expected cached self-status after remember")
	}
	if entry.Motd != motd || entry.CurrentPlayers == nil || *entry.CurrentPlayers != players {
		t.Fatalf("unexpected entry: %+v", entry)
	}

	// A second push that only sets currentPlayers must not clobber motd/max
	// (ports rememberAeroSelfStatus's merge semantics).
	updatedPlayers := int32(7)
	svc.RememberAeroSelfStatus(ctx, AeroSelfStatusPatch{
		ServerID:       "srv-1",
		CurrentPlayers: &updatedPlayers,
	})
	entry2, ok := svc.GetAeroSelfStatus(ctx, "srv-1")
	if !ok {
		t.Fatalf("expected cached self-status after second remember")
	}
	if entry2.Motd != motd {
		t.Fatalf("motd was clobbered: got %q want %q", entry2.Motd, motd)
	}
	if entry2.CurrentPlayers == nil || *entry2.CurrentPlayers != updatedPlayers {
		t.Fatalf("currentPlayers not updated: %+v", entry2)
	}
	if entry2.MaxPlayers == nil || *entry2.MaxPlayers != maxPlayers {
		t.Fatalf("maxPlayers was clobbered: %+v", entry2)
	}
}

func TestGetAeroSelfMotd_EmptyWhenNoCacheOrEmptyMotd(t *testing.T) {
	svc, _ := newTestSelfStatusService(t)
	ctx := context.Background()

	if _, ok := svc.GetAeroSelfMotd(ctx, "missing"); ok {
		t.Fatalf("expected no motd for missing server")
	}

	empty := ""
	svc.RememberAeroSelfStatus(ctx, AeroSelfStatusPatch{ServerID: "srv-2", Motd: &empty})
	if _, ok := svc.GetAeroSelfMotd(ctx, "srv-2"); ok {
		t.Fatalf("expected no motd when cached motd is empty")
	}
}

func TestAeroSelfStatus_ExpiresAfterTTL(t *testing.T) {
	svc, mr := newTestSelfStatusService(t)
	ctx := context.Background()

	motd := "Bye!"
	svc.RememberAeroSelfStatus(ctx, AeroSelfStatusPatch{ServerID: "srv-1", Motd: &motd})
	if _, ok := svc.GetAeroSelfStatus(ctx, "srv-1"); !ok {
		t.Fatalf("expected cached self-status before TTL expiry")
	}

	mr.FastForward(AeroSelfStatusTTL + time.Second)

	if _, ok := svc.GetAeroSelfStatus(ctx, "srv-1"); ok {
		t.Fatalf("expected self-status to expire after TTL")
	}
}

func TestClearAeroSelfStatus(t *testing.T) {
	svc, _ := newTestSelfStatusService(t)
	ctx := context.Background()

	motd := "Hi"
	svc.RememberAeroSelfStatus(ctx, AeroSelfStatusPatch{ServerID: "srv-1", Motd: &motd})
	svc.ClearAeroSelfStatus(ctx, "srv-1")
	if _, ok := svc.GetAeroSelfStatus(ctx, "srv-1"); ok {
		t.Fatalf("expected self-status to be cleared")
	}
}

func TestRecordAndGetServerReadiness_RedisRoundTrip(t *testing.T) {
	svc, _ := newTestSelfStatusService(t)
	ctx := context.Background()

	if _, ok := svc.GetServerReadiness(ctx, "srv-rg"); ok {
		t.Fatal("expected no readiness before first push")
	}

	pending := "pending"
	reason := "waiting for PluginA"
	svc.RecordAeroSelfStatus(ctx, "srv-rg", AeroSelfStatusBody{
		ReadinessState:  &pending,
		ReadinessReason: &reason,
	})
	snap, ok := svc.GetServerReadiness(ctx, "srv-rg")
	if !ok || snap.State != "PENDING" || snap.Reason != "waiting for PluginA" {
		t.Fatalf("unexpected readiness snapshot: ok=%v snap=%+v", ok, snap)
	}

	ready := "READY"
	svc.RecordAeroSelfStatus(ctx, "srv-rg", AeroSelfStatusBody{
		ReadinessState: &ready,
	})
	snap2, ok := svc.GetServerReadiness(ctx, "srv-rg")
	if !ok || snap2.State != "READY" || snap2.Reason != "" {
		t.Fatalf("expected READY with cleared reason: ok=%v snap=%+v", ok, snap2)
	}
}

func TestRememberAeroSelfStatus_FleetCache(t *testing.T) {
	str := func(s string) *string { return &s }
	yes, no := true, false
	tps, mspt, players := 19.4, 12.5, int32(3)

	for name, tc := range map[string]struct {
		patch AeroSelfStatusPatch
		evict bool
	}{
		"nothing new":      {AeroSelfStatusPatch{Motd: str("Hi"), LocalJoinable: &yes}, false},
		"load only":        {AeroSelfStatusPatch{Tps: &tps, Mspt: &mspt, CurrentPlayers: &players}, false},
		"motd":             {AeroSelfStatusPatch{Motd: str("Bye")}, true},
		"joinable":         {AeroSelfStatusPatch{LocalJoinable: &no}, true},
		"custom state":     {AeroSelfStatusPatch{CustomState: str("INGAME")}, true},
		"game group":       {AeroSelfStatusPatch{GameGroup: str("bedwars")}, true},
		"map":              {AeroSelfStatusPatch{MapName: str("castle")}, true},
		"readiness":        {AeroSelfStatusPatch{ReadinessState: str("PENDING")}, true},
		"reason":           {AeroSelfStatusPatch{ReadinessReason: str("waiting")}, true},
		"load and a state": {AeroSelfStatusPatch{Tps: &tps, CustomState: str("INGAME")}, true},
	} {
		t.Run(name, func(t *testing.T) {
			svc, _ := newTestSelfStatusService(t)
			svc.cache = newAeroCacheState()
			ctx := context.Background()
			svc.RememberAeroSelfStatus(ctx, AeroSelfStatusPatch{ServerID: "srv-1", Motd: str("Hi"), LocalJoinable: &yes})

			later := time.Now().Add(time.Minute)
			svc.cache.serversByOwn["owner"] = cachedServersEntry{expiresAt: later}
			svc.cache.groupsByOwn["owner"] = cachedGroupsEntry{expiresAt: later}
			svc.cache.tokenByHash["hash"] = cachedTokenEntry{expiresAt: later}
			svc.cache.actorOwner["srv-1"] = cachedActorOwnerEntry{expiresAt: later}

			tc.patch.ServerID = "srv-1"
			svc.RememberAeroSelfStatus(ctx, tc.patch)

			_, servers := svc.cache.serversByOwn["owner"]
			_, groups := svc.cache.groupsByOwn["owner"]
			if servers == tc.evict || groups == tc.evict {
				t.Errorf("fleet lists cached: servers=%v groups=%v, want %v", servers, groups, !tc.evict)
			}
			if len(svc.cache.tokenByHash) != 1 || len(svc.cache.actorOwner) != 1 {
				t.Error("a status push must not evict token or owner lookups")
			}
		})
	}
}
