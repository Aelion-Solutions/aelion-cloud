package profile

import (
	"strings"
	"testing"

	cloudv2 "github.com/Aelion-Solutions/aelion-cloud/daemon/gen/go/aelion/cloud/v2/types"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/paths"
	toml "github.com/pelletier/go-toml/v2"
)

func hasTomlAssign(s, key, value string) bool {
	return strings.Contains(s, key+` = "`+value+`"`) || strings.Contains(s, key+` = '`+value+`'`)
}

func hasTomlTry(s string, name string) bool {
	return strings.Contains(s, `try = ["`+name+`"]`) || strings.Contains(s, `try = ['`+name+`']`)
}

// assertEmptyOnDiskServers checks ApplyBackendRegistry left no live backends
// (Aero owns the in-memory registry; on-disk try must be []).
func assertEmptyOnDiskServers(t *testing.T, servers map[string]any) {
	t.Helper()
	try, ok := servers["try"]
	if !ok {
		t.Fatalf("servers.try missing: %#v", servers)
	}
	switch v := try.(type) {
	case []any:
		if len(v) != 0 {
			t.Fatalf("expected empty try, got %#v", v)
		}
	case []string:
		if len(v) != 0 {
			t.Fatalf("expected empty try, got %#v", v)
		}
	default:
		t.Fatalf("unexpected try type: %#v", try)
	}
	for k := range servers {
		if k == "try" {
			continue
		}
		t.Fatalf("expected no live backends on disk, found %q: %#v", k, servers)
	}
}

func TestRenderVelocityServersIncludesTry(t *testing.T) {
	p := ForSoftware(cloudv2.ServerSoftware_SERVER_SOFTWARE_VELOCITY)
	out, err := p.RenderBackendRegistry([]BackendEntry{
		{Name: "Lobby-1", Address: "10.0.0.1:25565", Role: cloudv2.ProxyRelationRole_PROXY_RELATION_ROLE_LOBBY},
		{Name: "Game_A", Address: "10.0.0.2:25566", Role: cloudv2.ProxyRelationRole_PROXY_RELATION_ROLE_BACKEND},
	})
	if err != nil {
		t.Fatal(err)
	}
	s := string(out)
	if !hasTomlAssign(s, "Lobby-1", "10.0.0.1:25565") {
		t.Fatalf("missing lobby entry: %s", s)
	}
	if !hasTomlAssign(s, "Game_A", "10.0.0.2:25566") {
		t.Fatalf("missing game entry: %s", s)
	}
	if !hasTomlTry(s, "Lobby-1") {
		t.Fatalf("missing try list: %s", s)
	}
}

func TestRenderVelocityServersEmptyWritesEmptyTry(t *testing.T) {
	p := ForSoftware(cloudv2.ServerSoftware_SERVER_SOFTWARE_VELOCITY)
	out, err := p.RenderBackendRegistry(nil)
	if err != nil {
		t.Fatal(err)
	}
	s := string(out)
	if !strings.Contains(s, "try = []") {
		t.Fatalf("expected empty try list, got: %s", s)
	}
	if strings.Contains(s, "lobby") {
		t.Fatalf("must not default to lobby: %s", s)
	}
}

func TestApplyVelocityMergesServersSection(t *testing.T) {
	dir := t.TempDir()
	if err := writeServerFile(dir, "velocity.toml", []byte("bind = \"0.0.0.0:25577\"\nmotd = \"x\"\n\n[servers]\nold = \"1.2.3.4:1\"\ntry = [\"old\"]\n")); err != nil {
		t.Fatal(err)
	}
	p := ForSoftware(cloudv2.ServerSoftware_SERVER_SOFTWARE_VELOCITY)
	if err := p.ApplyBackendRegistry(dir, []BackendEntry{
		{Name: "lobby", Address: "127.0.0.1:25565", Role: cloudv2.ProxyRelationRole_PROXY_RELATION_ROLE_LOBBY},
	}); err != nil {
		t.Fatal(err)
	}
	data, err := paths.ReadFileUnder(dir, "velocity.toml")
	if err != nil {
		t.Fatal(err)
	}
	s := string(data)
	doc := assertVelocityDocValid(t, s)
	if !hasTomlAssign(s, "bind", "0.0.0.0:25577") {
		t.Fatalf("lost bind: %s", s)
	}
	if doc["motd"] != "x" {
		t.Fatalf("lost motd: %#v", doc["motd"])
	}
	servers := doc["servers"].(map[string]any)
	if _, ok := servers["old"]; ok {
		t.Fatalf("old server not cleared: %#v", servers)
	}
	assertEmptyOnDiskServers(t, servers)
	if !strings.Contains(s, "try = []") {
		t.Fatalf("expected empty try on disk: %s", s)
	}
}

