package rpc

import (
	"path/filepath"
	"strings"
	"testing"

	services "github.com/Aelion-Solutions/aelion-cloud/daemon/gen/go/aelion/cloud/v2/services"
	cloudv2 "github.com/Aelion-Solutions/aelion-cloud/daemon/gen/go/aelion/cloud/v2/types"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/config"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/fsperm"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/paths"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/servermetadata"
)

func setupServersRoot(t *testing.T) string {
	t.Helper()
	prev := config.C.Paths.Servers
	dir := t.TempDir()
	config.C.Paths.Servers = dir
	t.Cleanup(func() { config.C.Paths.Servers = prev })
	return dir
}

func writeServerMeta(t *testing.T, serverID string, software cloudv2.ServerSoftware, port int) {
	t.Helper()
	if err := fsperm.MkdirAll(filepath.Join(config.C.Paths.Servers, serverID)); err != nil {
		t.Fatal(err)
	}
	if err := servermetadata.Write(serverID, servermetadata.Record{
		Software: software,
		Port:     port,
	}); err != nil {
		t.Fatal(err)
	}
}

type captureRespond struct {
	ok      bool
	errMsg  string
	payload any
	called  bool
}

func (c *captureRespond) fn(ok bool, errMsg string, payload any) {
	c.called = true
	c.ok = ok
	c.errMsg = errMsg
	c.payload = payload
}

func TestHandleEnsureVelocityForwarding_MissingServerID(t *testing.T) {
	var got captureRespond
	handleEnsureVelocityForwarding(&services.ControlEvent_EnsureVelocityForwarding{
		EnsureVelocityForwarding: &cloudv2.EnsureVelocityForwardingRequest{},
	}, got.fn)
	if !got.called || got.ok {
		t.Fatalf("expected failure, got ok=%v called=%v", got.ok, got.called)
	}
	if !strings.Contains(got.errMsg, "server_id") {
		t.Fatalf("err = %q", got.errMsg)
	}
}

func TestHandleEnsureVelocityForwarding_RejectsNonVelocity(t *testing.T) {
	setupServersRoot(t)
	writeServerMeta(t, "paper-1", cloudv2.ServerSoftware_SERVER_SOFTWARE_PAPER, 25565)

	var got captureRespond
	handleEnsureVelocityForwarding(&services.ControlEvent_EnsureVelocityForwarding{
		EnsureVelocityForwarding: &cloudv2.EnsureVelocityForwardingRequest{ServerId: "paper-1"},
	}, got.fn)
	if !got.called || got.ok {
		t.Fatalf("expected failure, got ok=%v", got.ok)
	}
	if !strings.Contains(got.errMsg, "not Velocity") {
		t.Fatalf("err = %q", got.errMsg)
	}
}

func TestHandleEnsureVelocityForwarding_WritesSecret(t *testing.T) {
	setupServersRoot(t)
	const id = "vel-1"
	writeServerMeta(t, id, cloudv2.ServerSoftware_SERVER_SOFTWARE_VELOCITY, 25577)

	var got captureRespond
	handleEnsureVelocityForwarding(&services.ControlEvent_EnsureVelocityForwarding{
		EnsureVelocityForwarding: &cloudv2.EnsureVelocityForwardingRequest{ServerId: id},
	}, got.fn)
	if !got.called || !got.ok {
		t.Fatalf("expected success, ok=%v err=%q", got.ok, got.errMsg)
	}
	m, _ := got.payload.(map[string]any)
	secret, _ := m["secret"].(string)
	if secret == "" {
		t.Fatal("expected secret in payload")
	}
	data, err := paths.ReadFileUnder(filepath.Join(config.C.Paths.Servers, id), "forwarding.secret")
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(string(data)) != secret {
		t.Fatalf("secret file mismatch")
	}
	toml, err := paths.ReadFileUnder(filepath.Join(config.C.Paths.Servers, id), "velocity.toml")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(toml), `player-info-forwarding-mode = "modern"`) {
		t.Fatalf("missing modern forwarding: %s", toml)
	}
}

