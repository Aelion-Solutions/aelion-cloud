package provision

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	cloudv2 "github.com/Aelion-Solutions/aelion-cloud/daemon/gen/go/aelion/cloud/v2/types"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/config"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/fsperm"
)

func TestImageCacheKey_Deterministic(t *testing.T) {
	key1 := imageCacheKey(cloudv2.ServerSoftware_SERVER_SOFTWARE_PAPER, "1.21.4", "tpl-1")
	key2 := imageCacheKey(cloudv2.ServerSoftware_SERVER_SOFTWARE_PAPER, "1.21.4", "tpl-1")
	if key1 != key2 {
		t.Errorf("imageCacheKey not deterministic: %q != %q", key1, key2)
	}
}

func TestImageCacheKey_DifferentInputs(t *testing.T) {
	key1 := imageCacheKey(cloudv2.ServerSoftware_SERVER_SOFTWARE_PAPER, "1.21.4", "tpl-1")
	key2 := imageCacheKey(cloudv2.ServerSoftware_SERVER_SOFTWARE_VELOCITY, "1.21.4", "tpl-1")
	key3 := imageCacheKey(cloudv2.ServerSoftware_SERVER_SOFTWARE_PAPER, "1.21.3", "tpl-1")
	key4 := imageCacheKey(cloudv2.ServerSoftware_SERVER_SOFTWARE_PAPER, "1.21.4", "tpl-2")

	keys := []string{key1, key2, key3, key4}
	seen := make(map[string]bool)
	for _, k := range keys {
		if seen[k] {
			t.Errorf("duplicate cache key: %q", k)
		}
		seen[k] = true
	}
}

func TestImageCacheKey_Length(t *testing.T) {
	key := imageCacheKey(cloudv2.ServerSoftware_SERVER_SOFTWARE_PAPER, "1.21.4", "")
	if len(key) != 32 {
		t.Errorf("cache key length = %d, want 32 (hex of 16 bytes)", len(key))
	}
}

func TestHasCachedImage_MissingDir(t *testing.T) {
	setupTestConfig(t)
	if hasCachedImage("nonexistent-key") {
		t.Error("hasCachedImage() returned true for nonexistent key")
	}
}

func TestHasCachedImage_DirExistsNoMeta(t *testing.T) {
	setupTestConfig(t)
	key := "test-key-no-meta"
	dir := cachedImagePath(key)
	if err := fsperm.MkdirAll(dir); err != nil {
		t.Fatal(err)
	}

	if hasCachedImage(key) {
		t.Error("hasCachedImage() returned true without .ae meta file")
	}
}

func TestHasCachedImage_FullCache(t *testing.T) {
	setupTestConfig(t)
	key := "test-key-full"
	dir := cachedImagePath(key)
	if err := fsperm.MkdirAll(dir); err != nil {
		t.Fatal(err)
	}
	if err := fsperm.WriteFile(cachedImageMetaPath(key), []byte(`{"key":"test"}`)); err != nil {
		t.Fatal(err)
	}

	if !hasCachedImage(key) {
		t.Error("hasCachedImage() returned false for valid cache entry")
	}
}

