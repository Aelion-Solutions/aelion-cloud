package profile

import (
	"bytes"
	"context"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	cloudv2 "github.com/Aelion-Solutions/aelion-cloud/daemon/gen/go/aelion/cloud/v2/types"
)

func TestW3ProfileBackendsConfigAndTomlBranches(t *testing.T) {
	paper := ForSoftware(cloudv2.ServerSoftware_SERVER_SOFTWARE_PAPER)
	velocity := ForSoftware(cloudv2.ServerSoftware_SERVER_SOFTWARE_VELOCITY)
	bungee := ForSoftware(cloudv2.ServerSoftware_SERVER_SOFTWARE_BUNGEECORD)
	unknownProxy := &Profile{Software: cloudv2.ServerSoftware_SERVER_SOFTWARE_CUSTOM, Kind: KindProxy, PrimaryConfig: "custom.cfg"}

	// RenderBackendRegistry error branches.
	if _, err := paper.RenderBackendRegistry(nil); err == nil {
		t.Fatal("expected non-proxy RenderBackendRegistry error")
	}
	if _, err := unknownProxy.RenderBackendRegistry(nil); err == nil {
		t.Fatal("expected unsupported proxy software RenderBackendRegistry error")
	}

	// ApplyBackendRegistry error branches.
	if err := paper.ApplyBackendRegistry(t.TempDir(), nil); err == nil {
		t.Fatal("expected non-proxy ApplyBackendRegistry error")
	}
	if err := unknownProxy.ApplyBackendRegistry(t.TempDir(), nil); err == nil {
		t.Fatal("expected unsupported proxy ApplyBackendRegistry error")
	}
	// Unreadable PrimaryConfig (directory at velocity.toml).
	velDir := t.TempDir()
	_ = os.MkdirAll(filepath.Join(velDir, "velocity.toml"), 0o755)
	if err := velocity.ApplyBackendRegistry(velDir, nil); err == nil {
		t.Fatal("expected error reading directory as velocity.toml")
	}

	// bungeeServersTable skips blank entries and falls back to first backend when no try role.
	servers, prio := bungeeServersTable([]BackendEntry{
		{Name: "survival", Address: "127.0.0.1:25566", Role: cloudv2.ProxyRelationRole_PROXY_RELATION_ROLE_UNSPECIFIED},
		{Name: "   ", Address: "127.0.0.1:25565"},
	})
	if len(servers) != 1 || len(prio) != 1 || prio[0] != "survival" {
		t.Fatalf("bungeeServersTable: servers=%v prio=%v", servers, prio)
	}

	// velocityConfigVersionAtLeast type switches.
	if !velocityConfigVersionAtLeast(float64(2.5), 2.0) || velocityConfigVersionAtLeast(float64(1.0), 2.0) {
		t.Fatal("float64 version check failed")
	}
	if !velocityConfigVersionAtLeast(float32(2.0), 2.0) {
		t.Fatal("float32 version check failed")
	}
	if !velocityConfigVersionAtLeast(int(3), 2.0) {
		t.Fatal("int version check failed")
	}
	if !velocityConfigVersionAtLeast(int64(2), 2.0) {
		t.Fatal("int64 version check failed")
	}
	if velocityConfigVersionAtLeast(true, 2.0) {
		t.Fatal("bool should return false")
	}

	// parseVelocityDoc empty doc + mergeBungeeConfig invalid YAML + setBungeeListenerPriorities non-map.
	if doc, err := parseVelocityDoc(""); err != nil || len(doc) != 0 {
		t.Fatalf("parseVelocityDoc empty: doc=%v err=%v", doc, err)
	}
	if _, err := mergeBungeeConfig(":::invalid yaml:::\n\t[", nil); err == nil {
		t.Fatal("expected invalid YAML error in mergeBungeeConfig")
	}
	docNonMap := map[string]any{"listeners": []any{"not-a-map"}}
	setBungeeListenerPriorities(docNonMap, []string{"lobby"})

	// velocity_toml helpers.
	if got := joinTomlLines(nil); got != "" {
		t.Fatalf("joinTomlLines(nil) = %q", got)
	}
	if got := appendTomlTable("a = 1", "[servers]"); !strings.Contains(got, "a = 1\n\n[servers]\n") {
		t.Fatalf("appendTomlTable = %q", got)
	}
	if _, ok := topLevelTomlInlineKeyValue("servers_extra = 1", "servers"); ok {
		t.Fatal("expected false for non-matching key prefix")
	}
	stripped := stripTopLevelTomlInlineKey("servers = \"legacy\"\nother = 1\n", "servers")
	if strings.Contains(stripped, "legacy") || !strings.Contains(stripped, "other = 1") {
		t.Fatalf("stripTopLevelTomlInlineKey = %q", stripped)
	}
	if forcedHostsNonEmpty(map[string]any{}) {
		t.Fatal("missing forced-hosts should be false")
	}
	if !forcedHostsNonEmpty(map[string]any{"forced-hosts": "invalid-type"}) {
		t.Fatal("non-map forced-hosts should be true")
	}

	// EnsureBungeeProxySettings + upsertYAMLBool + replaceFirstMatch.
	if err := EnsureBungeeProxySettings(t.TempDir(), 0, 100); err == nil {
		t.Fatal("expected invalid port error")
	}
	bungeeDir := t.TempDir()
	_ = os.MkdirAll(filepath.Join(bungeeDir, "config.yml"), 0o755)
	if err := EnsureBungeeProxySettings(bungeeDir, 25577, 100); err == nil {
		t.Fatal("expected read error when config.yml is a dir")
	}
	if got := upsertYAMLBool("foo: bar", bungeeOnlineModeRe, "online_mode: true"); !strings.HasSuffix(got, "online_mode: true\n") {
		t.Fatalf("upsertYAMLBool append = %q", got)
	}
	if got := replaceFirstMatch("no match", bungeeMaxPlayersRe, "x"); got != "no match" {
		t.Fatalf("replaceFirstMatch no match = %q", got)
	}

	// EnsureInstanceConfig & writeProxyConfig & ApplyServerPropertiesOnlineMode.
	paperDir := t.TempDir()
	_ = os.MkdirAll(filepath.Join(paperDir, "server.properties"), 0o755)
	if err := paper.EnsureInstanceConfig(ConfigRequest{Port: 25565}, paperDir); err == nil {
		t.Fatal("expected EnsureInstanceConfig read error")
	}
	if err := ApplyServerPropertiesOnlineMode(paperDir, false); err == nil {
		t.Fatal("expected ApplyServerPropertiesOnlineMode read error")
	}
	propDir := t.TempDir()
	_ = os.WriteFile(filepath.Join(propDir, "server.properties"), []byte("motd=no-newline"), 0o600)
	if err := paper.EnsureInstanceConfig(ConfigRequest{Port: 25566, MaxPlayers: 50, ProxyMode: true}, propDir); err != nil {
		t.Fatalf("EnsureInstanceConfig paper: %v", err)
	}
	// Proxy EnsureInstanceConfig with existing files.
	vDir := t.TempDir()
	_ = os.WriteFile(filepath.Join(vDir, "velocity.toml"), []byte("bind = \"0.0.0.0:25577\"\n"), 0o600)
	if err := velocity.EnsureInstanceConfig(ConfigRequest{Port: 25578, MaxPlayers: 80}, vDir); err != nil {
		t.Fatalf("EnsureInstanceConfig velocity: %v", err)
	}
	bDir := t.TempDir()
	_ = os.WriteFile(filepath.Join(bDir, "config.yml"), []byte("listeners:\n- host: 0.0.0.0:25577\n"), 0o600)
	if err := bungee.EnsureInstanceConfig(ConfigRequest{Port: 0}, bDir); err != nil {
		t.Fatalf("EnsureInstanceConfig bungee port=0: %v", err)
	}
	if err := bungee.EnsureInstanceConfig(ConfigRequest{Port: 25579}, bDir); err != nil {
		t.Fatalf("EnsureInstanceConfig bungee port=25579: %v", err)
	}
	uDir := t.TempDir()
	_ = os.WriteFile(filepath.Join(uDir, "custom.cfg"), []byte("x=1\n"), 0o600)
	if err := unknownProxy.EnsureInstanceConfig(ConfigRequest{Port: 25580}, uDir); err == nil {
		t.Fatal("expected unsupported proxy EnsureInstanceConfig error")
	}
	if err := unknownProxy.WriteInitialConfig(ConfigRequest{Port: 25580}, t.TempDir()); err == nil {
		t.Fatal("expected unsupported proxy WriteInitialConfig error")
	}
	// Velocity WriteInitialConfig error when serverPath is a regular file.
	filePath := filepath.Join(t.TempDir(), "not-a-dir")
	_ = os.WriteFile(filePath, []byte("x"), 0o600)
	if err := velocity.WriteInitialConfig(ConfigRequest{Port: 25577, MaxPlayers: 10}, filePath); err == nil {
		t.Fatal("expected writeProxyConfig error over file")
	}
}

