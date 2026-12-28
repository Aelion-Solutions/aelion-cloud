package file

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/config"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/fsperm"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/log"
)

func TestFileWrapperMethodsAndExtractZipFile(t *testing.T) {
	log.InitTest()
	orig := config.C.Paths.Servers
	t.Cleanup(func() { config.C.Paths.Servers = orig })
	root := t.TempDir()
	config.C.Paths.Servers = root

	m := &Manager{}
	srvID := "srv-wrap"
	if err := fsperm.MkdirAll(filepath.Join(root, srvID)); err != nil {
		t.Fatal(err)
	}
	if err := m.Mkdir(srvID, "dir1"); err != nil {
		t.Fatalf("Mkdir: %v", err)
	}
	if err := m.WriteFile(srvID, "dir1/a.txt", "alpha", "utf-8"); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	entries, err := m.List(srvID, "dir1")
	if err != nil || len(entries) != 1 || entries[0].Name != "a.txt" {
		t.Fatalf("List: entries=%+v err=%v", entries, err)
	}
	content, err := m.ReadFile(srvID, "dir1/a.txt")
	if err != nil || content.Content != "alpha" {
		t.Fatalf("ReadFile: content=%+v err=%v", content, err)
	}
	if err := m.CopyFile(srvID, "dir1/a.txt", "dir1/b.txt"); err != nil {
		t.Fatalf("CopyFile: %v", err)
	}
	if err := m.Rename(srvID, "dir1/b.txt", "dir1/c.txt"); err != nil {
		t.Fatalf("Rename: %v", err)
	}
	if err := m.Remove(srvID, "dir1/c.txt"); err != nil {
		t.Fatalf("Remove: %v", err)
	}

	// Compress directory and extract via ExtractZipFile with clearExisting=true.
	zipName, zipBytes, err := m.Compress(srvID, []string{"dir1"})
	if err != nil || zipName != "dir1.zip" || len(zipBytes) == 0 {
		t.Fatalf("Compress: name=%q len=%d err=%v", zipName, len(zipBytes), err)
	}
	if err := fsperm.WriteFile(filepath.Join(m.Root(srvID), "bundle.zip"), zipBytes); err != nil {
		t.Fatal(err)
	}
	if err := m.WriteFile(srvID, "out/stale.txt", "old", "utf-8"); err != nil {
		t.Fatal(err)
	}
	if err := m.ExtractZipFile(srvID, "out", "bundle.zip", true); err != nil {
		t.Fatalf("ExtractZipFile: %v", err)
	}
	if _, err := os.Stat(filepath.Join(m.Root(srvID), "out", "stale.txt")); !os.IsNotExist(err) {
		t.Fatal("expected stale file cleared")
	}
	if _, err := os.Stat(filepath.Join(m.Root(srvID), "out", "dir1", "a.txt")); err != nil {
		t.Fatalf("expected extracted file: %v", err)
	}

	// Error cases.
	if err := m.ExtractZip(srvID, "out", nil, false); err == nil {
		t.Fatal("expected empty zip error")
	}
	if err := m.ExtractZipFile(srvID, "out", "../escape.zip", false); err == nil {
		t.Fatal("expected traversal ExtractZipFile error")
	}
	if err := m.ExtractZipFile(srvID, "out", "missing.zip", false); err == nil {
		t.Fatal("expected missing ExtractZipFile error")
	}
}
