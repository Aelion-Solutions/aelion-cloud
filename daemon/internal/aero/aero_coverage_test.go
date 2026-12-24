package aero

import (
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	cloudv2 "github.com/Aelion-Solutions/aelion-cloud/daemon/gen/go/aelion/cloud/v2/types"
)

func TestAeroConfigHelpers(t *testing.T) {
	if got := OperatorConfigRelativePath(cloudv2.ServerSoftware_SERVER_SOFTWARE_VELOCITY); got != filepath.Join("plugins", "aelionaero", "config.yml") {
		t.Fatalf("velocity operator path = %q", got)
	}
	if got := OperatorConfigRelativePath(cloudv2.ServerSoftware_SERVER_SOFTWARE_PAPER); got != filepath.Join("plugins", "AelionAero", "config.yml") {
		t.Fatalf("paper operator path = %q", got)
	}

	cfg := Config{PanelURL: "http://127.0.0.1:8080", ServerID: "s1", Token: "tok"}
	if got := RenderConfigYAML(cfg); !strings.Contains(got, `"serverId": "s1"`) {
		t.Fatalf("RenderConfigYAML = %q", got)
	}

	for _, sw := range []cloudv2.ServerSoftware{
		cloudv2.ServerSoftware_SERVER_SOFTWARE_PAPER,
		cloudv2.ServerSoftware_SERVER_SOFTWARE_SPIGOT,
		cloudv2.ServerSoftware_SERVER_SOFTWARE_VELOCITY,
		cloudv2.ServerSoftware_SERVER_SOFTWARE_BUNGEECORD,
	} {
		if !SoftwareSupportsAero(sw) {
			t.Errorf("expected %v to support Aero", sw)
		}
	}
	if SoftwareSupportsAero(cloudv2.ServerSoftware_SERVER_SOFTWARE_VANILLA) {
		t.Error("expected VANILLA not to support Aero")
	}

	if isLoopbackHost("") || isLoopbackHost("203.0.113.10") || !isLoopbackHost("localhost") || !isLoopbackHost("127.0.0.1") || !isLoopbackHost("::1") {
		t.Fatal("unexpected isLoopbackHost behavior")
	}
}

func TestAeroNotifyControlEndpoints(t *testing.T) {
	// Control validation errors.
	if _, _, _, err := controlDialConfig(Config{}); err == nil {
		t.Fatal("expected disabled control error")
	}
	if _, _, _, err := controlDialConfig(Config{Control: Control{Enabled: true, Token: "t", Bind: "203.0.113.1"}}); err == nil {
		t.Fatal("expected non-loopback bind error")
	}
	if _, _, _, err := controlDialConfig(Config{Control: Control{Enabled: true, Token: "t", Port: 70000}}); err == nil {
		t.Fatal("expected out of range port error")
	}
	// Default bind and port filled when empty/zero.
	if b, p, tok, err := controlDialConfig(Config{Control: Control{Enabled: true, Token: "t"}}); err != nil || b != "127.0.0.1" || p != 25580 || tok != "t" {
		t.Fatalf("defaults: b=%q p=%d tok=%q err=%v", b, p, tok, err)
	}

	// Empty fleet notify is a no-op even when control disabled.
	if err := NotifyFleetNotify(Config{}, nil); err != nil {
		t.Fatalf("empty NotifyFleetNotify: %v", err)
	}

	var lastPath string
	var lastBody []byte
	status := http.StatusOK
	respBody := `{"players":null}`

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		lastPath = r.URL.Path
		var raw json.RawMessage
		_ = json.NewDecoder(r.Body).Decode(&raw)
		lastBody = raw
		w.WriteHeader(status)
		_, _ = w.Write([]byte(respBody))
	}))
	defer ts.Close()
	_, portStr, _ := net.SplitHostPort(ts.Listener.Addr().String())
	port, _ := strconv.Atoi(portStr)

	cfg := Config{Control: Control{Enabled: true, Bind: "127.0.0.1", Port: port, Token: "secret"}}

	if err := NotifyKickPlayer(cfg, "uuid-1", "kicked"); err != nil {
		t.Fatalf("NotifyKickPlayer: %v", err)
	}
	if lastPath != "/v1/players/kick" || !strings.Contains(string(lastBody), "uuid-1") {
		t.Fatalf("kick request path=%q body=%s", lastPath, lastBody)
	}

	if err := NotifyTransferPlayer(cfg, "uuid-1", "lobby", "s2", "Lobby-2", "g1", "Lobby"); err != nil {
		t.Fatalf("NotifyTransferPlayer: %v", err)
	}
	if lastPath != "/v1/players/transfer" || !strings.Contains(string(lastBody), "Lobby-2") {
		t.Fatalf("transfer request path=%q body=%s", lastPath, lastBody)
	}

	if err := NotifyFleetNotify(cfg, []FleetNotifyEvent{{ID: "s1", Name: "lobby-1", Status: "RUNNING"}}); err != nil {
		t.Fatalf("NotifyFleetNotify: %v", err)
	}
	if lastPath != "/v1/fleet-notify" {
		t.Fatalf("fleet-notify path=%q", lastPath)
	}

	// NotifyListPlayers with null players array returns empty non-nil slice.
	players, err := NotifyListPlayers(cfg)
	if err != nil || players == nil || len(players) != 0 {
		t.Fatalf("null players: %v err=%v", players, err)
	}

	// Invalid JSON decode error.
	respBody = "{bad"
	if _, err := NotifyListPlayers(cfg); err == nil {
		t.Fatal("expected decode error")
	}

	// Non-2xx returns error.
	status = http.StatusForbidden
	if err := NotifyKickPlayer(cfg, "uuid-1", ""); err == nil {
		t.Fatal("expected HTTP 403 error on kick")
	}
	if _, err := NotifyListPlayers(cfg); err == nil {
		t.Fatal("expected HTTP 403 error on list players")
	}
}
