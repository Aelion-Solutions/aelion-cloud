package admin

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/config"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/paths"
)

func TestResolveBindAndParseBind(t *testing.T) {
	origBind := config.C.AdminBind
	t.Cleanup(func() { config.C.AdminBind = origBind })

	t.Setenv("AELION_ADMIN_BIND", "tcp:127.0.0.1:9123")
	if got := ResolveBind(); got != "tcp:127.0.0.1:9123" {
		t.Fatalf("env bind = %q", got)
	}

	t.Setenv("AELION_ADMIN_BIND", "")
	config.C.AdminBind = "tcp:localhost:9124"
	if got := ResolveBind(); got != "tcp:localhost:9124" {
		t.Fatalf("config bind = %q", got)
	}

	config.C.AdminBind = ""
	if got := ResolveBind(); got != paths.DefaultAdminBind() {
		t.Fatalf("default bind = %q, want %q", got, paths.DefaultAdminBind())
	}

	cases := []struct {
		name    string
		bind    string
		wantNet string
		wantErr bool
	}{
		{"empty", "", "", true},
		{"unix empty path", "unix:", "", true},
		{"unix valid", "unix:/tmp/daemon.sock", "unix", false},
		{"tcp empty", "tcp:", "", true},
		{"tcp bad format", "tcp:127.0.0.1", "", true},
		{"tcp localhost", "tcp:localhost:9100", "tcp", false},
		{"tcp ipv4 loopback", "tcp:127.0.0.1:9100", "tcp", false},
		{"tcp ipv6 loopback", "tcp:[::1]:9100", "tcp", false},
		{"tcp public ip rejected", "tcp:203.0.113.10:9100", "", true},
		{"unknown scheme", "http://127.0.0.1:9100", "", true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			pb, err := ParseBind(tc.bind)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("ParseBind(%q) expected error, got %+v", tc.bind, pb)
				}
				return
			}
			if err != nil {
				t.Fatalf("ParseBind(%q) unexpected error: %v", tc.bind, err)
			}
			if pb.Network != tc.wantNet {
				t.Fatalf("Network = %q, want %q", pb.Network, tc.wantNet)
			}
		})
	}
}

func TestTCPServerClientAndCheckHealth(t *testing.T) {
	t.Setenv("AELION_DATA_DIR", t.TempDir())
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	_ = ln.Close()

	// Invalid bind rejected by NewServer.
	if _, err := NewServer("invalid", RuntimeStatus{}); err == nil {
		t.Fatal("expected NewServer error on invalid bind")
	}

	srv, err := NewServer("tcp:"+addr, RuntimeStatus{NodeID: "node-tcp"})
	if err != nil {
		t.Fatal(err)
	}
	if srv.SocketPath() != "" {
		t.Fatalf("TCP server SocketPath = %q, want empty", srv.SocketPath())
	}
	if err := srv.Start(); err != nil {
		t.Fatal(err)
	}
	// Second Start() is idempotent.
	if err := srv.Start(); err != nil {
		t.Fatalf("second Start: %v", err)
	}
	t.Cleanup(srv.Stop)

	t.Setenv("AELION_ADMIN_BIND", "tcp:"+addr)

	// Nil contexts default cleanly; disconnected state fails CheckHealth.
	//nolint:staticcheck // SA1012: intentionally verifying nil context fallback
	if err := CheckHealth(nil); err == nil {
		t.Fatal("expected CheckHealth error while disconnected")
	}

	srv.SetRpcStatus(RpcStatusConnected)
	//nolint:staticcheck // SA1012: intentionally verifying nil context fallback
	if err := CheckHealth(nil); err != nil {
		t.Fatalf("expected CheckHealth ok: %v", err)
	}
	//nolint:staticcheck // SA1012: intentionally verifying nil context fallback
	st, err := GetStatus(nil)
	if err != nil || st.NodeID != "node-tcp" {
		t.Fatalf("GetStatus(nil): st=%+v err=%v", st, err)
	}
	//nolint:staticcheck // SA1012: intentionally verifying nil context fallback
	if err := RequestShutdown(nil); err != nil {
		t.Fatalf("RequestShutdown(nil): %v", err)
	}
}

func TestClientErrorResponsesAndProbeBackend(t *testing.T) {
	mode := "status-500"
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/status":
			if mode == "status-500" {
				http.Error(w, "boom", http.StatusInternalServerError)
				return
			}
			_, _ = w.Write([]byte("not-json"))
		case "/health":
			if mode == "probe-ok" {
				w.WriteHeader(http.StatusOK)
				return
			}
			_, _ = w.Write([]byte("not-json"))
		case "/shutdown":
			http.Error(w, "not found", http.StatusNotFound)
		}
	}))
	defer ts.Close()

	hostPort := ts.Listener.Addr().String()
	t.Setenv("AELION_ADMIN_BIND", "tcp:"+hostPort)

	if _, err := GetStatus(context.Background()); err == nil {
		t.Fatal("expected GetStatus 500 error")
	}
	mode = "bad-json"
	if _, err := GetStatus(context.Background()); err == nil {
		t.Fatal("expected GetStatus decode error")
	}
	if _, _, err := GetHealth(context.Background()); err == nil {
		t.Fatal("expected GetHealth decode error")
	}
	if err := RequestShutdown(context.Background()); err == nil {
		t.Fatal("expected RequestShutdown 404 error")
	}

	// ProbeBackendHealth with trailing slashes and default timeout (0).
	mode = "probe-ok"
	if !ProbeBackendHealth(ts.URL+"///", 0) {
		t.Fatal("expected ProbeBackendHealth true")
	}
	if got := dirOf("no-slash"); got != "." {
		t.Fatalf("dirOf(no-slash) = %q, want .", got)
	}
	if got := dirOf(`a\b\c.sock`); got != `a\b` {
		t.Fatalf("dirOf(windows) = %q", got)
	}
}
