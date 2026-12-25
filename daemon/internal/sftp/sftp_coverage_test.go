package sftp

import (
	"encoding/binary"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/config"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/file"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/log"
	pkgsftp "github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"
)

func setupSFTPTestRoot(t *testing.T, serverID string) string {
	t.Helper()
	log.InitTest()
	origServers := config.C.Paths.Servers
	origEnabled := config.C.SFTP.Enabled
	origPort := config.C.SFTP.Port
	t.Cleanup(func() {
		config.C.Paths.Servers = origServers
		config.C.SFTP.Enabled = origEnabled
		config.C.SFTP.Port = origPort
	})

	root := t.TempDir()
	config.C.Paths.Servers = root
	srvDir := filepath.Join(root, serverID)
	if err := os.MkdirAll(srvDir, 0o755); err != nil {
		t.Fatal(err)
	}
	return srvDir
}

func TestHandlerFilereadAndFilewrite(t *testing.T) {
	srvDir := setupSFTPTestRoot(t, "srv-rw")
	h := &sftpHandler{jails: []Jail{
		{ServerID: "srv-rw", Folder: "survival", Writable: true},
		{ServerID: "srv-rw", Folder: "ro", Writable: false},
	}}

	// Root Fileread rejected.
	if _, err := h.Fileread(&pkgsftp.Request{Filepath: "/"}); err == nil {
		t.Fatal("expected Fileread on root to fail")
	}
	// Missing jail rejected.
	if _, err := h.Fileread(&pkgsftp.Request{Filepath: "/unknown/a.txt"}); err == nil {
		t.Fatal("expected Fileread on unknown jail to fail")
	}
	// Root Filewrite rejected.
	if _, err := h.Filewrite(&pkgsftp.Request{Filepath: "/"}); err == nil {
		t.Fatal("expected Filewrite on root to fail")
	}
	// Invalid path Filewrite rejected.
	if _, err := h.Filewrite(&pkgsftp.Request{Filepath: "/survival/../escape.txt"}); err == nil {
		t.Fatal("expected traversal Filewrite to fail")
	}

	// Write nested file via Filewrite.
	w, err := h.Filewrite(&pkgsftp.Request{Method: "Put", Filepath: "/survival/plugins/demo.txt"})
	if err != nil {
		t.Fatalf("Filewrite: %v", err)
	}
	if _, err := w.WriteAt([]byte("hello-sftp"), 0); err != nil {
		t.Fatalf("WriteAt: %v", err)
	}
	if c, ok := w.(io.Closer); ok {
		_ = c.Close()
	}

	// Read back via Fileread from both writable and read-only jails.
	r, err := h.Fileread(&pkgsftp.Request{Filepath: "/ro/plugins/demo.txt"})
	if err != nil {
		t.Fatalf("Fileread: %v", err)
	}
	buf := make([]byte, 10)
	n, err := r.ReadAt(buf, 0)
	if err != nil && err != io.EOF {
		t.Fatalf("ReadAt: %v", err)
	}
	if c, ok := r.(io.Closer); ok {
		_ = c.Close()
	}
	if string(buf[:n]) != "hello-sftp" {
		t.Fatalf("read = %q, want hello-sftp", string(buf[:n]))
	}
	if _, err := os.Stat(filepath.Join(srvDir, "plugins", "demo.txt")); err != nil {
		t.Fatalf("written file missing on disk: %v", err)
	}
}

