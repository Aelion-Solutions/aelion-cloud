package templates

import (
	"os"
	"path/filepath"
	"testing"
)

func TestBuildTemplateArchiveRoundTrip(t *testing.T) {
	StorageDir = t.TempDir()
	templateID := "tpl-archive"
	root := filepath.Join(StorageDir, templateID)
	if err := os.MkdirAll(filepath.Join(root, "plugins"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "server.jar"), []byte("jar"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "plugins", "WorldEdit.jar"), []byte("plugin"), 0o644); err != nil {
		t.Fatal(err)
	}
	checksum := ComputeManifestChecksum([]FileMeta{
		{Path: "server.jar", Checksum: "abc", IsDirectory: false},
	})
	path1, err := BuildTemplateArchive(templateID, checksum)
	if err != nil || path1 == "" {
		t.Fatalf("first build: path=%q err=%v", path1, err)
	}
	path2, err := BuildTemplateArchive(templateID, checksum)
	if err != nil || path2 != path1 {
		t.Fatalf("cache miss on second build: %q vs %q err=%v", path2, path1, err)
	}
	info, err := os.Stat(path1)
	if err != nil || info.Size() == 0 {
		t.Fatalf("archive stat: %v size=%d", err, info.Size())
	}
}
