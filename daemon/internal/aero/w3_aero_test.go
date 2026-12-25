package aero

import (
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	cloudv2 "github.com/Aelion-Solutions/aelion-cloud/daemon/gen/go/aelion/cloud/v2/types"
)

func TestW3AeroConfigErrorAndEdgeBranches(t *testing.T) {
	// ExtractFromEnv nil map, invalid port, default bind.
	if cfg, rem := ExtractFromEnv(nil); cfg != nil || len(rem) != 0 {
		t.Fatalf("ExtractFromEnv(nil): cfg=%v rem=%v", cfg, rem)
	}
	cfg, rem := ExtractFromEnv(map[string]string{
		"AELION_AERO_SERVER_ID":    "srv-1",
		"AELION_AERO_TOKEN":        "tok-1",
		"AELION_AERO_CONTROL_PORT": "99999",
		"OTHER":                    "v",
	})
	if cfg == nil || cfg.Control.Port != 25580 || cfg.Control.Bind != "127.0.0.1" || rem["OTHER"] != "v" {
		t.Fatalf("ExtractFromEnv defaults: cfg=%+v rem=%v", cfg, rem)
	}

	// RenderConfigYAML alias.
	if out := RenderConfigYAML(*cfg); out == "" {
		t.Fatal("expected non-empty RenderConfigYAML")
	}

	// WriteConfig error branches: plugins blocked by file, aero.ae is dir, sidecar is dir.
	d1 := t.TempDir()
	_ = os.WriteFile(filepath.Join(d1, "plugins"), []byte("blocker"), 0o600)
	if err := WriteConfig(d1, cloudv2.ServerSoftware_SERVER_SOFTWARE_PAPER, *cfg); err == nil {
		t.Fatal("expected MkdirAll error in WriteConfig")
	}

	d2 := t.TempDir()
	_ = os.MkdirAll(filepath.Join(d2, IdentityRelativePath(cloudv2.ServerSoftware_SERVER_SOFTWARE_PAPER)), 0o755)
	if err := WriteConfig(d2, cloudv2.ServerSoftware_SERVER_SOFTWARE_PAPER, *cfg); err == nil {
		t.Fatal("expected WriteConfig error when aero.ae is a directory")
	}

	d3 := t.TempDir()
	_ = os.MkdirAll(filepath.Join(d3, SidecarName), 0o755)
	if err := WriteConfig(d3, cloudv2.ServerSoftware_SERVER_SOFTWARE_PAPER, *cfg); err == nil {
		t.Fatal("expected WriteConfig error when sidecar is a directory")
	}

	// EnsureConfig: hash mismatch, write error, and no-op when already matching.
	if _, err := EnsureConfig(t.TempDir(), cloudv2.ServerSoftware_SERVER_SOFTWARE_PAPER, *cfg, "wrong-hash"); err == nil {
		t.Fatal("expected hash mismatch error")
	}
	if _, err := EnsureConfig(d1, cloudv2.ServerSoftware_SERVER_SOFTWARE_PAPER, *cfg, ""); err == nil {
		t.Fatal("expected EnsureConfig WriteConfig error")
	}
	d4 := t.TempDir()
	written, err := EnsureConfig(d4, cloudv2.ServerSoftware_SERVER_SOFTWARE_PAPER, *cfg, HashConfig(*cfg))
	if err != nil || !written {
		t.Fatalf("EnsureConfig first write: written=%v err=%v", written, err)
	}
	written, err = EnsureConfig(d4, cloudv2.ServerSoftware_SERVER_SOFTWARE_PAPER, *cfg, HashConfig(*cfg))
	if err != nil || written {
		t.Fatalf("EnsureConfig idempotent: written=%v err=%v", written, err)
	}

	// ReadSidecar missing and corrupt JSON.
	if _, err := ReadSidecar(t.TempDir()); err == nil {
		t.Fatal("expected ReadSidecar missing error")
	}
	badDir := t.TempDir()
	_ = os.WriteFile(filepath.Join(badDir, SidecarName), []byte("{bad"), 0o600)
	if _, err := ReadSidecar(badDir); err == nil {
		t.Fatal("expected ReadSidecar JSON error")
	}
}

