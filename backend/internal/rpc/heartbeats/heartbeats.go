// Package heartbeats is the per-node last-heartbeat cache (ports the
// rpcHeartbeatByNode map in backend/rpc/daemon-service.ts).
package heartbeats

import (
	"sync"
	"time"
)

// Resources mirrors the TS HeartbeatResourceSnapshot ({ memory, cpu?, disk? };
// proto3 defaults make cpu/disk plain numbers on the wire).
type Resources struct {
	Memory int32   `json:"memory"`
	Cpu    float64 `json:"cpu"`
	Disk   int32   `json:"disk"`
}

// Snapshot mirrors the TS HeartbeatSnapshot / HeartbeatData shape.
type Snapshot struct {
	NodeID         string
	Timestamp      time.Time
	RunningServers []string
	// StartingServers is the part of RunningServers that has not reported
	// ready yet. Older daemons leave it empty.
	StartingServers []string
	// Reconnected is set when the daemon was already connected since it
	// started. Older daemons never set it.
	Reconnected     bool
	Allocated       Resources
	Total           Resources
	PublicIP        string
	SFTPEnabled     bool
	SFTPListening   bool
	SFTPPort        int32
	SFTPFingerprint string
}

// Cache is a thread-safe nodeID -> last heartbeat snapshot map.
type Cache struct {
	mu   sync.RWMutex
	data map[string]*Snapshot
}

func NewCache() *Cache {
	return &Cache{data: make(map[string]*Snapshot)}
}

func (c *Cache) Set(snapshot *Snapshot) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.data[snapshot.NodeID] = snapshot
}

func (c *Cache) Get(nodeID string) *Snapshot {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.data[nodeID]
}

func (c *Cache) Delete(nodeID string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.data, nodeID)
}