func TestW3ProfileForwardingListenPortAndSafeFS(t *testing.T) {
	paper := ForSoftware(cloudv2.ServerSoftware_SERVER_SOFTWARE_PAPER)
	bungee := ForSoftware(cloudv2.ServerSoftware_SERVER_SOFTWARE_BUNGEECORD)
	unknownProxy := &Profile{Software: cloudv2.ServerSoftware_SERVER_SOFTWARE_CUSTOM, Kind: KindProxy, PrimaryConfig: "c.cfg"}

	// EnsureProxyListenPort errors & edge cases.
	if err := paper.EnsureProxyListenPort(t.TempDir(), 25577); err == nil {
		t.Fatal("expected non-proxy listen port error")
	}
	if err := bungee.EnsureProxyListenPort(t.TempDir(), 0); err == nil {
		t.Fatal("expected invalid port error")
	}
	if err := unknownProxy.EnsureProxyListenPort(t.TempDir(), 25577); err == nil {
		t.Fatal("expected unsupported proxy listen port error")
	}
	bDir := t.TempDir()
	_ = os.MkdirAll(filepath.Join(bDir, "config.yml"), 0o755)
	if err := bungee.EnsureProxyListenPort(bDir, 25577); err == nil {
		t.Fatal("expected read error when config.yml is a dir")
	}
	if got := ensureVelocityBind("", 25577); got != "bind = \"0.0.0.0:25577\"\n" {
		t.Fatalf("ensureVelocityBind empty = %q", got)
	}
	if got := ensureVelocityBind("motd = \"hi\"", 25577); !strings.HasPrefix(got, "bind = \"0.0.0.0:25577\"\n") {
		t.Fatalf("ensureVelocityBind prepend = %q", got)
	}
	if got := ensureBungeeListenerHost("online_mode: true\n", 25577); got != "online_mode: true\n" {
		t.Fatalf("ensureBungeeListenerHost no match = %q", got)
	}

	// Forwarding error & edge paths.
	fDir := t.TempDir()
	_ = os.MkdirAll(filepath.Join(fDir, "forwarding.secret"), 0o755)
	if _, err := EnsureVelocityModernForwarding(fDir); err == nil {
		t.Fatal("expected error when forwarding.secret is a dir")
	}
	fDir2 := t.TempDir()
	_ = os.MkdirAll(filepath.Join(fDir2, "velocity.toml"), 0o755)
	if _, err := EnsureVelocityModernForwarding(fDir2); err == nil {
		t.Fatal("expected error when velocity.toml is a dir")
	}
	// Non-existent serverPath parent blocked by regular file -> ensureForwardingSecret write error.
	blocker := filepath.Join(t.TempDir(), "blocker")
	_ = os.WriteFile(blocker, []byte("x"), 0o600)
	if _, err := ensureForwardingSecret(blocker); err == nil {
		t.Fatal("expected ensureForwardingSecret write error")
	}

	// ApplyPaperVelocitySupport error branches + append without newline.
	pDir := t.TempDir()
	_ = os.WriteFile(filepath.Join(pDir, "config"), []byte("blocker"), 0o600)
	if err := ApplyPaperVelocitySupport(pDir, "sec", true, true); err == nil {
		t.Fatal("expected mkdirServer error when config is a file")
	}
	pDir2 := t.TempDir()
	_ = os.MkdirAll(filepath.Join(pDir2, "config", "paper-global.yml"), 0o755)
	if err := ApplyPaperVelocitySupport(pDir2, "sec", true, true); err == nil {
		t.Fatal("expected read error when paper-global.yml is a dir")
	}
	appended := upsertPaperVelocityBlock("misc:\n  foo: bar", "sec", true, true)
	if !strings.Contains(appended, "proxies:\n  velocity:") {
		t.Fatalf("upsertPaperVelocityBlock append = %q", appended)
	}

	// ApplySpigotBungeeCord edge branches: read error, existing without bungeecord key (false & true without trailing newline).
	spDir := t.TempDir()
	_ = os.MkdirAll(filepath.Join(spDir, "spigot.yml"), 0o755)
	if err := ApplySpigotBungeeCord(spDir, true); err == nil {
		t.Fatal("expected read error when spigot.yml is a dir")
	}
	spDir2 := t.TempDir()
	_ = os.WriteFile(filepath.Join(spDir2, "spigot.yml"), []byte("world-settings:\n  default: {}"), 0o600)
	if err := ApplySpigotBungeeCord(spDir2, false); err != nil {
		t.Fatalf("ApplySpigotBungeeCord(false) missing key: %v", err)
	}
	if err := ApplySpigotBungeeCord(spDir2, true); err != nil {
		t.Fatalf("ApplySpigotBungeeCord(true) append: %v", err)
	}
	spRaw, _ := os.ReadFile(filepath.Join(spDir2, "spigot.yml"))
	if !strings.Contains(string(spRaw), "bungeecord: true") {
		t.Fatalf("spigot.yml = %q", spRaw)
	}

	// safe_fs traversal rejection.
	if err := writeServerFile(t.TempDir(), "../escape.txt", []byte("x")); err == nil {
		t.Fatal("expected writeServerFile traversal error")
	}
	if err := mkdirServer(t.TempDir(), "../escape"); err == nil {
		t.Fatal("expected mkdirServer traversal error")
	}
}

