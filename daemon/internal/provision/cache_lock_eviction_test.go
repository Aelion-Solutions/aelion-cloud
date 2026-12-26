package provision

import (
	"os"
	"path/filepath"
	"sync"
	"testing"

	cloudv2 "github.com/Aelion-Solutions/aelion-cloud/daemon/gen/go/aelion/cloud/v2/types"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/config"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/log"
)

func TestCacheLocksRefCountedEviction(t *testing.T) {
	log.Init()
	origCache := config.C.Paths.Cache
	config.C.Paths.Cache = t.TempDir()
	t.Cleanup(func() { config.C.Paths.Cache = origCache })

	srcDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(srcDir, "server.jar"), []byte("jar-bytes"), 0o600); err != nil {
		t.Fatal(err)
	}

	req := SetupRequest{
		Software:   cloudv2.ServerSoftware_SERVER_SOFTWARE_PAPER,
		Version:    "1.21.4",
		TemplateID: "tpl-evict-1",
	}

	var wg sync.WaitGroup
	for i := 0; i < 6; i++ {
		key := "ephemeral-key-" + string(rune('a'+i))
		wg.Add(1)
		go func(k string) {
			defer wg.Done()
			if err := saveToCache(k, req, srcDir); err != nil {
				t.Errorf("saveToCache(%s): %v", k, err)
				return
			}
			if !hasCachedImage(k) {
				t.Errorf("expected cached image for %s", k)
			}
			dest := t.TempDir()
			if err := restoreFromCache(k, dest); err != nil {
				t.Errorf("restoreFromCache(%s): %v", k, err)
			}
		}(key)
	}
	wg.Wait()

	PurgeImageCacheForTemplate("tpl-evict-1")

	cacheLocksMu.Lock()
	remaining := len(cacheLocks)
	cacheLocksMu.Unlock()
	if remaining != 0 {
		t.Fatalf("expected cacheLocks evicted to 0 after operations, got %d", remaining)
	}
}