func TestHandleConfigureBackendProxyMode_MissingServerID(t *testing.T) {
	var got captureRespond
	handleConfigureBackendProxyMode(&services.ControlEvent_ConfigureBackendProxyMode{
		ConfigureBackendProxyMode: &cloudv2.ConfigureBackendProxyModeRequest{Enabled: true},
	}, got.fn)
	if !got.called || got.ok {
		t.Fatalf("expected failure")
	}
}

func TestHandleConfigureBackendProxyMode_EnableVelocitySecret(t *testing.T) {
	setupServersRoot(t)
	const id = "paper-vel"
	if err := fsperm.MkdirAll(filepath.Join(config.C.Paths.Servers, id)); err != nil {
		t.Fatal(err)
	}

	var got captureRespond
	handleConfigureBackendProxyMode(&services.ControlEvent_ConfigureBackendProxyMode{
		ConfigureBackendProxyMode: &cloudv2.ConfigureBackendProxyModeRequest{
			ServerId:           id,
			Enabled:            true,
			ForwardingSecret:   "panel-secret",
			VelocityOnlineMode: true,
		},
	}, got.fn)
	if !got.called || !got.ok {
		t.Fatalf("expected success, ok=%v err=%q", got.ok, got.errMsg)
	}
	data, err := paths.ReadFileUnder(filepath.Join(config.C.Paths.Servers, id), "config/paper-global.yml")
	if err != nil {
		t.Fatal(err)
	}
	s := string(data)
	if !strings.Contains(s, "enabled: true") || !strings.Contains(s, `secret: "panel-secret"`) {
		t.Fatalf("paper-global missing velocity block: %s", s)
	}
}

func TestHandleConfigureBackendProxyMode_EnableLegacyBungee(t *testing.T) {
	setupServersRoot(t)
	const id = "paper-bungee"
	if err := fsperm.MkdirAll(filepath.Join(config.C.Paths.Servers, id)); err != nil {
		t.Fatal(err)
	}

	var got captureRespond
	handleConfigureBackendProxyMode(&services.ControlEvent_ConfigureBackendProxyMode{
		ConfigureBackendProxyMode: &cloudv2.ConfigureBackendProxyModeRequest{
			ServerId: id,
			Enabled:  true,
			// empty secret → legacy BungeeCord path
		},
	}, got.fn)
	if !got.called || !got.ok {
		t.Fatalf("expected success, ok=%v err=%q", got.ok, got.errMsg)
	}
	data, err := paths.ReadFileUnder(filepath.Join(config.C.Paths.Servers, id), "spigot.yml")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "bungeecord: true") {
		t.Fatalf("expected bungeecord true: %s", data)
	}
}

func TestHandleConfigureBackendProxyMode_Disable(t *testing.T) {
	setupServersRoot(t)
	const id = "paper-off"
	serverPath := filepath.Join(config.C.Paths.Servers, id)
	if err := fsperm.MkdirAll(filepath.Join(serverPath, "config")); err != nil {
		t.Fatal(err)
	}
	if err := fsperm.WriteFile(filepath.Join(serverPath, "spigot.yml"), []byte("settings:\n  bungeecord: true\n")); err != nil {
		t.Fatal(err)
	}
	if err := fsperm.WriteFile(filepath.Join(serverPath, "config", "paper-global.yml"), []byte(
		"proxies:\n  velocity:\n    enabled: true\n    online-mode: true\n    secret: \"x\"\n",
	)); err != nil {
		t.Fatal(err)
	}

	var got captureRespond
	handleConfigureBackendProxyMode(&services.ControlEvent_ConfigureBackendProxyMode{
		ConfigureBackendProxyMode: &cloudv2.ConfigureBackendProxyModeRequest{
			ServerId: id,
			Enabled:  false,
		},
	}, got.fn)
	if !got.called || !got.ok {
		t.Fatalf("expected success, ok=%v err=%q", got.ok, got.errMsg)
	}
	spigot, err := paths.ReadFileUnder(serverPath, "spigot.yml")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(spigot), "bungeecord: false") {
		t.Fatalf("expected bungeecord false: %s", spigot)
	}
	paper, err := paths.ReadFileUnder(serverPath, "config/paper-global.yml")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(paper), "enabled: false") {
		t.Fatalf("expected velocity disabled: %s", paper)
	}
}