func TestW3ProfileMCProtoStatusPingAndHelpers(t *testing.T) {
	// ParseReadyBootMs edge cases.
	if _, ok := ParseReadyBootMs("no match"); ok {
		t.Fatal("expected false on non-matching line")
	}
	if _, ok := ParseReadyBootMs("Done (1.2.3s)!"); ok {
		t.Fatal("expected false on invalid float")
	}

	// ensureNogui when nogui already present.
	args := ensureNogui([]string{"--port", "25565", "NOGUI"})
	if len(args) != 3 {
		t.Fatalf("expected nogui not duplicated: %v", args)
	}

	// QueryPlayerCount validation & nil ctx / empty host.
	pUnsupported := &Profile{PlayerCount: PlayerCountMethod(99)}
	if _, _, err := pUnsupported.QueryPlayerCount(context.Background(), RuntimeContext{Port: 25565}); err == nil {
		t.Fatal("expected unsupported player count method error")
	}
	paper := ForSoftware(cloudv2.ServerSoftware_SERVER_SOFTWARE_PAPER)
	if _, _, err := paper.QueryPlayerCount(context.Background(), RuntimeContext{Port: 0}); err == nil {
		t.Fatal("expected invalid port error")
	}
	// Dial a closed port with nil ctx and empty host.
	closedLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	closedPort := closedLn.Addr().(*net.TCPAddr).Port
	_ = closedLn.Close()
	var nilCtx context.Context
	if _, _, err := paper.QueryPlayerCount(nilCtx, RuntimeContext{Port: closedPort}); err == nil {
		t.Fatal("expected dial error on closed port")
	}

	// mcproto error branches.
	if _, err := readVarInt(bytes.NewReader(nil)); err == nil {
		t.Fatal("expected EOF from readVarInt")
	}
	if _, err := readVarInt(bytes.NewReader([]byte{0x80, 0x80, 0x80, 0x80, 0x80, 0x01})); err == nil {
		t.Fatal("expected varint too big error")
	}
	if _, err := readString(bytes.NewReader(nil)); err == nil {
		t.Fatal("expected readString varint error")
	}
	if _, err := readString(bytes.NewReader(encodeVarInt(-1))); err == nil {
		t.Fatal("expected readString invalid length error")
	}
	if _, err := readString(bytes.NewReader(append(encodeVarInt(10), []byte("hi")...))); err == nil {
		t.Fatal("expected readString truncated error")
	}
	if _, _, err := readPacket(bytes.NewReader(nil)); err == nil {
		t.Fatal("expected readPacket EOF")
	}
	if _, _, err := readPacket(bytes.NewReader(encodeVarInt(0))); err == nil {
		t.Fatal("expected readPacket length 0 error")
	}
	if _, _, err := readPacket(bytes.NewReader(append(encodeVarInt(10), []byte{1, 2}...))); err == nil {
		t.Fatal("expected readPacket truncated body error")
	}
	// Packet with invalid 6-byte varint inside body.
	badIDBody := []byte{0x80, 0x80, 0x80, 0x80, 0x80, 0x01}
	if _, _, err := readPacket(bytes.NewReader(append(encodeVarInt(int32(len(badIDBody))), badIDBody...))); err == nil {
		t.Fatal("expected readPacket bad packetID varint error")
	}
	if _, _, err := parseStatusPlayers("{invalid"); err == nil {
		t.Fatal("expected parseStatusPlayers JSON error")
	}
	if _, _, err := parseStatusResponsePayload(nil); err == nil {
		t.Fatal("expected parseStatusResponsePayload error")
	}

	// queryStatusPing edge branches: invalid port, empty host, bad packet ID, bad JSON, negative player counts, no deadline.
	if _, _, err := queryStatusPing(context.Background(), "", 0); err == nil {
		t.Fatal("expected invalid port error")
	}

	serveOnce := func(t *testing.T, reply []byte) int {
		t.Helper()
		ln, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = ln.Close() })
		go func() {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			defer func() { _ = c.Close() }()
			_, _, _ = readPacket(c)
			_, _, _ = readPacket(c)
			if len(reply) > 0 {
				_, _ = c.Write(reply)
			}
		}()
		return ln.Addr().(*net.TCPAddr).Port
	}

	// Unexpected packet ID (packetID = 5).
	p1 := serveOnce(t, appendPacket(5, appendString(nil, `{}`)))
	if _, _, err := queryStatusPing(context.Background(), "", p1); err == nil {
		t.Fatal("expected unexpected packet id error")
	}

	// Malformed JSON inside status response.
	p2 := serveOnce(t, appendPacket(0, appendString(nil, `{not-json`)))
	if _, _, err := queryStatusPing(context.Background(), "127.0.0.1", p2); err == nil {
		t.Fatal("expected parse status json error")
	}

	// Immediate EOF after request.
	p3 := serveOnce(t, nil)
	if _, _, err := queryStatusPing(context.Background(), "127.0.0.1", p3); err == nil {
		t.Fatal("expected status response EOF error")
	}

	// Negative online/max values clamped to 0 + context without deadline.
	p4 := serveOnce(t, appendPacket(0, appendString(nil, `{"players":{"online":-3,"max":-5}}`)))
	online, max, err := queryStatusPing(context.Background(), "", p4)
	if err != nil || online != 0 || max != 0 {
		t.Fatalf("negative clamp: online=%d max=%d err=%v", online, max, err)
	}

	// Context with explicit deadline also works.
	p5 := serveOnce(t, appendPacket(0, appendString(nil, `{"players":{"online":2,"max":10}}`)))
	dCtx, dCancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer dCancel()
	online, max, err = queryStatusPing(dCtx, "127.0.0.1", p5)
	if err != nil || online != 2 || max != 10 {
		t.Fatalf("with deadline: online=%d max=%d err=%v", online, max, err)
	}
}
