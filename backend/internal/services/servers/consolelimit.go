// consolelimit.go ports canSendConsoleCommand from backend/rpc/panel-
// service.ts.
//
// DEBT FIX (per phase-4 scope, mirrors actionthrottle.go): TS keeps the
// rate-limit window in a process-local Map, so limits reset whenever the
// backend restarts and are not shared across instances. This port uses a
// Redis fixed-window counter (INCR + EXPIRE-on-first-increment) so the
// limit is durable and shared across backend instances.
package servers

import (
	"context"
	"time"

	"github.com/redis/go-redis/v9"
)

// Console-command rate limit window/count ports CONSOLE_COMMAND_WINDOW_MS /
// CONSOLE_COMMAND_MAX_PER_WINDOW.
const (
	ConsoleCommandWindow       = 5 * time.Second
	ConsoleCommandMaxPerWindow = 5
)

func consoleCommandRateLimitKey(userID, serverID string) string {
	return "console-cmd-rate:" + userID + ":" + serverID
}

// ConsoleCommandLimiter ports canSendConsoleCommand.
type ConsoleCommandLimiter struct {
	rdb *redis.Client
}

func NewConsoleCommandLimiter(rdb *redis.Client) *ConsoleCommandLimiter {
	return &ConsoleCommandLimiter{rdb: rdb}
}

// Allow reports whether userId may send another console command to serverId
// right now, ports canSendConsoleCommand's fixed-window check. Fails open
// (allows) when Redis is unavailable, matching ActionThrottler's behavior so
// a cache outage cannot block console access entirely.
func (l *ConsoleCommandLimiter) Allow(ctx context.Context, userID, serverID string) bool {
	if l.rdb == nil {
		return true
	}
	key := consoleCommandRateLimitKey(userID, serverID)
	count, err := l.rdb.Incr(ctx, key).Result()
	if err != nil {
		return true
	}
	if count == 1 {
		l.rdb.Expire(ctx, key, ConsoleCommandWindow)
	}
	return count <= ConsoleCommandMaxPerWindow
}
