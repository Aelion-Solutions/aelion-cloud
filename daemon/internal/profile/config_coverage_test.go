package profile

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	cloudv2 "github.com/Aelion-Solutions/aelion-cloud/daemon/gen/go/aelion/cloud/v2/types"
)

func TestEnsureInstanceConfigAndWriteInitialConfig(t *testing.T) {
	t.Run("paper initial and update preserves extra properties", func(t *testing.T) {
		dir := t.TempDir()
		p := ForSoftware(cloudv2.ServerSoftware_SERVER_SOFTWARE_PAPER)

		if err := p.EnsureInstanceConfig(ConfigRequest{Name: "srv1", Port: 25570, MaxPlayers: 40, ProxyMode: true}, dir); err != nil {
			t.Fatalf("initial EnsureInstanceConfig: %v", err)
		}
		raw, err := os.ReadFile(filepath.Join(dir, "server.properties"))
		if err != nil {
			t.Fatal(err)
		}
		s := string(raw)
		if !strings.Contains(s, "server-port=25570") || !strings.Contains(s, "max-players=40") || !strings.Contains(s, "online-mode=false") {
			t.Fatalf("unexpected initial server.properties:\n%s", s)
		}

		// Patch existing file with new port/max-players/online-mode and custom key preserved.
		custom := "motd=Custom\r\nserver-port=25565\r\n"
		if err := os.WriteFile(filepath.Join(dir, "server.properties"), []byte(custom), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := p.EnsureInstanceConfig(ConfigRequest{Port: 25571, MaxPlayers: 50, ProxyMode: false}, dir); err != nil {
			t.Fatalf("patch EnsureInstanceConfig: %v", err)
		}
		raw, _ = os.ReadFile(filepath.Join(dir, "server.properties"))
		s = string(raw)
		if !strings.Contains(s, "motd=Custom") || !strings.Contains(s, "server-port=25571") || !strings.Contains(s, "max-players=50") || !strings.Contains(s, "online-mode=true") {
			t.Fatalf("unexpected patched server.properties:\n%s", s)
		}
	})

	t.Run("velocity initial and update", func(t *testing.T) {
		dir := t.TempDir()
		p := ForSoftware(cloudv2.ServerSoftware_SERVER_SOFTWARE_VELOCITY)

		if err := p.EnsureInstanceConfig(ConfigRequest{Port: 25577, MaxPlayers: 100}, dir); err != nil {
			t.Fatalf("velocity initial: %v", err)
		}
		if err := p.EnsureInstanceConfig(ConfigRequest{Port: 25578, MaxPlayers: 200}, dir); err != nil {
			t.Fatalf("velocity update: %v", err)
		}
		raw, err := os.ReadFile(filepath.Join(dir, "velocity.toml"))
		if err != nil {
			t.Fatal(err)
		}
		s := string(raw)
		if !strings.Contains(s, "25578") || !strings.Contains(s, "show-max-players = 200") {
			t.Fatalf("unexpected velocity.toml:\n%s", s)
		}
		if err := EnsureVelocityProxyConfig(dir); err != nil {
			t.Fatalf("EnsureVelocityProxyConfig: %v", err)
		}
	})

	t.Run("bungeecord initial and update", func(t *testing.T) {
		dir := t.TempDir()
		p := ForSoftware(cloudv2.ServerSoftware_SERVER_SOFTWARE_BUNGEECORD)

		if err := p.EnsureInstanceConfig(ConfigRequest{Port: 25566, MaxPlayers: 80}, dir); err != nil {
			t.Fatalf("bungee initial: %v", err)
		}
		if err := p.EnsureInstanceConfig(ConfigRequest{Port: 25567, MaxPlayers: 80}, dir); err != nil {
			t.Fatalf("bungee update: %v", err)
		}
		raw, err := os.ReadFile(filepath.Join(dir, "config.yml"))
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(raw), "25567") {
			t.Fatalf("unexpected config.yml:\n%s", raw)
		}
	})

	t.Run("ApplyServerPropertiesOnlineMode", func(t *testing.T) {
		dir := t.TempDir()
		// Empty / missing file creates online-mode=false.
		if err := ApplyServerPropertiesOnlineMode(dir, false); err != nil {
			t.Fatalf("missing file: %v", err)
		}
		raw, _ := os.ReadFile(filepath.Join(dir, "server.properties"))
		if strings.TrimSpace(string(raw)) != "online-mode=false" {
			t.Fatalf("got %q", raw)
		}
		// Existing file with online-mode replaces in place.
		if err := ApplyServerPropertiesOnlineMode(dir, true); err != nil {
			t.Fatalf("replace online-mode: %v", err)
		}
		raw, _ = os.ReadFile(filepath.Join(dir, "server.properties"))
		if strings.TrimSpace(string(raw)) != "online-mode=true" {
			t.Fatalf("got %q", raw)
		}
		// Existing file without online-mode and without trailing newline appends cleanly.
		if err := os.WriteFile(filepath.Join(dir, "server.properties"), []byte("motd=test"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := ApplyServerPropertiesOnlineMode(dir, false); err != nil {
			t.Fatalf("append online-mode: %v", err)
		}
		raw, _ = os.ReadFile(filepath.Join(dir, "server.properties"))
		if string(raw) != "motd=test\nonline-mode=false\n" {
			t.Fatalf("got %q", raw)
		}
	})
}