func TestW3AeroNotifyValidationAndHTTPErrors(t *testing.T) {
	// RoleString all variants.
	if RoleString(cloudv2.ProxyRelationRole_PROXY_RELATION_ROLE_BACKEND) != "backend" {
		t.Fatal("expected backend")
	}
	if RoleString(cloudv2.ProxyRelationRole_PROXY_RELATION_ROLE_UNSPECIFIED) != "backend" {
		t.Fatal("expected default backend")
	}

	// Free closed local port for immediate connection-refused errors.
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	closedPort := ln.Addr().(*net.TCPAddr).Port
	_ = ln.Close()

	// NotifyBackends validation + dial error + non-2xx.
	if err := NotifyBackends(Config{}, nil); err == nil {
		t.Fatal("expected disabled error")
	}
	if err := NotifyBackends(Config{Control: Control{Enabled: true, Token: "t", Bind: "203.0.113.10", Port: 25580}}, nil); err == nil {
		t.Fatal("expected non-loopback error")
	}
	if err := NotifyBackends(Config{Control: Control{Enabled: true, Token: "t", Bind: "", Port: 70000}}, nil); err == nil {
		t.Fatal("expected port out of range error")
	}
	if err := NotifyBackends(Config{Control: Control{Enabled: true, Token: "t", Port: closedPort}}, nil); err == nil {
		t.Fatal("expected dial error")
	}

	// NotifyShutdown validation + dial error + default bind/port fallback + non-2xx + 200 OK.
	if err := NotifyShutdown(Config{}); err == nil {
		t.Fatal("expected disabled error")
	}
	if err := NotifyShutdown(Config{Control: Control{Enabled: true, Token: "t", Bind: "203.0.113.10", Port: 0}}); err == nil {
		t.Fatal("expected non-loopback error with default port")
	}
	if err := NotifyShutdown(Config{Control: Control{Enabled: true, Token: "t", Bind: "", Port: 70000}}); err == nil {
		t.Fatal("expected port out of range error")
	}
	if err := NotifyShutdown(Config{Control: Control{Enabled: true, Token: "t", Port: closedPort}}); err == nil {
		t.Fatal("expected dial error")
	}

	status := http.StatusInternalServerError
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if status != http.StatusOK {
			w.WriteHeader(status)
			return
		}
		if r.URL.Path == "/v1/players" {
			_, _ = w.Write([]byte(`{"players":null}`))
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer ts.Close()
	_, portStr, _ := net.SplitHostPort(ts.Listener.Addr().String())
	port, _ := strconv.Atoi(portStr)

	liveCfg := Config{Control: Control{Enabled: true, Bind: "127.0.0.1", Port: port, Token: "tok"}}
	if err := NotifyShutdown(liveCfg); err == nil {
		t.Fatal("expected NotifyShutdown 500 error")
	}
	if _, err := NotifyListPlayers(liveCfg); err == nil {
		t.Fatal("expected NotifyListPlayers 500 error")
	}
	if err := NotifyKickPlayer(liveCfg, "u1", "bye"); err == nil {
		t.Fatal("expected NotifyKickPlayer 500 error")
	}
	if err := NotifyTransferPlayer(liveCfg, "u1", "lobby", "", "", "", ""); err == nil {
		t.Fatal("expected NotifyTransferPlayer 500 error")
	}
	if err := NotifyFleetNotify(liveCfg, []FleetNotifyEvent{{ID: "s1", Name: "l", Status: "RUNNING"}}); err == nil {
		t.Fatal("expected NotifyFleetNotify 500 error")
	}

	// Empty fleet notify is a no-op even with disabled control.
	if err := NotifyFleetNotify(Config{}, nil); err != nil {
		t.Fatalf("empty NotifyFleetNotify: %v", err)
	}

	// Control dial errors on getControlJSON / postControlJSON.
	closedCfg := Config{Control: Control{Enabled: true, Bind: "127.0.0.1", Port: closedPort, Token: "tok"}}
	if _, err := getControlJSON(closedCfg, "/v1/players"); err == nil {
		t.Fatal("expected getControlJSON dial error")
	}
	if err := postControlJSON(closedCfg, "/v1/players/kick", []byte(`{}`)); err == nil {
		t.Fatal("expected postControlJSON dial error")
	}

	status = http.StatusOK
	if err := NotifyShutdown(liveCfg); err != nil {
		t.Fatalf("NotifyShutdown 200: %v", err)
	}
	players, err := NotifyListPlayers(liveCfg)
	if err != nil || len(players) != 0 {
		t.Fatalf("NotifyListPlayers null array: players=%v err=%v", players, err)
	}
}
