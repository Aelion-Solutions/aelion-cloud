package profile

import (
	"strings"
	"testing"

	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/paths"
)

func TestEnsureVelocityModernForwarding(t *testing.T) {
	dir := t.TempDir()
	if err := writeServerFile(dir, "velocity.toml", []byte("bind = \"0.0.0.0:25577\"\n")); err != nil {
		t.Fatal(err)
	}
	secret, err := EnsureVelocityModernForwarding(dir)
	if err != nil {
		t.Fatal(err)
	}
	if secret == "" {
		t.Fatal("expected secret")
	}
	data, err := paths.ReadFileUnder(dir, "velocity.toml")
	if err != nil {
		t.Fatal(err)
	}
	s := string(data)
	if !strings.Contains(s, `player-info-forwarding-mode = "modern"`) {
		t.Fatalf("missing modern forwarding: %s", s)
	}
	secretFile, err := paths.ReadFileUnder(dir, "forwarding.secret")
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(string(secretFile)) != secret {
		t.Fatalf("secret file mismatch")
	}
	secret2, err := EnsureVelocityModernForwarding(dir)
	if err != nil {
		t.Fatal(err)
	}
	if secret2 != secret {
		t.Fatalf("secret changed on second call")
	}
}

func TestApplyPaperVelocitySupport(t *testing.T) {
	dir := t.TempDir()
	if err := ApplyPaperVelocitySupport(dir, "test-secret", true, true); err != nil {
		t.Fatal(err)
	}
	data, err := paths.ReadFileUnder(dir, "config/paper-global.yml")
	if err != nil {
		t.Fatal(err)
	}
	s := string(data)
	if !strings.Contains(s, "enabled: true") || !strings.Contains(s, `secret: "test-secret"`) {
		t.Fatalf("paper-global missing velocity support: %s", s)
	}
}

func TestEnsureVelocityModernForwarding_CreatesTomlWhenMissing(t *testing.T) {
	dir := t.TempDir()
	secret, err := EnsureVelocityModernForwarding(dir)
	if err != nil {
		t.Fatal(err)
	}
	if secret == "" {
		t.Fatal("expected secret")
	}
	data, err := paths.ReadFileUnder(dir, "velocity.toml")
	if err != nil {
		t.Fatal(err)
	}
	s := string(data)
	if !strings.Contains(s, `player-info-forwarding-mode = "modern"`) {
		t.Fatalf("missing modern forwarding: %s", s)
	}
	if !strings.Contains(s, "online-mode = true") {
		t.Fatalf("missing online-mode: %s", s)
	}
}

