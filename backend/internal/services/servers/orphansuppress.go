// orphansuppress.go ports backend/rpc/orphan-suppress.ts.
//
// DEBT FIX (per phase-3b scope): TS keeps the suppression window in a
// process-local Map, which does not survive a restart and is not shared
// across backend instances. This port uses a Redis key with a TTL instead
// so the 60s post-delete suppression window is durable and shared.
package servers

import (
	"context"
	"time"

	"github.com/redis/go-redis/v9"
)

// OrphanSuppressWindow ports SUPPRESS_ORPHAN_MS.
const OrphanSuppressWindow = 60 * time.Second

// OrphanSuppressor ports isOrphanSuppressed/noteServerDeleted.
type OrphanSuppressor struct {
	rdb *redis.Client
}

func NewOrphanSuppressor(rdb *redis.Client) *OrphanSuppressor {
	return &OrphanSuppressor{rdb: rdb}
}

func orphanSuppressKey(serverID string) string {
	return "orphan-suppress:" + serverID
}

// NoteServerDeleted ports noteServerDeleted.
func (s *OrphanSuppressor) NoteServerDeleted(ctx context.Context, serverID string) {
	if s.rdb == nil {
		return
	}
	s.rdb.Set(ctx, orphanSuppressKey(serverID), "1", OrphanSuppressWindow)
}

// IsSuppressed ports isOrphanSuppressed.
func (s *OrphanSuppressor) IsSuppressed(ctx context.Context, serverID string) bool {
	if s.rdb == nil {
		return false
	}
	n, err := s.rdb.Exists(ctx, orphanSuppressKey(serverID)).Result()
	return err == nil && n > 0
}
