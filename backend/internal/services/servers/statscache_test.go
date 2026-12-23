// Ports the behavior checks against backend/rpc/server-stats-cache.ts.
package servers

import (
	"testing"

	types "github.com/Aelion-Solutions/aelion-cloud/backend/gen/go/aelion/cloud/v2/types"
)

func TestStatsCache_RememberAndGet(t *testing.T) {
	cache := NewStatsCache()

	if got := cache.Get("srv-1"); got != nil {
		t.Fatalf("Get on empty cache = %v, want nil", got)
	}

	stats := &types.ServerStats{ServerId: "srv-1", Cpu: 12.5}
	cache.Remember(stats)

	got := cache.Get("srv-1")
	if got == nil || got.GetCpu() != 12.5 {
		t.Fatalf("Get after Remember = %v, want cpu 12.5", got)
	}

	if got := cache.Get("srv-2"); got != nil {
		t.Fatalf("Get for unrelated server = %v, want nil", got)
	}
}

func TestStatsCache_RememberIgnoresMissingServerID(t *testing.T) {
	cache := NewStatsCache()
	cache.Remember(nil)
	cache.Remember(&types.ServerStats{ServerId: ""})

	if got := cache.List(nil); len(got) != 0 {
		t.Fatalf("List after ignored Remember calls = %v, want empty", got)
	}
}

func TestStatsCache_Clear(t *testing.T) {
	cache := NewStatsCache()
	cache.Remember(&types.ServerStats{ServerId: "srv-1"})
	cache.Clear("srv-1")

	if got := cache.Get("srv-1"); got != nil {
		t.Fatalf("Get after Clear = %v, want nil", got)
	}
}

func TestStatsCache_ListFiltersByPredicate(t *testing.T) {
	cache := NewStatsCache()
	cache.Remember(&types.ServerStats{ServerId: "srv-1"})
	cache.Remember(&types.ServerStats{ServerId: "srv-2"})
	cache.Remember(&types.ServerStats{ServerId: "srv-3"})

	got := cache.List(func(id string) bool { return id != "srv-2" })
	if len(got) != 2 {
		t.Fatalf("List with predicate = %d entries, want 2", len(got))
	}
	for _, s := range got {
		if s.GetServerId() == "srv-2" {
			t.Fatalf("List included filtered-out server srv-2")
		}
	}

	all := cache.List(nil)
	if len(all) != 3 {
		t.Fatalf("List with nil predicate = %d entries, want 3", len(all))
	}
}
