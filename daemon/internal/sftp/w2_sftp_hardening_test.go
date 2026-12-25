package sftp

import (
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/config"
	pkgsftp "github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"
)

func startLoopbackSFTPServer(t *testing.T, serverID string) (*Server, string, string) {
	t.Helper()
	srvDir := setupSFTPTestRoot(t, serverID)
	t.Setenv("AELION_DATA_DIR", t.TempDir())
	config.C.SFTP.Enabled = true
	config.C.SFTP.Port = 0

	srv := &Server{
		accounts: make(map[string]Account),
		bindHost: "127.0.0.1",
	}
	if err := srv.Start(); err != nil {
		t.Fatalf("Start: %v", err)
	}
	t.Cleanup(srv.Stop)

	srv.mu.RLock()
	addr := srv.listener.Addr().String()
	srv.mu.RUnlock()
	return srv, addr, srvDir
}

func dialSFTPClient(t *testing.T, addr, user, pass string) (*ssh.Client, *pkgsftp.Client) {
	t.Helper()
	sshClient, err := ssh.Dial("tcp", addr, &ssh.ClientConfig{
		User:            user,
		Auth:            []ssh.AuthMethod{ssh.Password(pass)},
		HostKeyCallback: ssh.InsecureIgnoreHostKey(),
		Timeout:         3 * time.Second,
	})
	if err != nil {
		t.Fatalf("ssh.Dial(%s): %v", user, err)
	}
	client, err := pkgsftp.NewClient(sshClient)
	if err != nil {
		_ = sshClient.Close()
		t.Fatalf("sftp.NewClient(%s): %v", user, err)
	}
	return sshClient, client
}

func waitUntil(t *testing.T, timeout time.Duration, pred func() bool, desc string) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	ticker := time.NewTicker(10 * time.Millisecond)
	defer ticker.Stop()
	for {
		if pred() {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", desc)
		}
		<-ticker.C
	}
}

func TestW2SFTPHandshakeTimeoutFreesSlot(t *testing.T) {
	origHandshake := sshHandshakeTimeout
	sshHandshakeTimeout = 150 * time.Millisecond
	t.Cleanup(func() { sshHandshakeTimeout = origHandshake })

	srv, addr, _ := startLoopbackSFTPServer(t, "srv-handshake")

	// Open a raw TCP connection and never send an SSH banner (handshake DoS attempt).
	rawConn, err := net.DialTimeout("tcp", addr, 2*time.Second)
	if err != nil {
		t.Fatalf("net.DialTimeout: %v", err)
	}
	defer func() { _ = rawConn.Close() }()

	waitUntil(t, 2*time.Second, func() bool {
		return srv.sessions.Load() == 0
	}, "stalled handshake slot to be reclaimed after deadline")
}

func TestW2SFTPIdleTimeoutClosesInactiveSession(t *testing.T) {
	origIdle := sftpIdleTimeout
	sftpIdleTimeout = 180 * time.Millisecond
	t.Cleanup(func() { sftpIdleTimeout = origIdle })

	srv, addr, _ := startLoopbackSFTPServer(t, "srv-idle")
	srv.UpsertAccount(Account{
		Username:     "idle-user",
		PasswordHash: HashPassword("pass1"),
		Enabled:      true,
		Jails:        []Jail{{ServerID: "srv-idle", Folder: "main", Writable: true}},
	})

	sshClient, sftpClient := dialSFTPClient(t, addr, "idle-user", "pass1")
	defer func() {
		_ = sftpClient.Close()
		_ = sshClient.Close()
	}()

	waitDone := make(chan error, 1)
	go func() {
		waitDone <- sshClient.Wait()
	}()

	select {
	case <-waitDone:
	case <-time.After(3 * time.Second):
		t.Fatal("expected idle SSH session to be closed after idle timeout")
	}
}

