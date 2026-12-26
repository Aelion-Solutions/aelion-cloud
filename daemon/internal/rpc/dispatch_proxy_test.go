package rpc

import (
	"path/filepath"
	"strings"
	"sync"
	"testing"

	services "github.com/Aelion-Solutions/aelion-cloud/daemon/gen/go/aelion/cloud/v2/services"
	cloudv2 "github.com/Aelion-Solutions/aelion-cloud/daemon/gen/go/aelion/cloud/v2/types"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/config"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/fsperm"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/paths"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/profile"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/servermetadata"
)

func TestConvertProxyBackendEntries(t *testing.T) {
	got := convertProxyBackendEntries([]*cloudv2.ProxyBackend{
		{
			Name:    "Lobby",
			Address: "10.0.0.1:25565",
			Role:    cloudv2.ProxyRelationRole_PROXY_RELATION_ROLE_LOBBY,
		},
		nil,
		{
			Name:    "Game",
			Address: "10.0.0.2:25566",
			Role:    cloudv2.ProxyRelationRole_PROXY_RELATION_ROLE_BACKEND,
		},
	})
	if len(got) != 3 {
		t.Fatalf("len = %d, want 3 (nil proto still converts)", len(got))
	}
	if got[0].Name != "Lobby" || got[0].Address != "10.0.0.1:25565" {
		t.Fatalf("entry0 = %+v", got[0])
	}
	if got[0].Role != cloudv2.ProxyRelationRole_PROXY_RELATION_ROLE_LOBBY {
		t.Fatalf("role = %v", got[0].Role)
	}
	if got[1].Name != "" || got[1].Address != "" {
		t.Fatalf("nil proto should yield zero entry, got %+v", got[1])
	}
	if got[2].Name != "Game" {
		t.Fatalf("entry2 = %+v", got[2])
	}

	if empty := convertProxyBackendEntries(nil); len(empty) != 0 {
		t.Fatalf("nil backends: %+v", empty)
	}
}

func TestHandleUpdateProxyBackends_MissingServerID(t *testing.T) {
	var got captureRespond
	handleUpdateProxyBackends(&services.ControlEvent_UpdateProxyBackends{
		UpdateProxyBackends: &cloudv2.UpdateProxyBackendsRequest{},
	}, got.fn)
	if !got.called || got.ok {
		t.Fatalf("expected failure")
	}
	if !strings.Contains(got.errMsg, "server_id") {
		t.Fatalf("err = %q", got.errMsg)
	}
}

func TestHandleUpdateProxyBackends_RejectsDedicated(t *testing.T) {
	setupServersRoot(t)
	writeServerMeta(t, "paper-1", cloudv2.ServerSoftware_SERVER_SOFTWARE_PAPER, 25565)

	var got captureRespond
	handleUpdateProxyBackends(&services.ControlEvent_UpdateProxyBackends{
		UpdateProxyBackends: &cloudv2.UpdateProxyBackendsRequest{
			ServerId: "paper-1",
			Backends: []*cloudv2.ProxyBackend{{Name: "x", Address: "127.0.0.1:1"}},
		},
	}, got.fn)
	if !got.called || got.ok {
		t.Fatalf("expected failure")
	}
	if !strings.Contains(got.errMsg, "not proxy") {
		t.Fatalf("err = %q", got.errMsg)
	}
}

func mustWriteServerFile(t *testing.T, serverPath, name, body string) {
	t.Helper()
	if err := fsperm.WriteFile(filepath.Join(serverPath, name), []byte(body)); err != nil {
		t.Fatal(err)
	}
}

func mustContain(t *testing.T, body, want, label string) {
	t.Helper()
	if !strings.Contains(body, want) {
		t.Fatalf("%s missing %q in:\n%s", label, want, body)
	}
}