func TestApplyVelocityClearsExampleForcedHosts(t *testing.T) {
	dir := t.TempDir()
	initial := strings.Join([]string{
		`bind = "0.0.0.0:25577"`,
		``,
		`[servers]`,
		`lobby = "127.0.0.1:30066"`,
		`factions = "127.0.0.1:30067"`,
		`minigames = "127.0.0.1:30068"`,
		`try = ["lobby"]`,
		``,
		`[forced-hosts]`,
		`"lobby.example.com" = ["lobby"]`,
		`"factions.example.com" = ["factions"]`,
		`"minigames.example.com" = ["minigames"]`,
		``,
	}, "\n")
	if err := writeServerFile(dir, "velocity.toml", []byte(initial)); err != nil {
		t.Fatal(err)
	}
	p := ForSoftware(cloudv2.ServerSoftware_SERVER_SOFTWARE_VELOCITY)
	if err := p.ApplyBackendRegistry(dir, []BackendEntry{
		{Name: "paper-1", Address: "127.0.0.1:25565", Role: cloudv2.ProxyRelationRole_PROXY_RELATION_ROLE_BACKEND},
	}); err != nil {
		t.Fatal(err)
	}
	data, err := paths.ReadFileUnder(dir, "velocity.toml")
	if err != nil {
		t.Fatal(err)
	}
	s := string(data)
	doc := assertVelocityDocValid(t, s)
	if strings.Contains(s, "lobby.example.com") || strings.Contains(s, "factions.example.com") {
		t.Fatalf("example forced-hosts not cleared: %s", s)
	}
	servers := doc["servers"].(map[string]any)
	if _, ok := servers["factions"]; ok || func() bool { _, ok := servers["minigames"]; return ok }() {
		t.Fatalf("example servers not cleared: %#v", servers)
	}
	if _, ok := servers["lobby"]; ok || func() bool { _, ok := servers["paper-1"]; return ok }() {
		t.Fatalf("live backends must not be written to disk: %#v", servers)
	}
	assertEmptyOnDiskServers(t, servers)
}

func TestApplyVelocityRejectsDuplicateOrphanQuotedHeaders(t *testing.T) {
	dir := t.TempDir()
	// Duplicate quoted table headers make the file unparseable - reject, no rebuild.
	initial := strings.Join([]string{
		`bind = "0.0.0.0:25577"`,
		``,
		`[servers]`,
		`try = []`,
		`["local-e2e-paper-1784841721"]`,
		`["local-e2e-paper-1784841721"]`,
		``,
		`[forced-hosts]`,
		``,
	}, "\n")
	if err := writeServerFile(dir, "velocity.toml", []byte(initial)); err != nil {
		t.Fatal(err)
	}
	p := ForSoftware(cloudv2.ServerSoftware_SERVER_SOFTWARE_VELOCITY)
	err := p.ApplyBackendRegistry(dir, []BackendEntry{
		{Name: "test2", Address: "127.0.0.1:25565", Role: cloudv2.ProxyRelationRole_PROXY_RELATION_ROLE_LOBBY},
	})
	if err == nil || !strings.Contains(err.Error(), "parse velocity.toml") {
		t.Fatalf("expected parse error for duplicate orphan headers, got %v", err)
	}
}

func TestApplyVelocityReplacesInlineServersTable(t *testing.T) {
	dir := t.TempDir()
	// NightConfig treats servers = {} and [servers] as the same path.
	initial := strings.Join([]string{
		`bind = "0.0.0.0:25577"`,
		`motd = "x"`,
		`servers = {}`,
		`forced-hosts = {}`,
		``,
	}, "\n")
	if err := writeServerFile(dir, "velocity.toml", []byte(initial)); err != nil {
		t.Fatal(err)
	}
	p := ForSoftware(cloudv2.ServerSoftware_SERVER_SOFTWARE_VELOCITY)
	if err := p.ApplyBackendRegistry(dir, []BackendEntry{
		{Name: "lobby", Address: "127.0.0.1:25565", Role: cloudv2.ProxyRelationRole_PROXY_RELATION_ROLE_LOBBY},
	}); err != nil {
		t.Fatal(err)
	}
	data, err := paths.ReadFileUnder(dir, "velocity.toml")
	if err != nil {
		t.Fatal(err)
	}
	s := string(data)
	if strings.Contains(s, "servers =") {
		t.Fatalf("inline servers key left in place (duplicate path): %s", s)
	}
	// Empty forced-hosts = {} is already clear - leave Velocity's inline form alone.
	doc := assertVelocityDocValid(t, s)
	if !strings.Contains(s, "forced-hosts = {}") && doc["forced-hosts"] == nil {
		t.Fatalf("empty forced-hosts should be preserved or present, got: %s", s)
	}
	if strings.Count(s, "[servers]") != 1 {
		t.Fatalf("expected exactly one [servers] table: %s", s)
	}
	if hasTomlAssign(s, "lobby", "127.0.0.1:25565") {
		t.Fatalf("live backends must not be written to disk: %s", s)
	}
	if !strings.Contains(s, "try = []") {
		t.Fatalf("expected empty try on disk: %s", s)
	}
	if !hasTomlAssign(s, "bind", "0.0.0.0:25577") {
		t.Fatalf("lost bind: %s", s)
	}
}