func TestW2SFTPTerminatesSessionsOnRotateRevokeSyncAndStop(t *testing.T) {
	srv, addr, _ := startLoopbackSFTPServer(t, "srv-term")
	srv.UpsertAccount(Account{
		Username:     "alice",
		PasswordHash: HashPassword("v1"),
		Enabled:      true,
		Jails:        []Jail{{ServerID: "srv-term", Folder: "main", Writable: true}},
	})

	// 1. Live jail update with unchanged password keeps active session alive.
	ssh1, sftp1 := dialSFTPClient(t, addr, "alice", "v1")
	srv.UpsertAccount(Account{
		Username:     "alice",
		PasswordHash: HashPassword("v1"),
		Enabled:      true,
		Jails: []Jail{
			{ServerID: "srv-term", Folder: "main", Writable: true},
			{ServerID: "srv-term", Folder: "extra", Writable: false},
		},
	})
	if _, err := sftp1.ReadDir("/"); err != nil {
		t.Fatalf("expected active session alive after non-credential jail update: %v", err)
	}

	// 2. Password rotation terminates active session immediately.
	done1 := make(chan error, 1)
	go func() { done1 <- ssh1.Wait() }()
	srv.UpsertAccount(Account{
		Username:     "alice",
		PasswordHash: HashPassword("v2"),
		Enabled:      true,
		Jails:        []Jail{{ServerID: "srv-term", Folder: "main", Writable: true}},
	})
	select {
	case <-done1:
	case <-time.After(2 * time.Second):
		t.Fatal("expected password rotation to close active SSH session")
	}
	_ = sftp1.Close()

	// 3. RevokeAccount terminates active session immediately.
	ssh2, sftp2 := dialSFTPClient(t, addr, "alice", "v2")
	done2 := make(chan error, 1)
	go func() { done2 <- ssh2.Wait() }()
	srv.RevokeAccount("alice")
	select {
	case <-done2:
	case <-time.After(2 * time.Second):
		t.Fatal("expected RevokeAccount to close active SSH session")
	}
	_ = sftp2.Close()

	// 4. SyncAccounts removing or disabling account terminates active session.
	srv.UpsertAccount(Account{
		Username:     "bob",
		PasswordHash: HashPassword("p1"),
		Enabled:      true,
		Jails:        []Jail{{ServerID: "srv-term", Folder: "main", Writable: true}},
	})
	ssh3, sftp3 := dialSFTPClient(t, addr, "bob", "p1")
	done3 := make(chan error, 1)
	go func() { done3 <- ssh3.Wait() }()
	srv.SyncAccounts(nil)
	select {
	case <-done3:
	case <-time.After(2 * time.Second):
		t.Fatal("expected SyncAccounts removal to close active SSH session")
	}
	_ = sftp3.Close()

	// 5. Stop() closes active sessions immediately.
	srv.UpsertAccount(Account{
		Username:     "carol",
		PasswordHash: HashPassword("p2"),
		Enabled:      true,
		Jails:        []Jail{{ServerID: "srv-term", Folder: "main", Writable: true}},
	})
	ssh4, sftp4 := dialSFTPClient(t, addr, "carol", "p2")
	done4 := make(chan error, 1)
	go func() { done4 <- ssh4.Wait() }()
	srv.Stop()
	select {
	case <-done4:
	case <-time.After(2 * time.Second):
		t.Fatal("expected Stop() to close active SSH session")
	}
	_ = sftp4.Close()
}

