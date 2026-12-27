package templates

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestW2StagingDirForUploadIsUniqueAndRejectsUnsafeID(t *testing.T) {
	orig := StorageDir
	t.Cleanup(func() { StorageDir = orig })
	StorageDir = t.TempDir()

	dir1, err := StagingDirForUpload("tpl-unique")
	if err != nil {
		t.Fatalf("StagingDirForUpload 1: %v", err)
	}
	dir2, err := StagingDirForUpload("tpl-unique")
	if err != nil {
		t.Fatalf("StagingDirForUpload 2: %v", err)
	}
	if dir1 == dir2 {
		t.Fatalf("concurrent staging directories must not collide: both %q", dir1)
	}
	if _, err := StagingDirForUpload("../escape"); err == nil {
		t.Fatal("expected unsafe template ID rejection")
	}
}

func TestW2ExtractZipSecurityHardening(t *testing.T) {
	orig := StorageDir
	t.Cleanup(func() { StorageDir = orig })
	StorageDir = t.TempDir()

	templateID := "tpl-sec"
	if err := os.MkdirAll(filepath.Join(StorageDir, templateID), 0o755); err != nil {
		t.Fatal(err)
	}
	tmp := t.TempDir()

	t.Run("rejects symlink entries inside ZIP", func(t *testing.T) {
		zipPath := filepath.Join(tmp, "symlink.zip")
		f, err := os.Create(zipPath)
		if err != nil {
			t.Fatal(err)
		}
		zw := zip.NewWriter(f)
		hdr := &zip.FileHeader{Name: "link.txt", Method: zip.Store}
		hdr.SetMode(os.ModeSymlink | 0o777)
		w, err := zw.CreateHeader(hdr)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = w.Write([]byte("/etc/passwd"))
		_ = zw.Close()
		_ = f.Close()

		err = ExtractZipToTemplate(templateID, zipPath, "")
		ze, ok := err.(*ZipSecurityError)
		if !ok || ze.Code != "INVALID_PATH" {
			t.Fatalf("expected INVALID_PATH for symlink entry, got %T %v", err, err)
		}
	})

	t.Run("rejects special device entries inside ZIP", func(t *testing.T) {
		zipPath := filepath.Join(tmp, "fifo.zip")
		f, err := os.Create(zipPath)
		if err != nil {
			t.Fatal(err)
		}
		zw := zip.NewWriter(f)
		hdr := &zip.FileHeader{Name: "pipe", Method: zip.Store}
		hdr.SetMode(os.ModeNamedPipe | 0o600)
		_, err = zw.CreateHeader(hdr)
		if err != nil {
			t.Fatal(err)
		}
		_ = zw.Close()
		_ = f.Close()

		err = ExtractZipToTemplate(templateID, zipPath, "")
		ze, ok := err.(*ZipSecurityError)
		if !ok || ze.Code != "INVALID_PATH" {
			t.Fatalf("expected INVALID_PATH for FIFO entry, got %T %v", err, err)
		}
	})

	t.Run("rejects backslash traversal, colon drive paths, and excessive depth", func(t *testing.T) {
		for _, badName := range []string{
			`..\escape.txt`,
			`C:/windows/win.ini`,
			`a/b/c/d/e/f/g/h/i/j/k/deep.txt`,
			`con`,
		} {
			zipPath := createZipFile(t, tmp, "bad.zip", map[string]string{badName: "x"})
			err := ExtractZipToTemplate(templateID, zipPath, "")
			ze, ok := err.(*ZipSecurityError)
			if !ok || ze.Code != "INVALID_PATH" {
				t.Errorf("entry %q: expected INVALID_PATH, got %T %v", badName, err, err)
			}
		}
	})

	t.Run("defeats spoofed central-directory UncompressedSize64=1 zip bomb using actual written bytes", func(t *testing.T) {
		// Create a real high-ratio deflate ZIP, then forge the central directory
		// uncompressed size to 1 byte so header-only checks are bypassed and
		// actual io.Copy accounting catches the zip bomb.
		var buf bytes.Buffer
		zw := zip.NewWriter(&buf)
		w, err := zw.Create("spoofed.txt")
		if err != nil {
			t.Fatal(err)
		}
		payload := bytes.Repeat([]byte("Z"), 2*1024*1024)
		if _, err := w.Write(payload); err != nil {
			t.Fatal(err)
		}
		if err := zw.Close(); err != nil {
			t.Fatal(err)
		}
		raw := append([]byte(nil), buf.Bytes()...)

		// Patch central directory header (PK\x01\x02) uncompressed size (offset +24, 4 bytes) to 1.
		cdh := bytes.Index(raw, []byte{0x50, 0x4b, 0x01, 0x02})
		if cdh < 0 || cdh+28 > len(raw) {
			t.Fatal("failed to locate central directory header")
		}
		binary.LittleEndian.PutUint32(raw[cdh+24:cdh+28], 1)

		zipPath := filepath.Join(tmp, "spoofed-bomb.zip")
		if err := os.WriteFile(zipPath, raw, 0o600); err != nil {
			t.Fatal(err)
		}

		err = ExtractZipToTemplate(templateID, zipPath, "spoofed-out")
		ze, ok := err.(*ZipSecurityError)
		if !ok || ze.Code != "ZIP_BOMB_DETECTED" {
			t.Fatalf("expected ZIP_BOMB_DETECTED for spoofed-header bomb, got %T %v", err, err)
		}
		if _, statErr := os.Stat(filepath.Join(StorageDir, templateID, "spoofed-out", "spoofed.txt")); !os.IsNotExist(statErr) {
			t.Fatal("partial extracted bomb file should have been removed")
		}
	})

	t.Run("writeZipFileBounded enforces io.LimitReader ratio and template size caps", func(t *testing.T) {
		zipPath := createZipFile(t, tmp, "bounded.zip", map[string]string{
			"big.txt": strings.Repeat("B", 4096),
		})
		zr, err := zip.OpenReader(zipPath)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = zr.Close() }()

		destDir := filepath.Join(tmp, "bounded-out")
		if err := os.MkdirAll(destDir, 0o755); err != nil {
			t.Fatal(err)
		}
		destRoot, err := os.OpenRoot(destDir)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = destRoot.Close() }()

		// Ratio cap (zipSize=10 -> maxRatioBytes=1000 < 4096)
		err = writeZipFileBounded(zr.File[0], "big.txt", &zipExtractState{
			destRoot: destRoot,
			destDir:  destDir,
			zipSize:  10,
		})
		if ze, ok := err.(*ZipSecurityError); !ok || ze.Code != "ZIP_BOMB_DETECTED" {
			t.Fatalf("expected ZIP_BOMB_DETECTED from io.LimitReader ratio cap, got %T %v", err, err)
		}
		if _, statErr := os.Stat(filepath.Join(destDir, "big.txt")); !os.IsNotExist(statErr) {
			t.Fatal("partial ratio-capped file should have been removed")
		}

		// Remaining template size cap (writtenTotal near MaxTemplateSize)
		err = writeZipFileBounded(zr.File[0], "big.txt", &zipExtractState{
			destRoot:     destRoot,
			destDir:      destDir,
			writtenTotal: int64(MaxTemplateSize) - 100,
		})
		if ze, ok := err.(*ZipSecurityError); !ok || ze.Code != "SIZE_LIMIT" {
			t.Fatalf("expected SIZE_LIMIT from io.LimitReader template cap, got %T %v", err, err)
		}

		// Negative remaining budget fails immediately for both ratio and template caps.
		err = writeZipFileBounded(zr.File[0], "big.txt", &zipExtractState{
			destRoot:     destRoot,
			destDir:      destDir,
			zipSize:      10,
			writtenTotal: 2000,
		})
		if ze, ok := err.(*ZipSecurityError); !ok || ze.Code != "ZIP_BOMB_DETECTED" {
			t.Fatalf("expected ZIP_BOMB_DETECTED when ratio budget exhausted, got %T %v", err, err)
		}
		err = writeZipFileBounded(zr.File[0], "big.txt", &zipExtractState{
			destRoot:     destRoot,
			destDir:      destDir,
			writtenTotal: int64(MaxTemplateSize) + 1,
		})
		if ze, ok := err.(*ZipSecurityError); !ok || ze.Code != "SIZE_LIMIT" {
			t.Fatalf("expected SIZE_LIMIT when template budget exhausted, got %T %v", err, err)
		}
	})

	t.Run("extracts nested dirs with dot entry and rejects bad compressTemplatePaths inputs", func(t *testing.T) {
		nestedZip := createZipFile(t, tmp, "nested.zip", map[string]string{
			"./":                     "",
			"a/b/c/":                 "",
			"a/b/c/settings.yml":     "ok: true\n",
			"a/b/c/extra.properties": "k=v\n",
		})
		if err := ExtractZipToTemplate(templateID, nestedZip, "nested-out"); err != nil {
			t.Fatalf("ExtractZipToTemplate nested failed: %v", err)
		}
		if _, _, err := compressTemplatePathsForTest(filepath.Join(StorageDir, templateID), "../bad", []string{"a"}); err == nil {
			t.Fatal("expected invalid templateID error")
		}
		if _, _, err := compressTemplatePathsForTest(filepath.Join(StorageDir, "nonexistent-dir"), templateID, []string{"a"}); err == nil {
			t.Fatal("expected missing root dir error")
		}
	})

	t.Run("compressTemplatePaths rejects symlinks", func(t *testing.T) {
		if runtime.GOOS == "windows" {
			t.Skip("symlink creation requires elevated privileges on Windows")
		}
		root := filepath.Join(StorageDir, templateID)
		targetFile := filepath.Join(tmp, "outside.txt")
		if err := os.WriteFile(targetFile, []byte("secret"), 0o600); err != nil {
			t.Fatal(err)
		}
		linkPath := filepath.Join(root, "escape-link.txt")
		if err := os.Symlink(targetFile, linkPath); err != nil {
			t.Fatal(err)
		}
		if _, _, err := compressTemplatePathsForTest(root, templateID, []string{"escape-link.txt"}); err == nil || !strings.Contains(err.Error(), "symlinks") {
			t.Fatalf("expected symlink rejection in compressTemplatePathsToFile, got %v", err)
		}
	})

	t.Run("rejects disallowed extensions and hidden internal template entries inside ZIP", func(t *testing.T) {
		for _, badFile := range []string{
			"index.html",
			"page.htm",
			"vector.svg",
			"payload.exe",
			"native.dll",
			"libevil.so",
		} {
			zipPath := createZipFile(t, tmp, "bad-ext.zip", map[string]string{badFile: "bad"})
			err := ExtractZipToTemplate(templateID, zipPath, "ext-check")
			ze, ok := err.(*ZipSecurityError)
			if !ok || ze.Code != "INVALID_FILE" {
				t.Errorf("entry %q: expected INVALID_FILE, got %T %v", badFile, err, err)
			}
		}

		for _, hiddenFile := range []string{
			".manifest.json",
			".archives/fake.txt",
			".upload-tmp/x.txt",
			".extract-staging-123/x.txt",
		} {
			zipPath := createZipFile(t, tmp, "hidden.zip", map[string]string{hiddenFile: "bad"})
			err := ExtractZipToTemplate(templateID, zipPath, "hidden-check")
			ze, ok := err.(*ZipSecurityError)
			if !ok || ze.Code != "INVALID_PATH" {
				t.Errorf("hidden entry %q: expected INVALID_PATH, got %T %v", hiddenFile, err, err)
			}
		}
	})
}
