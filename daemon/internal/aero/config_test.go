package aero

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	cloudv2 "github.com/Aelion-Solutions/aelion-cloud/daemon/gen/go/aelion/cloud/v2/types"
)

func TestExtractFromEnv(t *testing.T) {
	cfg, rest := ExtractFromEnv(map[string]string{
		"FOO":                            "bar",
		"AELION_AERO_PANEL_URL":          "https://panel.example",
		"AELION_AERO_SERVER_ID":          "srv1",
		"AELION_AERO_TOKEN":              "aero_tok",
		"AELION_AERO_PANEL_INSECURE_SSL": "true",
		"AELION_AERO_CONTROL_ENABLED":    "true",
		"AELION_AERO_CONTROL_BIND":       "127.0.0.1",
		"AELION_AERO_CONTROL_PORT":       "25581",
		"AELION_AERO_CONTROL_TOKEN":      "act_x",
	})
	if cfg == nil {
		t.Fatal("expected config")
	}
	if cfg.PanelURL != "https://panel.example" || cfg.ServerID != "srv1" || cfg.Token != "aero_tok" {
		t.Fatalf("cfg = %+v", cfg)
	}
	if !cfg.PanelInsecureSsl {
		t.Fatal("expected panelInsecureSsl")
	}
	if !cfg.Control.Enabled || cfg.Control.Port != 25581 || cfg.Control.Token != "act_x" {
		t.Fatalf("control = %+v", cfg.Control)
	}
	if rest["FOO"] != "bar" {
		t.Fatalf("rest = %#v", rest)
	}
	if _, ok := rest["AELION_AERO_TOKEN"]; ok {
		t.Fatal("aero keys should be stripped from remaining env")
	}
}

func TestExtractFromEnv_MissingRequired(t *testing.T) {
	cfg, rest := ExtractFromEnv(map[string]string{
		"AELION_AERO_PANEL_URL": "https://x",
		"KEEP":                  "1",
	})
	if cfg != nil {
		t.Fatalf("expected nil, got %+v", cfg)
	}
	if rest["KEEP"] != "1" {
		t.Fatalf("rest = %#v", rest)
	}
}

func TestWriteAndReadConfig(t *testing.T) {
	dir := t.TempDir()
	cfg := Config{
		PanelURL:         "https://panel.example",
		ServerID:         "abc",
		Token:            "tok",
		PanelInsecureSsl: true,
		Control: Control{
			Enabled: true,
			Bind:    "127.0.0.1",
			Port:    25580,
			Token:   "ctrl",
		},
	}
	if err := WriteConfig(dir, cloudv2.ServerSoftware_SERVER_SOFTWARE_VELOCITY, cfg); err != nil {
		t.Fatal(err)
	}
	identityPath := filepath.Join(dir, "plugins", "aelionaero", "aero.ae")
	raw, err := os.ReadFile(identityPath)
	if err != nil {
		t.Fatal(err)
	}
	body := string(raw)
	for _, want := range []string{
		`"panelUrl": "https://panel.example"`,
		`"serverId": "abc"`,
		`"token": "tok"`,
		`"panelInsecureSsl": true`,
		`"enabled": true`,
		`"port": 25580`,
		`"token": "ctrl"`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("missing %q in:\n%s", want, body)
		}
	}

	// Operator config.yml must not be created by inject.
	if _, err := os.Stat(filepath.Join(dir, "plugins", "aelionaero", "config.yml")); !os.IsNotExist(err) {
		t.Fatalf("config.yml should not be written by inject, err=%v", err)
	}

	got, err := ReadSidecar(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got.Token != "tok" || got.Control.Token != "ctrl" || !got.PanelInsecureSsl {
		t.Fatalf("sidecar = %+v", got)
	}

	// Sidecar must NOT be placed inside the user-accessible server directory.
	if _, err := os.Stat(filepath.Join(dir, SidecarName)); !os.IsNotExist(err) {
		t.Fatalf("legacy sidecar %s must not exist inside server dir", SidecarName)
	}

	for _, path := range []string{identityPath, SidecarPath(dir)} {
		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		if runtime.GOOS == "windows" {
			continue
		}
		if perm := info.Mode().Perm(); perm != 0o600 {
			t.Fatalf("%s mode = %o, want 0600", path, perm)
		}
	}

	paperDir := t.TempDir()
	if err := WriteConfig(paperDir, cloudv2.ServerSoftware_SERVER_SOFTWARE_PAPER, cfg); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(paperDir, "plugins", "AelionAero", "aero.ae")); err != nil {
		t.Fatalf("paper path: %v", err)
	}
}

