package templates

import (
	"archive/zip"
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"testing"
)

func TestCompressPathsStream_UsesTempFileAndCleansUpOnClose(t *testing.T) {
	origStorage := StorageDir
	StorageDir = t.TempDir()
	t.Cleanup(func() { StorageDir = origStorage })

	tplID := "tpl-stream-zip"
	tplDir := filepath.Join(StorageDir, tplID)
	if err := os.MkdirAll(filepath.Join(tplDir, "plugins"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tplDir, "server.properties"), []byte("motd=hello\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tplDir, "plugins", "config.yml"), []byte("enabled: true\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	svc := &Service{}
	name, rc, size, svcErr := svc.CompressPathsStream(context.Background(), tplID, []string{"server.properties", "plugins"})
	if svcErr != nil {
		t.Fatalf("CompressPathsStream failed: %+v", svcErr)
	}
	if name != "files.zip" || size <= 0 {
		t.Fatalf("unexpected name=%q size=%d", name, size)
	}

	tz, ok := rc.(*tempZipFile)
	if !ok {
		t.Fatalf("expected *tempZipFile, got %T", rc)
	}
	tmpPath := tz.path
	if _, err := os.Stat(tmpPath); err != nil {
		t.Fatalf("expected temp zip file to exist before Close: %v", err)
	}

	raw, err := io.ReadAll(rc)
	if err != nil {
		t.Fatalf("read zip stream: %v", err)
	}
	if int64(len(raw)) != size {
		t.Fatalf("read len=%d want size=%d", len(raw), size)
	}
	if err := rc.Close(); err != nil {
		t.Fatalf("Close temp zip: %v", err)
	}
	if _, err := os.Stat(tmpPath); !os.IsNotExist(err) {
		t.Fatalf("expected temp zip file removed on Close, stat err=%v", err)
	}

	zr, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		t.Fatalf("parse streamed zip: %v", err)
	}
	if len(zr.File) != 2 {
		t.Fatalf("expected 2 files in zip, got %d", len(zr.File))
	}
}
