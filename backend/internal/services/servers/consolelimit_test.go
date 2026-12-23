package servers

import (
	"context"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
)

func TestConsoleCommandLimiter_AllowsUpToMaxPerWindow(t *testing.T) {
	rdb := newTestRedis(t)
	limiter := NewConsoleCommandLimiter(rdb)
	ctx := context.Background()

	for i := 0; i < ConsoleCommandMaxPerWindow; i++ {
		if !limiter.Allow(ctx, "user-1", "srv-1") {
			t.Fatalf("Allow() call #%d = false, want true (within max %d per window)", i+1, ConsoleCommandMaxPerWindow)
		}
	}
	if limiter.Allow(ctx, "user-1", "srv-1") {
		t.Fatalf("Allow() call #%d = true, want false (exceeds max per window)", ConsoleCommandMaxPerWindow+1)
	}
}

func TestConsoleCommandLimiter_KeyedByUserAndServer(t *testing.T) {
	rdb := newTestRedis(t)
	limiter := NewConsoleCommandLimiter(rdb)
	ctx := context.Background()

	for i := 0; i < ConsoleCommandMaxPerWindow; i++ {
		limiter.Allow(ctx, "user-1", "srv-1")
	}
	if limiter.Allow(ctx, "user-1", "srv-1") {
		t.Fatalf("user-1/srv-1 should be exhausted")
	}
	if !limiter.Allow(ctx, "user-1", "srv-2") {
		t.Fatalf("a different server for the same user should not be limited")
	}
	if !limiter.Allow(ctx, "user-2", "srv-1") {
		t.Fatalf("a different user for the same server should not be limited")
	}
}

func TestConsoleCommandLimiter_ResetsAfterWindowExpires(t *testing.T) {
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	limiter := NewConsoleCommandLimiter(rdb)
	ctx := context.Background()

	for i := 0; i < ConsoleCommandMaxPerWindow; i++ {
		limiter.Allow(ctx, "user-1", "srv-1")
	}
	if limiter.Allow(ctx, "user-1", "srv-1") {
		t.Fatalf("expected the window to be exhausted before fast-forwarding")
	}

	mr.FastForward(ConsoleCommandWindow + time.Second)

	if !limiter.Allow(ctx, "user-1", "srv-1") {
		t.Fatalf("Allow() after window expiry = false, want true")
	}
}

func TestConsoleCommandLimiter_FailsOpenWithoutRedis(t *testing.T) {
	limiter := NewConsoleCommandLimiter(nil)
	ctx := context.Background()
	for i := 0; i < ConsoleCommandMaxPerWindow+5; i++ {
		if !limiter.Allow(ctx, "user-1", "srv-1") {
			t.Fatalf("Allow() with nil client = false, want true (fail open)")
		}
	}
}
