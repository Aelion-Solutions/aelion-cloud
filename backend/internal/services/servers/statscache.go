// statscache.go ports backend/rpc/server-stats-cache.ts: an in-memory
// (not durable) map of the last ServerStats pushed by each daemon.
package servers

import (
	"sync"

	types "github.com/Aelion-Solutions/aelion-cloud/backend/gen/go/aelion/cloud/v2/types"
)

// StatsCache ports the lastByServerId Map behind a concurrency-safe type.
type StatsCache struct {
	mu   sync.RWMutex
	last map[string]*types.ServerStats
}

func NewStatsCache() *StatsCache {
	return &StatsCache{last: map[string]*types.ServerStats{}}
}

// Remember ports rememberServerStats.
func (c *StatsCache) Remember(stats *types.ServerStats) {
	if stats == nil || stats.GetServerId() == "" {
		return
	}
	c.mu.Lock()
	c.last[stats.GetServerId()] = stats
	c.mu.Unlock()
}

// Get ports getLastServerStats.
func (c *StatsCache) Get(serverID string) *types.ServerStats {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.last[serverID]
}

// Clear ports clearLastServerStats.
func (c *StatsCache) Clear(serverID string) {
	c.mu.Lock()
	delete(c.last, serverID)
	c.mu.Unlock()
}

// List ports listCachedServerStats.
func (c *StatsCache) List(predicate func(serverID string) bool) []*types.ServerStats {
	c.mu.RLock()
	defer c.mu.RUnlock()
	out := make([]*types.ServerStats, 0, len(c.last))
	for id, stats := range c.last {
		if predicate == nil || predicate(id) {
			out = append(out, stats)
		}
	}
	return out
}
