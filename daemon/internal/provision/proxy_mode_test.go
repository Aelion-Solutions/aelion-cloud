package provision

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	cloudv2 "github.com/Aelion-Solutions/aelion-cloud/daemon/gen/go/aelion/cloud/v2/types"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/config"
)

func TestSetupServer_ProxyModeWritesOnlineModeAndVelocitySecret(t *testing.T) {
	setupTestConfig(t)
	jarContent := []byte("fake-paper-jar")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(jarContent)
	}))
	defer srv.Close()

	mgr := &Manager{inProgress: make(map[string]struct{})}
	result := mgr.SetupServer(SetupRequest{
		ServerID:         "srv-proxy-ready",
		Name:             "Lobby",
		Software:         cloudv2.ServerSoftware_SERVER_SOFTWARE_CUSTOM,
		Version:          "latest",
		CustomJarURL:     srv.URL + "/server.jar",
		Port:             25565,
		MaxPlayers:       20,
		ProxyMode:        true,
		ForwardingSecret: "test-forwarding-secret",
		ManagementType:   cloudv2.ServerManagementType_SERVER_MANAGEMENT_TYPE_GROUP,
	})
	if !result.Success {
		t.Fatalf("SetupServer failed: %s", result.Error)
	}

	serverPath := filepath.Join(config.C.Paths.Servers, "srv-proxy-ready")
	props, err := os.ReadFile(filepath.Join(serverPath, "server.properties"))
	if err != nil {
		t.Fatalf("read server.properties: %v", err)
	}
	if !strings.Contains(string(props), "online-mode=false") {
		t.Fatalf("expected online-mode=false, got:\n%s", props)
	}

	paperGlobal, err := os.ReadFile(filepath.Join(serverPath, "config", "paper-global.yml"))
	if err != nil {
		t.Fatalf("read paper-global.yml: %v", err)
	}
	body := string(paperGlobal)
	if !strings.Contains(body, "enabled: true") {
		t.Fatalf("expected velocity enabled, got:\n%s", body)
	}
	if !strings.Contains(body, `secret: "test-forwarding-secret"`) {
		t.Fatalf("expected forwarding secret, got:\n%s", body)
	}
}

func TestApplyProvisionProxyForwarding_LegacyBungee(t *testing.T) {
	setupTestConfig(t)
	serverPath := filepath.Join(config.C.Paths.Servers, "srv-bungee")
	if err := os.MkdirAll(serverPath, 0o755); err != nil {
		t.Fatal(err)
	}

	err := applyProvisionProxyForwarding(SetupRequest{
		ProxyMode:    true,
		LegacyBungee: true,
	}, serverPath)
	if err != nil {
		t.Fatalf("applyProvisionProxyForwarding: %v", err)
	}

	data, err := os.ReadFile(filepath.Join(serverPath, "spigot.yml"))
	if err != nil {
		t.Fatalf("read spigot.yml: %v", err)
	}
	if !strings.Contains(string(data), "bungeecord: true") {
		t.Fatalf("expected bungeecord: true, got:\n%s", data)
	}
}

