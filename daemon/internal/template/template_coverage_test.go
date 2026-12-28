package template

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/config"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/fsperm"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/log"
)

func sha256Hex(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func newTestTemplateManager(t *testing.T) (*Manager, string) {
	t.Helper()
	log.InitTest()
	orig := config.C.Paths.Templates
	t.Cleanup(func() { config.C.Paths.Templates = orig })
	dir := filepath.Join(t.TempDir(), "templates")
	config.C.Paths.Templates = dir
	return &Manager{syncInProgress: make(map[string]struct{})}, dir
}

func syncTemplateForTest(mgr *Manager, manifest CachedTemplateManifest, fileData map[string][]byte) SyncResult {
	return mgr.SyncTemplateStream(manifest, func(relPath string, dst io.Writer) error {
		data, ok := fileData[relPath]
		if !ok {
			return fmt.Errorf("missing file data for: %s", relPath)
		}
		_, err := dst.Write(data)
		return err
	})
}

func TestSyncTemplate_FullLifecycleAndProgress(t *testing.T) {
	mgr, _ := newTestTemplateManager(t)
	var stages []string
	mgr.SetProgressHandler(func(p SyncProgress) {
		stages = append(stages, p.Stage)
	})

	file1 := []byte("eula=true\n")
	file2 := []byte("plugin-bytes")
	manifest := CachedTemplateManifest{
		TemplateID:   "tpl-lobby",
		TemplateName: "Lobby",
		Version:      "2.0.0",
		Checksum:     "chk-v2",
		Files: []CachedTemplateFile{
			{Path: "plugins", IsDirectory: true},
			{Path: "eula.txt", Size: int64(len(file1)), Checksum: sha256Hex(file1)},
			{Path: "plugins/a.jar", Size: int64(len(file2)), Checksum: sha256Hex(file2)},
		},
	}

	res := syncTemplateForTest(mgr, manifest, map[string][]byte{
		"eula.txt":      file1,
		"plugins/a.jar": file2,
	})
	if !res.Success {
		t.Fatalf("SyncTemplateStream failed: %s", res.Error)
	}
	if len(stages) < 4 || stages[len(stages)-1] != "complete" {
		t.Fatalf("unexpected progress stages: %v", stages)
	}
	if !mgr.HasTemplate("tpl-lobby") {
		t.Fatal("expected HasTemplate true")
	}
	if mgr.IsOutdated("tpl-lobby", "chk-v2") {
		t.Fatal("expected IsOutdated false for matching checksum")
	}
	if !mgr.IsOutdated("tpl-lobby", "chk-v3") {
		t.Fatal("expected IsOutdated true for differing checksum")
	}
	if !mgr.IsOutdated("missing-tpl", "chk-v2") {
		t.Fatal("expected IsOutdated true for missing template")
	}

	gotManifest, err := mgr.GetManifest("tpl-lobby")
	if err != nil || gotManifest.TemplateName != "Lobby" {
		t.Fatalf("GetManifest = %+v err=%v", gotManifest, err)
	}

	// ListCached returns valid entry, skips plain files, and skips unreadable dirs without deleting them.
	if err := fsperm.WriteFile(filepath.Join(config.C.Paths.Templates, "stray.txt"), []byte("x")); err != nil {
		t.Fatal(err)
	}
	corruptDir := filepath.Join(config.C.Paths.Templates, "corrupt-tpl")
	if err := fsperm.MkdirAll(corruptDir); err != nil {
		t.Fatal(err)
	}
	if err := fsperm.WriteFile(filepath.Join(corruptDir, ".manifest.ae"), []byte("{bad")); err != nil {
		t.Fatal(err)
	}

	cached := mgr.ListCached()
	if len(cached) != 1 || cached[0].TemplateID != "tpl-lobby" {
		t.Fatalf("ListCached = %+v", cached)
	}
	if _, err := os.Stat(corruptDir); err != nil {
		t.Fatalf("read-only ListCached must not delete unreadable template dir: %v", err)
	}

	// DeleteTemplate rejects invalid IDs and removes valid template.
	for _, bad := range []string{"", "  ", "../escape", "a/b", `a\b`} {
		if del := mgr.DeleteTemplate(bad); del.Success {
			t.Errorf("DeleteTemplate(%q) should fail", bad)
		}
	}
	if del := mgr.DeleteTemplate("tpl-lobby"); !del.Success {
		t.Fatalf("DeleteTemplate valid failed: %s", del.Error)
	}
	if mgr.HasTemplate("tpl-lobby") {
		t.Fatal("template should not exist after DeleteTemplate")
	}
}

func TestSyncTemplate_ErrorBranches(t *testing.T) {
	mgr, _ := newTestTemplateManager(t)

	// Missing file data.
	res := syncTemplateForTest(mgr, CachedTemplateManifest{
		TemplateID: "tpl-missing",
		Files:      []CachedTemplateFile{{Path: "missing.txt", Checksum: "abc"}},
	}, map[string][]byte{})
	if res.Success || !strings.Contains(res.Error, "missing file data") {
		t.Fatalf("missing file data: %+v", res)
	}

	// Checksum mismatch.
	res = syncTemplateForTest(mgr, CachedTemplateManifest{
		TemplateID: "tpl-bad-chk",
		Files:      []CachedTemplateFile{{Path: "a.txt", Checksum: "wrong"}},
	}, map[string][]byte{"a.txt": []byte("hello")})
	if res.Success || !strings.Contains(res.Error, "checksum mismatch") {
		t.Fatalf("checksum mismatch: %+v", res)
	}

	// Concurrent sync already in progress.
	mgr.syncInProgress["tpl-busy"] = struct{}{}
	res = syncTemplateForTest(mgr, CachedTemplateManifest{TemplateID: "tpl-busy"}, map[string][]byte{})
	delete(mgr.syncInProgress, "tpl-busy")
	if res.Success || !strings.Contains(res.Error, "already in progress") {
		t.Fatalf("busy sync: %+v", res)
	}

	// FailSync emits error stage.
	var last SyncProgress
	mgr.SetProgressHandler(func(p SyncProgress) { last = p })
	failRes := mgr.FailSync("tpl-fail", "network error")
	if failRes.Success || failRes.Error != "network error" || last.Stage != "error" {
		t.Fatalf("FailSync: res=%+v last=%+v", failRes, last)
	}
}

func TestSyncTemplateFromArchive_ErrorsAndDirectories(t *testing.T) {
	mgr, _ := newTestTemplateManager(t)

	// Corrupt gzip archive.
	res := mgr.SyncTemplateFromArchive(CachedTemplateManifest{TemplateID: "tpl-bad-gz"}, bytes.NewReader([]byte("not-gzip")))
	if res.Success {
		t.Fatal("expected corrupt gzip error")
	}

	// Missing file after extract.
	arch := buildManifestArchive(t, map[string]string{"present.txt": "ok"})
	res = mgr.SyncTemplateFromArchive(CachedTemplateManifest{
		TemplateID: "tpl-missing-file",
		Files: []CachedTemplateFile{
			{Path: "empty-dir", IsDirectory: true},
			{Path: "absent.txt", Checksum: "abc"},
		},
	}, arch)
	if res.Success || !strings.Contains(res.Error, "missing file after extract") {
		t.Fatalf("missing file after extract: %+v", res)
	}

	// Checksum mismatch after extract.
	arch2 := buildManifestArchive(t, map[string]string{"server.jar": "bytes"})
	res = mgr.SyncTemplateFromArchive(CachedTemplateManifest{
		TemplateID: "tpl-bad-arch-chk",
		Files: []CachedTemplateFile{
			{Path: "server.jar", Checksum: "bad"},
		},
	}, arch2)
	if res.Success || !strings.Contains(res.Error, "checksum mismatch") {
		t.Fatalf("archive checksum mismatch: %+v", res)
	}
}