func TestSaveAndRestoreFromCache_RoundTrip(t *testing.T) {
	setupTestConfig(t)

	// Create a source server directory.
	srcDir := filepath.Join(config.C.Paths.Servers, "src-server")
	if err := fsperm.MkdirAll(srcDir); err != nil {
		t.Fatal(err)
	}
	if err := fsperm.WriteFile(filepath.Join(srcDir, "server.jar"), []byte("jar-content")); err != nil {
		t.Fatal(err)
	}
	if err := fsperm.MkdirAll(filepath.Join(srcDir, "plugins")); err != nil {
		t.Fatal(err)
	}
	if err := fsperm.WriteFile(filepath.Join(srcDir, "plugins", "plugin.jar"), []byte("plugin-data")); err != nil {
		t.Fatal(err)
	}
	// Per-instance files should be excluded from cache.
	if err := fsperm.WriteFile(filepath.Join(srcDir, ".aelion-server.ae"), []byte("instance-meta")); err != nil {
		t.Fatal(err)
	}
	if err := fsperm.WriteFile(filepath.Join(srcDir, ".aelion-environment.ae"), []byte("instance-env")); err != nil {
		t.Fatal(err)
	}
	// Worlds / logs must not be cached (Paper migration + Windows rename failures).
	if err := fsperm.MkdirAll(filepath.Join(srcDir, "world", "region")); err != nil {
		t.Fatal(err)
	}
	if err := fsperm.WriteFile(filepath.Join(srcDir, "world", "level.dat"), []byte("world-data")); err != nil {
		t.Fatal(err)
	}
	if err := fsperm.MkdirAll(filepath.Join(srcDir, "logs")); err != nil {
		t.Fatal(err)
	}
	if err := fsperm.WriteFile(filepath.Join(srcDir, "logs", "latest.log"), []byte("log")); err != nil {
		t.Fatal(err)
	}

	key := "roundtrip-key"
	req := SetupRequest{
		ServerID: "src-server",
		Software: cloudv2.ServerSoftware_SERVER_SOFTWARE_PAPER,
		Version:  "1.21.4",
	}

	// Save to cache.
	if err := saveToCache(key, req, srcDir); err != nil {
		t.Fatalf("saveToCache() unexpected error: %v", err)
	}

	if !hasCachedImage(key) {
		t.Fatal("cache entry not found after save")
	}

	// Verify meta file.
	metaData, _ := os.ReadFile(cachedImageMetaPath(key))
	var meta imageCacheMeta
	if err := json.Unmarshal(metaData, &meta); err != nil {
		t.Fatal(err)
	}
	if meta.Key != key {
		t.Errorf("meta.Key = %q, want %q", meta.Key, key)
	}
	if meta.Version != "1.21.4" {
		t.Errorf("meta.Version = %q, want %q", meta.Version, "1.21.4")
	}

	// Restore to a new directory.
	destDir := filepath.Join(config.C.Paths.Servers, "dst-server")
	if err := restoreFromCache(key, destDir); err != nil {
		t.Fatalf("restoreFromCache() unexpected error: %v", err)
	}

	// Verify restored files.
	data, err := os.ReadFile(filepath.Join(destDir, "server.jar"))
	if err != nil || string(data) != "jar-content" {
		t.Error("server.jar not restored correctly")
	}
	data, err = os.ReadFile(filepath.Join(destDir, "plugins", "plugin.jar"))
	if err != nil || string(data) != "plugin-data" {
		t.Error("plugins/plugin.jar not restored correctly")
	}

	// Per-instance files should NOT be in the restored directory.
	if _, err := os.Stat(filepath.Join(destDir, ".aelion-server.ae")); err == nil {
		t.Error(".aelion-server.ae should be excluded from cache")
	}
	if _, err := os.Stat(filepath.Join(destDir, ".aelion-environment.ae")); err == nil {
		t.Error(".aelion-environment.ae should be excluded from cache")
	}
	if _, err := os.Stat(filepath.Join(destDir, "world")); err == nil {
		t.Error("world/ should be excluded from group golden image cache")
	}
	if _, err := os.Stat(filepath.Join(destDir, "logs")); err == nil {
		t.Error("logs/ should be excluded from group golden image cache")
	}
}

