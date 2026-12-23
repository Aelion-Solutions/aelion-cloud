package fsperm_test

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/fsperm"
)

func TestConstants(t *testing.T) {
	if fsperm.Dir != 0o750 {
		t.Fatalf("Dir = %o, want 0750", fsperm.Dir)
	}
	if fsperm.File != 0o640 {
		t.Fatalf("File = %o, want 0640", fsperm.File)
	}
	if fsperm.Socket != 0o600 {
		t.Fatalf("Socket = %o, want 0600", fsperm.Socket)
	}
	if fsperm.PrivateDir != 0o700 {
		t.Fatalf("PrivateDir = %o, want 0700", fsperm.PrivateDir)
	}
	if fsperm.PrivateFile != 0o600 {
		t.Fatalf("PrivateFile = %o, want 0600", fsperm.PrivateFile)
	}
	if fsperm.Dir&0o111 == 0 {
		t.Fatal("Dir should include execute bits for traversal")
	}
	if fsperm.PrivateDir&0o100 == 0 {
		t.Fatal("PrivateDir should include owner execute for traversal")
	}
}

func TestMkdirAllPortable(t *testing.T) {
	dir := t.TempDir()
	sub := filepath.Join(dir, "nested", "deep")
	if err := fsperm.MkdirAll(sub); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(sub)
	if err != nil {
		t.Fatal(err)
	}
	if !info.IsDir() {
		t.Fatalf("%q is not a directory", sub)
	}
	fsperm.ChmodDir(sub)
}

func TestWriteFilePortable(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "data.txt")
	want := []byte("portable")
	if err := fsperm.WriteFile(file, want); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(file)
	if err != nil {
		t.Fatal(err)
	}
	if info.Size() != int64(len(want)) {
		t.Fatalf("size = %d, want %d", info.Size(), len(want))
	}
	fsperm.ChmodFile(file)
}

func TestCreateFilePortable(t *testing.T) {
	dir := t.TempDir()
	created := filepath.Join(dir, "created.bin")
	out, err := fsperm.CreateFile(created)
	if err != nil {
		t.Fatal(err)
	}
	n, err := out.WriteString("x")
	_ = out.Close()
	if err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("wrote %d bytes, want 1", n)
	}
	info, err := os.Stat(created)
	if err != nil {
		t.Fatal(err)
	}
	if info.Size() != 1 {
		t.Fatalf("size = %d, want 1", info.Size())
	}
}

func TestOpenAppendFilePortable(t *testing.T) {
	dir := t.TempDir()
	appendPath := filepath.Join(dir, "append.log")
	af, err := fsperm.OpenAppendFile(appendPath)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := af.WriteString("a\n"); err != nil {
		_ = af.Close()
		t.Fatal(err)
	}
	_ = af.Close()

	af, err = fsperm.OpenAppendFile(appendPath)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := af.WriteString("b\n"); err != nil {
		_ = af.Close()
		t.Fatal(err)
	}
	_ = af.Close()

	info, err := os.Stat(appendPath)
	if err != nil {
		t.Fatal(err)
	}
	if info.Size() != 4 {
		t.Fatalf("append size = %d, want 4", info.Size())
	}
}

func TestMkdirAllPermissions(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("unix permission bits are not enforced on windows")
	}

	dir := t.TempDir()
	sub := filepath.Join(dir, "nested")
	if err := fsperm.MkdirAll(sub); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(sub)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != fsperm.Dir {
		t.Fatalf("dir mode = %o, want %o", info.Mode().Perm(), fsperm.Dir)
	}
}

func TestWriteAndCreateFilePermissions(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("unix permission bits are not enforced on windows")
	}

	dir := t.TempDir()
	sub := filepath.Join(dir, "nested")
	if err := fsperm.MkdirAll(sub); err != nil {
		t.Fatal(err)
	}

	file := filepath.Join(sub, "data.txt")
	if err := fsperm.WriteFile(file, []byte("ok")); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(file)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != fsperm.File {
		t.Fatalf("file mode = %o, want %o", info.Mode().Perm(), fsperm.File)
	}

	created := filepath.Join(sub, "created.bin")
	out, err := fsperm.CreateFile(created)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = out.Close() }()
	info, err = os.Stat(created)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != fsperm.File {
		t.Fatalf("created file mode = %o, want %o", info.Mode().Perm(), fsperm.File)
	}
}

func TestOpenAppendFilePermissions(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("unix permission bits are not enforced on windows")
	}

	dir := t.TempDir()
	appendPath := filepath.Join(dir, "append.log")
	appendFile, err := fsperm.OpenAppendFile(appendPath)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := appendFile.WriteString("line1\n"); err != nil {
		_ = appendFile.Close()
		t.Fatal(err)
	}
	_ = appendFile.Close()

	info, err := os.Stat(appendPath)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != fsperm.File {
		t.Fatalf("append file mode = %o, want %o", info.Mode().Perm(), fsperm.File)
	}
	if info.Size() != 6 {
		t.Fatalf("append size = %d, want 6", info.Size())
	}
}

func TestPrivatePermissions(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("unix permission bits are not enforced on windows")
	}

	dir := t.TempDir()
	sub := filepath.Join(dir, "private")
	if err := fsperm.MkdirPrivate(sub); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(sub)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != fsperm.PrivateDir {
		t.Fatalf("private dir mode = %o, want %o", info.Mode().Perm(), fsperm.PrivateDir)
	}

	file := filepath.Join(sub, "secret.ae")
	if err := fsperm.WriteFilePrivate(file, []byte("secret")); err != nil {
		t.Fatal(err)
	}
	info, err = os.Stat(file)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != fsperm.PrivateFile {
		t.Fatalf("private file mode = %o, want %o", info.Mode().Perm(), fsperm.PrivateFile)
	}
}

func TestMkdirPrivateTightensExistingDir(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("unix permission bits are not enforced on windows")
	}

	root := t.TempDir()
	// MkdirAll leaves Dir (0750); MkdirPrivate must tighten to PrivateDir (0700).
	dir := filepath.Join(root, "existing")
	if err := fsperm.MkdirAll(dir); err != nil {
		t.Fatal(err)
	}
	before, err := os.Stat(dir)
	if err != nil {
		t.Fatal(err)
	}
	if before.Mode().Perm() == fsperm.PrivateDir {
		t.Fatal("precondition: existing dir should not already be PrivateDir")
	}
	if err := fsperm.MkdirPrivate(dir); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(dir)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != fsperm.PrivateDir {
		t.Fatalf("existing dir mode = %o, want %o", info.Mode().Perm(), fsperm.PrivateDir)
	}
}
