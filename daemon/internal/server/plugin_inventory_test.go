package server

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func createTestJar(t *testing.T, dir, filename string, files map[string][]byte) (string, string) {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, content := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatalf("create zip entry %s: %v", name, err)
		}
		if _, err := w.Write(content); err != nil {
			t.Fatalf("write zip entry %s: %v", name, err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatalf("close zip: %v", err)
	}
	raw := buf.Bytes()
	full := filepath.Join(dir, filename)
	if err := os.WriteFile(full, raw, 0o644); err != nil {
		t.Fatalf("write jar: %v", err)
	}
	sum := sha256.Sum256(raw)
	return full, hex.EncodeToString(sum[:])
}

func TestScanPluginsInDirExtractsMetadataAndSHA256(t *testing.T) {
	root := t.TempDir()
	srvDir := filepath.Join(root, "srv-1")
	pluginsDir := filepath.Join(srvDir, "plugins")
	if err := os.MkdirAll(pluginsDir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}

	_, aeroHash := createTestJar(t, pluginsDir, "aero-paper-0.7.1.jar", map[string][]byte{
		"paper-plugin.yml": []byte("name: AelionAero\nversion: '0.7.1'\n"),
		"plugin.yml":       []byte("name: LegacyName\nversion: '0.6.0'\n"),
	})
	_, signsHash := createTestJar(t, pluginsDir, "aelion-signs-1.2.0.jar", map[string][]byte{
		"plugin.yml": []byte("name: AelionSigns\nversion: 1.2.0\n"),
	})
	_, velHash := createTestJar(t, pluginsDir, "aero-velocity-0.7.1.jar", map[string][]byte{
		"velocity-plugin.json": []byte(`{"id":"aelion-aero","name":"AelionAero","version":"0.7.1"}`),
	})
	_, bungeeHash := createTestJar(t, pluginsDir, "aero-bungee-0.7.1.jar", map[string][]byte{
		"bungee.yml": []byte("name: AelionAeroBungee\nversion: 0.7.1\n"),
	})
	// Non-jar file and subdirectory should be skipped.
	if err := os.WriteFile(filepath.Join(pluginsDir, "notes.txt"), []byte("ignore"), 0o644); err != nil {
		t.Fatalf("write txt: %v", err)
	}
	if err := os.MkdirAll(filepath.Join(pluginsDir, "AelionAero"), 0o755); err != nil {
		t.Fatalf("mkdir subdir: %v", err)
	}

	scanned, err := ScanServerPluginsUnderRoot(root, "srv-1")
	if err != nil {
		t.Fatalf("ScanServerPluginsUnderRoot: %v", err)
	}
	if len(scanned) != 4 {
		t.Fatalf("got %d plugins, want 4: %+v", len(scanned), scanned)
	}

	byFile := make(map[string]ScannedPlugin, len(scanned))
	for _, p := range scanned {
		byFile[p.Filename] = p
	}

	if p := byFile["aero-paper-0.7.1.jar"]; p.Name != "AelionAero" || p.Version != "0.7.1" || p.SHA256 != aeroHash || p.SizeBytes <= 0 {
		t.Fatalf("unexpected paper plugin entry: %+v", p)
	}
	if p := byFile["aelion-signs-1.2.0.jar"]; p.Name != "AelionSigns" || p.Version != "1.2.0" || p.SHA256 != signsHash {
		t.Fatalf("unexpected signs plugin entry: %+v", p)
	}
	if p := byFile["aero-velocity-0.7.1.jar"]; p.Name != "AelionAero" || p.Version != "0.7.1" || p.SHA256 != velHash {
		t.Fatalf("unexpected velocity plugin entry: %+v", p)
	}
	if p := byFile["aero-bungee-0.7.1.jar"]; p.Name != "AelionAeroBungee" || p.Version != "0.7.1" || p.SHA256 != bungeeHash {
		t.Fatalf("unexpected bungee plugin entry: %+v", p)
	}
}

func TestScanPluginsProtectsAgainstZipBombAndTraversal(t *testing.T) {
	root := t.TempDir()
	srvDir := filepath.Join(root, "srv-bomb")
	pluginsDir := filepath.Join(srvDir, "plugins")
	if err := os.MkdirAll(pluginsDir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}

	// Oversized plugin.yml (> 256 KiB uncompressed) must not be read into memory,
	// yet the JAR itself still reports filename/sha256/sizeBytes cleanly.
	oversized := bytes.Repeat([]byte("a"), maxPluginDescriptorBytes+4096)
	_, bombHash := createTestJar(t, pluginsDir, "bomb.jar", map[string][]byte{
		"plugin.yml": oversized,
	})

	scanned, err := ScanServerPluginsUnderRoot(root, "srv-bomb")
	if err != nil {
		t.Fatalf("ScanServerPluginsUnderRoot: %v", err)
	}
	if len(scanned) != 1 {
		t.Fatalf("expected 1 plugin, got %d", len(scanned))
	}
	if scanned[0].SHA256 != bombHash || scanned[0].Name != "" || scanned[0].Version != "" {
		t.Fatalf("expected capped descriptor read with empty metadata, got %+v", scanned[0])
	}

	// Path traversal in serverID must be rejected.
	for _, bad := range []string{"", ".", "..", "../etc", `foo\bar`, "a/b", "bad\x00id"} {
		if _, err := ScanServerPluginsUnderRoot(root, bad); err == nil {
			t.Fatalf("expected error for invalid serverID %q", bad)
		}
	}

	// Missing plugins dir inside existing server returns empty slice.
	emptySrv := filepath.Join(root, "srv-empty")
	if err := os.MkdirAll(emptySrv, 0o755); err != nil {
		t.Fatalf("mkdir empty: %v", err)
	}
	empty, err := ScanServerPluginsUnderRoot(root, "srv-empty")
	if err != nil || len(empty) != 0 {
		t.Fatalf("expected empty slice for missing plugins dir, got (%+v, %v)", empty, err)
	}

	// Velocity fallback to id when name is blank.
	velName, velVer := parseVelocityPluginJSON([]byte(`{"id":"my-vel-plugin","version":"2.0.0\r\n"}`))
	if velName != "my-vel-plugin" || velVer != "2.0.0" || strings.ContainsAny(velVer, "\r\n") {
		t.Fatalf("unexpected velocity fallback: name=%q version=%q", velName, velVer)
	}
}
