package admin

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"sync/atomic"
	"testing"
	"time"
)

func testUnixSocketPath(t *testing.T, name string) string {
	t.Helper()
	if runtime.GOOS != "windows" {
		return filepath.Join(t.TempDir(), name+".sock")
	}
	// Windows AF_UNIX sun_path is short (~108 bytes); t.TempDir embeds the full
	// test name and often exceeds that limit ("bind: invalid argument").
	sock := filepath.Join(os.TempDir(), fmt.Sprintf("ae-adm-%d-%s.sock", os.Getpid(), name))
	_ = os.Remove(sock)
	t.Cleanup(func() { _ = os.Remove(sock) })
	return sock
}

func TestAdminHealthAndStatus(t *testing.T) {
	sock := testUnixSocketPath(t, "health")
	srv, err := NewServer("unix:"+sock, RuntimeStatus{
		NodeID:   "node-1",
		NodeName: "test",
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := srv.Start(); err != nil {
		t.Fatal(err)
	}
	defer srv.Stop()

	t.Setenv("AELION_ADMIN_BIND", "unix:"+sock)

	srv.SetRpcStatus(RpcStatusDisconnected)
	hr, code, err := GetHealth(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if code != http.StatusServiceUnavailable || hr.OK {
		t.Fatalf("disconnected health: code=%d ok=%v rpc=%s", code, hr.OK, hr.RPC)
	}

	srv.Update(func(st *RuntimeStatus) {
		st.RpcStatus = RpcStatusConnected
		st.ConnectedAt = time.Now().UTC().Format(time.RFC3339)
		st.RpcURL = "http://localhost:3002/rpc"
		st.PanelURL = "http://localhost:8080"
	})
	hr, code, err = GetHealth(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if code != http.StatusOK || !hr.OK || hr.RPC != RpcStatusConnected {
		t.Fatalf("connected health: code=%d ok=%v rpc=%s", code, hr.OK, hr.RPC)
	}

	st, err := GetStatus(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if st.NodeID != "node-1" || st.RpcStatus != RpcStatusConnected || st.PanelURL != "http://localhost:8080" {
		t.Fatalf("status: %+v", st)
	}
	if st.UptimeSec < 0 {
		t.Fatalf("uptime: %d", st.UptimeSec)
	}
}

func TestParseBindRejectsNonLoopback(t *testing.T) {
	_, err := ParseBind("tcp:0.0.0.0:9100")
	if err == nil {
		t.Fatal("expected error for non-loopback bind")
	}
}

func TestProbeBackendHealth(t *testing.T) {
	if ProbeBackendHealth("http://127.0.0.1:1", 100*time.Millisecond) {
		t.Fatal("unreachable backend should return false")
	}
}

func startTestAdmin(t *testing.T, name string) *Server {
	t.Helper()
	sock := testUnixSocketPath(t, name)
	srv, err := NewServer("unix:"+sock, RuntimeStatus{NodeID: "node-" + name})
	if err != nil {
		t.Fatal(err)
	}
	if err := srv.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(srv.Stop)
	t.Setenv("AELION_ADMIN_BIND", "unix:"+sock)
	return srv
}

func TestAdminShutdown_MethodNotAllowed(t *testing.T) {
	_ = startTestAdmin(t, "shutdown-405")
	client, baseURL, _, err := newHTTPClientWithBind()
	if err != nil {
		t.Fatal(err)
	}
	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, baseURL+"/shutdown", nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusMethodNotAllowed {
		t.Fatalf("GET /shutdown: status=%d, want 405", resp.StatusCode)
	}
}

func TestAdminShutdown_InvokesLateRegisteredCallback(t *testing.T) {
	// Reproduces the race where POST /shutdown is accepted after the listener
	// starts but before the daemon wires up its cancel callback. The callback
	// must still fire once it is registered so graceful shutdown proceeds.
	srv := startTestAdmin(t, "shutdown-late")

	if err := RequestShutdown(context.Background()); err != nil {
		t.Fatalf("RequestShutdown before SetOnShutdown: %v", err)
	}

	var calls atomic.Int32
	done := make(chan struct{}, 1)
	srv.SetOnShutdown(func() {
		calls.Add(1)
		select {
		case done <- struct{}{}:
		default:
		}
	})

	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("late-registered shutdown callback was not invoked for a pending shutdown")
	}
	if got := calls.Load(); got != 1 {
		t.Fatalf("callback calls=%d, want 1", got)
	}

	if err := RequestShutdown(context.Background()); err != nil {
		t.Fatalf("second RequestShutdown: %v", err)
	}
	time.Sleep(50 * time.Millisecond)
	if got := calls.Load(); got != 1 {
		t.Fatalf("callback calls after repeat=%d, want 1", got)
	}
}

func TestAdminShutdown_InvokesCallbackOnce(t *testing.T) {
	srv := startTestAdmin(t, "shutdown-once")
	var calls atomic.Int32
	done := make(chan struct{}, 1)
	srv.SetOnShutdown(func() {
		calls.Add(1)
		select {
		case done <- struct{}{}:
		default:
		}
	})

	if err := RequestShutdown(context.Background()); err != nil {
		t.Fatalf("RequestShutdown: %v", err)
	}
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("shutdown callback not invoked")
	}

	st, err := GetStatus(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if st.RpcStatus != RpcStatusShutdown {
		t.Fatalf("rpc status=%q, want shutdown", st.RpcStatus)
	}

	if err := RequestShutdown(context.Background()); err != nil {
		t.Fatalf("second RequestShutdown: %v", err)
	}
	time.Sleep(50 * time.Millisecond)
	if calls.Load() != 1 {
		t.Fatalf("callback calls=%d, want 1", calls.Load())
	}
}
