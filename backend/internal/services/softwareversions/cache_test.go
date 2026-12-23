package softwareversions

import (
	"context"
	"testing"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
)

func TestVersionCatalogAdapterCustom(t *testing.T) {
	t.Parallel()

	adapter := VersionCatalogAdapter{}
	versions, err := adapter.Versions(context.Background(), "custom")
	if err != nil {
		t.Fatalf("custom catalog: %v", err)
	}
	if len(versions) != 0 {
		t.Fatalf("custom should be empty slice, got %v", versions)
	}
}

func TestCachedListUsesRedis(t *testing.T) {
	t.Parallel()

	mr, err := miniredis.Run()
	if err != nil {
		t.Fatalf("miniredis: %v", err)
	}
	defer mr.Close()
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})

	versions := []VersionEntry{{Version: "1.21", Label: "Minecraft 1.21"}}
	raw := `[{"version":"1.21","label":"Minecraft 1.21"}]`
	_ = mr.Set(catalogCacheKey("paper"), raw)

	got, err := CachedList(context.Background(), rdb, "paper")
	if err != nil {
		t.Fatalf("CachedList: %v", err)
	}
	if len(got) != 1 || got[0].Version != versions[0].Version {
		t.Fatalf("cache miss: %+v", got)
	}
}