func TestHandleUpdateProxyBackends_VelocityAppliesRegistry(t *testing.T) {
	setupServersRoot(t)
	const id = "vel-proxy"
	writeServerMeta(t, id, cloudv2.ServerSoftware_SERVER_SOFTWARE_VELOCITY, 25577)
	serverPath := filepath.Join(config.C.Paths.Servers, id)
	mustWriteServerFile(t, serverPath, "velocity.toml", "bind = \"0.0.0.0:25577\"\nmotd = \"test\"\n")

	var got captureRespond
	handleUpdateProxyBackends(&services.ControlEvent_UpdateProxyBackends{
		UpdateProxyBackends: &cloudv2.UpdateProxyBackendsRequest{
			ServerId: id,
			Backends: []*cloudv2.ProxyBackend{
				{Name: "lobby", Address: "127.0.0.1:25565", Role: cloudv2.ProxyRelationRole_PROXY_RELATION_ROLE_LOBBY},
				{Name: "game", Address: "127.0.0.1:25566", Role: cloudv2.ProxyRelationRole_PROXY_RELATION_ROLE_BACKEND},
			},
		},
	}, got.fn)
	if !got.called || !got.ok {
		t.Fatalf("expected success, ok=%v err=%q", got.ok, got.errMsg)
	}
	m, _ := got.payload.(map[string]any)
	if m["count"] != 2 {
		t.Fatalf("count = %v, want 2", m["count"])
	}
	if m["diskSynced"] != true {
		t.Fatalf("diskSynced = %v, want true", m["diskSynced"])
	}
	if _, ok := m["aeroApplied"]; ok {
		t.Fatalf("aeroApplied should be omitted when process not running, got %v", m["aeroApplied"])
	}
	data, err := paths.ReadFileUnder(serverPath, "velocity.toml")
	if err != nil {
		t.Fatal(err)
	}
	s := string(data)
	mustContain(t, s, `lobby = "127.0.0.1:25565"`, "velocity lobby backend")
	mustContain(t, s, `game = "127.0.0.1:25566"`, "velocity game backend")
	mustContain(t, s, `try = ["lobby"]`, "velocity try list")
	secret, err := paths.ReadFileUnder(serverPath, "forwarding.secret")
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(string(secret)) == "" {
		t.Fatal("expected forwarding secret from ensureProxyServerReady")
	}
}

func TestHandleUpdateProxyBackends_VelocityRejectsCorruptToml(t *testing.T) {
	setupServersRoot(t)
	const id = "vel-corrupt"
	writeServerMeta(t, id, cloudv2.ServerSoftware_SERVER_SOFTWARE_VELOCITY, 25577)
	serverPath := filepath.Join(config.C.Paths.Servers, id)
	mustWriteServerFile(t, serverPath, "velocity.toml", strings.Join([]string{
		`bind = "0.0.0.0:25577"`,
		``,
		`[servers]`,
		`try = []`,
		``,
		`[servers]`,
		`old = "1.2.3.4:1"`,
		`try = ["old"]`,
		``,
	}, "\n"))

	var got captureRespond
	handleUpdateProxyBackends(&services.ControlEvent_UpdateProxyBackends{
		UpdateProxyBackends: &cloudv2.UpdateProxyBackendsRequest{
			ServerId: id,
			Backends: []*cloudv2.ProxyBackend{
				{Name: "lobby", Address: "127.0.0.1:25565", Role: cloudv2.ProxyRelationRole_PROXY_RELATION_ROLE_LOBBY},
			},
		},
	}, got.fn)
	if !got.called || got.ok {
		t.Fatalf("expected parse failure for corrupt toml, ok=%v err=%q", got.ok, got.errMsg)
	}
	if !strings.Contains(got.errMsg, "parse velocity.toml") {
		t.Fatalf("expected parse error, got %q", got.errMsg)
	}
}

func TestHandleUpdateProxyBackends_BungeeAppliesRegistry(t *testing.T) {
	setupServersRoot(t)
	const id = "bungee-proxy"
	writeServerMeta(t, id, cloudv2.ServerSoftware_SERVER_SOFTWARE_BUNGEECORD, 25577)
	serverPath := filepath.Join(config.C.Paths.Servers, id)
	mustWriteServerFile(t, serverPath, "config.yml", `online_mode: true
servers:
  lobby:
    address: localhost:25565
    restricted: false
listeners:
- query_port: 25577
  priorities:
  - lobby
  host: 0.0.0.0:25577
  max_players: 1
ip_forward: false
`)

	var got captureRespond
	handleUpdateProxyBackends(&services.ControlEvent_UpdateProxyBackends{
		UpdateProxyBackends: &cloudv2.UpdateProxyBackendsRequest{
			ServerId: id,
			Backends: []*cloudv2.ProxyBackend{
				{Name: "paper-lobby", Address: "127.0.0.1:25565", Role: cloudv2.ProxyRelationRole_PROXY_RELATION_ROLE_LOBBY},
			},
		},
	}, got.fn)
	if !got.called || !got.ok {
		t.Fatalf("expected success, ok=%v err=%q", got.ok, got.errMsg)
	}
	data, err := paths.ReadFileUnder(serverPath, "config.yml")
	if err != nil {
		t.Fatal(err)
	}
	s := string(data)
	mustContain(t, s, "ip_forward: true", "ip_forward")
	mustContain(t, s, "paper-lobby:", "bungee backend entry")
	mustContain(t, s, "address: 127.0.0.1:25565", "bungee backend address")
	mustContain(t, s, "- paper-lobby", "bungee listener priority")
	if strings.Contains(s, "localhost:25565") {
		t.Fatalf("default lobby address still present:\n%s", s)
	}
}

