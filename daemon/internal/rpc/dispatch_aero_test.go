package rpc

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/aero"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/config"
	services "github.com/Aelion-Solutions/aelion-cloud/gen/go/aelion/cloud/v2/services"
	cloudv2 "github.com/Aelion-Solutions/aelion-cloud/gen/go/aelion/cloud/v2/types"
)

func TestHandleEnsureAeroConfig_MissingServerID(t *testing.T) {
	var got captureRespond
	handleEnsureAeroConfig(&services.ControlEvent_EnsureAeroConfig{
		EnsureAeroConfig: &cloudv2.EnsureAeroConfigRequest{},
	}, got.fn)
	if !got.called || got.ok {
		t.Fatalf("expected failure, ok=%v called=%v", got.ok, got.called)
	}
	if !strings.Contains(got.errMsg, "server_id") {
		t.Fatalf("err = %q", got.errMsg)
	}
}

func TestHandleEnsureAeroConfig_RejectsUnsupportedSoftware(t *testing.T) {
	setupServersRoot(t)
	writeServerMeta(t, "forge-1", cloudv2.ServerSoftware_SERVER_SOFTWARE_FORGE, 25565)

	var got captureRespond
	handleEnsureAeroConfig(&services.ControlEvent_EnsureAeroConfig{
		EnsureAeroConfig: &cloudv2.EnsureAeroConfigRequest{
			ServerId: "forge-1",
			Token:    "tok",
		},
	}, got.fn)
	if !got.called || got.ok {
		t.Fatalf("expected failure, ok=%v", got.ok)
	}
	if !strings.Contains(got.errMsg, "does not support Aero") {
		t.Fatalf("err = %q", got.errMsg)
	}
}

func TestHandleAeroListPlayers_MissingSidecarNotRunningReturnsEmpty(t *testing.T) {
	setupServersRoot(t)
	const id = "orphan-list-1"

	var got captureRespond
	handleAeroListPlayers(&services.ControlEvent_AeroListPlayers{
		AeroListPlayers: &cloudv2.AeroListPlayersRequest{ServerId: id},
	}, got.fn)
	if !got.called || !got.ok {
		t.Fatalf("expected success with empty players, ok=%v err=%q", got.ok, got.errMsg)
	}
	m, ok := got.payload.(map[string]any)
	if !ok {
		t.Fatalf("payload type %T", got.payload)
	}
	players, ok := m["players"].([]map[string]string)
	if !ok {
		t.Fatalf("players type %T value=%#v", m["players"], m["players"])
	}
	if len(players) != 0 {
		t.Fatalf("expected empty players, got %#v", players)
	}
}

func TestHandleAeroListPlayers_MissingSidecarStillRunningFailsClosed(t *testing.T) {
	setupServersRoot(t)
	const id = "tracked-list-1"

	prev := aeroServerTracked
	t.Cleanup(func() { aeroServerTracked = prev })
	aeroServerTracked = func(sid string) bool { return sid == id }

	var got captureRespond
	handleAeroListPlayers(&services.ControlEvent_AeroListPlayers{
		AeroListPlayers: &cloudv2.AeroListPlayersRequest{ServerId: id},
	}, got.fn)
	if !got.called {
		t.Fatal("expected respond to be called")
	}
	if got.ok {
		t.Fatalf("expected failure when sidecar missing but process tracked, payload=%#v", got.payload)
	}
	if !strings.Contains(got.errMsg, "aero sidecar missing") {
		t.Fatalf("err = %q, want to mention missing sidecar", got.errMsg)
	}
	if got.payload != nil {
		t.Fatalf("expected nil payload on failure, got %#v", got.payload)
	}
}

func TestHandleAeroListPlayers_MissingServerID(t *testing.T) {
	var got captureRespond
	handleAeroListPlayers(&services.ControlEvent_AeroListPlayers{
		AeroListPlayers: &cloudv2.AeroListPlayersRequest{},
	}, got.fn)
	if !got.called || got.ok {
		t.Fatalf("expected failure, ok=%v called=%v", got.ok, got.called)
	}
	if !strings.Contains(got.errMsg, "server_id") {
		t.Fatalf("err = %q", got.errMsg)
	}
}

