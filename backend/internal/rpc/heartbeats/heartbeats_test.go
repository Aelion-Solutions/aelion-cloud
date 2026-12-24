package heartbeats

import (
	"testing"
	"time"
)

func TestCacheOperations(t *testing.T) {
	c := NewCache()
	if got := c.Get("node-1"); got != nil {
		t.Fatalf("expected nil on empty cache, got %+v", got)
	}

	snap := &Snapshot{
		NodeID:         "node-1",
		Timestamp:      time.Now().UTC(),
		RunningServers: []string{"srv-1", "srv-2"},
		Allocated:      Resources{Memory: 2048, Cpu: 2.0, Disk: 10240},
		Total:          Resources{Memory: 16384, Cpu: 8.0, Disk: 102400},
		PublicIP:       "203.0.113.5",
		SFTPEnabled:    true,
		SFTPListening:  true,
		SFTPPort:       2022,
	}
	c.Set(snap)

	got := c.Get("node-1")
	if got == nil || got.NodeID != "node-1" || len(got.RunningServers) != 2 || got.SFTPPort != 2022 {
		t.Fatalf("unexpected snapshot: %+v", got)
	}

	updated := &Snapshot{NodeID: "node-1", RunningServers: []string{"srv-3"}}
	c.Set(updated)
	if got := c.Get("node-1"); got == nil || len(got.RunningServers) != 1 || got.RunningServers[0] != "srv-3" {
		t.Fatalf("expected overwrite, got %+v", got)
	}

	c.Delete("node-1")
	if got := c.Get("node-1"); got != nil {
		t.Fatalf("expected nil after delete, got %+v", got)
	}
}
