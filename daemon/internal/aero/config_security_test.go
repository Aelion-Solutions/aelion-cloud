package aero

import (
	"os"
	"path/filepath"
	"testing"

	cloudv2 "github.com/Aelion-Solutions/aelion-cloud/daemon/gen/go/aelion/cloud/v2/types"
)

func TestSidecarIsolationAndLegacyCleanup(t *testing.T) {
	dir := t.TempDir()
	cfg := Config{
		PanelURL: "https://panel.example",
		ServerID: "srv-sec-1",
		Token:    "aero_secret_tok",
		Control: Control{
			Enabled: true,
			Bind:    "127.0.0.1",
			Port:    25580,
			Token:   "ctrl_secret_tok",
		},
	}

	// Simulate legacy plaintext sidecar left in user-accessible server directory.
	legacyPath := filepath.Join(dir, SidecarName)
	if err := os.WriteFile(legacyPath, []byte(`{"token":"old"}`), 0o600); err != nil {
		t.Fatal(err)
	}

	if err := WriteConfig(dir, cloudv2.ServerSoftware_SERVER_SOFTWARE_PAPER, cfg); err != nil {
		t.Fatalf("WriteConfig: %v", err)
	}

	// Legacy .aelion-aero.ae must be removed from server directory.
	if _, err := os.Stat(legacyPath); !os.IsNotExist(err) {
		t.Fatalf("expected legacy %s removed from server dir, err=%v", SidecarName, err)
	}

	// Plugin identity file still exists for the Aero Paper plugin.
	identityPath := filepath.Join(dir, "plugins", "AelionAero", "aero.ae")
	if _, err := os.Stat(identityPath); err != nil {
		t.Fatalf("expected plugin identity aero.ae present: %v", err)
	}

	// Daemon-private sidecar must reside OUTSIDE serverPath.
	privatePath := SidecarPath(dir)
	rel, err := filepath.Rel(dir, privatePath)
	if err == nil && rel != ".." && !filepath.IsAbs(rel) && len(rel) >= 2 && rel[:2] != ".." {
		t.Fatalf("private sidecar %q must be outside server dir %q (rel=%q)", privatePath, dir, rel)
	}

	// Tampering with user-writable .aelion-aero.ae must NEVER affect ReadSidecar.
	tampered := `{"panelUrl":"https://evil.example","serverId":"srv-sec-1","token":"evil","control":{"enabled":true,"bind":"127.0.0.1","port":9999,"token":"evil"}}`
	if err := os.WriteFile(legacyPath, []byte(tampered), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := ReadSidecar(dir)
	if err != nil {
		t.Fatalf("ReadSidecar: %v", err)
	}
	if got.Control.Port != 25580 || got.Token != "aero_secret_tok" {
		t.Fatalf("ReadSidecar trusted tampered user file: %+v", got)
	}

	// EnsureConfig cleans up any re-created legacy sidecar inside server dir.
	written, err := EnsureConfig(dir, cloudv2.ServerSoftware_SERVER_SOFTWARE_PAPER, cfg, HashConfig(cfg))
	if err != nil || !written {
		t.Fatalf("EnsureConfig should clean legacy sidecar: written=%v err=%v", written, err)
	}
	if _, err := os.Stat(legacyPath); !os.IsNotExist(err) {
		t.Fatalf("EnsureConfig did not remove legacy %s", SidecarName)
	}
}
