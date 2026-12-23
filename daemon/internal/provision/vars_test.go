package provision

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	cloudv2 "github.com/Aelion-Solutions/aelion-cloud/daemon/gen/go/aelion/cloud/v2/types"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/config"
)

func TestInterpolateContent_ReplacesKnownAndKeepsUnknown(t *testing.T) {
	t.Parallel()
	vars := map[string]string{"SERVER_NAME": "Survival", "SERVER_PORT": "25565"}
	out, unknown := interpolateContent("name={{SERVER_NAME}} port={{SERVER_PORT}} extra={{FOO}}", vars)
	if out != "name=Survival port=25565 extra={{FOO}}" {
		t.Fatalf("content = %q", out)
	}
	if len(unknown) != 1 || unknown[0] != "FOO" {
		t.Fatalf("unknown = %v", unknown)
	}
}

func TestInterpolateTextFiles_SkipsJars(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	yml := filepath.Join(dir, "server.properties")
	jar := filepath.Join(dir, "server.jar")
	if err := os.WriteFile(yml, []byte("motd={{SERVER_NAME}}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(jar, []byte("{{SERVER_NAME}}"), 0o644); err != nil {
		t.Fatal(err)
	}
	interpolateTextFiles(dir, map[string]string{"SERVER_NAME": "Lobby"})
	gotYml, _ := os.ReadFile(yml)
	gotJar, _ := os.ReadFile(jar)
	if string(gotYml) != "motd=Lobby\n" {
		t.Fatalf("yml = %q", gotYml)
	}
	if string(gotJar) != "{{SERVER_NAME}}" {
		t.Fatalf("jar was rewritten: %q", gotJar)
	}
}

func TestVarsFromSetup_BuiltinsAndEnvExtras(t *testing.T) {
	t.Parallel()
	config.C.Node.ID = "node-1"
	config.C.Node.Name = "east"
	config.C.PublicIP = "10.0.0.5"
	vars := varsFromSetup(SetupRequest{
		ServerID: "srv-1", Name: "Hub", Software: cloudv2.ServerSoftware_SERVER_SOFTWARE_PAPER,
		Version: "1.21.4", Memory: 2048, Port: 25565, MaxPlayers: 40,
		GroupName: "Network", JvmArgs: []string{"-Xms512M"},
		Environment: map[string]string{"CUSTOM_FLAG": "yes", "SERVER_NAME": "ignored"},
	})
	if vars["SERVER_NAME"] != "Hub" {
		t.Fatalf("SERVER_NAME = %q", vars["SERVER_NAME"])
	}
	if vars["SERVER_TYPE"] != "paper" {
		t.Fatalf("SERVER_TYPE = %q", vars["SERVER_TYPE"])
	}
	if vars["MEMORY_MIN"] != "512" || vars["MEMORY_MAX"] != "2048" {
		t.Fatalf("memory min/max = %s/%s", vars["MEMORY_MIN"], vars["MEMORY_MAX"])
	}
	if vars["CUSTOM_FLAG"] != "yes" {
		t.Fatalf("CUSTOM_FLAG = %q", vars["CUSTOM_FLAG"])
	}
	if vars["NODE_NAME"] != "east" || vars["SERVER_IP"] != "10.0.0.5" {
		t.Fatalf("node vars = %+v", vars)
	}
	if !strings.Contains(vars["DATE"], "-") {
		t.Fatalf("DATE = %q", vars["DATE"])
	}
}