func TestWriteConfig_SkipsUnchanged(t *testing.T) {
	dir := t.TempDir()
	cfg := Config{
		PanelURL: "https://panel.example",
		ServerID: "abc",
		Token:    "tok",
		Control: Control{
			Enabled: true,
			Bind:    "127.0.0.1",
			Port:    25580,
			Token:   "ctrl",
		},
	}
	if err := WriteConfig(dir, cloudv2.ServerSoftware_SERVER_SOFTWARE_VELOCITY, cfg); err != nil {
		t.Fatal(err)
	}
	identityPath := filepath.Join(dir, "plugins", "aelionaero", "aero.ae")
	sidecarPath := SidecarPath(dir)

	beforeIdentity, err := os.Stat(identityPath)
	if err != nil {
		t.Fatal(err)
	}
	beforeSidecar, err := os.Stat(sidecarPath)
	if err != nil {
		t.Fatal(err)
	}

	time.Sleep(10 * time.Millisecond)

	if err := WriteConfig(dir, cloudv2.ServerSoftware_SERVER_SOFTWARE_VELOCITY, cfg); err != nil {
		t.Fatal(err)
	}

	afterIdentity, err := os.Stat(identityPath)
	if err != nil {
		t.Fatal(err)
	}
	afterSidecar, err := os.Stat(sidecarPath)
	if err != nil {
		t.Fatal(err)
	}
	if !afterIdentity.ModTime().Equal(beforeIdentity.ModTime()) {
		t.Fatalf("aero.ae mtime changed on identical rewrite: %v -> %v", beforeIdentity.ModTime(), afterIdentity.ModTime())
	}
	if !afterSidecar.ModTime().Equal(beforeSidecar.ModTime()) {
		t.Fatalf("sidecar mtime changed on identical rewrite: %v -> %v", beforeSidecar.ModTime(), afterSidecar.ModTime())
	}
}

func TestHashConfig_Stable(t *testing.T) {
	cfg := Config{
		PanelURL: "https://panel.example.com",
		ServerID: "srv1",
		Token:    "tok",
		Control: Control{
			Enabled: true,
			Bind:    "127.0.0.1",
			Port:    25580,
			Token:   "ctrl",
		},
	}
	h1 := HashConfig(cfg)
	h2 := HashConfig(cfg)
	if h1 == "" || h1 != h2 {
		t.Fatalf("hash unstable: %q vs %q", h1, h2)
	}
	cfg.Token = "other"
	if HashConfig(cfg) == h1 {
		t.Fatal("hash should change when token changes")
	}
	cfg.Token = "tok"
	cfg.PanelInsecureSsl = true
	if HashConfig(cfg) == h1 {
		t.Fatal("hash should change when panelInsecureSsl changes")
	}
}

func TestHashConfig_MatchesNodeJSONStringify(t *testing.T) {
	cfg := Config{
		PanelURL:         "https://panel.example.com/?a=1&b=2",
		ServerID:         "srv<1>",
		Token:            "tok&x",
		PanelInsecureSsl: false,
		Control: Control{
			Enabled: true,
			Bind:    "127.0.0.1",
			Port:    25580,
			Token:   "ctrl&<>",
		},
	}
	nodeCanonical := `{"panelUrl":"https://panel.example.com/?a=1&b=2","serverId":"srv<1>","token":"tok&x","panelInsecureSsl":false,"control":{"enabled":true,"bind":"127.0.0.1","port":25580,"token":"ctrl&<>"}}`
	sum := sha256.Sum256([]byte(nodeCanonical))
	expected := hex.EncodeToString(sum[:])

	if got := HashConfig(cfg); got != expected {
		t.Fatalf("HashConfig mismatch with Node JSON.stringify:\n  got  %s\n  want %s", got, expected)
	}
}

