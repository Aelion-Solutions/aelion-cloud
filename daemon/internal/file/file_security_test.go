package file

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestProtectedInternalPathsDeniedAcrossAllOperations(t *testing.T) {
	m, srvID, srvRoot := w3SetupFileManager(t)

	// Populate internal files plus normal user files.
	for rel, body := range map[string]string{
		".aelion-aero.ae":               `{"token":"secret-aero"}`,
		".aelion-runtime.ae":            `{"pid":1234}`,
		".aelion-start.ae":              `{"startupJar":"server.jar"}`,
		".aelion-environment.ae":        `{"SECRET":"x"}`,
		".aelion-server.ae":             `{"software":"paper"}`,
		"plugins/AelionAero/aero.ae":    `{"token":"plugin-secret"}`,
		"plugins/aelionaero/aero.ae":    `{"token":"velocity-secret"}`,
		"plugins/AelionAero/config.yml": "enabled: true\n",
		"server.properties":             "motd=hello\n",
	} {
		abs := filepath.Join(srvRoot, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(abs, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	protected := []string{
		".aelion-aero.ae",
		".aelion-runtime.ae",
		".aelion-start.ae",
		".aelion-environment.ae",
		".aelion-server.ae",
		"plugins/AelionAero/aero.ae",
		"plugins/aelionaero/aero.ae",
		"plugins/custom/aero.ae",
		".AELION-AERO.AE",
		"plugins/AelionAero/AERO.AE",
	}

	for _, rel := range protected {
		if _, err := m.ResolvePath(srvID, rel); err == nil {
			t.Errorf("ResolvePath(%q) must deny protected path (SFTP entry point)", rel)
		}
		if _, err := m.ReadFile(srvID, rel); err == nil {
			t.Errorf("ReadFile(%q) must deny protected path", rel)
		}
		if _, err := m.ReadChunk(srvID, rel, 0, 64); err == nil {
			t.Errorf("ReadChunk(%q) must deny protected path", rel)
		}
		if err := m.WriteFile(srvID, rel, "tampered", "utf-8"); err == nil {
			t.Errorf("WriteFile(%q) must deny protected path", rel)
		}
		if err := m.WriteChunk(srvID, rel, 0, []byte("tampered"), true); err == nil {
			t.Errorf("WriteChunk(%q) must deny protected path", rel)
		}
		if err := m.DeleteFile(srvID, rel); err == nil {
			t.Errorf("DeleteFile(%q) must deny protected path", rel)
		}
		if err := m.MoveFile(srvID, rel, "stolen.txt"); err == nil {
			t.Errorf("MoveFile(%q -> stolen.txt) must deny protected path", rel)
		}
		if err := m.CopyFile(srvID, rel, "stolen.txt"); err == nil {
			t.Errorf("CopyFile(%q -> stolen.txt) must deny protected path", rel)
		}
		if _, _, err := m.Compress(srvID, []string{rel}); err == nil {
			t.Errorf("Compress(%q) must deny protected path", rel)
		}
	}

	// ListDirectory hides internal files while keeping user files visible.
	rootEntries, err := m.ListDirectory(srvID, "")
	if err != nil {
		t.Fatalf("ListDirectory root: %v", err)
	}
	for _, e := range rootEntries {
		if strings.HasPrefix(strings.ToLower(e.Name), ".aelion-") {
			t.Fatalf("protected internal file leaked in root listing: %q", e.Name)
		}
	}
	pluginEntries, err := m.ListDirectory(srvID, "plugins/AelionAero")
	if err != nil {
		t.Fatalf("ListDirectory plugins/AelionAero: %v", err)
	}
	if len(pluginEntries) != 1 || pluginEntries[0].Name != "config.yml" {
		t.Fatalf("expected only config.yml visible in plugins/AelionAero, got %+v", pluginEntries)
	}

	// Moving or deleting a directory containing aero.ae must be rejected.
	if err := m.MoveFile(srvID, "plugins/AelionAero", "stolen-aero"); err == nil {
		t.Fatal("expected MoveFile of directory containing aero.ae to be denied")
	}
	if err := m.DeleteFile(srvID, "plugins/AelionAero"); err == nil {
		t.Fatal("expected DeleteFile of directory containing aero.ae to be denied")
	}

	// Recursive Copy of plugins skips aero.ae (never copies secrets into user path).
	if err := m.CopyFile(srvID, "plugins", "plugins-copy"); err != nil {
		t.Fatalf("CopyFile plugins: %v", err)
	}
	if _, err := os.Stat(filepath.Join(srvRoot, "plugins-copy", "AelionAero", "aero.ae")); !os.IsNotExist(err) {
		t.Fatal("CopyFile leaked plugins/AelionAero/aero.ae into plugins-copy")
	}
	if _, err := os.Stat(filepath.Join(srvRoot, "plugins-copy", "AelionAero", "config.yml")); err != nil {
		t.Fatalf("CopyFile dropped user config.yml: %v", err)
	}

	// Recursive Compress of '.' omits .aelion-*.ae and plugins/*/aero.ae.
	_, zipBytes, err := m.Compress(srvID, []string{"."})
	if err != nil {
		t.Fatalf("Compress '.': %v", err)
	}
	zr, err := zip.NewReader(bytes.NewReader(zipBytes), int64(len(zipBytes)))
	if err != nil {
		t.Fatalf("open compressed zip: %v", err)
	}
	for _, f := range zr.File {
		if IsProtectedInternalPath(f.Name) {
			t.Fatalf("Compress leaked protected internal file in zip: %q", f.Name)
		}
	}

	// ExtractZip rejects archive attempting to overwrite protected internal files.
	var evilZip bytes.Buffer
	zw := zip.NewWriter(&evilZip)
	w, _ := zw.Create("plugins/AelionAero/aero.ae")
	_, _ = w.Write([]byte(`{"token":"overwritten"}`))
	_ = zw.Close()
	if err := m.ExtractZip(srvID, "", evilZip.Bytes(), false); err == nil {
		t.Fatal("ExtractZip must reject overwriting plugins/AelionAero/aero.ae")
	}
}

func TestCompressAndCopyRejectSymlinks(t *testing.T) {
	m, srvID, srvRoot := w3SetupFileManager(t)

	outside := t.TempDir()
	secretPath := filepath.Join(outside, "daemon-credentials.ae")
	if err := os.WriteFile(secretPath, []byte("PRIVATE-KEY-SECRET"), 0o600); err != nil {
		t.Fatal(err)
	}

	subDir := filepath.Join(srvRoot, "world")
	if err := os.MkdirAll(subDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(subDir, "level.dat"), []byte("ok"), 0o600); err != nil {
		t.Fatal(err)
	}
	linkPath := filepath.Join(subDir, "leak.txt")
	if err := os.Symlink(secretPath, linkPath); err != nil {
		t.Skipf("symlinks unavailable in test environment: %v", err)
	}

	if _, _, err := m.Compress(srvID, []string{"world"}); err == nil {
		t.Fatal("Compress must reject directory containing symlink")
	}
	if _, _, err := m.Compress(srvID, []string{"world/leak.txt"}); err == nil {
		t.Fatal("Compress must reject direct symlink target")
	}
	if err := m.CopyFile(srvID, "world", "world-copy"); err == nil {
		t.Fatal("CopyFile must reject directory containing symlink")
	}
	if err := m.CopyFile(srvID, "world/leak.txt", "stolen.txt"); err == nil {
		t.Fatal("CopyFile must reject direct symlink target")
	}
	if _, err := os.Stat(filepath.Join(srvRoot, "stolen.txt")); !os.IsNotExist(err) {
		t.Fatal("stolen.txt must not be created")
	}
}

func TestExtractZip_ClearExistingPreservesDataOnFailureAndDefeatsSpoofedHeaderBomb(t *testing.T) {
	m, srvID, srvRoot := w3SetupFileManager(t)

	// Pre-populate live files in target directory.
	if err := m.WriteFile(srvID, "target/keep.txt", "precious-data", "utf-8"); err != nil {
		t.Fatal(err)
	}

	// 1. Corrupt ZIP with clearExisting=true must NOT wipe target/keep.txt.
	if err := m.ExtractZip(srvID, "target", []byte("corrupt-zip-bytes"), true); err == nil {
		t.Fatal("expected corrupt zip error")
	}
	got, err := os.ReadFile(filepath.Join(srvRoot, "target", "keep.txt"))
	if err != nil || string(got) != "precious-data" {
		t.Fatalf("corrupt zip wiped existing data! got=%q err=%v", string(got), err)
	}

	// 2. ZIP with valid first entry + traversal second entry must NOT wipe target/keep.txt.
	var mixedZip bytes.Buffer
	zw := zip.NewWriter(&mixedZip)
	f1, _ := zw.Create("ok.txt")
	_, _ = f1.Write([]byte("ok"))
	f2, _ := zw.Create("../escape.txt")
	_, _ = f2.Write([]byte("evil"))
	_ = zw.Close()
	if err := m.ExtractZip(srvID, "target", mixedZip.Bytes(), true); err == nil {
		t.Fatal("expected traversal zip error")
	}
	got, err = os.ReadFile(filepath.Join(srvRoot, "target", "keep.txt"))
	if err != nil || string(got) != "precious-data" {
		t.Fatalf("failed traversal zip wiped existing data! got=%q err=%v", string(got), err)
	}

	// 3. ZIP with symlink entry rejected and target untouched.
	var symZip bytes.Buffer
	sw := zip.NewWriter(&symZip)
	hdr := &zip.FileHeader{Name: "link"}
	hdr.SetMode(os.ModeSymlink | 0o777)
	sf, _ := sw.CreateHeader(hdr)
	_, _ = sf.Write([]byte("/etc/passwd"))
	_ = sw.Close()
	if err := m.ExtractZip(srvID, "target", symZip.Bytes(), true); err == nil {
		t.Fatal("expected symlink zip entry rejection")
	}
	got, err = os.ReadFile(filepath.Join(srvRoot, "target", "keep.txt"))
	if err != nil || string(got) != "precious-data" {
		t.Fatalf("symlink zip wiped existing data! got=%q err=%v", string(got), err)
	}

	// 4. Zip-bomb with spoofed UncompressedSize64=1 in central directory header.
	var bombBuf bytes.Buffer
	bw := zip.NewWriter(&bombBuf)
	bf, _ := bw.Create("bomb.bin")
	_, _ = bf.Write(make([]byte, 2*1024*1024)) // compresses to ~2 KiB (>100x ratio)
	_ = bw.Close()
	bombBytes := append([]byte(nil), bombBuf.Bytes()...)
	// Spoof central directory UncompressedSize (offset +24 from PK\x01\x02) to 1 byte.
	cdIdx := bytes.Index(bombBytes, []byte{0x50, 0x4b, 0x01, 0x02})
	if cdIdx > 0 && cdIdx+28 <= len(bombBytes) {
		binary.LittleEndian.PutUint32(bombBytes[cdIdx+24:cdIdx+28], 1)
	}
	if err := m.ExtractZip(srvID, "target", bombBytes, true); err == nil {
		t.Fatal("expected spoofed-header zip bomb rejection")
	}
	got, err = os.ReadFile(filepath.Join(srvRoot, "target", "keep.txt"))
	if err != nil || string(got) != "precious-data" {
		t.Fatalf("spoofed-header zip bomb wiped existing data! got=%q err=%v", string(got), err)
	}
}

func TestReadFile_NonExistentServerDirReturnsErrNotExistNotAccessDenied(t *testing.T) {
	m, _, _ := w3SetupFileManager(t)

	// Brand-new group server directory does not exist on disk yet before ProvisionServer.
	// ProxyModeService probes ReadFile(<id>, "server.properties") and expects os.ErrNotExist
	// (NOT "access denied: symlink points outside server directory").
	_, err := m.ReadFile("unprovisioned-group-srv", "server.properties")
	if err == nil {
		t.Fatal("expected os.ErrNotExist reading server.properties on unprovisioned server")
	}
	if !os.IsNotExist(err) {
		t.Fatalf("expected os.ErrNotExist, got %v", err)
	}
	if strings.Contains(strings.ToLower(err.Error()), "access denied") {
		t.Fatalf("must not report access denied for unprovisioned server dir: %v", err)
	}

	// Path traversal & protected internal files are STILL strictly rejected on unprovisioned servers.
	if _, err := m.ReadFile("unprovisioned-group-srv", "../../etc/passwd"); err == nil || os.IsNotExist(err) {
		t.Fatalf("expected access denied for traversal on unprovisioned server, got %v", err)
	}
	if _, err := m.ReadFile("unprovisioned-group-srv", ".aelion-aero.ae"); err == nil || os.IsNotExist(err) {
		t.Fatalf("expected access denied for protected internal file on unprovisioned server, got %v", err)
	}

	// Dangling symlink at server root itself is strictly rejected.
	danglingTarget := filepath.Join(t.TempDir(), "does-not-exist-outside")
	danglingBase := m.Root("dangling-srv")
	if err := os.Symlink(danglingTarget, danglingBase); err == nil {
		if _, err := m.ResolvePath("dangling-srv", "server.properties"); err == nil {
			t.Fatal("expected dangling symlink server root to be rejected")
		}
	}

	// Valid symlinked SERVERS_PATH mount (e.g. /srv/servers -> /mnt/nvme/servers)
	// must work cleanly for not-yet-created server dirs (returning os.ErrNotExist).
	realServers := filepath.Join(t.TempDir(), "nvme-servers")
	if err := os.MkdirAll(realServers, 0o755); err != nil {
		t.Fatal(err)
	}
	symlinkServers := filepath.Join(t.TempDir(), "servers-link")
	if err := os.Symlink(realServers, symlinkServers); err == nil {
		missingUnderSymlinkRoot := filepath.Join(symlinkServers, "new-group-srv")
		validated, err := validatePath(missingUnderSymlinkRoot, filepath.Join(missingUnderSymlinkRoot, "server.properties"))
		if err != nil {
			t.Fatalf("expected valid symlinked SERVERS_PATH mount to validate cleanly, got: %v", err)
		}
		if _, statErr := os.Stat(validated); !os.IsNotExist(statErr) {
			t.Fatalf("expected os.ErrNotExist on missing file under symlinked SERVERS_PATH, got: %v", statErr)
		}
	}
}

func TestDanglingSymlinkRootWipeAndProtectedClearExistingHardening(t *testing.T) {
	m, srvID, srvRoot := w3SetupFileManager(t)

	// 1. Server ID traversal rejected across file operations.
	for _, badID := range []string{"../daemon", ".", "..", "a/b", ".hidden"} {
		if err := m.WriteFile(badID, "a.txt", "x", "utf-8"); err == nil {
			t.Errorf("WriteFile with invalid serverID %q must fail", badID)
		}
		if err := m.DeleteFile(badID, "a.txt"); err == nil {
			t.Errorf("DeleteFile with invalid serverID %q must fail", badID)
		}
	}

	// 2. Root-wipe protection: DeleteFile/WriteFile/CreateDirectory reject "" and ".".
	if err := m.WriteFile(srvID, "keep.txt", "safe", "utf-8"); err != nil {
		t.Fatal(err)
	}
	for _, rootRel := range []string{"", ".", "/"} {
		if err := m.DeleteFile(srvID, rootRel); err == nil {
			t.Errorf("DeleteFile(%q) must fail", rootRel)
		}
		if err := m.WriteFile(srvID, rootRel, "x", "utf-8"); err == nil {
			t.Errorf("WriteFile(%q) must fail", rootRel)
		}
		if err := m.CreateDirectory(srvID, rootRel); err == nil {
			t.Errorf("CreateDirectory(%q) must fail", rootRel)
		}
	}
	if _, err := os.Stat(filepath.Join(srvRoot, "keep.txt")); err != nil {
		t.Fatalf("server root files must survive rejected root DeleteFile: %v", err)
	}

	// 3. ExtractZip(..., clearExisting=true) preserves nested plugins/AelionAero/aero.ae at root and plugins/.
	aeroPath := filepath.Join(srvRoot, "plugins", "AelionAero", "aero.ae")
	if err := os.MkdirAll(filepath.Dir(aeroPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(aeroPath, []byte(`{"token":"keep-me"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	var goodZip bytes.Buffer
	zw := zip.NewWriter(&goodZip)
	w, _ := zw.Create("fresh.txt")
	_, _ = w.Write([]byte("fresh"))
	_ = zw.Close()

	if err := m.ExtractZip(srvID, "", goodZip.Bytes(), true); err != nil {
		t.Fatalf("ExtractZip root clearExisting: %v", err)
	}
	if got, err := os.ReadFile(aeroPath); err != nil || string(got) != `{"token":"keep-me"}` {
		t.Fatalf("root ExtractZip(clearExisting=true) wiped plugins/AelionAero/aero.ae: got=%q err=%v", string(got), err)
	}
	if err := m.ExtractZip(srvID, "plugins", goodZip.Bytes(), true); err != nil {
		t.Fatalf("ExtractZip plugins clearExisting: %v", err)
	}
	if got, err := os.ReadFile(aeroPath); err != nil || string(got) != `{"token":"keep-me"}` {
		t.Fatalf("plugins ExtractZip(clearExisting=true) wiped plugins/AelionAero/aero.ae: got=%q err=%v", string(got), err)
	}

	// 4. Dangling symlink pointing outside sandbox blocked for mutating ops; DeleteFile unlinks symlink only.
	outsideDir := t.TempDir()
	outsideMissing := filepath.Join(outsideDir, "escaped.txt")
	danglingLink := filepath.Join(srvRoot, "dangling.txt")
	if err := os.Symlink(outsideMissing, danglingLink); err != nil {
		t.Skipf("symlinks unavailable in test environment: %v", err)
	}

	if err := m.WriteFile(srvID, "dangling.txt", "pwned", "utf-8"); err == nil {
		t.Fatal("WriteFile through dangling symlink must fail")
	}
	if err := m.WriteChunk(srvID, "dangling.txt", 0, []byte("pwned"), true); err == nil {
		t.Fatal("WriteChunk through dangling symlink must fail")
	}
	if err := m.CreateDirectory(srvID, "dangling.txt"); err == nil {
		t.Fatal("CreateDirectory through dangling symlink must fail")
	}
	if err := m.MoveFile(srvID, "fresh.txt", "dangling.txt"); err == nil {
		t.Fatal("MoveFile onto dangling symlink must fail")
	}
	if _, err := os.Stat(outsideMissing); !os.IsNotExist(err) {
		t.Fatal("dangling symlink target outside sandbox must not be created")
	}

	// DeleteFile on a symlink pointing to an existing outside file unlinks ONLY the symlink, never the target.
	outsideVictim := filepath.Join(outsideDir, "victim.txt")
	if err := os.WriteFile(outsideVictim, []byte("precious"), 0o600); err != nil {
		t.Fatal(err)
	}
	liveLink := filepath.Join(srvRoot, "live-link.txt")
	if err := os.Symlink(outsideVictim, liveLink); err != nil {
		t.Fatal(err)
	}
	if err := m.DeleteFile(srvID, "live-link.txt"); err != nil {
		t.Fatalf("DeleteFile on symlink should unlink symlink itself: %v", err)
	}
	if _, err := os.Lstat(liveLink); !os.IsNotExist(err) {
		t.Fatal("symlink itself should have been removed")
	}
	if got, err := os.ReadFile(outsideVictim); err != nil || string(got) != "precious" {
		t.Fatalf("DeleteFile followed symlink and damaged target: got=%q err=%v", string(got), err)
	}
}
