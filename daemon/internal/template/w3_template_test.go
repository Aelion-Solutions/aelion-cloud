package template

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"os"
	"path/filepath"
	"testing"

	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/config"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/fsperm"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/log"
)

func w3SetupTemplateMgr(t *testing.T) (*Manager, string) {
	t.Helper()
	log.InitTest()
	orig := config.C.Paths.Templates
	t.Cleanup(func() { config.C.Paths.Templates = orig })
	root := t.TempDir()
	config.C.Paths.Templates = root
	return &Manager{syncInProgress: make(map[string]struct{})}, root
}

func TestW3TemplateErrorBranches(t *testing.T) {
	mgr, root := w3SetupTemplateMgr(t)

	// 1. SyncTemplate MkdirAll failure when Templates root is a regular file.
	blocker := filepath.Join(t.TempDir(), "blocker")
	if err := os.WriteFile(blocker, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	config.C.Paths.Templates = blocker
	if res := mgr.SyncTemplateStream(CachedTemplateManifest{TemplateID: "t1"}, nil); res.Success {
		t.Fatal("expected SyncTemplateStream MkdirAll failure")
	}
	if res := mgr.SyncTemplateFromArchive(CachedTemplateManifest{TemplateID: "t1"}, bytes.NewReader(nil)); res.Success {
		t.Fatal("expected SyncTemplateFromArchive failure")
	}
	// ListCached when Templates root is under a file blocker (non-existent -> MkdirAll fails).
	config.C.Paths.Templates = filepath.Join(blocker, "nested")
	if got := mgr.ListCached(); len(got) != 0 {
		t.Fatalf("expected empty ListCached on MkdirAll failure, got %v", got)
	}
	// ListCached non-IsNotExist ReadDir error via NUL byte path.
	config.C.Paths.Templates = filepath.Join(t.TempDir(), "bad\x00templates")
	if got := mgr.ListCached(); len(got) != 0 {
		t.Fatalf("expected empty ListCached on invalid path, got %v", got)
	}
	config.C.Paths.Templates = root

	// 2. SyncTemplateStream directory entry MkdirAll error (manifest writes file "sub" then dir "sub/child").
	res := syncTemplateForTest(mgr, CachedTemplateManifest{
		TemplateID: "t-dir-block",
		Files: []CachedTemplateFile{
			{Path: "sub", Checksum: sha256Hex([]byte("file"))},
			{Path: "sub/child", IsDirectory: true},
		},
	}, map[string][]byte{"sub": []byte("file")})
	if res.Success {
		t.Fatal("expected dir entry MkdirAll failure")
	}

	// 3. SyncTemplateStream file parent MkdirAll error & CreateFile over directory in staged sync.
	res = syncTemplateForTest(mgr, CachedTemplateManifest{
		TemplateID: "t-dir-block",
		Files: []CachedTemplateFile{
			{Path: "sub", Checksum: sha256Hex([]byte("file"))},
			{Path: "sub/file.txt", Checksum: sha256Hex([]byte("hi"))},
		},
	}, map[string][]byte{"sub": []byte("file"), "sub/file.txt": []byte("hi")})
	if res.Success {
		t.Fatal("expected file parent MkdirAll failure")
	}
	res = syncTemplateForTest(mgr, CachedTemplateManifest{
		TemplateID: "t-dir-block",
		Files: []CachedTemplateFile{
			{Path: "asdir", IsDirectory: true},
			{Path: "asdir", Checksum: sha256Hex([]byte("hi"))},
		},
	}, map[string][]byte{"asdir": []byte("hi")})
	if res.Success {
		t.Fatal("expected CreateFile over directory failure")
	}

	// 4. SyncTemplateFromArchive: directory entry MkdirAll blocked by extracted file.
	var archBuf bytes.Buffer
	gz := gzip.NewWriter(&archBuf)
	tw := tar.NewWriter(gz)
	_ = tw.WriteHeader(&tar.Header{Name: "plug", Mode: 0o644, Size: 1})
	_, _ = tw.Write([]byte("x"))
	_ = tw.Close()
	_ = gz.Close()
	res = mgr.SyncTemplateFromArchive(CachedTemplateManifest{
		TemplateID: "t-arch-dir-block",
		Files:      []CachedTemplateFile{{Path: "plug/sub", IsDirectory: true}},
	}, bytes.NewReader(archBuf.Bytes()))
	if res.Success {
		t.Fatal("expected archive dir entry MkdirAll failure")
	}

	// 5. verifyChecksum & fileChecksum errors: missing file and directory.
	if r := mgr.verifyChecksum("t1", filepath.Join(root, "does-not-exist"), "abc", "x"); r == nil || r.Success {
		t.Fatal("expected verifyChecksum error on missing file")
	}
	if _, err := fileChecksum(root); err == nil {
		t.Fatal("expected fileChecksum error on directory")
	}

	// 6. saveManifestAtomic rename failure when .manifest.ae is a directory.
	mDir := filepath.Join(root, "t-manifest-dir")
	_ = fsperm.MkdirAll(filepath.Join(mDir, ".manifest.ae"))
	if res := mgr.saveManifestAtomic("t-manifest-dir", mDir, CachedTemplateManifest{TemplateID: "t-manifest-dir"}, 0); res.Success {
		t.Fatal("expected saveManifestAtomic error when .manifest.ae is a directory")
	}

	// 7. DeleteTemplate RemoveAll error via NUL byte in templateID.
	if res := mgr.DeleteTemplate("bad\x00id"); res.Success {
		t.Fatal("expected DeleteTemplate RemoveAll error on invalid path")
	}
}
