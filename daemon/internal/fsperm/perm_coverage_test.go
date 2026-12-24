package fsperm

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestPrivateHelpersAndAppend(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "private-dir")
	if err := MkdirPrivate(dir); err != nil {
		t.Fatalf("MkdirPrivate: %v", err)
	}
	filePath := filepath.Join(dir, "secret.ae")
	if err := WriteFilePrivate(filePath, []byte("secret")); err != nil {
		t.Fatalf("WriteFilePrivate: %v", err)
	}
	if runtime.GOOS != "windows" {
		if st, err := os.Stat(dir); err != nil || st.Mode().Perm() != PrivateDir {
			t.Fatalf("dir perm = %o err=%v", st.Mode().Perm(), err)
		}
		if st, err := os.Stat(filePath); err != nil || st.Mode().Perm() != PrivateFile {
			t.Fatalf("file perm = %o err=%v", st.Mode().Perm(), err)
		}
	}

	// Error paths when parent directory doesn't exist.
	missingFile := filepath.Join(dir, "nonexistent", "f.txt")
	if err := WriteFilePrivate(missingFile, []byte("x")); err == nil {
		t.Fatal("expected WriteFilePrivate error on missing parent")
	}
	if err := WriteFile(missingFile, []byte("x")); err == nil {
		t.Fatal("expected WriteFile error on missing parent")
	}
	if _, err := CreateFile(missingFile); err == nil {
		t.Fatal("expected CreateFile error on missing parent")
	}
	if _, err := OpenAppendFile(missingFile); err == nil {
		t.Fatal("expected OpenAppendFile error on missing parent")
	}
}