func TestHandlerFilecmdOperations(t *testing.T) {
	srvDir := setupSFTPTestRoot(t, "srv-cmd")
	if err := os.WriteFile(filepath.Join(srvDir, "a.txt"), []byte("abcdef"), 0o644); err != nil {
		t.Fatal(err)
	}
	h := &sftpHandler{jails: []Jail{
		{ServerID: "srv-cmd", Folder: "main", Writable: true},
		{ServerID: "srv-cmd", Folder: "other", Writable: true},
		{ServerID: "srv-cmd", Folder: "ro", Writable: false},
	}}

	// Root Filecmd rejected.
	if err := h.Filecmd(&pkgsftp.Request{Method: "Remove", Filepath: "/"}); err == nil {
		t.Fatal("expected root Filecmd error")
	}
	// Symlink rejected.
	if err := h.Filecmd(&pkgsftp.Request{Method: "Symlink", Filepath: "/main/a.txt", Target: "/main/link"}); err == nil {
		t.Fatal("expected symlink error")
	}
	// Unsupported method rejected.
	if err := h.Filecmd(&pkgsftp.Request{Method: "Bogus", Filepath: "/main/a.txt"}); err == nil {
		t.Fatal("expected unsupported method error")
	}
	// Mkdir read-only rejected; writable succeeds.
	if err := h.Filecmd(&pkgsftp.Request{Method: "Mkdir", Filepath: "/ro/sub"}); err == nil {
		t.Fatal("expected read-only Mkdir error")
	}
	if err := h.Filecmd(&pkgsftp.Request{Method: "Mkdir", Filepath: "/main/sub"}); err != nil {
		t.Fatalf("Mkdir: %v", err)
	}
	// Rename validations: read-only, invalid target, root target, valid rename.
	if err := h.Filecmd(&pkgsftp.Request{Method: "Rename", Filepath: "/ro/a.txt", Target: "/ro/b.txt"}); err == nil {
		t.Fatal("expected read-only Rename error")
	}
	if err := h.Filecmd(&pkgsftp.Request{Method: "Rename", Filepath: "/main/a.txt", Target: "/missing/b.txt"}); err == nil {
		t.Fatal("expected missing target jail Rename error")
	}
	if err := h.Filecmd(&pkgsftp.Request{Method: "Rename", Filepath: "/main/a.txt", Target: "/"}); err == nil {
		t.Fatal("expected root target Rename error")
	}
	if err := h.Filecmd(&pkgsftp.Request{Method: "Rename", Filepath: "/main/a.txt", Target: "/main/b.txt"}); err != nil {
		t.Fatalf("Rename: %v", err)
	}
	// Remove file and Rmdir directory.
	if err := h.Filecmd(&pkgsftp.Request{Method: "Remove", Filepath: "/main/b.txt"}); err != nil {
		t.Fatalf("Remove: %v", err)
	}
	if err := h.Filecmd(&pkgsftp.Request{Method: "Rmdir", Filepath: "/main/sub"}); err != nil {
		t.Fatalf("Rmdir: %v", err)
	}
}

