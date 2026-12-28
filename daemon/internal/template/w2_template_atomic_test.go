package template

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/config"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/fsperm"
)

func TestW2TemplateAtomicSwapPreservesExistingOnFailure(t *testing.T) {
	mgr, root := newTestTemplateManager(t)

	goodData := []byte("v1-stable-jar")
	goodManifest := CachedTemplateManifest{
		TemplateID:   "tpl-atomic",
		TemplateName: "Atomic",
		Version:      "1.0.0",
		Checksum:     "chk-v1",
		Files: []CachedTemplateFile{
			{Path: "server.jar", Size: int64(len(goodData)), Checksum: sha256Hex(goodData)},
		},
	}
	if res := syncTemplateForTest(mgr, goodManifest, map[string][]byte{"server.jar": goodData}); !res.Success {
		t.Fatalf("initial SyncTemplateStream: %s", res.Error)
	}

	// Failed archive sync (corrupt gzip) must NOT wipe existing v1 cache.
	if res := mgr.SyncTemplateFromArchive(CachedTemplateManifest{
		TemplateID: "tpl-atomic",
		Version:    "2.0.0",
		Checksum:   "chk-v2",
	}, bytes.NewReader([]byte("corrupt-gzip"))); res.Success {
		t.Fatal("expected corrupt archive sync to fail")
	}
	got, err := os.ReadFile(filepath.Join(root, "tpl-atomic", "server.jar"))
	if err != nil || string(got) != "v1-stable-jar" {
		t.Fatalf("existing cached template damaged after failed archive sync: err=%v got=%q", err, string(got))
	}
	if m, err := mgr.GetManifest("tpl-atomic"); err != nil || m.Checksum != "chk-v1" {
		t.Fatalf("manifest damaged after failed archive sync: m=%+v err=%v", m, err)
	}

	// Failed archive sync (checksum mismatch) must NOT wipe existing v1 cache.
	badArch := buildManifestArchive(t, map[string]string{"server.jar": "tampered"})
	if res := mgr.SyncTemplateFromArchive(CachedTemplateManifest{
		TemplateID: "tpl-atomic",
		Version:    "2.0.0",
		Checksum:   "chk-v2",
		Files: []CachedTemplateFile{
			{Path: "server.jar", Size: 8, Checksum: "expected-different"},
		},
	}, badArch); res.Success {
		t.Fatal("expected checksum mismatch archive sync to fail")
	}
	got, err = os.ReadFile(filepath.Join(root, "tpl-atomic", "server.jar"))
	if err != nil || string(got) != "v1-stable-jar" {
		t.Fatalf("existing cached template damaged after checksum mismatch: err=%v got=%q", err, string(got))
	}

	// Failed SyncTemplateStream (path traversal in manifest) must NOT wipe existing v1 cache.
	if res := syncTemplateForTest(mgr, CachedTemplateManifest{
		TemplateID: "tpl-atomic",
		Files:      []CachedTemplateFile{{Path: "../escape.txt", Checksum: sha256Hex([]byte("x"))}},
	}, map[string][]byte{"../escape.txt": []byte("x")}); res.Success {
		t.Fatal("expected path traversal manifest entry to fail")
	}
	if got, err = os.ReadFile(filepath.Join(root, "tpl-atomic", "server.jar")); err != nil || string(got) != "v1-stable-jar" {
		t.Fatalf("existing cached template damaged after SyncTemplateStream failure: err=%v got=%q", err, string(got))
	}

	// Invalid template IDs rejected cleanly.
	for _, badID := range []string{"../escape", ".hidden", "a/b", `a\b`} {
		if res := mgr.SyncTemplateStream(CachedTemplateManifest{TemplateID: badID}, nil); res.Success {
			t.Errorf("expected invalid templateID %q rejected", badID)
		}
	}

	// ListCached must skip hidden staging directories and templates actively syncing.
	stageDummy := filepath.Join(config.C.Paths.Templates, ".stage-tpl-atomic-12345")
	if err := fsperm.MkdirAll(stageDummy); err != nil {
		t.Fatal(err)
	}
	syncingDir := filepath.Join(config.C.Paths.Templates, "in-flight-tpl")
	if err := fsperm.MkdirAll(syncingDir); err != nil {
		t.Fatal(err)
	}
	mgr.mu.Lock()
	mgr.syncInProgress["in-flight-tpl"] = struct{}{}
	mgr.mu.Unlock()

	cached := mgr.ListCached()
	mgr.mu.Lock()
	delete(mgr.syncInProgress, "in-flight-tpl")
	mgr.mu.Unlock()

	if len(cached) != 1 || cached[0].TemplateID != "tpl-atomic" {
		t.Fatalf("ListCached = %+v, want [tpl-atomic]", cached)
	}
	if _, err := os.Stat(stageDummy); err != nil {
		t.Fatalf("ListCached must not delete active staging dir: %v", err)
	}
	if _, err := os.Stat(syncingDir); err != nil {
		t.Fatalf("ListCached must not delete in-flight syncing dir: %v", err)
	}

	// Manifest-only SyncTemplateStream (no files) on an existing template directory updates
	// .manifest.ae atomically without wiping pre-existing files.
	if res := mgr.SyncTemplateStream(CachedTemplateManifest{
		TemplateID:    "tpl-atomic",
		TemplateName:  "AtomicUpdated",
		Version:       "1.0.1",
		Checksum:      "chk-v1-meta",
		EntryPointJar: "server.jar",
	}, nil); !res.Success {
		t.Fatalf("manifest-only SyncTemplateStream failed: %s", res.Error)
	}
	if got, err := os.ReadFile(filepath.Join(root, "tpl-atomic", "server.jar")); err != nil || string(got) != "v1-stable-jar" {
		t.Fatalf("manifest-only SyncTemplate wiped existing file: err=%v got=%q", err, string(got))
	}
	if m, err := mgr.GetManifest("tpl-atomic"); err != nil || m.EntryPointJar != "server.jar" || m.Checksum != "chk-v1-meta" {
		t.Fatalf("manifest-only SyncTemplate manifest mismatch: m=%+v err=%v", m, err)
	}

	// DeleteTemplate(".") / ("..") must be rejected without wiping the templates cache root.
	for _, badID := range []string{".", "..", "../templates", ".hidden", "a/b"} {
		if res := mgr.DeleteTemplate(badID); res.Success {
			t.Errorf("DeleteTemplate(%q) must fail", badID)
		}
	}
	if _, err := os.Stat(filepath.Join(root, "tpl-atomic", "server.jar")); err != nil {
		t.Fatalf("DeleteTemplate('.') damaged cached templates: %v", err)
	}

	// SyncTemplateFromArchive must reject archives containing extra unmanifested files.
	extraArch := buildManifestArchive(t, map[string]string{
		"server.jar": "v1-stable-jar",
		"sneaky.jar": "unmanifested-payload",
	})
	if res := mgr.SyncTemplateFromArchive(goodManifest, extraArch); res.Success {
		t.Fatal("SyncTemplateFromArchive must reject unmanifested files")
	}

	// SyncTemplateStream must reject non-directory entries with empty checksum.
	emptyChkManifest := CachedTemplateManifest{
		TemplateID: "tpl-empty-chk",
		Files:      []CachedTemplateFile{{Path: "server.jar", Size: 4, Checksum: ""}},
	}
	if res := mgr.SyncTemplateStream(emptyChkManifest, func(_ string, dst io.Writer) error {
		_, err := dst.Write([]byte("data"))
		return err
	}); res.Success {
		t.Fatal("SyncTemplateStream must reject missing checksum")
	}
}
