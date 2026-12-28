package file

import (
	"archive/zip"
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/config"
)

func withTempServers(t *testing.T) (serverID string, cleanup func()) {
	t.Helper()
	root := t.TempDir()
	prev := config.C
	config.C.Paths.Servers = root
	serverID = "srv-test"
	if err := os.MkdirAll(filepath.Join(root, serverID), 0o755); err != nil {
		t.Fatal(err)
	}
	return serverID, func() { config.C = prev }
}

func TestRecursiveCopy(t *testing.T) {
	serverID, cleanup := withTempServers(t)
	defer cleanup()
	m := &Manager{}
	base := m.Root(serverID)
	if err := os.MkdirAll(filepath.Join(base, "plugins", "nested"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(base, "plugins", "a.jar"), []byte("jar"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(base, "plugins", "nested", "b.txt"), []byte("txt"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := m.CopyFile(serverID, "plugins", "plugins-bak"); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(base, "plugins-bak", "nested", "b.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "txt" {
		t.Fatalf("got %q", data)
	}
}

func TestWriteReadChunkRoundTrip(t *testing.T) {
	serverID, cleanup := withTempServers(t)
	defer cleanup()
	m := &Manager{}
	payload := bytes.Repeat([]byte("abc"), 1000)
	half := len(payload) / 2
	if err := m.WriteChunk(serverID, "data.bin", 0, payload[:half], false); err != nil {
		t.Fatal(err)
	}
	if err := m.WriteChunk(serverID, "data.bin", int64(half), payload[half:], true); err != nil {
		t.Fatal(err)
	}
	chunk, err := m.ReadChunk(serverID, "data.bin", 0, int64(len(payload)))
	if err != nil {
		t.Fatal(err)
	}
	if !chunk.EOF || chunk.TotalSize != int64(len(payload)) {
		t.Fatalf("chunk=%+v", chunk)
	}
}

func TestExtractZipPathTraversalRejected(t *testing.T) {
	serverID, cleanup := withTempServers(t)
	defer cleanup()
	m := &Manager{}
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	w, err := zw.Create("../escape.txt")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write([]byte("evil")); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	err = m.ExtractZip(serverID, "", buf.Bytes(), false)
	if err == nil {
		t.Fatal("expected path traversal rejection")
	}
}

func TestCompressAndExtract(t *testing.T) {
	serverID, cleanup := withTempServers(t)
	defer cleanup()
	m := &Manager{}
	base := m.Root(serverID)
	if err := os.WriteFile(filepath.Join(base, "hello.txt"), []byte("hi"), 0o644); err != nil {
		t.Fatal(err)
	}
	name, data, err := m.Compress(serverID, []string{"hello.txt"})
	if err != nil {
		t.Fatal(err)
	}
	if name == "" || len(data) == 0 {
		t.Fatal("empty zip")
	}
	if err := m.Mkdir(serverID, "out"); err != nil {
		t.Fatal(err)
	}
	if err := m.ExtractZip(serverID, "out", data, false); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Join(base, "out", "hello.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "hi" {
		t.Fatalf("got %q", got)
	}
}

func TestExtractZipClearExisting(t *testing.T) {
	serverID, cleanup := withTempServers(t)
	defer cleanup()
	m := &Manager{}
	base := m.Root(serverID)
	if err := m.Mkdir(serverID, "out"); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(base, "out", "stale.txt"), []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(base, "hello.txt"), []byte("hi"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, data, err := m.Compress(serverID, []string{"hello.txt"})
	if err != nil {
		t.Fatal(err)
	}
	if err := m.ExtractZip(serverID, "out", data, true); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(base, "out", "stale.txt")); !os.IsNotExist(err) {
		t.Fatal("expected stale.txt removed")
	}
	got, err := os.ReadFile(filepath.Join(base, "out", "hello.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "hi" {
		t.Fatalf("got %q", got)
	}
}

func TestSymlinkParentEscapeBlocked(t *testing.T) {
	serverID, cleanup := withTempServers(t)
	defer cleanup()
	m := &Manager{}
	base := m.Root(serverID)

	outside := t.TempDir()
	pluginsDir := filepath.Join(base, "plugins")
	if err := os.MkdirAll(pluginsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	linkPath := filepath.Join(pluginsDir, "escape")
	if err := os.Symlink(outside, linkPath); err != nil {
		t.Skipf("symlinks unavailable in test environment: %v", err)
	}

	if err := os.WriteFile(filepath.Join(base, "ok.txt"), []byte("ok"), 0o644); err != nil {
		t.Fatal(err)
	}

	if _, err := m.ResolvePath(serverID, "plugins/escape/newfile.txt"); err == nil {
		t.Fatal("expected ResolvePath through symlinked parent to fail")
	}
	if err := m.WriteFile(serverID, "plugins/escape/nested/pwn.txt", "evil", "utf-8"); err == nil {
		t.Fatal("expected WriteFile through symlinked parent to fail")
	}
	if err := m.WriteChunk(serverID, "plugins/escape/pwn.bin", 0, []byte("evil"), true); err == nil {
		t.Fatal("expected WriteChunk through symlinked parent to fail")
	}
	if err := m.Mkdir(serverID, "plugins/escape/sub/dir"); err == nil {
		t.Fatal("expected Mkdir through symlinked parent to fail")
	}
	if err := m.MoveFile(serverID, "ok.txt", "plugins/escape/moved.txt"); err == nil {
		t.Fatal("expected MoveFile through symlinked parent to fail")
	}
	if err := m.CopyFile(serverID, "ok.txt", "plugins/escape/copied.txt"); err == nil {
		t.Fatal("expected CopyFile through symlinked parent to fail")
	}

	entries, err := os.ReadDir(outside)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Fatalf("expected outside dir untouched, found %d entries", len(entries))
	}
}
