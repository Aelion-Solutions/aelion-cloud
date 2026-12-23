package provision

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/fsperm"
	"os"
	"path/filepath"
	"strings"
	"time"

	cloudv2 "github.com/Aelion-Solutions/aelion-cloud/daemon/gen/go/aelion/cloud/v2/types"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/config"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/template"
)

const groupImageDir = "grim"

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
// that determine the base server image (software, version, template content).
func imageCacheKey(software cloudv2.ServerSoftware, version, templateID string) string {
	templateChecksum := resolveTemplateChecksum(templateID)
	raw := fmt.Sprintf("%s|%s|%s|%s", software.String(), version, templateID, templateChecksum)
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

func hasCachedImage(key string) bool {
	info, err := os.Stat(cachedImagePath(key))
	if err != nil {
		return false
	}
	if !info.IsDir() {
		return false
	}
	_, err = os.Stat(cachedImageMetaPath(key))
	return err == nil
}

func restoreFromCache(key, destPath string) error {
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
	dest := cachedImagePath(key)
	// Remove stale cache entry if it exists.
	_ = os.RemoveAll(dest)
	if err := fsperm.MkdirAll(dest); err != nil {
		return err
	}
	if err := copyDirSelective(srcPath, dest); err != nil {
		_ = os.RemoveAll(dest)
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
	raw, _ := json.MarshalIndent(meta, "", "  ")
	if err := fsperm.WriteFile(cachedImageMetaPath(key), raw); err != nil {
		_ = os.RemoveAll(dest)
		return err
	}
	return nil
}

func shouldSkipWorldDir(name string, isDir bool) bool {
	return isDir && strings.HasPrefix(name, "world")
}

// copyDirSelective recursively copies a directory, skipping per-instance metadata files.
func copyDirSelective(src, dest string) error {
	entries, err := os.ReadDir(src)
	if err != nil {
		return err
	}
	for _, entry := range entries {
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
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".ae") {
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
			_ = os.RemoveAll(cachedImagePath(key))
			_ = os.Remove(filepath.Join(dir, entry.Name()))
			log.Info("purged cached group image for updated template", "key", key, "templateId", templateID)
		}
	}
}
