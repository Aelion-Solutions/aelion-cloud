package softwareversions

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"
)

const catalogCacheTTL = time.Hour

func catalogCacheKey(software string) string {
	return "software-versions:" + strings.ToLower(strings.TrimSpace(software))
}

// CachedList returns catalog versions, using Redis when available.
func CachedList(ctx context.Context, rdb *redis.Client, software string) ([]VersionEntry, error) {
	key := catalogCacheKey(software)
	if rdb != nil {
		if raw, err := rdb.Get(ctx, key).Bytes(); err == nil {
			var cached []VersionEntry
			if json.Unmarshal(raw, &cached) == nil {
				return cached, nil
			}
		}
	}

	versions, err := List(software)
	if err != nil {
		return nil, err
	}
	if versions == nil {
		return nil, nil
	}

	if rdb != nil && (len(versions) > 0 || strings.EqualFold(strings.TrimSpace(software), "custom")) {
		if raw, err := json.Marshal(versions); err == nil {
			_ = rdb.Set(ctx, key, raw, catalogCacheTTL).Err()
		}
	}
	return versions, nil
}

// VersionCatalogAdapter implements servers.VersionCatalog using the cached
// upstream catalog (ports listSoftwareVersions for change-version validation).
type VersionCatalogAdapter struct {
	RDB *redis.Client
}

func (a VersionCatalogAdapter) Versions(ctx context.Context, softwareJSON string) ([]string, error) {
	entries, err := CachedList(ctx, a.RDB, softwareJSON)
	if err != nil {
		return nil, err
	}
	if entries == nil {
		return nil, fmt.Errorf("unsupported software: %s", softwareJSON)
	}
	out := make([]string, 0, len(entries))
	for _, e := range entries {
		out = append(out, e.Version)
	}
	return out, nil
}
