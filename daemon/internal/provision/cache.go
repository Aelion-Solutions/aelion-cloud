package provision

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/config"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/fsperm"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/template"
	cloudv2 "github.com/Aelion-Solutions/aelion-cloud/gen/go/aelion/cloud/v2/types"
)

const groupImageDir = "grim"

type refCacheRWMutex struct {
	mu   sync.RWMutex
	refs int
}

var (
	cacheLocksMu sync.Mutex
	cacheLocks   = make(map[string]*refCacheRWMutex)
)

// acquireCacheLock returns a ref-counted per-key RWMutex and a release callback
// that evicts the entry from cacheLocks once no holders/waiters remain.
func acquireCacheLock(key string) (*refCacheRWMutex, func()) {
	cacheLocksMu.Lock()
	lk, ok := cacheLocks[key]
	if !ok {
		lk = &refCacheRWMutex{}
		cacheLocks[key] = lk
	}
	lk.refs++
	cacheLocksMu.Unlock()

	return lk, func() {
		cacheLocksMu.Lock()
		lk.refs--
		if lk.refs == 0 && cacheLocks[key] == lk {
			delete(cacheLocks, key)
		}
		cacheLocksMu.Unlock()
	}
}

// perInstanceFiles are overwritten after cache restore and excluded from cache copies.
var perInstanceFiles = map[string]bool{
	".aelion-server.ae":      true,
	".aelion-environment.ae": true,
	".aelion-runtime.ae":     true,
	".aelion-aero.ae":        true,
	"aero.ae":                true,
}

// skipFromGroupImage excludes runtime/world state from golden images. Caching worlds
// causes Paper world-folder migrations (and Windows AccessDenied on rename) on every
// new group member restored from cache.
var skipFromGroupImage = map[string]bool{
	"world":         true,
	"world_nether":  true,
	"world_the_end": true,
	"logs":          true,
	"cache":         true,
	"crash-reports": true,
	"session.lock":  true,
}

type imageCacheMeta struct {
	Key              string `json:"key"`
	Software         string `json:"software"`
	Version          string `json:"version"`
	TemplateID       string `json:"templateId,omitempty"`
	TemplateChecksum string `json:"templateChecksum,omitempty"`
	CreatedAt        string `json:"createdAt"`
}

func groupImageCacheDir() string {
	return filepath.Join(config.C.Paths.Cache, groupImageDir)
}

// imageCacheKey produces a deterministic hash from the provisioning parameters
// that determine the base server image (software, version, template content,
// and optional custom JAR URL).
func imageCacheKey(software cloudv2.ServerSoftware, version, templateID string, customJarURL ...string) string {
	templateChecksum := resolveTemplateChecksum(templateID)
	jarURL := ""
	if len(customJarURL) > 0 {
		jarURL = strings.TrimSpace(customJarURL[0])
	}
	raw := fmt.Sprintf("%s|%s|%s|%s", software.String(), version, templateID, templateChecksum)
	if jarURL != "" {
		raw += "|" + jarURL
	}
	h := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(h[:16])
}

func resolveTemplateChecksum(templateID string) string {
	if templateID == "" {
		return ""
	}
	manifest, err := template.Default.GetManifest(templateID)
	if err != nil || manifest == nil {
		return ""
	}
	return manifest.Checksum
}

func cachedImagePath(key string) string {
	return filepath.Join(groupImageCacheDir(), key)
}

func cachedImageMetaPath(key string) string {
	return filepath.Join(groupImageCacheDir(), key+".ae")
}

func hasCachedImageUnlocked(key string) bool {
	info, err := os.Stat(cachedImagePath(key))
	if err != nil {
		return false
	}
	if !info.IsDir() {
		return false
	}
	metaInfo, err := os.Stat(cachedImageMetaPath(key))
	return err == nil && !metaInfo.IsDir()
}

func hasCachedImage(key string) bool {
	lk, release := acquireCacheLock(key)
	defer release()
	lk.mu.RLock()
	defer lk.mu.RUnlock()
	return hasCachedImageUnlocked(key)
}

func restoreFromCache(key, destPath string) error {
	lk, release := acquireCacheLock(key)
	defer release()
	lk.mu.RLock()
	defer lk.mu.RUnlock()

	src := cachedImagePath(key)
	if err := fsperm.MkdirAll(destPath); err != nil {
		return err
	}
	return copyDirSelective(src, destPath)
}

