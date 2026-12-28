package provision

import (
	"context"
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/config"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/log"
)

// staleCacheTempMaxAge is how old a hidden staging leftover must be before it is
// treated as debris from an interrupted save rather than a save still in flight.
const staleCacheTempMaxAge = 24 * time.Hour

var pruneMu sync.Mutex

type cachedImage struct {
	key      string
	size     int64
	lastUsed time.Time
	// superseded images carry a template checksum the node no longer has, so no
	// new group member can hit them unless the template is reverted.
	superseded bool
}

// StartImageCacheJanitor prunes the golden image cache now and then on every
// interval until ctx is canceled. The returned function stops it and waits for a
// running prune to finish.
func StartImageCacheJanitor(ctx context.Context, interval time.Duration) func() {
	ctx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			pruneImageCache(ctx, "")
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
			}
		}
	}()
	return func() {
		cancel()
		<-done
	}
}

// pruneImageCache enforces config.C.ImageCache. Superseded images are removed once
// they pass the age limit; if the cache is still over the size limit, images are
// removed least recently used first, superseded ones before current ones. keepKey
// (when non-empty) and images locked by a restore or save are never removed.
func pruneImageCache(ctx context.Context, keepKey string) {
	if !pruneMu.TryLock() {
		return
	}
	defer pruneMu.Unlock()

	removeStaleCacheTemps(time.Now())

	limits := config.C.ImageCache
	maxBytes := int64(limits.MaxSizeMB) * 1024 * 1024
	maxAge := time.Duration(limits.MaxAgeHours) * time.Hour
	if maxBytes <= 0 && maxAge <= 0 {
		return
	}

	images, err := listCachedImages()
	if err != nil {
		log.Warn("failed to list group image cache", "error", err)
		return
	}
	sort.Slice(images, func(i, j int) bool {
		if images[i].superseded != images[j].superseded {
			return images[i].superseded
		}
		return images[i].lastUsed.Before(images[j].lastUsed)
	})
	var total int64
	for _, img := range images {
		total += img.size
	}

	removed := 0
	var freed int64
	for _, img := range images {
		if ctx.Err() != nil {
			break
		}
		expired := maxAge > 0 && img.superseded && time.Since(img.lastUsed) > maxAge
		overSize := maxBytes > 0 && total > maxBytes
		if img.key == keepKey || (!expired && !overSize) {
			continue
		}
		ok, err := removeCachedImage(img)
		if err != nil {
			log.Warn("failed to remove cached group image", "key", img.key, "error", err)
		}
		if !ok {
			continue
		}
		total -= img.size
		freed += img.size
		removed++
	}
	if removed > 0 {
		log.Info("pruned group image cache", "removed", removed, "freedBytes", freed, "remainingBytes", total)
	}
}

// removeCachedImage deletes one image and reports whether it did. It leaves the
// image alone when a restore or save holds it, or used it after it was listed.
func removeCachedImage(img cachedImage) (bool, error) {
	lk, release := acquireCacheLock(img.key)
	defer release()
	if !lk.mu.TryLock() {
		return false, nil
	}
	defer lk.mu.Unlock()

	lastUsed, err := cachedImageLastUsed(img.key)
	if err != nil {
		return false, err
	}
	if !lastUsed.Equal(img.lastUsed) {
		return false, nil
	}
	// Metadata goes first: without it a partly deleted directory is never a cache hit.
	if err := os.Remove(cachedImageMetaPath(img.key)); err != nil && !os.IsNotExist(err) {
		return false, err
	}
	if err := os.RemoveAll(cachedImagePath(img.key)); err != nil {
		return false, err
	}
	return true, nil
}

func listCachedImages() ([]cachedImage, error) {
	entries, err := os.ReadDir(groupImageCacheDir())
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var images []cachedImage
	for _, entry := range entries {
		key := entry.Name()
		if !entry.IsDir() || strings.HasPrefix(key, ".") {
			continue
		}
		lastUsed, err := cachedImageLastUsed(key)
		if err != nil {
			continue
		}
		images = append(images, cachedImage{
			key:        key,
			size:       dirSize(cachedImagePath(key)),
			lastUsed:   lastUsed,
			superseded: isSupersededImage(key),
		})
	}
	return images, nil
}

// cachedImageLastUsed reads the metadata mtime, which touchCachedImage refreshes on
// every restore. A directory without metadata falls back to its own mtime.
func cachedImageLastUsed(key string) (time.Time, error) {
	info, err := os.Stat(cachedImageMetaPath(key))
	if os.IsNotExist(err) {
		info, err = os.Stat(cachedImagePath(key))
	}
	if err != nil {
		return time.Time{}, err
	}
	return info.ModTime(), nil
}

func touchCachedImage(key string) {
	now := time.Now()
	if err := os.Chtimes(cachedImageMetaPath(key), now, now); err != nil {
		log.Warn("failed to record group image cache use", "key", key, "error", err)
	}
}

func isSupersededImage(key string) bool {
	raw, err := os.ReadFile(cachedImageMetaPath(key))
	if err != nil {
		return true
	}
	var meta imageCacheMeta
	if err := json.Unmarshal(raw, &meta); err != nil {
		return true
	}
	return resolveTemplateChecksum(meta.TemplateID) != meta.TemplateChecksum
}

func dirSize(dir string) int64 {
	var total int64
	_ = filepath.WalkDir(dir, func(_ string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		if info, infoErr := d.Info(); infoErr == nil {
			total += info.Size()
		}
		return nil
	})
	return total
}

// removeStaleCacheTemps deletes staging leftovers of saves that a crash interrupted.
func removeStaleCacheTemps(now time.Time) {
	cacheDir := groupImageCacheDir()
	entries, err := os.ReadDir(cacheDir)
	if err != nil {
		return
	}
	for _, entry := range entries {
		name := entry.Name()
		if !strings.HasPrefix(name, ".stage-") && !strings.HasPrefix(name, ".old-") && !strings.HasPrefix(name, ".meta-") {
			continue
		}
		info, err := entry.Info()
		if err != nil || now.Sub(info.ModTime()) < staleCacheTempMaxAge {
			continue
		}
		if err := os.RemoveAll(filepath.Join(cacheDir, name)); err != nil {
			log.Warn("failed to remove stale group image staging data", "name", name, "error", err)
		}
	}
}
