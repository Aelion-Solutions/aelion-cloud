package admin

import (
	"context"
	"net"
	"net/http"
	"os"
	"runtime"
	"sync/atomic"
	"testing"
	"time"
)

func startLoopbackTCPAdmin(t *testing.T) (*Server, string) {
	t.Helper()
	t.Setenv("AELION_DATA_DIR", t.TempDir())
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	_ = ln.Close()

	srv, err := NewServer("tcp:"+addr, RuntimeStatus{NodeID: "node-auth-test"})
	if err != nil {
		t.Fatal(err)
	}
	if err := srv.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(srv.Stop)
	t.Setenv("AELION_ADMIN_BIND", "tcp:"+addr)
	return srv, "http://" + addr
}

func TestW2AdminShutdownRequiresPerBootTokenAndBlocksCSRF(t *testing.T) {
	srv, baseURL := startLoopbackTCPAdmin(t)

	// Verify per-boot token file exists with 0600 permissions on Unix.
	tokPath := srv.TokenPath()
	if tokPath == "" || srv.Token() == "" {
		t.Fatalf("expected non-empty token and token path, got path=%q tokLen=%d", tokPath, len(srv.Token()))
	}
	st, err := os.Stat(tokPath)
	if err != nil {
		t.Fatalf("stat token file: %v", err)
	}
	if runtime.GOOS != "windows" && st.Mode().Perm() != 0o600 {
		t.Fatalf("token file perm = %o, want 0600", st.Mode().Perm())
	}

	var called atomic.Int32
	done := make(chan struct{}, 1)
	srv.SetOnShutdown(func() {
		called.Add(1)
		select {
		case done <- struct{}{}:
		default:
		}
	})

	client := &http.Client{Timeout: 2 * time.Second}
	doPost := func(headers map[string]string) int {
		req, err := http.NewRequestWithContext(context.Background(), http.MethodPost, baseURL+"/shutdown", nil)
		if err != nil {
			t.Fatal(err)
		}
		for k, v := range headers {
			req.Header.Set(k, v)
		}
		resp, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		_ = resp.Body.Close()
		return resp.StatusCode
	}

	// 1. Missing Content-Type (simple form/no-cors CSRF) -> 415.
	if code := doPost(map[string]string{"Authorization": "Bearer " + srv.Token()}); code != http.StatusUnsupportedMediaType {
		t.Fatalf("missing Content-Type: status=%d, want 415", code)
	}
	// 2. HTML form Content-Type -> 415.
	if code := doPost(map[string]string{
		"Content-Type":  "application/x-www-form-urlencoded",
		"Authorization": "Bearer " + srv.Token(),
	}); code != http.StatusUnsupportedMediaType {
		t.Fatalf("form Content-Type: status=%d, want 415", code)
	}
	// 3. Browser Origin header -> 403 even with valid token.
	if code := doPost(map[string]string{
		"Content-Type":  "application/json",
		"Origin":        "https://attacker.example",
		"Authorization": "Bearer " + srv.Token(),
	}); code != http.StatusForbidden {
		t.Fatalf("Origin header: status=%d, want 403", code)
	}
	// 4. Browser Sec-Fetch-Site header -> 403 even with valid token.
	if code := doPost(map[string]string{
		"Content-Type":   "application/json",
		"Sec-Fetch-Site": "cross-site",
		"Authorization":  "Bearer " + srv.Token(),
	}); code != http.StatusForbidden {
		t.Fatalf("Sec-Fetch-Site header: status=%d, want 403", code)
	}
	// 5. Missing token -> 401.
	if code := doPost(map[string]string{"Content-Type": "application/json"}); code != http.StatusUnauthorized {
		t.Fatalf("missing token: status=%d, want 401", code)
	}
	// 6. Wrong token -> 401.
	if code := doPost(map[string]string{
		"Content-Type":  "application/json",
		"Authorization": "Bearer deadbeef",
	}); code != http.StatusUnauthorized {
		t.Fatalf("wrong token: status=%d, want 401", code)
	}
	if called.Load() != 0 {
		t.Fatalf("shutdown callback fired prematurely (%d times)", called.Load())
	}

	// 7. Valid X-Aelion-Admin-Token header -> 202 Accepted.
	if code := doPost(map[string]string{
		"Content-Type":   "application/json",
		adminTokenHeader: srv.Token(),
	}); code != http.StatusAccepted {
		t.Fatalf("valid X-Aelion-Admin-Token: status=%d, want 202", code)
	}
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("shutdown callback not invoked")
	}

	// 8. Stop removes the per-boot token file cleanly.
	srv.Stop()
	if _, err := os.Stat(tokPath); !os.IsNotExist(err) {
		t.Fatalf("expected token file %s removed on Stop, err=%v", tokPath, err)
	}
}

func TestW2AdminTokenPathDerivation(t *testing.T) {
	if got := tokenPathForBind(ParsedBind{Network: "unix", SocketPath: "/var/lib/aelion/daemon/admin.sock"}); got != "/var/lib/aelion/daemon/admin.token" {
		t.Fatalf("admin.sock token path = %q", got)
	}
	if got := tokenPathForBind(ParsedBind{Network: "unix", SocketPath: "/tmp/custom.sock"}); got != "/tmp/custom.sock.token" {
		t.Fatalf("custom.sock token path = %q", got)
	}
}