func TestCopyDirSelective_SkipsPerInstanceFiles(t *testing.T) {
	src := t.TempDir()
	dest := t.TempDir()

	if err := fsperm.WriteFile(filepath.Join(src, "server.jar"), []byte("jar")); err != nil {
		t.Fatal(err)
	}
	if err := fsperm.WriteFile(filepath.Join(src, ".aelion-server.ae"), []byte("meta")); err != nil {
		t.Fatal(err)
	}
	if err := fsperm.WriteFile(filepath.Join(src, ".aelion-environment.ae"), []byte("env")); err != nil {
		t.Fatal(err)
	}
	if err := fsperm.WriteFile(filepath.Join(src, ".aelion-runtime.ae"), []byte("runtime")); err != nil {
		t.Fatal(err)
	}
	if err := fsperm.WriteFile(filepath.Join(src, ".aelion-aero.ae"), []byte(`{"token":"x"}`)); err != nil {
		t.Fatal(err)
	}
	if err := fsperm.WriteFile(filepath.Join(src, "aero.ae"), []byte(`{"token":"y"}`)); err != nil {
		t.Fatal(err)
	}
	if err := fsperm.WriteFile(filepath.Join(src, "config.yml"), []byte("cfg")); err != nil {
		t.Fatal(err)
	}

	if err := copyDirSelective(src, dest); err != nil {
		t.Fatalf("copyDirSelective() unexpected error: %v", err)
	}

	// Regular files should be copied.
	if _, err := os.Stat(filepath.Join(dest, "server.jar")); err != nil {
		t.Error("server.jar not copied")
	}
	if _, err := os.Stat(filepath.Join(dest, "config.yml")); err != nil {
		t.Error("config.yml not copied")
	}

	// Per-instance files should be skipped.
	for _, name := range []string{".aelion-server.ae", ".aelion-environment.ae", ".aelion-runtime.ae", ".aelion-aero.ae", "aero.ae"} {
		if _, err := os.Stat(filepath.Join(dest, name)); err == nil {
			t.Errorf("%s should have been skipped", name)
		}
	}
}

func TestPurgeImageCache_RemovesAll(t *testing.T) {
	setupTestConfig(t)

	// Create some cache entries.
	dir := groupImageCacheDir()
	if err := fsperm.MkdirAll(filepath.Join(dir, "key1")); err != nil {
		t.Fatal(err)
	}
	if err := fsperm.WriteFile(filepath.Join(dir, "key1.ae"), []byte("{}")); err != nil {
		t.Fatal(err)
	}
	if err := fsperm.MkdirAll(filepath.Join(dir, "key2")); err != nil {
		t.Fatal(err)
	}
	if err := fsperm.WriteFile(filepath.Join(dir, "key2.ae"), []byte("{}")); err != nil {
		t.Fatal(err)
	}

	if err := PurgeImageCache(); err != nil {
		t.Fatalf("PurgeImageCache() unexpected error: %v", err)
	}

	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Error("cache directory still exists after purge")
	}
}

func TestPurgeImageCache_NoopWhenEmpty(t *testing.T) {
	setupTestConfig(t)
	// Should not error when cache dir doesn't exist.
	if err := PurgeImageCache(); err != nil {
		t.Fatalf("PurgeImageCache() unexpected error: %v", err)
	}
}

func TestPurgeImageCacheForTemplate_RemovesMatchingEntries(t *testing.T) {
	setupTestConfig(t)

	dir := groupImageCacheDir()
	if err := fsperm.MkdirAll(dir); err != nil {
		t.Fatal(err)
	}

	// Create two cache entries: one for tpl-target, one for tpl-other.
	meta1 := imageCacheMeta{Key: "key1", TemplateID: "tpl-target"}
	meta2 := imageCacheMeta{Key: "key2", TemplateID: "tpl-other"}
	raw1, _ := json.Marshal(meta1)
	raw2, _ := json.Marshal(meta2)

	if err := fsperm.MkdirAll(filepath.Join(dir, "key1")); err != nil {
		t.Fatal(err)
	}
	if err := fsperm.WriteFile(filepath.Join(dir, "key1.ae"), raw1); err != nil {
		t.Fatal(err)
	}
	if err := fsperm.MkdirAll(filepath.Join(dir, "key2")); err != nil {
		t.Fatal(err)
	}
	if err := fsperm.WriteFile(filepath.Join(dir, "key2.ae"), raw2); err != nil {
		t.Fatal(err)
	}

	PurgeImageCacheForTemplate("tpl-target")

	// key1 should be removed.
	if _, err := os.Stat(filepath.Join(dir, "key1")); err == nil {
		t.Error("key1 directory should have been removed")
	}
	if _, err := os.Stat(filepath.Join(dir, "key1.ae")); err == nil {
		t.Error("key1.ae meta should have been removed")
	}

	// key2 should remain.
	if _, err := os.Stat(filepath.Join(dir, "key2")); err != nil {
		t.Error("key2 directory should still exist")
	}
	if _, err := os.Stat(filepath.Join(dir, "key2.ae")); err != nil {
		t.Error("key2.ae meta should still exist")
	}
}
