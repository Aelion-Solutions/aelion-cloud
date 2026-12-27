package file

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/config"
)

func TestForwardingSecretProtectedAndOnlineModeBlocked(t *testing.T) {
	for _, p := range []string{"forwarding.secret", "sub/forwarding.secret", "plugins/velocity/forwarding.secret", "FORWARDING.SECRET"} {
		if !IsProtectedInternalPath(p) {
			t.Errorf("IsProtectedInternalPath(%q) = false, want true", p)
		}
	}

	tmp := t.TempDir()
	origServers := config.C.Paths.Servers
	config.C.Paths.Servers = tmp
	t.Cleanup(func() { config.C.Paths.Servers = origServers })

	serverID := "srv-proxy-1"
	srvDir := filepath.Join(tmp, serverID)
	if err := os.MkdirAll(filepath.Join(srvDir, "config"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(srvDir, "config", "paper-global.yml"), []byte("proxies:\n  velocity:\n    enabled: true\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	m := &Manager{}
	if err := m.WriteFile(serverID, "server.properties", "online-mode=true\n", "utf-8"); err != ErrOnlineModeBlocked {
		t.Fatalf("WriteFile online-mode=true behind proxy: got %v, want ErrOnlineModeBlocked", err)
	}
	if err := m.WriteChunk(serverID, "server.properties", 0, []byte("online-mode=true\n"), true); err != ErrOnlineModeBlocked {
		t.Fatalf("WriteChunk online-mode=true behind proxy: got %v, want ErrOnlineModeBlocked", err)
	}
	if err := m.WriteFile(serverID, "server.properties", "online-mode=false\n", "utf-8"); err != nil {
		t.Fatalf("WriteFile online-mode=false behind proxy failed: %v", err)
	}
}

func TestCopyFileRejectsDestinationSymlinks(t *testing.T) {
	tmp := t.TempDir()
	origServers := config.C.Paths.Servers
	config.C.Paths.Servers = tmp
	t.Cleanup(func() { config.C.Paths.Servers = origServers })

	outsideFile := filepath.Join(tmp, "outside-secret.txt")
	if err := os.WriteFile(outsideFile, []byte("ORIGINAL-SECRET"), 0o644); err != nil {
		t.Fatal(err)
	}
	outsideDir := filepath.Join(tmp, "outside-dir")
	if err := os.MkdirAll(outsideDir, 0o755); err != nil {
		t.Fatal(err)
	}

	serverID := "srv-copy-sec"
	srvDir := filepath.Join(tmp, serverID)
	if err := os.MkdirAll(srvDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(srvDir, "src.txt"), []byte("ATTACKER-DATA"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outsideFile, filepath.Join(srvDir, "dest.txt")); err != nil {
		t.Skipf("symlink creation unavailable on host: %v", err)
	}
	if err := os.Symlink(outsideDir, filepath.Join(srvDir, "dstdir")); err != nil {
		t.Skipf("directory symlink creation unavailable on host: %v", err)
	}

	m := &Manager{}
	if err := m.CopyFile(serverID, "src.txt", "dest.txt"); err == nil {
		t.Fatal("expected CopyFile to reject destination file symlink")
	}
	if err := m.CopyFile(serverID, "src.txt", "dstdir/pwned.txt"); err == nil {
		t.Fatal("expected CopyFile to reject destination directory symlink")
	}

	got, err := os.ReadFile(outsideFile)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "ORIGINAL-SECRET" {
		t.Fatalf("outside file was modified: %q", string(got))
	}
}