func TestEnsureConfig_WritesThenNoops(t *testing.T) {
	dir := t.TempDir()
	cfg := Config{
		PanelURL: "https://panel.example",
		ServerID: "abc",
		Token:    "tok",
		Control: Control{
			Enabled: true,
			Bind:    "127.0.0.1",
			Port:    25580,
			Token:   "ctrl",
		},
	}
	hash := HashConfig(cfg)

	written, err := EnsureConfig(dir, cloudv2.ServerSoftware_SERVER_SOFTWARE_VELOCITY, cfg, hash)
	if err != nil {
		t.Fatal(err)
	}
	if !written {
		t.Fatal("expected first ensure to write")
	}

	written, err = EnsureConfig(dir, cloudv2.ServerSoftware_SERVER_SOFTWARE_VELOCITY, cfg, hash)
	if err != nil {
		t.Fatal(err)
	}
	if written {
		t.Fatal("expected second ensure to skip write")
	}
}

func TestEnsureConfig_RepairsDeletedFile(t *testing.T) {
	dir := t.TempDir()
	cfg := Config{
		PanelURL: "https://panel.example",
		ServerID: "abc",
		Token:    "tok",
		Control: Control{
			Enabled: false,
			Bind:    "127.0.0.1",
			Port:    25580,
			Token:   "ctrl",
		},
	}
	hash := HashConfig(cfg)
	if _, err := EnsureConfig(dir, cloudv2.ServerSoftware_SERVER_SOFTWARE_PAPER, cfg, hash); err != nil {
		t.Fatal(err)
	}
	identityPath := filepath.Join(dir, "plugins", "AelionAero", "aero.ae")
	if err := os.Remove(identityPath); err != nil {
		t.Fatal(err)
	}
	written, err := EnsureConfig(dir, cloudv2.ServerSoftware_SERVER_SOFTWARE_PAPER, cfg, hash)
	if err != nil {
		t.Fatal(err)
	}
	if !written {
		t.Fatal("expected repair write after delete")
	}
	if _, err := os.Stat(identityPath); err != nil {
		t.Fatal(err)
	}
}

func TestEnsureConfig_RejectsHashMismatch(t *testing.T) {
	dir := t.TempDir()
	cfg := Config{ServerID: "abc", Token: "tok"}
	_, err := EnsureConfig(dir, cloudv2.ServerSoftware_SERVER_SOFTWARE_PAPER, cfg, "deadbeef")
	if err == nil {
		t.Fatal("expected hash mismatch error")
	}
}

func TestEnsureConfig_AcceptsPanelHashForHTMLSpecialChars(t *testing.T) {
	dir := t.TempDir()
	cfg := Config{
		PanelURL:         "https://panel.example.com/?a=1&b=2",
		ServerID:         "srv1",
		Token:            "tok&<>",
		PanelInsecureSsl: false,
		Control: Control{
			Enabled: true,
			Bind:    "127.0.0.1",
			Port:    25580,
			Token:   "ctrl&x",
		},
	}
	nodeCanonical := `{"panelUrl":"https://panel.example.com/?a=1&b=2","serverId":"srv1","token":"tok&<>","panelInsecureSsl":false,"control":{"enabled":true,"bind":"127.0.0.1","port":25580,"token":"ctrl&x"}}`
	sum := sha256.Sum256([]byte(nodeCanonical))
	panelHash := hex.EncodeToString(sum[:])

	written, err := EnsureConfig(dir, cloudv2.ServerSoftware_SERVER_SOFTWARE_VELOCITY, cfg, panelHash)
	if err != nil {
		t.Fatalf("EnsureConfig rejected panel hash for HTML special chars: %v", err)
	}
	if !written {
		t.Fatal("expected initial ensure to write files")
	}
	written, err = EnsureConfig(dir, cloudv2.ServerSoftware_SERVER_SOFTWARE_VELOCITY, cfg, panelHash)
	if err != nil {
		t.Fatalf("second EnsureConfig rejected panel hash: %v", err)
	}
	if written {
		t.Fatal("second ensure should be a no-op")
	}
}

func TestConfigRelativePath(t *testing.T) {
	if got := ConfigRelativePath(cloudv2.ServerSoftware_SERVER_SOFTWARE_VELOCITY); !strings.Contains(got, "aelionaero") || !strings.HasSuffix(got, "aero.ae") {
		t.Fatalf("velocity path = %q", got)
	}
	if got := ConfigRelativePath(cloudv2.ServerSoftware_SERVER_SOFTWARE_PAPER); !strings.Contains(got, "AelionAero") || !strings.HasSuffix(got, "aero.ae") {
		t.Fatalf("paper path = %q", got)
	}
}
