package provision

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/config"
	cloudv2 "github.com/Aelion-Solutions/aelion-cloud/gen/go/aelion/cloud/v2/types"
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

func TestInterpolateTextFiles_ExcludesAeroTokensSymlinksAndOversizedFiles(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	outsideDir := t.TempDir()

	// Protected Aero secrets must never enter vars or expand in template files.
	vars := varsFromSetup(SetupRequest{
		ServerID: "srv-sec",
		Name:     "Lobby",
		Environment: map[string]string{
			"AELION_AERO_TOKEN":         "super-secret-panel-token",
			"AELION_AERO_CONTROL_TOKEN": "super-secret-control-token",
			"AELION_INTERNAL_SECRET":    "internal-only",
			"SAFE_PUBLIC_VAR":           "hello",
		},
	})
	for _, secretKey := range []string{"AELION_AERO_TOKEN", "AELION_AERO_CONTROL_TOKEN", "AELION_INTERNAL_SECRET"} {
		if _, exists := vars[secretKey]; exists {
			t.Fatalf("varsFromSetup leaked protected key %q", secretKey)
		}
	}
	if vars["SAFE_PUBLIC_VAR"] != "hello" {
		t.Fatalf("expected SAFE_PUBLIC_VAR preserved, got %q", vars["SAFE_PUBLIC_VAR"])
	}

	propsPath := filepath.Join(dir, "server.properties")
	propsBody := "a={{AELION_AERO_TOKEN}}\nb={{AELION_AERO_CONTROL_TOKEN}}\nc={{SAFE_PUBLIC_VAR}}\n"
	if err := os.WriteFile(propsPath, []byte(propsBody), 0o644); err != nil {
		t.Fatal(err)
	}

	// Protected internal file must not be touched even if it matches an extension.
	aeroDir := filepath.Join(dir, "plugins", "AelionAero")
	if err := os.MkdirAll(aeroDir, 0o755); err != nil {
		t.Fatal(err)
	}
	aeroFile := filepath.Join(aeroDir, "aero.ae")
	if err := os.WriteFile(aeroFile, []byte("{{SAFE_PUBLIC_VAR}}"), 0o600); err != nil {
		t.Fatal(err)
	}

	// Oversized file (>5 MiB) must be skipped cleanly.
	oversized := filepath.Join(dir, "huge.txt")
	bigPayload := strings.Repeat("A", maxInterpolateFileBytes+64) + "{{SAFE_PUBLIC_VAR}}"
	if err := os.WriteFile(oversized, []byte(bigPayload), 0o644); err != nil {
		t.Fatal(err)
	}

	// Symlink pointing outside server root must never be followed or rewritten.
	outsideTarget := filepath.Join(outsideDir, "secret.yml")
	if err := os.WriteFile(outsideTarget, []byte("val: {{SAFE_PUBLIC_VAR}}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	linkPath := filepath.Join(dir, "link.yml")
	hasSymlink := os.Symlink(outsideTarget, linkPath) == nil

	interpolateTextFiles(dir, vars)

	gotProps, _ := os.ReadFile(propsPath)
	if strings.Contains(string(gotProps), "super-secret") {
		t.Fatalf("Aero token leaked into server.properties: %q", string(gotProps))
	}
	if !strings.Contains(string(gotProps), "a={{AELION_AERO_TOKEN}}") || !strings.Contains(string(gotProps), "c=hello") {
		t.Fatalf("unexpected interpolated props: %q", string(gotProps))
	}
	gotBig, _ := os.ReadFile(oversized)
	if !strings.HasSuffix(string(gotBig), "{{SAFE_PUBLIC_VAR}}") {
		t.Fatal("oversized file should have been skipped")
	}
	if hasSymlink {
		gotOutside, _ := os.ReadFile(outsideTarget)
		if string(gotOutside) != "val: {{SAFE_PUBLIC_VAR}}\n" {
			t.Fatalf("interpolateTextFiles followed symlink and modified external file: %q", string(gotOutside))
		}
	}
}
