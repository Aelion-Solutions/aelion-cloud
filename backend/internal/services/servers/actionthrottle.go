// actionthrottle.go ports the click-storm throttle and idempotency-replay
// cache from backend/services/servers/routes/helpers.ts.
//
// DEBT FIX (per phase-3b scope): TS keeps both caches in process-local Maps.
// This port uses Redis keys with a TTL so throttling and idempotent-replay
// are durable and shared across backend instances.
package servers

import (
	"context"
	"encoding/json"
	"time"

	"github.com/redis/go-redis/v9"
)

// Throttle window/limit ports ACTION_THROTTLE_WINDOW_MS / ACTION_THROTTLE_MAX
// (1 action per 5s window per server).
const ActionThrottleWindow = 5 * time.Second

// IdempotencyTTL ports IDEMPOTENCY_TTL_MS.
const IdempotencyTTL = 5 * time.Minute

func actionThrottleKey(serverID string) string {
	return "action-throttle:" + serverID
}

// ActionThrottler ports checkActionThrottle.
type ActionThrottler struct {
	rdb *redis.Client
}

func NewActionThrottler(rdb *redis.Client) *ActionThrottler {
	return &ActionThrottler{rdb: rdb}
}

// Allow ports checkActionThrottle: true if this call may proceed. Fails
// open (allows) when Redis is unavailable so a cache outage cannot block
// server actions entirely.
func (t *ActionThrottler) Allow(ctx context.Context, serverID string) bool {
	if t.rdb == nil {
		return true
	}
	ok, err := t.rdb.SetNX(ctx, actionThrottleKey(serverID), "1", ActionThrottleWindow).Result()
	if err != nil {
		return true
	}
	return ok
}

// IdempotencyReplayKind mirrors IdempotencyReplay's discriminant.
type IdempotencyReplayKind string

const (
	ReplayCreated IdempotencyReplayKind = "created"
	ReplaySuccess IdempotencyReplayKind = "success"
	ReplayOK      IdempotencyReplayKind = "ok"
)

// IdempotencyReplay mirrors the TS IdempotencyReplay union.
type IdempotencyReplay struct {
	Kind    IdempotencyReplayKind `json:"kind"`
	Body    json.RawMessage       `json:"body,omitempty"`
	Message string                `json:"message,omitempty"`
}

// IdempotencyCache ports the idempotencyCache Map.
type IdempotencyCache struct {
	rdb *redis.Client
}

func NewIdempotencyCache(rdb *redis.Client) *IdempotencyCache {
	return &IdempotencyCache{rdb: rdb}
}

// BuildScope ports buildIdempotencyScope.
func BuildScope(userID, method, path, idempotencyKey string) string {
	if idempotencyKey == "" || userID == "" {
		return ""
	}
	return "idempotency:" + userID + ":" + method + ":" + path + ":" + idempotencyKey
}

// GetReplay ports getIdempotentReplay.
func (c *IdempotencyCache) GetReplay(ctx context.Context, scope string) *IdempotencyReplay {
	if scope == "" || c.rdb == nil {
		return nil
	}
	raw, err := c.rdb.Get(ctx, scope).Result()
	if err != nil {
		return nil
	}
	var replay IdempotencyReplay
	if err := json.Unmarshal([]byte(raw), &replay); err != nil {
		return nil
	}
	return &replay
}

// SetReplay ports setIdempotentReplay.
func (c *IdempotencyCache) SetReplay(ctx context.Context, scope string, replay IdempotencyReplay) {
	if scope == "" || c.rdb == nil {
		return
	}
	raw, err := json.Marshal(replay)
	if err != nil {
		return
	}
	c.rdb.Set(ctx, scope, raw, IdempotencyTTL)
}