func saveToCache(key string, req SetupRequest, srcPath string) error {
	cacheDir := groupImageCacheDir()
	if err := fsperm.MkdirAll(cacheDir); err != nil {
		return err
	}

	// Stage into an isolated sibling directory first so concurrent readers/writers
	// never observe a partial image or race on os.RemoveAll.
	stageDir, err := os.MkdirTemp(cacheDir, ".stage-"+key+"-*")
	if err != nil {
		return err
	}
	defer func() {
		if stageDir != "" {
			_ = os.RemoveAll(stageDir)
		}
	}()
	fsperm.ChmodDir(stageDir)

	if err := copyDirSelective(srcPath, stageDir); err != nil {
		return err
	}

	meta := imageCacheMeta{
		Key:              key,
		Software:         req.Software.String(),
		Version:          req.Version,
		TemplateID:       req.TemplateID,
		TemplateChecksum: resolveTemplateChecksum(req.TemplateID),
		CreatedAt:        time.Now().UTC().Format(time.RFC3339),
	}
	raw, err := json.MarshalIndent(meta, "", "  ")
	if err != nil {
		return err
	}
	stageMetaPath, err := writeTempFileAtomic(cacheDir, ".meta-"+key+"-*", raw)
	if err != nil {
		return err
	}
	defer func() {
		if stageMetaPath != "" {
			_ = os.Remove(stageMetaPath)
		}
	}()

	lk, release := acquireCacheLock(key)
	defer release()
	lk.mu.Lock()
	defer lk.mu.Unlock()

	dest := cachedImagePath(key)
	oldDir, err := swapDirectoryAtomic(stageDir, dest, cacheDir, ".old-"+key+"-*")
	if err != nil {
		return err
	}
	stageDir = ""

	metaDest := cachedImageMetaPath(key)
	if err := os.Rename(stageMetaPath, metaDest); err != nil {
		// Roll back directory swap on metadata commit failure.
		_ = os.RemoveAll(dest)
		if oldDir != "" {
			_ = os.Rename(oldDir, dest)
		}
		return err
	}
	stageMetaPath = ""

	if oldDir != "" {
		_ = os.RemoveAll(oldDir)
	}
	return nil
}

func writeTempFileAtomic(dir, pattern string, data []byte) (string, error) {
	tmp, err := os.CreateTemp(dir, pattern)
	if err != nil {
		return "", err
	}
	tmpPath := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpPath)
		return "", err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpPath)
		return "", err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return "", err
	}
	fsperm.ChmodFile(tmpPath)
	return tmpPath, nil
}

// swapDirectoryAtomic moves an existing dest aside to a unique backup path inside
// parentDir and renames stageDir into dest. On rename failure it restores the old
// directory so dest is never lost.
func swapDirectoryAtomic(stageDir, dest, parentDir, oldPattern string) (string, error) {
	var oldDir string
	if _, err := os.Lstat(dest); err == nil {
		backupDir, err := os.MkdirTemp(parentDir, oldPattern)
		if err != nil {
			return "", err
		}
		// Remove empty placeholder so os.Rename can occupy the unique path.
		_ = os.Remove(backupDir)
		if err := os.Rename(dest, backupDir); err != nil {
			return "", err
		}
		oldDir = backupDir
	}
	if err := os.Rename(stageDir, dest); err != nil {
		if oldDir != "" {
			_ = os.Rename(oldDir, dest)
		}
		return "", err
	}
	return oldDir, nil
}

func shouldSkipWorldDir(name string, isDir bool) bool {
	return isDir && strings.HasPrefix(name, "world")
}

// copyDirSelective recursively copies a directory, skipping per-instance metadata files and symlinks.
func copyDirSelective(src, dest string) error {
	entries, err := os.ReadDir(src)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if entry.Type()&os.ModeSymlink != 0 {
			continue
		}
		name := entry.Name()
		if perInstanceFiles[name] || skipFromGroupImage[name] || shouldSkipWorldDir(name, entry.IsDir()) {
			continue
		}
		srcPath := filepath.Join(src, name)
		destPath := filepath.Join(dest, name)
		if entry.IsDir() {
			if err := fsperm.MkdirAll(destPath); err != nil {
				return err
			}
			if err := copyDirSelective(srcPath, destPath); err != nil {
				return err
			}
		} else {
			if err := copyFile(srcPath, destPath); err != nil {
				return err
			}
		}
	}
	return nil
}

// PurgeImageCache removes all cached golden images. Called by daemonctl cleanup.
func PurgeImageCache() error {
	dir := groupImageCacheDir()
	if _, err := os.Stat(dir); os.IsNotExist(err) {
		return nil
	}
	return os.RemoveAll(dir)
}

// PurgeImageCacheForTemplate removes cached images that used a specific template.
func PurgeImageCacheForTemplate(templateID string) {
	dir := groupImageCacheDir()
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, entry := range entries {
		if entry.IsDir() || strings.HasPrefix(entry.Name(), ".") || !strings.HasSuffix(entry.Name(), ".ae") {
			continue
		}
		data, err := os.ReadFile(filepath.Join(dir, entry.Name()))
		if err != nil {
			continue
		}
		var meta imageCacheMeta
		if json.Unmarshal(data, &meta) != nil {
			continue
		}
		if meta.TemplateID == templateID {
			key := strings.TrimSuffix(entry.Name(), ".ae")
			lk, release := acquireCacheLock(key)
			lk.mu.Lock()
			_ = os.RemoveAll(cachedImagePath(key))
			_ = os.Remove(filepath.Join(dir, entry.Name()))
			lk.mu.Unlock()
			release()
			log.Info("purged cached group image for updated template", "key", key, "templateId", templateID)
		}
	}
}
