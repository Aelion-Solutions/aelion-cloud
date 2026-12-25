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

	t.Run("defeats spoofed UncompressedSize64=0 zip bomb using actual written bytes", func(t *testing.T) {
		// Create a real high-ratio deflate ZIP, then forge the uncompressed size
		// fields in both the local file header and central directory to 1 byte so
		// header-only checks are bypassed and actual io.Copy accounting must catch it.
		var buf bytes.Buffer
		zw := zip.NewWriter(&buf)
		w, err := zw.Create("spoofed.txt")
		if err != nil {
			t.Fatal(err)
		}
		payload := bytes.Repeat([]byte("Z"), 512*1024)
		if _, err := w.Write(payload); err != nil {
			t.Fatal(err)
		}
		if err := zw.Close(); err != nil {
			t.Fatal(err)
		}
		raw := buf.Bytes()

		// Patch local file header (PK\x03\x04) uncompressed size (offset +22, 4 bytes) to 1.
		if lfh := bytes.Index(raw, []byte{0x50, 0x4b, 0x03, 0x04}); lfh >= 0 {
			binary.LittleEndian.PutUint32(raw[lfh+22:lfh+26], 1)
		}
		// Patch central directory header (PK\x01\x02) uncompressed size (offset +24, 4 bytes) to 1.
		if cdh := bytes.Index(raw, []byte{0x50, 0x4b, 0x01, 0x02}); cdh >= 0 {
			binary.LittleEndian.PutUint32(raw[cdh+24:cdh+28], 1)
		}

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
		if _, _, err := compressTemplatePaths(root, templateID, []string{"escape-link.txt"}); err == nil || !strings.Contains(err.Error(), "symlinks") {
			t.Fatalf("expected symlink rejection in compressTemplatePaths, got %v", err)
		}
	})
}
