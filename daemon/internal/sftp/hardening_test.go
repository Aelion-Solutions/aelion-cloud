package sftp

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/config"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/file"
	pkgsftp "github.com/pkg/sftp"
)

func TestSanitizeSFTPModeMasksDangerousBits(t *testing.T) {
	if got := sanitizeSFTPMode(0o000, false); got != 0o600 {
		t.Fatalf("file 0000 -> %o, want 0600", got)
	}
	if got := sanitizeSFTPMode(0o777, false); got != 0o644 {
		t.Fatalf("file 0777 -> %o, want 0644", got)
	}
	if got := sanitizeSFTPMode(0o000, true); got != 0o700 {
		t.Fatalf("dir 0000 -> %o, want 0700", got)
	}
	if got := sanitizeSFTPMode(0o777, true); got != 0o755 {
		t.Fatalf("dir 0777 -> %o, want 0755", got)
	}
}

func TestSFTPForwardingSecretSymlinkAndProxyOnlineMode(t *testing.T) {
	tmp := t.TempDir()
	origServers := config.C.Paths.Servers
	config.C.Paths.Servers = tmp
	t.Cleanup(func() { config.C.Paths.Servers = origServers })

	serverID := "srv-sftp-hardening"
	srvDir := filepath.Join(tmp, serverID)
	if err := os.MkdirAll(filepath.Join(srvDir, "config"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(srvDir, "forwarding.secret"), []byte("super-secret"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(srvDir, "config", "paper-global.yml"), []byte("proxies:\n  velocity:\n    enabled: true\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	h := &sftpHandler{
		jails: []Jail{{ServerID: serverID, Folder: "main", Writable: true}},
	}

	if _, err := h.Fileread(&pkgsftp.Request{Filepath: "/main/forwarding.secret"}); err == nil {
		t.Fatal("expected SFTP Fileread of forwarding.secret to be rejected")
	}

	// SFTP write setting online-mode=true on proxy-managed server must fail on Close.
	w, err := h.Filewrite(&pkgsftp.Request{Filepath: "/main/server.properties"})
	if err != nil {
		t.Fatalf("Filewrite server.properties open failed: %v", err)
	}
	if _, err := w.WriteAt([]byte("online-mode=true\n"), 0); err != nil {
		t.Fatalf("WriteAt failed: %v", err)
	}
	closer, ok := w.(interface{ Close() error })
	if !ok {
		t.Fatal("expected closer")
	}
	if err := closer.Close(); err != file.ErrOnlineModeBlocked {
		t.Fatalf("expected ErrOnlineModeBlocked on Close, got %v", err)
	}
}
