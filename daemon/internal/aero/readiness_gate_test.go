package aero

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"

	cloudv2 "github.com/Aelion-Solutions/aelion-cloud/gen/go/aelion/cloud/v2/types"
)

func TestReadinessGate_ExtractHashAndEnsure(t *testing.T) {
	block := true
	rgJSON := `{"enabled":true,"requiredPlugins":["PluginA","PluginB"],"requireSignals":["ready-signal"],"timeoutSeconds":60,"actionOnFailure":"shutdown","blockLoginsUntilReady":true,"unreadyKickMessage":"Wait","failedKickMessage":"Failed"}`

	cfg, rest := ExtractFromEnv(map[string]string{
		"KEEP":                       "yes",
		"AELION_AERO_PANEL_URL":      "https://panel.example.com",
		"AELION_AERO_SERVER_ID":      "srv-rg",
		"AELION_AERO_TOKEN":          "aero_tok",
		"AELION_AERO_CONTROL_BIND":   "127.0.0.1",
		"AELION_AERO_CONTROL_PORT":   "25580",
		"AELION_AERO_CONTROL_TOKEN":  "ctrl",
		"AELION_AERO_READINESS_GATE": rgJSON,
	})
	if cfg == nil || cfg.ReadinessGate == nil {
		t.Fatalf("expected readinessGate extracted from env, got %+v", cfg)
	}
	if _, leaked := rest["AELION_AERO_READINESS_GATE"]; leaked {
		t.Fatal("AELION_AERO_READINESS_GATE should be stripped from remaining env")
	}
	if !cfg.ReadinessGate.Enabled || cfg.ReadinessGate.TimeoutSeconds != 60 || cfg.ReadinessGate.ActionOnFailure != "shutdown" {
		t.Fatalf("unexpected extracted readinessGate: %+v", cfg.ReadinessGate)
	}
	if cfg.ReadinessGate.BlockLoginsUntilReady == nil || !*cfg.ReadinessGate.BlockLoginsUntilReady {
		t.Fatalf("expected blockLoginsUntilReady=true, got %v", cfg.ReadinessGate.BlockLoginsUntilReady)
	}

	// Verify canonical hash matches panel JSON byte-for-byte.
	expectedCanonical := `{"panelUrl":"https://panel.example.com","serverId":"srv-rg","token":"aero_tok","panelInsecureSsl":false,"control":{"enabled":false,"bind":"127.0.0.1","port":25580,"token":"ctrl"},"readinessGate":` + rgJSON + `}`
	sum := sha256.Sum256([]byte(expectedCanonical))
	expectedHash := hex.EncodeToString(sum[:])
	if got := HashConfig(*cfg); got != expectedHash {
		t.Fatalf("HashConfig mismatch:\n got: %s\nwant: %s", got, expectedHash)
	}

	// EnsureConfig writes readinessGate into plugins/AelionAero/aero.ae and sidecar.
	dir := t.TempDir()
	written, err := EnsureConfig(dir, cloudv2.ServerSoftware_SERVER_SOFTWARE_PAPER, *cfg, expectedHash)
	if err != nil || !written {
		t.Fatalf("EnsureConfig: written=%v err=%v", written, err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, "plugins", "AelionAero", "aero.ae"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), `"readinessGate"`) || !strings.Contains(string(raw), `"PluginA"`) {
		t.Fatalf("aero.ae missing readinessGate:\n%s", string(raw))
	}

	sidecar, err := ReadSidecar(dir)
	if err != nil || sidecar.ReadinessGate == nil || sidecar.ReadinessGate.TimeoutSeconds != 60 {
		t.Fatalf("sidecar readinessGate = %+v err=%v", sidecar.ReadinessGate, err)
	}

	// Changing readinessGate changes hash and forces rewrite.
	cfg2 := *cfg
	rg2 := *cfg.ReadinessGate
	rg2.BlockLoginsUntilReady = &block
	rg2.TimeoutSeconds = 90
	cfg2.ReadinessGate = &rg2
	h2 := HashConfig(cfg2)
	if h2 == expectedHash {
		t.Fatal("expected hash change when readinessGate timeout changes")
	}
	written2, err := EnsureConfig(dir, cloudv2.ServerSoftware_SERVER_SOFTWARE_PAPER, cfg2, h2)
	if err != nil || !written2 {
		t.Fatalf("expected rewrite on readinessGate update: written=%v err=%v", written2, err)
	}
}
