package status

import (
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/admin"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/auth"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/fsperm"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/paths"
)

func startLoopbackAdmin(t *testing.T, initial admin.RuntimeStatus) *admin.Server {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	_ = ln.Close()

	srv, err := admin.NewServer("tcp:"+addr, initial)
	if err != nil {
		t.Fatal(err)
	}
	if err := srv.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(srv.Stop)
	t.Setenv("AELION_ADMIN_BIND", "tcp:"+addr)
	return srv
}

func writeRunningPIDFile(t *testing.T, dataDir string) {
	t.Helper()
	if err := fsperm.MkdirAll(dataDir); err != nil {
		t.Fatal(err)
	}
	rec := map[string]any{
		"pid":       os.Getpid(),
		"startedAt": time.Now().Add(-5 * time.Minute).UTC().Format(time.RFC3339),
		"command":   "aelion-daemon",
	}
	raw, _ := json.Marshal(rec)
	if err := fsperm.WriteFile(filepath.Join(dataDir, "daemon.pid"), raw); err != nil {
		t.Fatal(err)
	}
}

func TestPrintDaemonRuntimeStatusAndKeyRotation(t *testing.T) {
	dataRoot := t.TempDir()
	t.Setenv("AELION_DATA_DIR", dataRoot)
	dataDir := paths.DataDir()

	// Unregistered daemon.
	if err := PrintDaemonRuntimeStatus(dataDir); err != nil {
		t.Fatalf("unregistered runtime status: %v", err)
	}
	if err := PrintWithKeyRotation(dataDir); err != nil {
		t.Fatalf("unregistered with key rotation: %v", err)
	}

	// Mock panel /health server.
	healthyPanel := true
	panelSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/health" && healthyPanel {
			w.WriteHeader(http.StatusOK)
			return
		}
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer panelSrv.Close()

	// Registered, stopped, future key rotation.
	creds := &auth.Credentials{
		NodeID:         "node-1",
		NodeName:       "alpha",
		BackendURL:     panelSrv.URL,
		KeyRotationDue: time.Now().Add(72 * time.Hour).UTC().Format(time.RFC3339),
	}
	if err := auth.SaveCredentials(dataDir, creds); err != nil {
		t.Fatal(err)
	}
	if err := PrintWithKeyRotation(dataDir); err != nil {
		t.Fatalf("stopped future rotation: %v", err)
	}

	// Running + connected admin API + overdue key rotation + unreachable panel.
	healthyPanel = false
	creds.KeyRotationDue = time.Now().Add(-24 * time.Hour).UTC().Format(time.RFC3339)
	if err := auth.SaveCredentials(dataDir, creds); err != nil {
		t.Fatal(err)
	}
	writeRunningPIDFile(t, dataDir)
	adm := startLoopbackAdmin(t, admin.RuntimeStatus{
		RpcStatus:   admin.RpcStatusConnected,
		RpcURL:      "http://127.0.0.1:8080/rpc",
		ConnectedAt: time.Now().UTC().Format(time.RFC3339),
	})
	if err := PrintWithKeyRotation(dataDir); err != nil {
		t.Fatalf("running connected: %v", err)
	}

	// Running + disconnected with last error & disconnect time.
	adm.Update(func(st *admin.RuntimeStatus) {
		st.RpcStatus = admin.RpcStatusDisconnected
		st.LastError = "eof"
		st.LastDisconnectAt = time.Now().UTC().Format(time.RFC3339)
	})
	if err := PrintDaemonRuntimeStatus(dataDir); err != nil {
		t.Fatalf("running disconnected: %v", err)
	}
}

func TestCheckHealth(t *testing.T) {
	dataRoot := t.TempDir()
	t.Setenv("AELION_DATA_DIR", dataRoot)
	dataDir := paths.DataDir()

	// Process not running -> error.
	if err := CheckHealth(); err == nil {
		t.Fatal("expected error when daemon process is not running")
	}

	writeRunningPIDFile(t, dataDir)
	adm := startLoopbackAdmin(t, admin.RuntimeStatus{RpcStatus: admin.RpcStatusDisconnected})

	// Running but disconnected -> unhealthy error.
	if err := CheckHealth(); err == nil {
		t.Fatal("expected error when RPC is disconnected")
	}

	// Running and connected -> healthy!
	adm.SetRpcStatus(admin.RpcStatusConnected)
	if err := CheckHealth(); err != nil {
		t.Fatalf("expected healthy CheckHealth, got %v", err)
	}
}