func TestHandleEnsureAeroConfig_WritesAndNoops(t *testing.T) {
	setupServersRoot(t)
	const id = "paper-aero-1"
	writeServerMeta(t, id, cloudv2.ServerSoftware_SERVER_SOFTWARE_PAPER, 25565)

	cfg := aero.Config{
		PanelURL: "https://panel.example",
		ServerID: id,
		Token:    "tok",
		Control: aero.Control{
			Enabled: false,
			Bind:    "127.0.0.1",
			Port:    25580,
			Token:   "ctrl",
		},
	}
	hash := aero.HashConfig(cfg)
	req := &cloudv2.EnsureAeroConfigRequest{
		ServerId:       id,
		ContentHash:    hash,
		PanelUrl:       cfg.PanelURL,
		Token:          cfg.Token,
		ControlEnabled: cfg.Control.Enabled,
		ControlBind:    cfg.Control.Bind,
		ControlPort:    int32(cfg.Control.Port),
		ControlToken:   cfg.Control.Token,
	}

	var first captureRespond
	handleEnsureAeroConfig(&services.ControlEvent_EnsureAeroConfig{EnsureAeroConfig: req}, first.fn)
	if !first.called || !first.ok {
		t.Fatalf("expected success, ok=%v err=%q", first.ok, first.errMsg)
	}
	m, _ := first.payload.(map[string]any)
	if m["written"] != true {
		t.Fatalf("payload = %#v", first.payload)
	}
	identityPath := filepath.Join(config.C.Paths.Servers, id, "plugins", "AelionAero", "aero.ae")
	if _, err := os.Stat(identityPath); err != nil {
		t.Fatal(err)
	}
	// Operator config.yml must remain untouched / uncreated by inject.
	yamlPath := filepath.Join(config.C.Paths.Servers, id, "plugins", "AelionAero", "config.yml")
	if _, err := os.Stat(yamlPath); !os.IsNotExist(err) {
		t.Fatalf("config.yml should not be written by EnsureAeroConfig, err=%v", err)
	}

	var second captureRespond
	handleEnsureAeroConfig(&services.ControlEvent_EnsureAeroConfig{EnsureAeroConfig: req}, second.fn)
	if !second.called || !second.ok {
		t.Fatalf("expected success, ok=%v err=%q", second.ok, second.errMsg)
	}
	m2, _ := second.payload.(map[string]any)
	if m2["written"] != false {
		t.Fatalf("second ensure should not write, payload=%#v", second.payload)
	}
}

func TestHandleAeroBroadcast_ValidationAndMissingSidecar(t *testing.T) {
	setupServersRoot(t)

	// Missing server_id fails cleanly.
	var missingID captureRespond
	handleAeroBroadcast(&services.ControlEvent_AeroBroadcast{
		AeroBroadcast: &cloudv2.AeroBroadcastRequest{Message: "hello"},
	}, missingID.fn)
	if !missingID.called || missingID.ok || !strings.Contains(missingID.errMsg, "server_id") {
		t.Fatalf("expected server_id validation failure, got ok=%v err=%q", missingID.ok, missingID.errMsg)
	}

	// Missing sidecar fails cleanly.
	var missingSidecar captureRespond
	handleAeroBroadcast(&services.ControlEvent_AeroBroadcast{
		AeroBroadcast: &cloudv2.AeroBroadcastRequest{ServerId: "srv-no-sidecar", Type: "chat", Message: "hello"},
	}, missingSidecar.fn)
	if !missingSidecar.called || missingSidecar.ok || !strings.Contains(missingSidecar.errMsg, "aero sidecar missing") {
		t.Fatalf("expected missing sidecar failure, got ok=%v err=%q", missingSidecar.ok, missingSidecar.errMsg)
	}

	// Valid sidecar with empty message fails validation before any network dial.
	const id = "srv-bcast-empty"
	writeServerMeta(t, id, cloudv2.ServerSoftware_SERVER_SOFTWARE_PAPER, 25565)
	cfg := aero.Config{
		PanelURL: "https://panel.example",
		ServerID: id,
		Token:    "tok",
		Control:  aero.Control{Enabled: true, Bind: "127.0.0.1", Port: 25580, Token: "ctrl"},
	}
	if _, err := aero.EnsureConfig(filepath.Join(config.C.Paths.Servers, id), cloudv2.ServerSoftware_SERVER_SOFTWARE_PAPER, cfg, ""); err != nil {
		t.Fatal(err)
	}
	var emptyMsg captureRespond
	handleAeroBroadcast(&services.ControlEvent_AeroBroadcast{
		AeroBroadcast: &cloudv2.AeroBroadcastRequest{ServerId: id, Type: "title", Message: "   "},
	}, emptyMsg.fn)
	if !emptyMsg.called || emptyMsg.ok || !strings.Contains(emptyMsg.errMsg, "message is required") {
		t.Fatalf("expected message required failure, got ok=%v err=%q", emptyMsg.ok, emptyMsg.errMsg)
	}
}

