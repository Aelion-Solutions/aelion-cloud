package provision

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/config"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/fsperm"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/template"
	cloudv2 "github.com/Aelion-Solutions/aelion-cloud/gen/go/aelion/cloud/v2/types"
)

const testImageBytes = 400 * 1024

func setupPruneTest(t *testing.T, maxMB, maxAgeHours int) {
	t.Helper()
	setupTestConfig(t)
	orig := config.C.ImageCache
	t.Cleanup(func() { config.C.ImageCache = orig })
	config.C.ImageCache = config.ImageCacheConfig{MaxSizeMB: maxMB, MaxAgeHours: maxAgeHours}
}

func syncTestTemplate(t *testing.T, id, checksum string) {
	t.Helper()
	res := template.Default.SyncTemplateStream(template.CachedTemplateManifest{
		TemplateID: id, TemplateName: id, Checksum: checksum, EntryPointJar: "entry.jar",
	}, nil)
	if !res.Success {
		t.Fatalf("sync template: %s", res.Error)
	}
	if err := fsperm.WriteFile(filepath.Join(config.C.Paths.Templates, id, "entry.jar"), []byte(checksum)); err != nil {
		t.Fatal(err)
	}
}

// addCachedImage saves a ~400 KB image for the template's current checksum, last used idle ago.
func addCachedImage(t *testing.T, key, templateID string, idle time.Duration) {
	t.Helper()
	src := t.TempDir()
	if err := os.WriteFile(filepath.Join(src, "server.jar"), bytes.Repeat([]byte("x"), testImageBytes), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := saveToCache(key, SetupRequest{TemplateID: templateID}, src); err != nil {
		t.Fatal(err)
	}
	used := time.Now().Add(-idle)
	if err := os.Chtimes(cachedImageMetaPath(key), used, used); err != nil {
		t.Fatal(err)
	}
}

func assertCached(t *testing.T, want map[string]bool) {
	t.Helper()
	for key, cached := range want {
		if got := hasCachedImage(key); got != cached {
			t.Errorf("hasCachedImage(%q) = %v, want %v", key, got, cached)
		}
		if _, err := os.Stat(cachedImagePath(key)); (err == nil) != cached {
			t.Errorf("image directory %q present = %v, want %v", key, err == nil, cached)
		}
	}
}

func TestPruneImageCache_SizeLimitRemovesLeastRecentlyUsed(t *testing.T) {
	setupPruneTest(t, 1, 0)
	addCachedImage(t, "oldest", "", 4*time.Hour)
	addCachedImage(t, "older", "", 3*time.Hour)
	addCachedImage(t, "newer", "", 2*time.Hour)
	addCachedImage(t, "newest", "", time.Hour)
	// A restore makes the oldest image the most recently used one.
	if err := restoreFromCache("oldest", t.TempDir()); err != nil {
		t.Fatal(err)
	}

	pruneImageCache(context.Background(), "")

	assertCached(t, map[string]bool{"oldest": true, "older": false, "newer": false, "newest": true})
}

func TestPruneImageCache_SizeLimitRemovesSupersededBeforeCurrent(t *testing.T) {
	setupPruneTest(t, 1, 0)
	syncTestTemplate(t, "tpl", "v1")
	addCachedImage(t, "superseded", "tpl", time.Hour)
	syncTestTemplate(t, "tpl", "v2")
	addCachedImage(t, "current-a", "tpl", 5*time.Hour)
	addCachedImage(t, "current-b", "tpl", 4*time.Hour)

	pruneImageCache(context.Background(), "")

	assertCached(t, map[string]bool{"superseded": false, "current-a": true, "current-b": true})
}

func TestPruneImageCache_AgeLimitOnlyExpiresSuperseded(t *testing.T) {
	setupPruneTest(t, 0, 24)
	syncTestTemplate(t, "tpl", "v1")
	addCachedImage(t, "superseded-old", "tpl", 25*time.Hour)
	addCachedImage(t, "superseded-recent", "tpl", 23*time.Hour)
	syncTestTemplate(t, "tpl", "v2")
	addCachedImage(t, "current-old", "tpl", 1000*time.Hour)

	pruneImageCache(context.Background(), "")

	assertCached(t, map[string]bool{"superseded-old": false, "superseded-recent": true, "current-old": true})
}

func TestPruneImageCache_NeverRemovesImageInUse(t *testing.T) {
	setupPruneTest(t, 1, 1)
	syncTestTemplate(t, "tpl", "v1")
	addCachedImage(t, "in-use", "tpl", 100*time.Hour)
	addCachedImage(t, "idle", "tpl", 50*time.Hour)
	syncTestTemplate(t, "tpl", "v2")
	addCachedImage(t, "current-a", "tpl", time.Hour)
	addCachedImage(t, "current-b", "tpl", time.Hour)

	// Hold the read lock the way restoreFromCache does while it copies.
	lk, release := acquireCacheLock("in-use")
	lk.mu.RLock()
	pruneImageCache(context.Background(), "")
	lk.mu.RUnlock()
	release()
	if !hasCachedImage("in-use") {
		t.Fatal("image was removed while a restore was reading it")
	}
	assertCached(t, map[string]bool{"idle": false})

	pruneImageCache(context.Background(), "")
	assertCached(t, map[string]bool{"in-use": false})
}

func TestRemoveCachedImage_SkipsImageUsedAfterListing(t *testing.T) {
	setupPruneTest(t, 1, 0)
	addCachedImage(t, "key", "", time.Hour)
	images, err := listCachedImages()
	if err != nil || len(images) != 1 {
		t.Fatalf("listCachedImages() = %+v, %v", images, err)
	}
	if err := restoreFromCache("key", t.TempDir()); err != nil {
		t.Fatal(err)
	}

	removed, err := removeCachedImage(images[0])
	if err != nil || removed {
		t.Fatalf("removeCachedImage() = %v, %v; want the image kept", removed, err)
	}
	assertCached(t, map[string]bool{"key": true})
}

func TestPruneImageCache_ZeroLimitsKeepEverything(t *testing.T) {
	setupPruneTest(t, 0, 0)
	addCachedImage(t, "a", "gone-template", 1000*time.Hour)
	pruneImageCache(context.Background(), "")
	assertCached(t, map[string]bool{"a": true})
}

func TestPruneImageCache_RemovesOnlyStaleStagingLeftovers(t *testing.T) {
	setupPruneTest(t, 1, 0)
	old := time.Now().Add(-2 * staleCacheTempMaxAge)
	for _, name := range []string{".stage-k-1", ".old-k-1", ".stage-k-active"} {
		if err := fsperm.MkdirAll(filepath.Join(groupImageCacheDir(), name)); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{".stage-k-1", ".old-k-1"} {
		if err := os.Chtimes(filepath.Join(groupImageCacheDir(), name), old, old); err != nil {
			t.Fatal(err)
		}
	}

	pruneImageCache(context.Background(), "")

	entries, err := os.ReadDir(groupImageCacheDir())
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != ".stage-k-active" {
		t.Fatalf("cache dir = %v, want only .stage-k-active", entries)
	}
}

func TestSetupServer_GroupSavePrunesCacheAndKeepsServerFiles(t *testing.T) {
	setupPruneTest(t, 1, 1)
	mgr := &Manager{inProgress: make(map[string]struct{})}
	setup := func(serverID string) string {
		t.Helper()
		req := SetupRequest{
			ServerID: serverID, Name: serverID, Version: "1.21.4", TemplateID: "tpl",
			Software:       cloudv2.ServerSoftware_SERVER_SOFTWARE_PAPER,
			ManagementType: cloudv2.ServerManagementType_SERVER_MANAGEMENT_TYPE_GROUP,
		}
		if res := mgr.SetupServer(req); !res.Success {
			t.Fatalf("SetupServer(%s): %s", serverID, res.Error)
		}
		return imageCacheKey(req.Software, req.Version, req.TemplateID, req.CustomJarURL)
	}

	syncTestTemplate(t, "tpl", "v1")
	keyV1 := setup("grp-1")
	idleSince := time.Now().Add(-2 * time.Hour)
	if err := os.Chtimes(cachedImageMetaPath(keyV1), idleSince, idleSince); err != nil {
		t.Fatal(err)
	}
	syncTestTemplate(t, "tpl", "v2")
	keyV2 := setup("grp-2")

	if keyV1 == keyV2 {
		t.Fatal("template change did not change the cache key")
	}
	assertCached(t, map[string]bool{keyV1: false, keyV2: true})
	// The server provisioned from the removed image owns a full copy.
	data, err := os.ReadFile(filepath.Join(config.C.Paths.Servers, "grp-1", "entry.jar"))
	if err != nil || string(data) != "v1" {
		t.Fatalf("grp-1 entry.jar = %q, %v", data, err)
	}
}

func TestStartImageCacheJanitor_PrunesExistingBacklog(t *testing.T) {
	setupPruneTest(t, 1, 0)
	for _, key := range []string{"a", "b", "c", "d"} {
		addCachedImage(t, key, "", time.Hour)
	}
	stop := StartImageCacheJanitor(context.Background(), time.Hour)
	defer stop()

	deadline := time.Now().Add(5 * time.Second)
	for {
		images, err := listCachedImages()
		if err != nil {
			t.Fatal(err)
		}
		if len(images) == 2 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("janitor left %d images, want 2", len(images))
		}
		time.Sleep(10 * time.Millisecond)
	}
}
