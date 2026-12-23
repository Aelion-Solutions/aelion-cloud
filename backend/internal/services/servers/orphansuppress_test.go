// Ports the suppression-window checks against backend/rpc/orphan-suppress.ts
// (DEBT FIX: Redis-backed TTL instead of a process-local Map).
package servers

import (
	"context"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
)

func TestOrphanSuppressor_NoteThenSuppressed(t *testing.T) {
	rdb := newTestRedis(t)
	suppressor := NewOrphanSuppressor(rdb)
	ctx := context.Background()

	if suppressor.IsSuppressed(ctx, "srv-1") {
		t.Fatalf("IsSuppressed before NoteServerDeleted = true, want false")
	}

	suppressor.NoteServerDeleted(ctx, "srv-1")
	if !suppressor.IsSuppressed(ctx, "srv-1") {
		t.Fatalf("IsSuppressed after NoteServerDeleted = false, want true")
	}
	if suppressor.IsSuppressed(ctx, "srv-2") {
		t.Fatalf("IsSuppressed for unrelated server = true, want false")
	}
}

func TestOrphanSuppressor_ExpiresAfterWindow(t *testing.T) {
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	suppressor := NewOrphanSuppressor(rdb)
	ctx := context.Background()

	suppressor.NoteServerDeleted(ctx, "srv-1")
	mr.FastForward(OrphanSuppressWindow + time.Second)

	if suppressor.IsSuppressed(ctx, "srv-1") {
		t.Fatalf("IsSuppressed after window expiry = true, want false")
	}
}

func TestOrphanSuppressor_NilClientIsNoop(t *testing.T) {
	suppressor := NewOrphanSuppressor(nil)
	ctx := context.Background()
	suppressor.NoteServerDeleted(ctx, "srv-1")
	if suppressor.IsSuppressed(ctx, "srv-1") {
		t.Fatalf("IsSuppressed with nil client = true, want false")
	}
}
