package template

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/config"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/log"
)

func TestSyncTemplateStreamAndReadLock(t *testing.T) {
	log.Init()
	origTemplates := config.C.Paths.Templates
	config.C.Paths.Templates = t.TempDir()
	t.Cleanup(func() { config.C.Paths.Templates = origTemplates })

	mgr := &Manager{
		syncInProgress: make(map[string]struct{}),
		keyLocks:       make(map[string]*refTemplateRWMutex),
	}

	payload := []byte("hello streaming template")
	sum := sha256.Sum256(payload)
	hexSum := hex.EncodeToString(sum[:])

	manifest := CachedTemplateManifest{
		TemplateID:   "tpl-stream-1",
		TemplateName: "StreamTpl",
		Version:      "1.21.4",
		Checksum:     "manifest-1",
		Files: []CachedTemplateFile{
			{Path: "plugins", IsDirectory: true},
			{Path: "plugins/config.yml", Size: int64(len(payload)), Checksum: hexSum},
		},
	}

	res := mgr.SyncTemplateStream(manifest, func(relPath string, dst io.Writer) error {
		if relPath != "plugins/config.yml" {
			return errors.New("unexpected path: " + relPath)
		}
		_, err := dst.Write(payload)
		return err
	})
	if !res.Success {
		t.Fatalf("SyncTemplateStream failed: %s", res.Error)
	}

	got, err := os.ReadFile(filepath.Join(config.C.Paths.Templates, "tpl-stream-1", "plugins", "config.yml"))
	if err != nil || string(got) != string(payload) {
		t.Fatalf("read synced file: got=%q err=%v", string(got), err)
	}

	// Checksum mismatch fails cleanly and preserves previous committed template.
	badManifest := manifest
	badManifest.Checksum = "manifest-bad"
	badManifest.Files = []CachedTemplateFile{
		{Path: "plugins/config.yml", Size: int64(len(payload)), Checksum: "0000bad"},
	}
	resBad := mgr.SyncTemplateStream(badManifest, func(_ string, dst io.Writer) error {
		_, err := dst.Write(payload)
		return err
	})
	if resBad.Success {
		t.Fatal("expected checksum mismatch failure")
	}

	// Fetch error fails cleanly.
	resErr := mgr.SyncTemplateStream(manifest, func(_ string, _ io.Writer) error {
		return errors.New("network drop")
	})
	if resErr.Success {
		t.Fatal("expected fetch error failure")
	}

	// Invalid traversal path fails cleanly.
	travManifest := manifest
	travManifest.Files = []CachedTemplateFile{{Path: "../escape.txt"}}
	resTrav := mgr.SyncTemplateStream(travManifest, func(_ string, _ io.Writer) error { return nil })
	if resTrav.Success {
		t.Fatal("expected traversal rejection")
	}

	// Manifest-only update in place works cleanly.
	metaOnly := CachedTemplateManifest{
		TemplateID:   "tpl-stream-1",
		TemplateName: "StreamTpl",
		Checksum:     "manifest-2",
	}
	if r := mgr.SyncTemplateStream(metaOnly, nil); !r.Success {
		t.Fatalf("manifest-only SyncTemplateStream failed: %s", r.Error)
	}

	// WithTemplateReadLock allows concurrent readers and serializes with DeleteTemplate.
	if err := mgr.WithTemplateReadLock("", func() error { return nil }); err != nil {
		t.Fatalf("empty templateID read lock: %v", err)
	}
	if err := mgr.WithTemplateReadLock("tpl-stream-1", func() error {
		_, err := os.Stat(filepath.Join(config.C.Paths.Templates, "tpl-stream-1", ".manifest.ae"))
		return err
	}); err != nil {
		t.Fatalf("WithTemplateReadLock: %v", err)
	}

	// Ref-counted keyLocks must evict idle entries so map size stays bounded.
	mgr.mu.Lock()
	remainingLocks := len(mgr.keyLocks)
	mgr.mu.Unlock()
	if remainingLocks != 0 {
		t.Fatalf("expected keyLocks evicted to 0 after operations, got %d", remainingLocks)
	}
}
