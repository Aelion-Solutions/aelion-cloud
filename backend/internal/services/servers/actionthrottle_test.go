// Ports the throttle/idempotency key + TTL checks against
// backend/services/servers/routes/helpers.ts (DEBT FIX: Redis-backed).
package servers

import (
	"context"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
)

func newTestRedis(t *testing.T) *redis.Client {
	t.Helper()
	mr := miniredis.RunT(t)
	return redis.NewClient(&redis.Options{Addr: mr.Addr()})
}

func TestActionThrottler_Allow(t *testing.T) {
	rdb := newTestRedis(t)
	throttler := NewActionThrottler(rdb)
	ctx := context.Background()

	if !throttler.Allow(ctx, "srv-1") {
		t.Fatalf("first Allow() = false, want true")
	}
	if throttler.Allow(ctx, "srv-1") {
		t.Fatalf("second Allow() within window = true, want false")
	}
	if !throttler.Allow(ctx, "srv-2") {
		t.Fatalf("Allow() for a different server = false, want true")
	}
}

func TestActionThrottler_AllowAfterWindowExpires(t *testing.T) {
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	throttler := NewActionThrottler(rdb)
	ctx := context.Background()

	if !throttler.Allow(ctx, "srv-1") {
		t.Fatalf("first Allow() = false, want true")
	}
	mr.FastForward(ActionThrottleWindow + time.Second)
	if !throttler.Allow(ctx, "srv-1") {
		t.Fatalf("Allow() after window expiry = false, want true")
	}
}

func TestActionThrottler_FailsOpenWithoutRedis(t *testing.T) {
	throttler := NewActionThrottler(nil)
	if !throttler.Allow(context.Background(), "srv-1") {
		t.Fatalf("Allow() with nil client = false, want true (fail open)")
	}
}

func TestBuildScope(t *testing.T) {
	cases := []struct {
		name           string
		userID         string
		idempotencyKey string
		want           bool
	}{
		{"both present", "user-1", "key-1", true},
		{"missing idempotency key", "user-1", "", false},
		{"missing user id", "", "key-1", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			scope := BuildScope(c.userID, "POST", "/api/servers/srv-1/start", c.idempotencyKey)
			if (scope != "") != c.want {
				t.Fatalf("BuildScope(...) = %q, want non-empty=%v", scope, c.want)
			}
		})
	}

	scope := BuildScope("user-1", "POST", "/api/servers/srv-1/start", "key-1")
	want := "idempotency:user-1:POST:/api/servers/srv-1/start:key-1"
	if scope != want {
		t.Fatalf("BuildScope(...) = %q, want %q", scope, want)
	}
}

func TestIdempotencyCache_SetAndGetReplay(t *testing.T) {
	rdb := newTestRedis(t)
	cache := NewIdempotencyCache(rdb)
	ctx := context.Background()
	scope := BuildScope("user-1", "POST", "/api/servers/srv-1/start", "key-1")

	if got := cache.GetReplay(ctx, scope); got != nil {
		t.Fatalf("GetReplay before Set = %v, want nil", got)
	}

	cache.SetReplay(ctx, scope, IdempotencyReplay{Kind: ReplaySuccess, Message: "started"})

	got := cache.GetReplay(ctx, scope)
	if got == nil || got.Kind != ReplaySuccess || got.Message != "started" {
		t.Fatalf("GetReplay after Set = %+v, want kind=success message=started", got)
	}
}

func TestIdempotencyCache_ExpiresAfterTTL(t *testing.T) {
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	cache := NewIdempotencyCache(rdb)
	ctx := context.Background()
	scope := BuildScope("user-1", "POST", "/api/servers/srv-1/start", "key-1")

	cache.SetReplay(ctx, scope, IdempotencyReplay{Kind: ReplayCreated})
	mr.FastForward(IdempotencyTTL + time.Second)

	if got := cache.GetReplay(ctx, scope); got != nil {
		t.Fatalf("GetReplay after TTL expiry = %v, want nil", got)
	}
}

func TestIdempotencyCache_NoopWithoutScopeOrRedis(t *testing.T) {
	cache := NewIdempotencyCache(nil)
	ctx := context.Background()
	cache.SetReplay(ctx, "some-scope", IdempotencyReplay{Kind: ReplayOK})
	if got := cache.GetReplay(ctx, "some-scope"); got != nil {
		t.Fatalf("GetReplay with nil client = %v, want nil", got)
	}

	rdb := newTestRedis(t)
	cache = NewIdempotencyCache(rdb)
	cache.SetReplay(ctx, "", IdempotencyReplay{Kind: ReplayOK})
	if got := cache.GetReplay(ctx, ""); got != nil {
		t.Fatalf("GetReplay with empty scope = %v, want nil", got)
	}
}
