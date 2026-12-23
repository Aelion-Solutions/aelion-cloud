package profile

import (
	"strings"
	"testing"

	cloudv2 "github.com/Aelion-Solutions/aelion-cloud/daemon/gen/go/aelion/cloud/v2/types"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/paths"
)

// Realistic shape after BungeeCord first-start rewrite of our slim stub.
const bungeeDefaultRewrite = `network_compression_threshold: 256
remote_ping_timeout: 5000
remote_ping_cache: -1
timeout: 30000
log_commands: false
online_mode: true
disable_entity_metadata_whitelist: false
servers:
  lobby:
    motd: '&1Just another BungeeCord - Forced Host'
    address: localhost:25565
    restricted: false
listeners:
- query_port: 25577
  motd: '&1Another Bungee server'
  priorities:
  - lobby
  bind_local_address: true
  host: 0.0.0.0:25577
  max_players: 1
  force_default_server: false
ip_forward: false
prevent_proxy_connections: false
groups:
  md_5:
  - admin
`

func TestEnsureBungeeProxySettingsHealsFirstStartRewrite(t *testing.T) {
	dir := t.TempDir()
	if err := writeServerFile(dir, "config.yml", []byte(bungeeDefaultRewrite)); err != nil {
		t.Fatal(err)
	}
	if err := EnsureBungeeProxySettings(dir, 25610, 50); err != nil {
		t.Fatal(err)
	}
	data, err := paths.ReadFileUnder(dir, "config.yml")
	if err != nil {
		t.Fatal(err)
	}
	s := string(data)
	if !strings.Contains(s, "ip_forward: true") {
		t.Fatalf("ip_forward not forced true: %s", s)
	}
	if !strings.Contains(s, "online_mode: true") {
		t.Fatalf("online_mode missing: %s", s)
	}
	if !strings.Contains(s, "host: 0.0.0.0:25610") {
		t.Fatalf("listener host not updated: %s", s)
	}
	if !strings.Contains(s, "query_port: 25610") {
		t.Fatalf("query_port not updated: %s", s)
	}
	if !strings.Contains(s, "max_players: 50") {
		t.Fatalf("max_players not updated: %s", s)
	}
}

func setupBungeeDefaultRewriteDir(t *testing.T, port, maxPlayers int) string {
	dir := t.TempDir()
	if err := writeServerFile(dir, "config.yml", []byte(bungeeDefaultRewrite)); err != nil {
		t.Fatal(err)
	}
	if err := EnsureBungeeProxySettings(dir, port, maxPlayers); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestApplyBungeeRegistryOverDefaultRewrite(t *testing.T) {
	dir := setupBungeeDefaultRewriteDir(t, 25610, 50)
	p := ForSoftware(cloudv2.ServerSoftware_SERVER_SOFTWARE_BUNGEECORD)
	if err := p.ApplyBackendRegistry(dir, []BackendEntry{
		{Name: "paper-lobby", Address: "127.0.0.1:25565", Role: cloudv2.ProxyRelationRole_PROXY_RELATION_ROLE_LOBBY},
		{Name: "paper-game", Address: "127.0.0.1:25566", Role: cloudv2.ProxyRelationRole_PROXY_RELATION_ROLE_BACKEND},
	}); err != nil {
		t.Fatal(err)
	}
	data, err := paths.ReadFileUnder(dir, "config.yml")
	if err != nil {
		t.Fatal(err)
	}
	s := string(data)
	if strings.Contains(s, "localhost:25565") {
		t.Fatalf("default lobby address still present: %s", s)
	}
	if strings.Contains(s, "paper-lobby:") || strings.Contains(s, "paper-game:") {
		t.Fatalf("live backends must not be written to disk: %s", s)
	}
	if strings.Contains(s, "address: 127.0.0.1:25565") || strings.Contains(s, "address: 127.0.0.1:25566") {
		t.Fatalf("live backend addresses must not be written to disk: %s", s)
	}
	if strings.Contains(s, "- paper-lobby") || strings.Contains(s, "- lobby") {
		t.Fatalf("priorities should be empty, not live backends: %s", s)
	}
	if !strings.Contains(s, "priorities: []") && !strings.Contains(s, "priorities:\n") {
		t.Fatalf("expected empty priorities on disk: %s", s)
	}
	if !strings.Contains(s, "ip_forward: true") {
		t.Fatalf("ip_forward lost after registry: %s", s)
	}
	if !strings.Contains(s, "host: 0.0.0.0:25610") {
		t.Fatalf("host lost after registry: %s", s)
	}
}

func TestMergeBungeeServersEmptyFlowMap(t *testing.T) {
	existing := "listeners:\n- host: 0.0.0.0:25577\n  priorities: []\n\nservers: {}\n\nip_forward: true\n"
	out, err := mergeBungeeConfig(existing, []BackendEntry{
		{Name: "lobby1", Address: "127.0.0.1:25565", Role: cloudv2.ProxyRelationRole_PROXY_RELATION_ROLE_LOBBY},
	})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out, "servers: {}") {
		t.Fatalf("empty flow map not replaced: %s", out)
	}
	if !strings.Contains(out, "lobby1:") {
		t.Fatalf("server not merged: %s", out)
	}
	if !strings.Contains(out, "- lobby1") {
		t.Fatalf("priorities not updated from []: %s", out)
	}
	if !strings.Contains(out, "ip_forward: true") {
		t.Fatalf("ip_forward lost: %s", out)
	}
}

func TestEnsureBungeeProxySettings_InvalidPort(t *testing.T) {
	dir := t.TempDir()
	if err := EnsureBungeeProxySettings(dir, 0, 10); err == nil {
		t.Fatal("expected invalid port error")
	}
	if err := EnsureBungeeProxySettings(dir, 70000, 10); err == nil {
		t.Fatal("expected invalid port error")
	}
}

func TestEnsureBungeeProxySettings_EmptyCreatesStub(t *testing.T) {
	dir := t.TempDir()
	if err := EnsureBungeeProxySettings(dir, 25577, 0); err != nil {
		t.Fatal(err)
	}
	data, err := paths.ReadFileUnder(dir, "config.yml")
	if err != nil {
		t.Fatal(err)
	}
	s := string(data)
	if !strings.Contains(s, "host: 0.0.0.0:25577") || !strings.Contains(s, "ip_forward: true") {
		t.Fatalf("stub incomplete: %s", s)
	}
	if !strings.Contains(s, "max_players: 100") {
		t.Fatalf("expected default max_players 100: %s", s)
	}
}

func TestEnsureBungeeProxySettings_NoopWhenUnchanged(t *testing.T) {
	dir := setupBungeeDefaultRewriteDir(t, 25610, 50)
	before, err := paths.ReadFileUnder(dir, "config.yml")
	if err != nil {
		t.Fatal(err)
	}
	if err := EnsureBungeeProxySettings(dir, 25610, 50); err != nil {
		t.Fatal(err)
	}
	after, err := paths.ReadFileUnder(dir, "config.yml")
	if err != nil {
		t.Fatal(err)
	}
	if string(before) != string(after) {
		t.Fatal("expected noop when settings already applied")
	}
}

func TestEnsureBungeeProxySettingsText_MaxPlayersDefault(t *testing.T) {
	got := ensureBungeeProxySettingsText("", 25577, 0)
	if !strings.Contains(got, "max_players: 100") {
		t.Fatalf("want default 100: %s", got)
	}
	if maxPlayersOrDefault(0) != 100 || maxPlayersOrDefault(-1) != 100 || maxPlayersOrDefault(25) != 25 {
		t.Fatal("maxPlayersOrDefault mismatch")
	}
}