func TestApplyVelocityRejectsDuplicateServersTables(t *testing.T) {
	dir := t.TempDir()
	initial := strings.Join([]string{
		`bind = "0.0.0.0:25577"`,
		``,
		`[servers]`,
		`try = []`,
		``,
		`[forced-hosts]`,
		``,
		`[servers]`,
		`old = "1.2.3.4:1"`,
		`try = ["old"]`,
		``,
		`[advanced]`,
		`compression-threshold = 256`,
		``,
	}, "\n")
	if err := writeServerFile(dir, "velocity.toml", []byte(initial)); err != nil {
		t.Fatal(err)
	}
	p := ForSoftware(cloudv2.ServerSoftware_SERVER_SOFTWARE_VELOCITY)
	err := p.ApplyBackendRegistry(dir, []BackendEntry{
		{Name: "lobby", Address: "127.0.0.1:25565", Role: cloudv2.ProxyRelationRole_PROXY_RELATION_ROLE_LOBBY},
	})
	if err == nil || !strings.Contains(err.Error(), "parse velocity.toml") {
		t.Fatalf("expected parse error for duplicate [servers], got %v", err)
	}
}

func TestApplyVelocityHandlesServersHeaderWithComment(t *testing.T) {
	dir := t.TempDir()
	initial := strings.Join([]string{
		`bind = "0.0.0.0:25577"`,
		``,
		`[servers] # backends`,
		`old = "1.2.3.4:1"`,
		`try = ["old"]`,
		``,
		`[forced-hosts]`,
		``,
	}, "\n")
	if err := writeServerFile(dir, "velocity.toml", []byte(initial)); err != nil {
		t.Fatal(err)
	}
	p := ForSoftware(cloudv2.ServerSoftware_SERVER_SOFTWARE_VELOCITY)
	if err := p.ApplyBackendRegistry(dir, []BackendEntry{
		{Name: "lobby", Address: "127.0.0.1:25565", Role: cloudv2.ProxyRelationRole_PROXY_RELATION_ROLE_LOBBY},
	}); err != nil {
		t.Fatal(err)
	}
	data, err := paths.ReadFileUnder(dir, "velocity.toml")
	if err != nil {
		t.Fatal(err)
	}
	s := string(data)
	if strings.Count(s, "[servers]") != 1 {
		t.Fatalf("expected one [servers] table: %s", s)
	}
	if strings.Contains(s, `old = "`) || strings.Contains(s, `old = '`) {
		t.Fatalf("commented header section not replaced: %s", s)
	}
	if hasTomlAssign(s, "lobby", "127.0.0.1:25565") {
		t.Fatalf("live backends must not be written to disk: %s", s)
	}
	if !strings.Contains(s, "try = []") {
		t.Fatalf("expected empty try on disk: %s", s)
	}
	if !hasTomlAssign(s, "bind", "0.0.0.0:25577") {
		t.Fatalf("lost bind: %s", s)
	}
}

func TestRenderBungeeServers(t *testing.T) {
	p := ForSoftware(cloudv2.ServerSoftware_SERVER_SOFTWARE_BUNGEECORD)
	out, err := p.RenderBackendRegistry([]BackendEntry{
		{Name: "lobby", Address: "127.0.0.1:25565", Role: cloudv2.ProxyRelationRole_PROXY_RELATION_ROLE_LOBBY},
	})
	if err != nil {
		t.Fatal(err)
	}
	s := string(out)
	if !strings.Contains(s, "servers:") || !strings.Contains(s, "address: 127.0.0.1:25565") {
		t.Fatalf("unexpected bungee render: %s", s)
	}
}

