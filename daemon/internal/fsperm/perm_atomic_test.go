package fsperm

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestWriteFileAtomicAndPrivateNoTmpLeftovers(t *testing.T) {
	dir := t.TempDir()
	credsPath := filepath.Join(dir, "daemon-credentials.ae")

	if err := WriteFilePrivate(credsPath, []byte(`{"v":1}`)); err != nil {
		t.Fatalf("WriteFilePrivate initial: %v", err)
	}
	if err := WriteFilePrivate(credsPath, []byte(`{"v":2,"key":"rotated"}`)); err != nil {
		t.Fatalf("WriteFilePrivate overwrite: %v", err)
	}

	got, err := os.ReadFile(credsPath)
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	if string(got) != `{"v":2,"key":"rotated"}` {
		t.Fatalf("got %q, want updated content", string(got))
	}

	normalPath := filepath.Join(dir, "remote-config.ae")
	if err := WriteFile(normalPath, []byte("cfg-v1")); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	if err := WriteFile(normalPath, []byte("cfg-v2")); err != nil {
		t.Fatalf("WriteFile overwrite: %v", err)
	}
	gotNormal, err := os.ReadFile(normalPath)
	if err != nil || string(gotNormal) != "cfg-v2" {
		t.Fatalf("WriteFile read = %q, err = %v", string(gotNormal), err)
	}

	// Ensure no leftover .tmp-* files remain in the directory.
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if strings.Contains(entry.Name(), ".tmp-") {
			t.Fatalf("leftover temp file found after atomic write: %s", entry.Name())
		}
	}

	// Missing parent directory fails cleanly without panic.
	if err := WriteFilePrivate(filepath.Join(dir, "nonexistent", "creds.ae"), []byte("x")); err == nil {
		t.Fatal("expected error when parent directory does not exist")
	}

	// CopyFile copies cleanly and preserves contents.
	copied := filepath.Join(dir, "sub", "copied.ae")
	if err := CopyFile(normalPath, copied); err != nil {
		t.Fatalf("CopyFile: %v", err)
	}
	gotCopied, err := os.ReadFile(copied)
	if err != nil || string(gotCopied) != "cfg-v2" {
		t.Fatalf("CopyFile content = %q, err = %v", string(gotCopied), err)
	}
}