func TestEnsureVelocityModernForwarding_RewritesExistingMode(t *testing.T) {
	dir := t.TempDir()
	initial := "bind = \"0.0.0.0:25577\"\r\nplayer-info-forwarding-mode = \"legacy\"\r\nonline-mode = false\r\n"
	if err := writeServerFile(dir, "velocity.toml", []byte(initial)); err != nil {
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
	if strings.Contains(s, "legacy") || strings.Contains(s, "online-mode = false") {
		t.Fatalf("did not rewrite: %s", s)
	}
	if !strings.Contains(s, `player-info-forwarding-mode = "modern"`) || !strings.Contains(s, "online-mode = true") {
		t.Fatalf("missing modern settings: %s", s)
	}
}

func TestEnsureVelocityModernForwarding_SingleQuotedNoDuplicate(t *testing.T) {
	dir := t.TempDir()
	initial := "bind = '0.0.0.0:25577'\nplayer-info-forwarding-mode = 'legacy'\nonline-mode = false\n"
	if err := writeServerFile(dir, "velocity.toml", []byte(initial)); err != nil {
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
	if strings.Count(s, "player-info-forwarding-mode") != 1 {
		t.Fatalf("duplicate forwarding-mode keys: %s", s)
	}
	if strings.Contains(s, "legacy") {
		t.Fatalf("did not rewrite single-quoted mode: %s", s)
	}
	if !strings.Contains(s, `player-info-forwarding-mode = "modern"`) && !strings.Contains(s, `player-info-forwarding-mode = 'modern'`) {
		t.Fatalf("missing modern settings: %s", s)
	}
}

func TestEnsureForwardingSecret_IgnoresWhitespaceOnlyFile(t *testing.T) {
	dir := t.TempDir()
	if err := writeServerFile(dir, "forwarding.secret", []byte("   \n\t\n")); err != nil {
		t.Fatal(err)
	}
	secret, err := ensureForwardingSecret(dir)
	if err != nil {
		t.Fatal(err)
	}
	if secret == "" {
		t.Fatal("expected regenerated secret")
	}
	data, err := paths.ReadFileUnder(dir, "forwarding.secret")
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(string(data)) != secret {
		t.Fatalf("secret file mismatch")
	}
}

func TestUpsertPaperVelocityBlock(t *testing.T) {
	tests := []struct {
		name     string
		existing string
		wantSub  []string
	}{
		{
			name:     "empty",
			existing: "",
			wantSub:  []string{"proxies:", "velocity:", "enabled: true", `secret: "s"`},
		},
		{
			name:     "replace existing velocity",
			existing: "proxies:\n  velocity:\n    enabled: false\n    online-mode: false\n    secret: \"old\"\n",
			wantSub:  []string{"enabled: true", `secret: "s"`, "online-mode: true"},
		},
		{
			name:     "append under proxies header",
			existing: "proxies:\n  bungee-cord:\n    online-mode: false\n",
			wantSub:  []string{"proxies:", "velocity:", `secret: "s"`, "bungee-cord:"},
		},
		{
			name:     "append when no proxies",
			existing: "unsupported-settings:\n  something: true\n",
			wantSub:  []string{"unsupported-settings:", "proxies:", "velocity:"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := upsertPaperVelocityBlock(tt.existing, "s", true, true)
			for _, sub := range tt.wantSub {
				if !strings.Contains(got, sub) {
					t.Fatalf("missing %q in:\n%s", sub, got)
				}
			}
			if tt.name == "replace existing velocity" && strings.Contains(got, `secret: "old"`) {
				t.Fatalf("old secret retained:\n%s", got)
			}
		})
	}
}

func TestApplySpigotBungeeCord_EnableCreate(t *testing.T) {
	dir := t.TempDir()
	if err := ApplySpigotBungeeCord(dir, true); err != nil {
		t.Fatal(err)
	}
	data, err := paths.ReadFileUnder(dir, "spigot.yml")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "bungeecord: true") {
		t.Fatalf("got %s", data)
	}
}

func TestApplySpigotBungeeCord_DisableMissingIsNoop(t *testing.T) {
	dir := t.TempDir()
	if err := ApplySpigotBungeeCord(dir, false); err != nil {
		t.Fatal(err)
	}
	if _, err := paths.ReadFileUnder(dir, "spigot.yml"); err == nil {
		t.Fatal("expected no spigot.yml when disabling missing file")
	}
}

func TestApplySpigotBungeeCord_TogglesExisting(t *testing.T) {
	dir := t.TempDir()
	if err := writeServerFile(dir, "spigot.yml", []byte("settings:\r\n  bungeecord: false\r\n")); err != nil {
		t.Fatal(err)
	}
	if err := ApplySpigotBungeeCord(dir, true); err != nil {
		t.Fatal(err)
	}
	data, err := paths.ReadFileUnder(dir, "spigot.yml")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "bungeecord: true") {
		t.Fatalf("enable failed: %s", data)
	}
	if err := ApplySpigotBungeeCord(dir, false); err != nil {
		t.Fatal(err)
	}
	data, err = paths.ReadFileUnder(dir, "spigot.yml")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "bungeecord: false") {
		t.Fatalf("disable failed: %s", data)
	}
}

func TestApplyPaperVelocitySupport_DisablesSpigotBungee(t *testing.T) {
	dir := t.TempDir()
	if err := writeServerFile(dir, "spigot.yml", []byte("settings:\n  bungeecord: true\n")); err != nil {
		t.Fatal(err)
	}
	if err := ApplyPaperVelocitySupport(dir, "sec", true, true); err != nil {
		t.Fatal(err)
	}
	data, err := paths.ReadFileUnder(dir, "spigot.yml")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "bungeecord: false") {
		t.Fatalf("expected bungee disabled: %s", data)
	}
}
