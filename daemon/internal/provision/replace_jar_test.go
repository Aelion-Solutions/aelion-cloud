package provision

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	cloudv2 "github.com/Aelion-Solutions/aelion-cloud/daemon/gen/go/aelion/cloud/v2/types"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/config"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/fsperm"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/paths"
)

func setupReplaceJarServer(t *testing.T, serverID string) (serverPath string, props string, velocity string) {
	serverPath = filepath.Join(config.C.Paths.Servers, serverID)
	if err := fsperm.MkdirAll(serverPath); err != nil {
		t.Fatal(err)
	}
	if err := writeUnder(t, serverPath, "server.jar", []byte("old-jar")); err != nil {
		t.Fatal(err)
	}
	props = "online-mode=false\nserver-port=25565\n"
	if err := writeUnder(t, serverPath, "server.properties", []byte(props)); err != nil {
		t.Fatal(err)
	}
	velocity = "bind = \"0.0.0.0:25577\"\n\n[servers]\ntry = []\n\n[forced-hosts]\n"
	if err := writeUnder(t, serverPath, "velocity.toml", []byte(velocity)); err != nil {
		t.Fatal(err)
	}
	return serverPath, props, velocity
}

func writeUnder(t *testing.T, base, rel string, data []byte) error {
	t.Helper()
	target, err := paths.JoinUnderPath(base, rel)
	if err != nil {
		return err
	}
	return fsperm.WriteFile(target, data)
}

func TestReplaceServerJar_ReplacesJarWithoutRewritingConfig(t *testing.T) {
	setupTestConfig(t)
	mgr := &Manager{inProgress: make(map[string]struct{})}

	serverID := "srv-replace"
	serverPath, props, velocity := setupReplaceJarServer(t, serverID)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("new-jar-bytes"))
	}))
	t.Cleanup(srv.Close)

	result := mgr.ReplaceServerJar(SetupRequest{
		ServerID:     serverID,
		Software:     cloudv2.ServerSoftware_SERVER_SOFTWARE_CUSTOM,
		Version:      "custom",
		CustomJarURL: srv.URL + "/server.jar",
	})
	if !result.Success {
		t.Fatalf("ReplaceServerJar failed: %s", result.Error)
	}

	jar, err := paths.ReadFileUnder(serverPath, "server.jar")
	if err != nil {
		t.Fatal(err)
	}
	if string(jar) != "new-jar-bytes" {
		t.Fatalf("jar not replaced: %q", string(jar))
	}

	gotProps, err := paths.ReadFileUnder(serverPath, "server.properties")
	if err != nil {
		t.Fatal(err)
	}
	if string(gotProps) != props {
		t.Fatalf("server.properties rewritten: %q", string(gotProps))
	}

	gotVelocity, err := paths.ReadFileUnder(serverPath, "velocity.toml")
	if err != nil {
		t.Fatal(err)
	}
	if string(gotVelocity) != velocity {
		t.Fatalf("velocity.toml rewritten: %q", string(gotVelocity))
	}

	startup, err := paths.ReadFileUnder(serverPath, startupConfigFile)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(startup), `"source": "version-switch"`) {
		t.Fatalf("startup config missing version-switch source: %s", startup)
	}
}

func TestReplaceServerJar_MissingDirectory(t *testing.T) {
	setupTestConfig(t)
	mgr := &Manager{inProgress: make(map[string]struct{})}
	result := mgr.ReplaceServerJar(SetupRequest{
		ServerID: "missing",
		Software: cloudv2.ServerSoftware_SERVER_SOFTWARE_PAPER,
		Version:  "1.21.4",
	})
	if result.Success {
		t.Fatal("expected failure for missing directory")
	}
}