func TestApplyProvisionProxyForwarding_ForcesOnlineModeFalse(t *testing.T) {
	setupTestConfig(t)
	serverPath := filepath.Join(config.C.Paths.Servers, "srv-online")
	if err := os.MkdirAll(serverPath, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(serverPath, "server.properties"), []byte("online-mode=true\nmotd=x\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	err := applyProvisionProxyForwarding(SetupRequest{
		ProxyMode:        true,
		ForwardingSecret: "sec",
	}, serverPath)
	if err != nil {
		t.Fatalf("applyProvisionProxyForwarding: %v", err)
	}

	props, err := os.ReadFile(filepath.Join(serverPath, "server.properties"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(props), "online-mode=false") {
		t.Fatalf("expected online-mode=false, got:\n%s", props)
	}
}

func TestApplyProvisionProxyForwarding_NoopWithoutProxyMode(t *testing.T) {
	setupTestConfig(t)
	serverPath := filepath.Join(config.C.Paths.Servers, "srv-plain")
	if err := os.MkdirAll(serverPath, 0o755); err != nil {
		t.Fatal(err)
	}

	err := applyProvisionProxyForwarding(SetupRequest{
		ProxyMode:        false,
		ForwardingSecret: "ignored",
	}, serverPath)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if _, err := os.Stat(filepath.Join(serverPath, "config", "paper-global.yml")); !os.IsNotExist(err) {
		t.Fatal("expected no paper-global.yml when proxyMode is false")
	}
}

func TestSetupServer_GroupCacheHitRestoresTemplateWorldAndPreservesProperties(t *testing.T) {
	setupTestConfig(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("fake-paper-jar"))
	}))
	defer srv.Close()

	tplID := "tpl-lobby"
	tplDir := filepath.Join(config.C.Paths.Templates, tplID)
	if err := os.MkdirAll(filepath.Join(tplDir, "world", "region"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tplDir, ".manifest.ae"), []byte(`{"templateId":"tpl-lobby","checksum":"abc123"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tplDir, "world", "level.dat"), []byte("lobby-world-bytes"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tplDir, "server.properties"), []byte(
		"server-port=25565\nmax-players=20\nonline-mode=true\nenforce-secure-profile=false\nspawn-protection=0\n",
	), 0o644); err != nil {
		t.Fatal(err)
	}

	mgr := &Manager{inProgress: make(map[string]struct{})}
	// First instance populates the golden image cache.
	res1 := mgr.SetupServer(SetupRequest{
		ServerID:         "lobby-1",
		Name:             "Lobby-1",
		Software:         cloudv2.ServerSoftware_SERVER_SOFTWARE_CUSTOM,
		Version:          "26.4.1",
		CustomJarURL:     srv.URL + "/server.jar",
		TemplateID:       tplID,
		Port:             25567,
		MaxPlayers:       60,
		ProxyMode:        true,
		ForwardingSecret: "sec-1",
		ManagementType:   cloudv2.ServerManagementType_SERVER_MANAGEMENT_TYPE_GROUP,
	})
	if !res1.Success {
		t.Fatalf("first SetupServer failed: %s", res1.Error)
	}

	// Second instance hits the golden image cache.
	res2 := mgr.SetupServer(SetupRequest{
		ServerID:         "lobby-2",
		Name:             "Lobby-2",
		Software:         cloudv2.ServerSoftware_SERVER_SOFTWARE_CUSTOM,
		Version:          "26.4.1",
		CustomJarURL:     srv.URL + "/server.jar",
		TemplateID:       tplID,
		Port:             25569,
		MaxPlayers:       80,
		ProxyMode:        true,
		ForwardingSecret: "sec-1",
		ManagementType:   cloudv2.ServerManagementType_SERVER_MANAGEMENT_TYPE_GROUP,
	})
	if !res2.Success {
		t.Fatalf("second SetupServer (cache hit) failed: %s", res2.Error)
	}

	srv2Path := filepath.Join(config.C.Paths.Servers, "lobby-2")
	worldData, err := os.ReadFile(filepath.Join(srv2Path, "world", "level.dat"))
	if err != nil || string(worldData) != "lobby-world-bytes" {
		t.Fatalf("expected template world/level.dat on cache hit, got err=%v data=%q", err, worldData)
	}

	propsBytes, err := os.ReadFile(filepath.Join(srv2Path, "server.properties"))
	if err != nil {
		t.Fatalf("read lobby-2 server.properties: %v", err)
	}
	props := string(propsBytes)
	for _, want := range []string{
		"enforce-secure-profile=false",
		"spawn-protection=0",
		"server-port=25569",
		"max-players=80",
		"online-mode=false",
	} {
		if !strings.Contains(props, want) {
			t.Errorf("lobby-2 server.properties missing %q:\n%s", want, props)
		}
	}
}

func TestSetupServer_PreservesTemplateVelocityToml(t *testing.T) {
	setupTestConfig(t)

	tplID := "tpl-proxy"
	tplDir := filepath.Join(config.C.Paths.Templates, tplID)
	if err := os.MkdirAll(tplDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tplDir, ".manifest.ae"), []byte(`{"templateId":"tpl-proxy","checksum":"vel1","entryPointJar":"velocity.jar"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tplDir, "velocity.jar"), []byte("fake-vel-jar"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tplDir, "velocity.toml"), []byte(
		"config-version = \"2.7\"\nbind = \"0.0.0.0:25577\"\nshow-max-players = 100\nforce-key-authentication = false\n\n[servers]\ntry = []\n\n[forced-hosts]\n",
	), 0o644); err != nil {
		t.Fatal(err)
	}

	mgr := &Manager{inProgress: make(map[string]struct{})}
	res := mgr.SetupServer(SetupRequest{
		ServerID:       "proxy-1",
		Name:           "Proxy-1",
		Software:       cloudv2.ServerSoftware_SERVER_SOFTWARE_VELOCITY,
		Version:        "4.4.1",
		TemplateID:     tplID,
		Port:           25565,
		MaxPlayers:     500,
		ManagementType: cloudv2.ServerManagementType_SERVER_MANAGEMENT_TYPE_STANDALONE,
	})
	if !res.Success {
		t.Fatalf("SetupServer velocity failed: %s", res.Error)
	}

	velBytes, err := os.ReadFile(filepath.Join(config.C.Paths.Servers, "proxy-1", "velocity.toml"))
	if err != nil {
		t.Fatalf("read velocity.toml: %v", err)
	}
	vel := string(velBytes)
	for _, want := range []string{
		`force-key-authentication = false`,
		`bind = "0.0.0.0:25565"`,
		`show-max-players = 500`,
		`player-info-forwarding-mode = "modern"`,
		`online-mode = true`,
	} {
		if !strings.Contains(vel, want) {
			t.Errorf("velocity.toml missing %q:\n%s", want, vel)
		}
	}
}