func TestJavaDedicatedRejectsBackendRegistry(t *testing.T) {
	p := ForSoftware(cloudv2.ServerSoftware_SERVER_SOFTWARE_PAPER)
	_, err := p.RenderBackendRegistry(nil)
	if err == nil {
		t.Fatal("expected error for non-proxy")
	}
}

func TestSanitizeProxyName(t *testing.T) {
	tests := []struct {
		in, want string
	}{
		{"", ""},
		{"  ", ""},
		{"Lobby-1", "Lobby-1"},
		{"Game A", "Game_A"},
		{"café", "caf"},
		{"!!!", "server"},
		{"__ab__", "ab"},
	}
	for _, tt := range tests {
		if got := sanitizeProxyName(tt.in); got != tt.want {
			t.Errorf("sanitizeProxyName(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func TestIsTryRole(t *testing.T) {
	if !isTryRole(cloudv2.ProxyRelationRole_PROXY_RELATION_ROLE_LOBBY) {
		t.Fatal("lobby should be try role")
	}
	if !isTryRole(cloudv2.ProxyRelationRole_PROXY_RELATION_ROLE_TRY) {
		t.Fatal("try should be try role")
	}
	if isTryRole(cloudv2.ProxyRelationRole_PROXY_RELATION_ROLE_BACKEND) {
		t.Fatal("backend should not be try role")
	}
}

func TestRenderVelocityServers_DefaultsTryToFirst(t *testing.T) {
	p := ForSoftware(cloudv2.ServerSoftware_SERVER_SOFTWARE_VELOCITY)
	out, err := p.RenderBackendRegistry([]BackendEntry{
		{Name: "game-a", Address: "10.0.0.1:25565", Role: cloudv2.ProxyRelationRole_PROXY_RELATION_ROLE_BACKEND},
		{Name: "game-b", Address: "10.0.0.2:25566", Role: cloudv2.ProxyRelationRole_PROXY_RELATION_ROLE_BACKEND},
	})
	if err != nil {
		t.Fatal(err)
	}
	s := string(out)
	if !hasTomlTry(s, "game-a") {
		t.Fatalf("expected first backend as try default: %s", s)
	}
}

func TestRenderVelocityServers_SkipsIncompleteEntries(t *testing.T) {
	p := ForSoftware(cloudv2.ServerSoftware_SERVER_SOFTWARE_VELOCITY)
	out, err := p.RenderBackendRegistry([]BackendEntry{
		{Name: "", Address: "10.0.0.1:25565"},
		{Name: "ok", Address: ""},
		{Name: "good", Address: "10.0.0.3:25567", Role: cloudv2.ProxyRelationRole_PROXY_RELATION_ROLE_LOBBY},
	})
	if err != nil {
		t.Fatal(err)
	}
	s := string(out)
	if strings.Contains(s, "10.0.0.1") || strings.Contains(s, `ok =`) {
		t.Fatalf("incomplete entries should be skipped: %s", s)
	}
	if !hasTomlAssign(s, "good", "10.0.0.3:25567") {
		t.Fatalf("valid entry missing: %s", s)
	}
}

func TestMergeBungeeSetsListenerPriorities(t *testing.T) {
	existing := "listeners:\n- query_port: 25577\n  host: 0.0.0.0:25577\n\nservers: {}\n"
	got, err := mergeBungeeConfig(existing, []BackendEntry{
		{Name: "lobby", Address: "127.0.0.1:25565", Role: cloudv2.ProxyRelationRole_PROXY_RELATION_ROLE_LOBBY},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got, "priorities:") || !strings.Contains(got, "- lobby") {
		t.Fatalf("priorities not injected: %s", got)
	}
}

func assertVelocityDocValid(t *testing.T, raw string) map[string]any {
	t.Helper()
	var doc map[string]any
	if err := toml.Unmarshal([]byte(raw), &doc); err != nil {
		t.Fatalf("output is not valid TOML: %v\n%s", err, raw)
	}
	if strings.Count(raw, "[servers]") != 1 {
		t.Fatalf("expected exactly one [servers] table:\n%s", raw)
	}
	if strings.Contains(raw, "servers =") {
		t.Fatalf("inline servers key must not remain:\n%s", raw)
	}
	servers, ok := doc["servers"].(map[string]any)
	if !ok {
		t.Fatalf("servers table missing or wrong type: %#v", doc["servers"])
	}
	if _, ok := servers["try"]; !ok {
		t.Fatalf("servers.try missing: %#v", servers)
	}
	forced, ok := doc["forced-hosts"].(map[string]any)
	if !ok {
		t.Fatalf("forced-hosts missing or wrong type: %#v", doc["forced-hosts"])
	}
	if len(forced) != 0 {
		t.Fatalf("forced-hosts should be empty: %#v", forced)
	}
	return doc
}

func TestApplyVelocityEmptyAndMissingFile(t *testing.T) {
	p := ForSoftware(cloudv2.ServerSoftware_SERVER_SOFTWARE_VELOCITY)
	entries := []BackendEntry{
		{Name: "lobby", Address: "127.0.0.1:25565", Role: cloudv2.ProxyRelationRole_PROXY_RELATION_ROLE_LOBBY},
	}

	dirEmpty := t.TempDir()
	if err := writeServerFile(dirEmpty, "velocity.toml", []byte("")); err != nil {
		t.Fatal(err)
	}
	if err := p.ApplyBackendRegistry(dirEmpty, entries); err == nil {
		t.Fatal("expected error for empty velocity.toml")
	}

	dirMissing := t.TempDir()
	if err := p.ApplyBackendRegistry(dirMissing, entries); err == nil {
		t.Fatal("expected error for missing velocity.toml")
	}
}

func TestApplyVelocityInlinePopulatedServers(t *testing.T) {
	dir := t.TempDir()
	initial := strings.Join([]string{
		`bind = "0.0.0.0:25577"`,
		`servers = { lobby = "127.0.0.1:30066", try = ["lobby"] }`,
		`forced-hosts = { "lobby.example.com" = ["lobby"] }`,
		``,
	}, "\n")
	if err := writeServerFile(dir, "velocity.toml", []byte(initial)); err != nil {
		t.Fatal(err)
	}
	p := ForSoftware(cloudv2.ServerSoftware_SERVER_SOFTWARE_VELOCITY)
	if err := p.ApplyBackendRegistry(dir, []BackendEntry{
		{Name: "paper-1", Address: "10.0.0.1:25565", Role: cloudv2.ProxyRelationRole_PROXY_RELATION_ROLE_TRY},
	}); err != nil {
		t.Fatal(err)
	}
	data, err := paths.ReadFileUnder(dir, "velocity.toml")
	if err != nil {
		t.Fatal(err)
	}
	s := string(data)
	doc := assertVelocityDocValid(t, s)
	servers := doc["servers"].(map[string]any)
	if _, ok := servers["paper-1"]; ok {
		t.Fatalf("live backends must not be written to disk: %#v", servers)
	}
	if _, ok := servers["lobby"]; ok {
		t.Fatalf("old inline lobby should be gone: %#v", servers)
	}
	assertEmptyOnDiskServers(t, servers)
	if strings.Contains(s, "lobby.example.com") {
		t.Fatalf("inline forced-hosts not cleared: %s", s)
	}
}

func TestApplyVelocityPreservesAdvancedOnHappyPath(t *testing.T) {
	dir := t.TempDir()
	initial := strings.Join([]string{
		`bind = "0.0.0.0:25577"`,
		`motd = "proxy"`,
		``,
		`[servers]`,
		`old = "1.2.3.4:1"`,
		`try = ["old"]`,
		``,
		`[forced-hosts]`,
		``,
		`[advanced]`,
		`compression-threshold = 256`,
		`login-ratelimit = 3000`,
		``,
	}, "\n")
	if err := writeServerFile(dir, "velocity.toml", []byte(initial)); err != nil {
		t.Fatal(err)
	}
	p := ForSoftware(cloudv2.ServerSoftware_SERVER_SOFTWARE_VELOCITY)
	if err := p.ApplyBackendRegistry(dir, []BackendEntry{
		{Name: "lobby", Address: "127.0.0.1:25565", Role: cloudv2.ProxyRelationRole_PROXY_RELATION_ROLE_LOBBY},
	}); err != nil {
		t.Fatal(err)
	}
	data, err := paths.ReadFileUnder(dir, "velocity.toml")
	if err != nil {
		t.Fatal(err)
	}
	doc := assertVelocityDocValid(t, string(data))
	assertEmptyOnDiskServers(t, doc["servers"].(map[string]any))
	advanced, ok := doc["advanced"].(map[string]any)
	if !ok {
		t.Fatalf("advanced section lost: %s", data)
	}
	if toInt64(advanced["compression-threshold"]) != 256 {
		t.Fatalf("compression-threshold lost: %#v", advanced)
	}
	if toInt64(advanced["login-ratelimit"]) != 3000 {
		t.Fatalf("login-ratelimit lost: %#v", advanced)
	}
	if doc["motd"] != "proxy" {
		t.Fatalf("motd lost: %#v", doc["motd"])
	}
}

func toInt64(v any) int64 {
	switch n := v.(type) {
	case int64:
		return n
	case int:
		return int64(n)
	case float64:
		return int64(n)
	default:
		return 0
	}
}

func TestApplyVelocityIdempotentResync(t *testing.T) {
	dir := t.TempDir()
	if err := writeServerFile(dir, "velocity.toml", []byte("bind = \"0.0.0.0:25577\"\nservers = {}\n")); err != nil {
		t.Fatal(err)
	}
	p := ForSoftware(cloudv2.ServerSoftware_SERVER_SOFTWARE_VELOCITY)
	entries := []BackendEntry{
		{Name: "lobby", Address: "127.0.0.1:25565", Role: cloudv2.ProxyRelationRole_PROXY_RELATION_ROLE_LOBBY},
		{Name: "game", Address: "127.0.0.1:25566", Role: cloudv2.ProxyRelationRole_PROXY_RELATION_ROLE_BACKEND},
	}
	for i := 0; i < 3; i++ {
		if err := p.ApplyBackendRegistry(dir, entries); err != nil {
			t.Fatalf("apply #%d: %v", i+1, err)
		}
	}
	data, err := paths.ReadFileUnder(dir, "velocity.toml")
	if err != nil {
		t.Fatal(err)
	}
	doc := assertVelocityDocValid(t, string(data))
	servers := doc["servers"].(map[string]any)
	assertEmptyOnDiskServers(t, servers)
	if _, ok := servers["lobby"]; ok || func() bool { _, ok := servers["game"]; return ok }() {
		t.Fatalf("live backends must not be written to disk after resync: %#v", servers)
	}
}

func TestApplyVelocityMultilineVelocityDefaultTry(t *testing.T) {
	dir := t.TempDir()
	initial := strings.Join([]string{
		`bind = "0.0.0.0:25577"`,
		``,
		`[servers]`,
		`lobby = "127.0.0.1:30066"`,
		`try = [`,
		`  "lobby"`,
		`]`,
		``,
		`[forced-hosts]`,
		`"lobby.example.com" = [`,
		`  "lobby"`,
		`]`,
		``,
	}, "\n")
	if err := writeServerFile(dir, "velocity.toml", []byte(initial)); err != nil {
		t.Fatal(err)
	}
	p := ForSoftware(cloudv2.ServerSoftware_SERVER_SOFTWARE_VELOCITY)
	if err := p.ApplyBackendRegistry(dir, []BackendEntry{
		{Name: "hub", Address: "10.0.0.5:25565", Role: cloudv2.ProxyRelationRole_PROXY_RELATION_ROLE_LOBBY},
	}); err != nil {
		t.Fatal(err)
	}
	data, err := paths.ReadFileUnder(dir, "velocity.toml")
	if err != nil {
		t.Fatal(err)
	}
	doc := assertVelocityDocValid(t, string(data))
	servers := doc["servers"].(map[string]any)
	if _, ok := servers["hub"]; ok {
		t.Fatalf("live backends must not be written to disk: %#v", servers)
	}
	if _, ok := servers["lobby"]; ok {
		t.Fatalf("old lobby should be gone: %#v", servers)
	}
	assertEmptyOnDiskServers(t, servers)
}

func TestApplyVelocityRejectsCorruptDuplicateServers(t *testing.T) {
	dir := t.TempDir()
	initial := strings.Join([]string{
		`bind = "0.0.0.0:25577"`,
		`motd = "proxy"`,
		``,
		`[servers]`,
		`try = []`,
		``,
		`[servers]`,
		`old = "1.2.3.4:1"`,
		`try = ["old"]`,
		``,
	}, "\n")
	if err := writeServerFile(dir, "velocity.toml", []byte(initial)); err != nil {
		t.Fatal(err)
	}
	p := ForSoftware(cloudv2.ServerSoftware_SERVER_SOFTWARE_VELOCITY)
	err := p.ApplyBackendRegistry(dir, []BackendEntry{
		{Name: "lobby", Address: "127.0.0.1:25565", Role: cloudv2.ProxyRelationRole_PROXY_RELATION_ROLE_LOBBY},
	})
	if err == nil || !strings.Contains(err.Error(), "parse velocity.toml") {
		t.Fatalf("expected parse error for duplicate [servers], got %v", err)
	}
}

func TestApplyVelocityThenEnsureReady_NoDuplicateKeys(t *testing.T) {
	dir := t.TempDir()
	initial := strings.Join([]string{
		`bind = "0.0.0.0:25577"`,
		`motd = "proxy"`,
		`show-max-players = 50`,
		``,
		`[servers]`,
		`try = []`,
		``,
		`[advanced]`,
		`compression-threshold = 256`,
		``,
	}, "\n")
	if err := writeServerFile(dir, "velocity.toml", []byte(initial)); err != nil {
		t.Fatal(err)
	}
	p := ForSoftware(cloudv2.ServerSoftware_SERVER_SOFTWARE_VELOCITY)
	if err := p.ApplyBackendRegistry(dir, []BackendEntry{
		{Name: "lobby", Address: "127.0.0.1:25565", Role: cloudv2.ProxyRelationRole_PROXY_RELATION_ROLE_LOBBY},
	}); err != nil {
		t.Fatal(err)
	}
	// Post-registry ensureProxyServerReady path: must not duplicate after go-toml
	// rewrote bind/forwarding-mode with single quotes.
	if err := p.EnsureProxyListenPort(dir, 25577); err != nil {
		t.Fatal(err)
	}
	if _, err := EnsureVelocityModernForwarding(dir); err != nil {
		t.Fatal(err)
	}
	data, err := paths.ReadFileUnder(dir, "velocity.toml")
	if err != nil {
		t.Fatal(err)
	}
	s := string(data)
	doc := assertVelocityDocValid(t, s)
	if strings.Count(s, "bind =") != 1 {
		t.Fatalf("duplicate bind after ensure ready: %s", s)
	}
	if strings.Count(s, "player-info-forwarding-mode") != 1 {
		t.Fatalf("duplicate forwarding-mode after ensure ready: %s", s)
	}
	if strings.Count(s, "online-mode") != 1 {
		t.Fatalf("duplicate online-mode after ensure ready: %s", s)
	}
	if doc["motd"] != "proxy" {
		t.Fatalf("motd dropped: %#v", doc["motd"])
	}
	if toInt64(doc["show-max-players"]) != 50 {
		t.Fatalf("show-max-players dropped: %#v", doc["show-max-players"])
	}
	advanced, ok := doc["advanced"].(map[string]any)
	if !ok || toInt64(advanced["compression-threshold"]) != 256 {
		t.Fatalf("advanced dropped: %#v", doc["advanced"])
	}

	// Second sync must still parse.
	if err := p.ApplyBackendRegistry(dir, []BackendEntry{
		{Name: "lobby", Address: "127.0.0.1:25565", Role: cloudv2.ProxyRelationRole_PROXY_RELATION_ROLE_LOBBY},
	}); err != nil {
		t.Fatal(err)
	}
	data2, err := paths.ReadFileUnder(dir, "velocity.toml")
	if err != nil {
		t.Fatal(err)
	}
	doc2 := assertVelocityDocValid(t, string(data2))
	if doc2["motd"] != "proxy" || toInt64(doc2["show-max-players"]) != 50 {
		t.Fatalf("second sync dropped settings: %#v", doc2)
	}
}

func TestApplyVelocityHygieneSecretFileAndConfigVersion(t *testing.T) {
	dir := t.TempDir()
	// online-mode / forwarding-mode are EnsureVelocityModernForwarding's job.
	// Apply hygiene covers secret-file, config-version, and empty [servers].
	initial := "bind = \"0.0.0.0:25577\"\n\n[servers]\ntry = []\n"
	if err := writeServerFile(dir, "velocity.toml", []byte(initial)); err != nil {
		t.Fatal(err)
	}
	p := ForSoftware(cloudv2.ServerSoftware_SERVER_SOFTWARE_VELOCITY)
	if err := p.ApplyBackendRegistry(dir, nil); err != nil {
		t.Fatal(err)
	}
	data, err := paths.ReadFileUnder(dir, "velocity.toml")
	if err != nil {
		t.Fatal(err)
	}
	doc := assertVelocityDocValid(t, string(data))
	if doc["forwarding-secret-file"] != velocityForwardingSecretFileName {
		t.Fatalf("expected forwarding-secret-file: %#v", doc["forwarding-secret-file"])
	}
	if !velocityConfigVersionAtLeast(doc["config-version"], 2.0) {
		t.Fatalf("expected config-version >= 2.0: %#v", doc["config-version"])
	}
	if _, ok := doc["motd"]; ok {
		t.Fatalf("valid file without motd must not get a default injected: %#v", doc["motd"])
	}
}

func TestApplyVelocityStripsLegacyForwardingSecret(t *testing.T) {
	dir := t.TempDir()
	initial := strings.Join([]string{
		`config-version = "1.0"`,
		`bind = "0.0.0.0:25577"`,
		`motd = "custom motd"`,
		`forwarding-secret = "leaked-in-toml"`,
		`player-info-forwarding-mode = "modern"`,
		``,
		`[servers]`,
		`try = []`,
		``,
		`[forced-hosts]`,
		``,
	}, "\n")
	if err := writeServerFile(dir, "velocity.toml", []byte(initial)); err != nil {
		t.Fatal(err)
	}
	p := ForSoftware(cloudv2.ServerSoftware_SERVER_SOFTWARE_VELOCITY)
	if err := p.ApplyBackendRegistry(dir, nil); err != nil {
		t.Fatal(err)
	}
	data, err := paths.ReadFileUnder(dir, "velocity.toml")
	if err != nil {
		t.Fatal(err)
	}
	s := string(data)
	doc := assertVelocityDocValid(t, s)
	if _, ok := doc["forwarding-secret"]; ok || strings.Contains(s, "forwarding-secret =") {
		t.Fatalf("legacy forwarding-secret must be stripped: %s", s)
	}
	if doc["forwarding-secret-file"] != velocityForwardingSecretFileName {
		t.Fatalf("forwarding-secret-file missing: %#v", doc["forwarding-secret-file"])
	}
	if !velocityConfigVersionAtLeast(doc["config-version"], 2.0) {
		t.Fatalf("config-version not upgraded: %#v", doc["config-version"])
	}
	if doc["motd"] != "custom motd" {
		t.Fatalf("custom motd should be preserved: %#v", doc["motd"])
	}
}

func TestApplyVelocityPreservesCommentsAndNewerConfigVersion(t *testing.T) {
	dir := t.TempDir()
	initial := strings.Join([]string{
		`bind = "0.0.0.0:25565"`,
		`# What should be the MOTD?`,
		`motd = "Aelion Cloud Proxy"`,
		`show-max-players = 20`,
		`online-mode = true`,
		`player-info-forwarding-mode = "modern"`,
		`forced-hosts = {}`,
		`forwarding-secret-file = "forwarding.secret"`,
		`config-version = "2.8"`,
		``,
		`[servers]`,
		`lobby = "127.0.0.1:25566"`,
		`try = ["lobby"]`,
		``,
		`[advanced]`,
		`#Allows players transferred from other hosts`,
		`accepts-transfers = false`,
		``,
	}, "\n")
	if err := writeServerFile(dir, "velocity.toml", []byte(initial)); err != nil {
		t.Fatal(err)
	}
	p := ForSoftware(cloudv2.ServerSoftware_SERVER_SOFTWARE_VELOCITY)
	if err := p.ApplyBackendRegistry(dir, nil); err != nil {
		t.Fatal(err)
	}
	data, err := paths.ReadFileUnder(dir, "velocity.toml")
	if err != nil {
		t.Fatal(err)
	}
	s := string(data)
	doc := assertVelocityDocValid(t, s)
	if !strings.Contains(s, `# What should be the MOTD?`) {
		t.Fatalf("MOTD comment lost: %s", s)
	}
	if !strings.Contains(s, `#Allows players transferred from other hosts`) {
		t.Fatalf("advanced comment lost: %s", s)
	}
	if !strings.Contains(s, "forced-hosts = {}") {
		t.Fatalf("empty inline forced-hosts should stay put: %s", s)
	}
	if version, _ := doc["config-version"].(string); version != "2.8" {
		t.Fatalf("newer config-version should be kept: %#v", doc["config-version"])
	}
	assertEmptyOnDiskServers(t, doc["servers"].(map[string]any))
	if strings.Contains(s, "127.0.0.1:25566") {
		t.Fatalf("disk backend address must not remain: %s", s)
	}
}

func TestMergeBungeeInvalidYAML(t *testing.T) {
	_, err := mergeBungeeConfig("listeners: [\n  - broken", nil)
	if err == nil {
		t.Fatal("expected parse error for invalid YAML")
	}
}

func TestMergeBungeeNoListenersStillWritesServers(t *testing.T) {
	out, err := mergeBungeeConfig("online_mode: true\nservers: {}\n", []BackendEntry{
		{Name: "lobby", Address: "127.0.0.1:25565", Role: cloudv2.ProxyRelationRole_PROXY_RELATION_ROLE_LOBBY},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "lobby:") || !strings.Contains(out, "address: 127.0.0.1:25565") {
		t.Fatalf("servers not written: %s", out)
	}
	if strings.Contains(out, "servers: {}") {
		t.Fatalf("empty servers left behind: %s", out)
	}
}
