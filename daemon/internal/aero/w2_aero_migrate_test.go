package aero

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestW2ReadSidecarSafeOneTimeLegacyMigration(t *testing.T) {
	t.Setenv("AELION_DATA_DIR", t.TempDir())

	// 1. Valid pre-Wave-1 Velocity proxy: legacy .aelion-aero.ae matches plugins/aelionaero/aero.ae.
	srvDir := filepath.Join(t.TempDir(), "proxy-legacy")
	if err := os.MkdirAll(filepath.Join(srvDir, "plugins", "aelionaero"), 0o750); err != nil {
		t.Fatal(err)
	}
	cfg := Config{
		PanelURL: "https://panel.example",
		ServerID: "srv-proxy-1",
		Token:    "aero-tok-1",
		Control: Control{
			Enabled: true,
			Bind:    "127.0.0.1",
			Port:    25580,
			Token:   "ctrl-tok-1",
		},
	}
	raw, err := RenderIdentityJSON(cfg)
	if err != nil {
		t.Fatal(err)
	}
	raw = append(raw, '\n')

	legacyPath := filepath.Join(srvDir, SidecarName)
	identPath := filepath.Join(srvDir, "plugins", "aelionaero", IdentityName)
	if err := os.WriteFile(legacyPath, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(identPath, raw, 0o600); err != nil {
		t.Fatal(err)
	}

	got, err := ReadSidecar(srvDir)
	if err != nil {
		t.Fatalf("ReadSidecar migration failed: %v", err)
	}
	if got.ServerID != "srv-proxy-1" || got.Token != "aero-tok-1" || got.Control.Port != 25580 {
		t.Fatalf("migrated config mismatch: %+v", got)
	}

	// Legacy file must be deleted and daemon-private sidecar created with 0600 perms.
	if _, err := os.Stat(legacyPath); !os.IsNotExist(err) {
		t.Fatalf("expected legacy %s deleted after migration, err=%v", legacyPath, err)
	}
	privPath := SidecarPath(srvDir)
	st, err := os.Stat(privPath)
	if err != nil {
		t.Fatalf("expected daemon-private sidecar at %s: %v", privPath, err)
	}
	if runtime.GOOS != "windows" && st.Mode().Perm() != 0o600 {
		t.Fatalf("migrated sidecar perm = %o, want 0600", st.Mode().Perm())
	}

	// Subsequent ReadSidecar reads directly from daemon-private sidecar.
	got2, err := ReadSidecar(srvDir)
	if err != nil || got2.Token != "aero-tok-1" {
		t.Fatalf("subsequent ReadSidecar failed: cfg=%+v err=%v", got2, err)
	}
}

func TestW2ReadSidecarRejectsTamperedOrSymlinkLegacyMigration(t *testing.T) {
	t.Setenv("AELION_DATA_DIR", t.TempDir())

	// 1. Standalone legacy file with NO matching plugins/*/aero.ae is rejected.
	d1 := filepath.Join(t.TempDir(), "standalone-legacy")
	if err := os.MkdirAll(d1, 0o750); err != nil {
		t.Fatal(err)
	}
	validJSON := `{"panelUrl":"https://p","serverId":"s1","token":"t1","control":{"enabled":true,"bind":"127.0.0.1","port":25580,"token":"c1"}}`
	if err := os.WriteFile(filepath.Join(d1, SidecarName), []byte(validJSON), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadSidecar(d1); err == nil {
		t.Fatal("expected standalone legacy .aelion-aero.ae without matching plugin aero.ae to be rejected")
	}

	// 2. Mismatched legacy file vs plugins/AelionAero/aero.ae is rejected.
	d2 := filepath.Join(t.TempDir(), "mismatched-legacy")
	if err := os.MkdirAll(filepath.Join(d2, "plugins", "AelionAero"), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(d2, SidecarName), []byte(validJSON), 0o600); err != nil {
		t.Fatal(err)
	}
	tampered := `{"panelUrl":"https://p","serverId":"s1","token":"other","control":{"enabled":true,"bind":"127.0.0.1","port":9999,"token":"c1"}}`
	if err := os.WriteFile(filepath.Join(d2, "plugins", "AelionAero", IdentityName), []byte(tampered), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadSidecar(d2); err == nil {
		t.Fatal("expected mismatched legacy sidecar to be rejected")
	}

	// 3. Non-loopback control bind in legacy file is rejected even if matching.
	d3 := filepath.Join(t.TempDir(), "bad-bind-legacy")
	if err := os.MkdirAll(filepath.Join(d3, "plugins", "aelionaero"), 0o750); err != nil {
		t.Fatal(err)
	}
	badBind := `{"panelUrl":"https://p","serverId":"s1","token":"t1","control":{"enabled":true,"bind":"203.0.113.10","port":25580,"token":"c1"}}`
	_ = os.WriteFile(filepath.Join(d3, SidecarName), []byte(badBind), 0o600)
	_ = os.WriteFile(filepath.Join(d3, "plugins", "aelionaero", IdentityName), []byte(badBind), 0o600)
	if _, err := ReadSidecar(d3); err == nil {
		t.Fatal("expected non-loopback control bind legacy sidecar to be rejected")
	}

	// 4. Symlink legacy file is rejected on Unix.
	if runtime.GOOS != "windows" {
		d4 := filepath.Join(t.TempDir(), "symlink-legacy")
		if err := os.MkdirAll(filepath.Join(d4, "plugins", "aelionaero"), 0o750); err != nil {
			t.Fatal(err)
		}
		identPath := filepath.Join(d4, "plugins", "aelionaero", IdentityName)
		_ = os.WriteFile(identPath, []byte(validJSON), 0o600)
		if err := os.Symlink(identPath, filepath.Join(d4, SidecarName)); err == nil {
			if _, err := ReadSidecar(d4); err == nil {
				t.Fatal("expected symlink legacy sidecar to be rejected")
			}
		}
	}
}