func TestHandleEnsureAeroConfig_WithReadinessGateJSON(t *testing.T) {
	setupServersRoot(t)
	const id = "paper-rg-1"
	writeServerMeta(t, id, cloudv2.ServerSoftware_SERVER_SOFTWARE_PAPER, 25565)

	rgJSON := `{"enabled":true,"requiredPlugins":["PluginA"],"timeoutSeconds":45,"actionOnFailure":"shutdown"}`
	cfg := aero.Config{
		PanelURL: "https://panel.example",
		ServerID: id,
		Token:    "tok",
		Control: aero.Control{
			Enabled: false,
			Bind:    "127.0.0.1",
			Port:    25580,
			Token:   "ctrl",
		},
		ReadinessGate: &aero.ReadinessGate{
			Enabled:         true,
			RequiredPlugins: []string{"PluginA"},
			TimeoutSeconds:  45,
			ActionOnFailure: "shutdown",
		},
	}
	hash := aero.HashConfig(cfg)

	var okResp captureRespond
	handleEnsureAeroConfig(&services.ControlEvent_EnsureAeroConfig{
		EnsureAeroConfig: &cloudv2.EnsureAeroConfigRequest{
			ServerId:          id,
			ContentHash:       hash,
			PanelUrl:          cfg.PanelURL,
			Token:             cfg.Token,
			ControlEnabled:    cfg.Control.Enabled,
			ControlBind:       cfg.Control.Bind,
			ControlPort:       int32(cfg.Control.Port),
			ControlToken:      cfg.Control.Token,
			ReadinessGateJson: &rgJSON,
		},
	}, okResp.fn)
	if !okResp.called || !okResp.ok {
		t.Fatalf("expected success with readinessGate JSON, ok=%v err=%q", okResp.ok, okResp.errMsg)
	}

	raw, err := os.ReadFile(filepath.Join(config.C.Paths.Servers, id, "plugins", "AelionAero", "aero.ae"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), `"requiredPlugins"`) || !strings.Contains(string(raw), `"PluginA"`) {
		t.Fatalf("expected readinessGate written to aero.ae, got:\n%s", string(raw))
	}

	// Malformed readiness_gate_json is rejected cleanly.
	badRG := "{not-json"
	var badResp captureRespond
	handleEnsureAeroConfig(&services.ControlEvent_EnsureAeroConfig{
		EnsureAeroConfig: &cloudv2.EnsureAeroConfigRequest{
			ServerId:          id,
			PanelUrl:          cfg.PanelURL,
			Token:             cfg.Token,
			ReadinessGateJson: &badRG,
		},
	}, badResp.fn)
	if !badResp.called || badResp.ok || !strings.Contains(badResp.errMsg, "invalid readiness_gate_json") {
		t.Fatalf("expected malformed readiness_gate_json failure, got ok=%v err=%q", badResp.ok, badResp.errMsg)
	}
}