func TestHandlerFilelistAndInfoTypes(t *testing.T) {
	srvDir := setupSFTPTestRoot(t, "srv-list")
	if err := os.WriteFile(filepath.Join(srvDir, "notes.txt"), []byte("hi"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(srvDir, "world"), 0o755); err != nil {
		t.Fatal(err)
	}

	h := &sftpHandler{jails: []Jail{
		{ServerID: "srv-list", Folder: "survival", Writable: true},
	}}

	// List real jail directory.
	lister, err := h.Filelist(&pkgsftp.Request{Method: "List", Filepath: "/survival"})
	if err != nil {
		t.Fatalf("List /survival: %v", err)
	}
	one := make([]os.FileInfo, 1)
	n, err := lister.ListAt(one, 0)
	if n != 1 || err != nil {
		t.Fatalf("first page: n=%d err=%v", n, err)
	}
	rest := make([]os.FileInfo, 4)
	n2, err2 := lister.ListAt(rest, 1)
	if n2 != 1 || err2 != io.EOF {
		t.Fatalf("second page: n=%d err=%v", n2, err2)
	}
	if n3, err3 := lister.ListAt(rest, 10); n3 != 0 || err3 != io.EOF {
		t.Fatalf("past end: n=%d err=%v", n3, err3)
	}

	// Stat root, jail root, and file.
	for _, tc := range []struct {
		method   string
		path     string
		wantName string
	}{
		{"Stat", "/", "/"},
		{"Lstat", "/survival", "survival"},
		{"Stat", "/survival/notes.txt", "notes.txt"},
	} {
		l, err := h.Filelist(&pkgsftp.Request{Method: tc.method, Filepath: tc.path})
		if err != nil {
			t.Fatalf("%s %s: %v", tc.method, tc.path, err)
		}
		buf := make([]os.FileInfo, 2)
		gotN, _ := l.ListAt(buf, 0)
		if gotN != 1 || buf[0].Name() != tc.wantName {
			t.Fatalf("%s %s: n=%d name=%q want %q", tc.method, tc.path, gotN, buf[0].Name(), tc.wantName)
		}
	}

	if _, err := h.Filelist(&pkgsftp.Request{Method: "Unknown", Filepath: "/"}); err == nil {
		t.Fatal("expected unsupported Filelist method error")
	}

	// Exercise dirInfo and entryInfo accessors directly.
	now := time.Now().Truncate(time.Second)
	di := dirInfo{name: "root", mod: now}
	if di.Name() != "root" || di.Size() != 0 || !di.IsDir() || di.Mode() != (os.ModeDir|0o755) || !di.ModTime().Equal(now) || di.Sys() != nil {
		t.Fatalf("unexpected dirInfo behavior")
	}

	eiDir := entryInfo{file.Entry{Name: "world", Type: "directory", Size: 0, Modified: now.Format(time.RFC3339)}}
	if eiDir.Name() != "world" || !eiDir.IsDir() || eiDir.Mode() != (os.ModeDir|0o755) || !eiDir.ModTime().Equal(now) || eiDir.Sys() != nil {
		t.Fatalf("unexpected entryInfo(dir)")
	}
	eiFile := entryInfo{file.Entry{Name: "a.txt", Type: "file", Size: 42, Modified: ""}}
	if eiFile.Size() != 42 || eiFile.IsDir() || eiFile.Mode() != 0o644 || eiFile.ModTime().IsZero() {
		t.Fatalf("unexpected entryInfo(file empty mod)")
	}
	eiBadMod := entryInfo{file.Entry{Name: "b.txt", Type: "file", Modified: "not-rfc3339"}}
	if eiBadMod.ModTime().IsZero() {
		t.Fatalf("expected fallback ModTime")
	}
}

func TestOpenFlagsAndCleanRelEdgeCases(t *testing.T) {
	cases := []struct {
		name string
		pf   pkgsftp.FileOpenFlags
		want int
	}{
		{"all false default", pkgsftp.FileOpenFlags{}, os.O_WRONLY | os.O_CREATE | os.O_TRUNC},
		{"read+write", pkgsftp.FileOpenFlags{Read: true, Write: true}, os.O_RDWR},
		{"read only", pkgsftp.FileOpenFlags{Read: true}, os.O_RDONLY},
		{"write+append+creat+trunc+excl", pkgsftp.FileOpenFlags{Write: true, Append: true, Creat: true, Trunc: true, Excl: true}, os.O_WRONLY | os.O_APPEND | os.O_CREATE | os.O_TRUNC | os.O_EXCL},
	}
	for _, tc := range cases {
		if got := openFlags(tc.pf); got != tc.want {
			t.Errorf("%s: openFlags() = %d, want %d", tc.name, got, tc.want)
		}
	}

	if _, err := cleanRel("bad\x00path"); err == nil {
		t.Fatal("expected null byte path rejected")
	}
	if got, err := cleanRel("  /a//b/./c  "); err != nil || got != "a/b/c" {
		t.Fatalf("cleanRel normalized = %q err=%v", got, err)
	}
	if runtime.GOOS != "windows" {
		if _, err := cleanRel(`a\b`); err == nil {
			t.Fatal("expected backslash rejected on unix")
		}
	}
}

func TestSubsystemNameAndHostKey(t *testing.T) {
	if got := subsystemName([]byte("ab")); got != "" {
		t.Fatalf("short payload = %q", got)
	}
	payload := make([]byte, 4+4)
	binary.BigEndian.PutUint32(payload[:4], 4)
	copy(payload[4:], "sftp")
	if got := subsystemName(payload); got != "sftp" {
		t.Fatalf("valid payload = %q, want sftp", got)
	}
	badLen := []byte{0, 0, 1, 0, 'x', 'y'}
	if got := subsystemName(badLen); got != string(badLen) {
		t.Fatalf("overflow payload = %q", got)
	}

	keyPath := filepath.Join(t.TempDir(), "keys", "host_key")
	k1, err := loadOrCreateHostKey(keyPath)
	if err != nil {
		t.Fatalf("create host key: %v", err)
	}
	k2, err := loadOrCreateHostKey(keyPath)
	if err != nil {
		t.Fatalf("reload host key: %v", err)
	}
	if ssh.FingerprintSHA256(k1.PublicKey()) != ssh.FingerprintSHA256(k2.PublicKey()) {
		t.Fatal("reloaded host key fingerprint mismatch")
	}

	corruptPath := filepath.Join(t.TempDir(), "corrupt_key")
	if err := os.WriteFile(corruptPath, []byte("not-a-key"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := loadOrCreateHostKey(corruptPath); err == nil {
		t.Fatal("expected corrupt key parse error")
	}
}

func TestServerStartDisabledAndUpsertNilMap(t *testing.T) {
	setupSFTPTestRoot(t, "srv-disabled")
	config.C.SFTP.Enabled = false

	srv := &Server{}
	srv.UpsertAccount(Account{
		Username:     "u1",
		PasswordHash: HashPassword("p1"),
		Enabled:      true,
		Jails:        []Jail{{ServerID: "srv-disabled", Folder: "f", Writable: true}},
	})
	if err := srv.Start(); err != nil {
		t.Fatalf("Start disabled: %v", err)
	}
	if srv.Status().Listening {
		t.Fatal("disabled server should not be listening")
	}
	// Disabled/missing account returns nil jails.
	h := &sftpHandler{username: "missing", server: srv}
	if jails := h.currentJails(); len(jails) != 0 {
		t.Fatalf("expected 0 jails for missing user, got %v", jails)
	}
	srv.Stop()
}

func TestServerEndToEndSSHAndSFTP(t *testing.T) {
	srvDir := setupSFTPTestRoot(t, "srv-e2e")
	t.Setenv("AELION_DATA_DIR", t.TempDir())
	config.C.SFTP.Enabled = true
	config.C.SFTP.Port = 0

	srv := &Server{accounts: make(map[string]Account), bindHost: "127.0.0.1"}
	var loginCount atomic.Int32
	srv.SetLoginReporter(func(username string) {
		if username == "alice" {
			loginCount.Add(1)
		}
	})
	srv.UpsertAccount(Account{
		Username:     "alice",
		PasswordHash: HashPassword("top-secret"),
		Enabled:      true,
		Jails:        []Jail{{ServerID: "srv-e2e", Folder: "survival", Writable: true}},
	})

	if err := srv.Start(); err != nil {
		t.Fatalf("Start: %v", err)
	}
	t.Cleanup(srv.Stop)

	st := srv.Status()
	if !st.Listening || st.Fingerprint == "" {
		t.Fatalf("unexpected status: %+v", st)
	}

	srv.mu.RLock()
	addr := srv.listener.Addr().String()
	srv.mu.RUnlock()

	// Wrong password fails.
	_, err := ssh.Dial("tcp", addr, &ssh.ClientConfig{
		User:            "alice",
		Auth:            []ssh.AuthMethod{ssh.Password("wrong")},
		HostKeyCallback: ssh.InsecureIgnoreHostKey(),
		Timeout:         3 * time.Second,
	})
	if err == nil {
		t.Fatal("expected wrong password to fail SSH auth")
	}

	// Correct password connects and fires login reporter.
	sshClient, err := ssh.Dial("tcp", addr, &ssh.ClientConfig{
		User:            "alice",
		Auth:            []ssh.AuthMethod{ssh.Password("top-secret")},
		HostKeyCallback: ssh.InsecureIgnoreHostKey(),
		Timeout:         3 * time.Second,
	})
	if err != nil {
		t.Fatalf("ssh.Dial: %v", err)
	}
	defer func() { _ = sshClient.Close() }()

	if loginCount.Load() != 1 {
		t.Fatalf("loginCount = %d, want 1", loginCount.Load())
	}

	// Non-session channel rejected.
	if _, _, err := sshClient.OpenChannel("direct-tcpip", nil); err == nil {
		t.Fatal("expected non-session channel to be rejected")
	}

	// Full SFTP file operations over the live SSH connection, including Setstat (Truncate + Chtimes + Chmod).
	client, err := pkgsftp.NewClient(sshClient)
	if err != nil {
		t.Fatalf("sftp.NewClient: %v", err)
	}
	defer func() { _ = client.Close() }()

	entries, err := client.ReadDir("/")
	if err != nil || len(entries) != 1 || entries[0].Name() != "survival" {
		t.Fatalf("ReadDir(/): entries=%v err=%v", entries, err)
	}

	f, err := client.Create("/survival/hello.txt")
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if _, err := f.Write([]byte("0123456789")); err != nil {
		t.Fatalf("Write: %v", err)
	}
	if err := f.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}

	// Exercise applySetstat: Truncate, Chtimes, Chmod.
	if err := client.Truncate("/survival/hello.txt", 5); err != nil {
		t.Fatalf("Truncate: %v", err)
	}
	targetTime := time.Date(2025, 5, 1, 12, 0, 0, 0, time.UTC)
	if err := client.Chtimes("/survival/hello.txt", targetTime, targetTime); err != nil {
		t.Fatalf("Chtimes: %v", err)
	}
	if err := client.Chmod("/survival/hello.txt", 0o644); err != nil {
		t.Fatalf("Chmod: %v", err)
	}

	raw, err := os.ReadFile(filepath.Join(srvDir, "hello.txt"))
	if err != nil {
		t.Fatalf("read disk file: %v", err)
	}
	if string(raw) != "01234" {
		t.Fatalf("truncated file = %q, want 01234", string(raw))
	}
}