func TestW2SFTPBoundedWriteTruncateAndProtectedPaths(t *testing.T) {
	srvDir := setupSFTPTestRoot(t, "srv-caps")
	origMax := maxSFTPFileSize
	maxSFTPFileSize = 16
	t.Cleanup(func() { maxSFTPFileSize = origMax })

	// Create protected internal files to confirm SFTP blocks them.
	if err := os.WriteFile(filepath.Join(srvDir, ".aelion-aero.ae"), []byte(`{"token":"secret"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(srvDir, ".aelion-runtime.ae"), []byte(`{"pid":123}`), 0o600); err != nil {
		t.Fatal(err)
	}

	h := &sftpHandler{jails: []Jail{{ServerID: "srv-caps", Folder: "main", Writable: true}}}

	// Protected internal paths rejected.
	if _, err := h.Fileread(&pkgsftp.Request{Filepath: "/main/.aelion-aero.ae"}); err == nil {
		t.Fatal("expected .aelion-aero.ae read to be rejected")
	}
	if _, err := h.Filewrite(&pkgsftp.Request{Filepath: "/main/.aelion-runtime.ae"}); err == nil {
		t.Fatal("expected .aelion-runtime.ae write to be rejected")
	}

	// Bounded Filewrite allows <= 16 bytes and rejects > 16 bytes or negative offset.
	w, err := h.Filewrite(&pkgsftp.Request{Method: "Put", Filepath: "/main/capped.bin"})
	if err != nil {
		t.Fatalf("Filewrite: %v", err)
	}
	if _, err := w.WriteAt([]byte("0123456789"), 0); err != nil {
		t.Fatalf("WriteAt within limit: %v", err)
	}
	if _, err := w.WriteAt([]byte("overflow!!"), 10); err == nil {
		t.Fatal("expected WriteAt exceeding maxSFTPFileSize to fail")
	}
	if _, err := w.WriteAt([]byte("x"), -1); err == nil {
		t.Fatal("expected negative WriteAt offset to fail")
	}
	if c, ok := w.(io.Closer); ok {
		_ = c.Close()
	}

	// Test Setstat Truncate > maxSFTPFileSize over real loopback SFTP client so pkg/sftp populates AttrFlags/Size properly.
	srv, addr, _ := startLoopbackSFTPServer(t, "srv-trunc")
	srv.UpsertAccount(Account{
		Username:     "trunc-user",
		PasswordHash: HashPassword("pw"),
		Enabled:      true,
		Jails:        []Jail{{ServerID: "srv-trunc", Folder: "main", Writable: true}},
	})
	sshClient, client := dialSFTPClient(t, addr, "trunc-user", "pw")
	defer func() {
		_ = client.Close()
		_ = sshClient.Close()
	}()
	f, err := client.Create("/main/t.bin")
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if _, err := f.Write([]byte("12345678")); err != nil {
		t.Fatalf("Write within cap: %v", err)
	}
	_ = f.Close()
	if err := client.Truncate("/main/t.bin", 32); err == nil {
		t.Fatal("expected Truncate exceeding maxSFTPFileSize to fail")
	}
	if err := client.Truncate("/main/t.bin", 4); err != nil {
		t.Fatalf("expected Truncate within cap to succeed: %v", err)
	}
}

type failingListener struct {
	calls atomic.Int32
	addr  net.Addr
}

func (l *failingListener) Accept() (net.Conn, error) {
	l.calls.Add(1)
	return nil, errors.New("too many open files")
}
func (l *failingListener) Close() error   { return nil }
func (l *failingListener) Addr() net.Addr { return l.addr }

func TestW2SFTPAcceptBackoffAndAuthThrottle(t *testing.T) {
	origMin := acceptBackoffMin
	origMax := acceptBackoffMax
	origMaxFail := maxAuthFailuresPerIP
	acceptBackoffMin = 15 * time.Millisecond
	acceptBackoffMax = 30 * time.Millisecond
	maxAuthFailuresPerIP = 2
	t.Cleanup(func() {
		acceptBackoffMin = origMin
		acceptBackoffMax = origMax
		maxAuthFailuresPerIP = origMaxFail
	})

	// 1. Accept backoff prevents tight CPU spin and exits promptly on stopCh close.
	srv := &Server{accounts: make(map[string]Account)}
	srv.running.Store(true)
	stopCh := make(chan struct{})
	ln := &failingListener{addr: &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 2022}}
	done := make(chan struct{})
	go func() {
		defer close(done)
		srv.acceptLoop(ln, stopCh)
	}()

	time.Sleep(80 * time.Millisecond)
	srv.running.Store(false)
	close(stopCh)
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("acceptLoop did not exit on stopCh close")
	}
	// Without backoff, 80ms would invoke Accept millions of times; with 15-30ms backoff it should be tiny.
	if calls := ln.calls.Load(); calls < 1 || calls > 20 {
		t.Fatalf("accept calls during 80ms backoff = %d, expected bounded backoff (1..20)", calls)
	}

	// 2. Per-IP failed-auth throttling and clear on success.
	ip := "198.51.100.10"
	if srv.isAuthThrottled(ip) {
		t.Fatal("unexpected throttle before failures")
	}
	srv.recordAuthFailure(ip)
	if srv.isAuthThrottled(ip) {
		t.Fatal("unexpected throttle after 1 failure")
	}
	srv.recordAuthFailure(ip)
	if !srv.isAuthThrottled(ip) {
		t.Fatal("expected throttle after reaching maxAuthFailuresPerIP")
	}
	srv.clearAuthFailures(ip)
	if srv.isAuthThrottled(ip) {
		t.Fatal("expected throttle cleared after successful login")
	}

	// 3. Per-IP concurrent connection limit acquisition and release.
	origPerIP := maxPerIPConns
	maxPerIPConns = 2
	t.Cleanup(func() { maxPerIPConns = origPerIP })
	if !srv.tryAcquireIP(ip) {
		t.Fatal("expected first connection allowed")
	}
	if !srv.tryAcquireIP(ip) {
		t.Fatal("expected second connection allowed")
	}
	if srv.tryAcquireIP(ip) {
		t.Fatal("expected third concurrent connection from same IP rejected")
	}
	srv.releaseIP(ip)
	if !srv.tryAcquireIP(ip) {
		t.Fatal("expected slot available after release")
	}
}