func TestHandleUpdateProxyBackends_SerializedWithEnsureVelocityForwarding(t *testing.T) {
	setupServersRoot(t)
	const id = "vel-race"
	writeServerMeta(t, id, cloudv2.ServerSoftware_SERVER_SOFTWARE_VELOCITY, 25577)
	serverPath := filepath.Join(config.C.Paths.Servers, id)
	mustWriteServerFile(t, serverPath, "velocity.toml", "bind = \"0.0.0.0:25577\"\nmotd = \"race\"\n")

	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(2)
		go func() {
			defer wg.Done()
			var res captureRespond
			handleUpdateProxyBackends(&services.ControlEvent_UpdateProxyBackends{
				UpdateProxyBackends: &cloudv2.UpdateProxyBackendsRequest{
					ServerId: id,
					Backends: []*cloudv2.ProxyBackend{
						{Name: "lobby", Address: "127.0.0.1:25565", Role: cloudv2.ProxyRelationRole_PROXY_RELATION_ROLE_LOBBY},
					},
				},
			}, res.fn)
			if !res.ok {
				t.Errorf("handleUpdateProxyBackends failed under contention: %s", res.errMsg)
			}
		}()
		go func() {
			defer wg.Done()
			var res captureRespond
			handleEnsureVelocityForwarding(&services.ControlEvent_EnsureVelocityForwarding{
				EnsureVelocityForwarding: &cloudv2.EnsureVelocityForwardingRequest{ServerId: id},
			}, res.fn)
			if !res.ok {
				t.Errorf("handleEnsureVelocityForwarding failed under contention: %s", res.errMsg)
			}
		}()
	}
	wg.Wait()

	data, err := paths.ReadFileUnder(serverPath, "velocity.toml")
	if err != nil {
		t.Fatal(err)
	}
	s := string(data)
	mustContain(t, s, `lobby = "127.0.0.1:25565"`, "backend preserved after concurrent forwarding")
	mustContain(t, s, `forwarding-secret-file = "forwarding.secret"`, "forwarding secret file preserved")

	proxyConfigLocksMu.Lock()
	remaining := len(proxyConfigLocks)
	proxyConfigLocksMu.Unlock()
	if remaining != 0 {
		t.Fatalf("expected proxyConfigLocks evicted to 0, got %d", remaining)
	}
}

func TestEnsureProxyServerReady_VelocityAndBungee(t *testing.T) {
	setupServersRoot(t)

	velPath := filepath.Join(config.C.Paths.Servers, "vel")
	if err := fsperm.MkdirAll(velPath); err != nil {
		t.Fatal(err)
	}
	vel := profile.ForSoftware(cloudv2.ServerSoftware_SERVER_SOFTWARE_VELOCITY)
	if err := ensureProxyServerReady(vel, servermetadata.Record{
		Software: cloudv2.ServerSoftware_SERVER_SOFTWARE_VELOCITY,
		Port:     25577,
	}, velPath); err != nil {
		t.Fatal(err)
	}
	if _, err := paths.ReadFileUnder(velPath, "forwarding.secret"); err != nil {
		t.Fatal(err)
	}

	bungeePath := filepath.Join(config.C.Paths.Servers, "bungee")
	if err := fsperm.MkdirAll(bungeePath); err != nil {
		t.Fatal(err)
	}
	bungee := profile.ForSoftware(cloudv2.ServerSoftware_SERVER_SOFTWARE_BUNGEECORD)
	if err := ensureProxyServerReady(bungee, servermetadata.Record{
		Software:   cloudv2.ServerSoftware_SERVER_SOFTWARE_BUNGEECORD,
		Port:       25610,
		MaxPlayers: 40,
	}, bungeePath); err != nil {
		t.Fatal(err)
	}
	data, err := paths.ReadFileUnder(bungeePath, "config.yml")
	if err != nil {
		t.Fatal(err)
	}
	s := string(data)
	if !strings.Contains(s, "host: 0.0.0.0:25610") || !strings.Contains(s, "ip_forward: true") {
		t.Fatalf("bungee stub incomplete: %s", s)
	}
}

func TestTryAeroHotApply(t *testing.T) {
	setupServersRoot(t)
	const id = "vel-aero"
	serverPath := filepath.Join(config.C.Paths.Servers, id)
	if err := fsperm.MkdirAll(serverPath); err != nil {
		t.Fatal(err)
	}

	// Sidecar missing → false
	if tryAeroHotApply(serverPath, nil) {
		t.Fatal("expected false without sidecar")
	}

	cfgJSON := `{
  "panelUrl": "https://panel.example",
  "serverId": "vel-aero",
  "token": "tok",
  "control": { "enabled": true, "bind": "127.0.0.1", "port": 1, "token": "ctrl" }
}`
	if err := fsperm.WriteFile(filepath.Join(serverPath, ".aelion-aero.ae"), []byte(cfgJSON)); err != nil {
		t.Fatal(err)
	}
	// Port 1 unreachable → false (fallback path)
	if tryAeroHotApply(serverPath, []profile.BackendEntry{
		{Name: "lobby", Address: "127.0.0.1:25565", Role: cloudv2.ProxyRelationRole_PROXY_RELATION_ROLE_LOBBY},
	}) {
		t.Fatal("expected false when control API unreachable")
	}
}
