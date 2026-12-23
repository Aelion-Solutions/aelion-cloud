package file

import (
	"encoding/base64"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/config"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/fsperm"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/log"
)

func init() {
	log.InitTest()
}

func setupFileTestConfig(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	config.C.Paths.Servers = dir
	return dir
}

func createServer(t *testing.T, root, serverID string) string {
	t.Helper()
	serverDir := filepath.Join(root, serverID)
	if err := fsperm.MkdirAll(serverDir); err != nil {
		t.Fatal(err)
	}
	return serverDir
}

// --- validatePath tests ---

func TestValidatePath_AllowsValidPaths(t *testing.T) {
	base := t.TempDir()
	nested := filepath.Join(base, "sub", "dir")
	if err := fsperm.MkdirAll(nested); err != nil {
		t.Fatal(err)
	}

	validPaths := []string{
		filepath.Join(base, "file.txt"),
		filepath.Join(base, "sub", "nested.txt"),
		base,
	}
	for _, p := range validPaths {
		if _, err := validatePath(base, p); err != nil {
			t.Errorf("validatePath(%q, %q) unexpected error: %v", base, p, err)
		}
	}
}

func TestValidatePath_BlocksTraversal(t *testing.T) {
	base := t.TempDir()
	attackPaths := []string{
		filepath.Join(base, "..", "escape"),
		filepath.Join(base, "sub", "..", "..", "escape"),
	}
	for _, p := range attackPaths {
		if _, err := validatePath(base, p); err == nil {
			t.Errorf("validatePath(%q, %q) should have failed", base, p)
		}
	}
}

func TestValidatePath_BlocksSymlinkEscape(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlink tests require elevated privileges on Windows")
	}
	base := t.TempDir()
	outside := t.TempDir()
	if err := fsperm.WriteFile(filepath.Join(outside, "secret.txt"), []byte("secret")); err != nil {
		t.Fatal(err)
	}

	symlink := filepath.Join(base, "escape")
	if err := os.Symlink(outside, symlink); err != nil {
		t.Skipf("cannot create symlink: %v", err)
	}

	target := filepath.Join(symlink, "secret.txt")
	_, err := validatePath(base, target)
	if err == nil {
		t.Error("validatePath() should block symlink escape")
	}
}

func TestValidatePath_AllowsSymlinkWithinBase(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlink tests require elevated privileges on Windows")
	}
	base := t.TempDir()
	subDir := filepath.Join(base, "real")
	if err := fsperm.MkdirAll(subDir); err != nil {
		t.Fatal(err)
	}
	if err := fsperm.WriteFile(filepath.Join(subDir, "data.txt"), []byte("ok")); err != nil {
		t.Fatal(err)
	}

	symlink := filepath.Join(base, "link")
	if err := os.Symlink(subDir, symlink); err != nil {
		t.Skipf("cannot create symlink: %v", err)
	}

	target := filepath.Join(symlink, "data.txt")
	_, err := validatePath(base, target)
	if err != nil {
		t.Errorf("validatePath() should allow symlink within base: %v", err)
	}
}

// --- pathWithin tests ---

func TestPathWithin(t *testing.T) {
	tests := []struct {
		base, target string
		want         bool
	}{
		{"/a/b", "/a/b/c", true},
		{"/a/b", "/a/b", true},
		{"/a/b", "/a/c", false},
		{"/a/b", "/a", false},
		{"/a/b", "/a/b/../c", false},
	}
	for _, tt := range tests {
		t.Run(tt.target, func(t *testing.T) {
			if got := pathWithin(tt.base, tt.target); got != tt.want {
				t.Errorf("pathWithin(%q, %q) = %v, want %v", tt.base, tt.target, got, tt.want)
			}
		})
	}
}

// --- ListDirectory tests ---

func TestListDirectory_ReturnsEntriesSorted(t *testing.T) {
	root := setupFileTestConfig(t)
	srv := createServer(t, root, "srv-1")
	if err := fsperm.WriteFile(filepath.Join(srv, "b.txt"), []byte("b")); err != nil {
		t.Fatal(err)
	}
	if err := fsperm.WriteFile(filepath.Join(srv, "a.txt"), []byte("a")); err != nil {
		t.Fatal(err)
	}
	if err := fsperm.MkdirAll(filepath.Join(srv, "plugins")); err != nil {
		t.Fatal(err)
	}

	mgr := &Manager{}
	entries, err := mgr.ListDirectory("srv-1", "")
	if err != nil {
		t.Fatalf("ListDirectory() error: %v", err)
	}
	if len(entries) != 3 {
		t.Fatalf("entries count = %d, want 3", len(entries))
	}
	// Directories should come first.
	if entries[0].Type != "directory" {
		t.Errorf("first entry should be directory, got %q", entries[0].Type)
	}
	if entries[0].Name != "plugins" {
		t.Errorf("first entry name = %q, want %q", entries[0].Name, "plugins")
	}
}

func TestListDirectory_BlocksTraversal(t *testing.T) {
	root := setupFileTestConfig(t)
	createServer(t, root, "srv-1")

	mgr := &Manager{}
	_, err := mgr.ListDirectory("srv-1", "../..")
	if err == nil {
		t.Fatal("ListDirectory() should reject path traversal")
	}
}

// --- ReadFile tests ---

func TestReadFile_TextFile(t *testing.T) {
	root := setupFileTestConfig(t)
	srv := createServer(t, root, "srv-1")
	if err := fsperm.WriteFile(filepath.Join(srv, "server.properties"), []byte("motd=hello")); err != nil {
		t.Fatal(err)
	}

	mgr := &Manager{}
	content, err := mgr.ReadFile("srv-1", "server.properties")
	if err != nil {
		t.Fatalf("ReadFile() error: %v", err)
	}
	if content.Encoding != "utf-8" {
		t.Errorf("encoding = %q, want %q", content.Encoding, "utf-8")
	}
	if content.Content != "motd=hello" {
		t.Errorf("content = %q, want %q", content.Content, "motd=hello")
	}
}

func TestReadFile_BinaryFile(t *testing.T) {
	root := setupFileTestConfig(t)
	srv := createServer(t, root, "srv-1")
	binaryData := []byte{0x50, 0x4b, 0x03, 0x04, 0xFF, 0x00}
	if err := fsperm.WriteFile(filepath.Join(srv, "plugin.jar"), binaryData); err != nil {
		t.Fatal(err)
	}

	mgr := &Manager{}
	content, err := mgr.ReadFile("srv-1", "plugin.jar")
	if err != nil {
		t.Fatalf("ReadFile() error: %v", err)
	}
	if content.Encoding != "base64" {
		t.Errorf("encoding = %q, want %q", content.Encoding, "base64")
	}
	decoded, _ := base64.StdEncoding.DecodeString(content.Content)
	if string(decoded) != string(binaryData) {
		t.Error("decoded base64 content doesn't match original")
	}
}

func TestReadFile_AeExtensionIsText(t *testing.T) {
	root := setupFileTestConfig(t)
	srv := createServer(t, root, "srv-1")
	if err := fsperm.WriteFile(filepath.Join(srv, "config.ae"), []byte(`{"key":"value"}`)); err != nil {
		t.Fatal(err)
	}

	mgr := &Manager{}
	content, err := mgr.ReadFile("srv-1", "config.ae")
	if err != nil {
		t.Fatalf("ReadFile() error: %v", err)
	}
	if content.Encoding != "utf-8" {
		t.Errorf(".ae file encoding = %q, want %q", content.Encoding, "utf-8")
	}
}

func TestReadFile_RejectsLargeFiles(t *testing.T) {
	root := setupFileTestConfig(t)
	srv := createServer(t, root, "srv-1")
	// Create a file slightly over 5MB.
	bigData := make([]byte, maxReadSize+1)
	if err := fsperm.WriteFile(filepath.Join(srv, "huge.bin"), bigData); err != nil {
		t.Fatal(err)
	}

	mgr := &Manager{}
	_, err := mgr.ReadFile("srv-1", "huge.bin")
	if err == nil {
		t.Fatal("ReadFile() should reject files > 5MB")
	}
}

func TestReadFile_BlocksTraversal(t *testing.T) {
	root := setupFileTestConfig(t)
	createServer(t, root, "srv-1")

	mgr := &Manager{}
	_, err := mgr.ReadFile("srv-1", "../../etc/passwd")
	if err == nil {
		t.Fatal("ReadFile() should reject path traversal")
	}
}

// --- WriteFile tests ---

func TestWriteFile_WritesUTF8(t *testing.T) {
	root := setupFileTestConfig(t)
	createServer(t, root, "srv-1")

	mgr := &Manager{}
	err := mgr.WriteFile("srv-1", "new-config.yml", "hello: world", "utf-8")
	if err != nil {
		t.Fatalf("WriteFile() error: %v", err)
	}
	data, _ := os.ReadFile(filepath.Join(root, "srv-1", "new-config.yml"))
	if string(data) != "hello: world" {
		t.Errorf("file content = %q", data)
	}
}

func TestWriteFile_WritesBase64(t *testing.T) {
	root := setupFileTestConfig(t)
	createServer(t, root, "srv-1")

	original := []byte{0xDE, 0xAD, 0xBE, 0xEF}
	encoded := base64.StdEncoding.EncodeToString(original)

	mgr := &Manager{}
	err := mgr.WriteFile("srv-1", "data.bin", encoded, "base64")
	if err != nil {
		t.Fatalf("WriteFile() error: %v", err)
	}
	data, _ := os.ReadFile(filepath.Join(root, "srv-1", "data.bin"))
	if string(data) != string(original) {
		t.Error("decoded file content doesn't match")
	}
}

func TestWriteFile_CreatesParentDirs(t *testing.T) {
	root := setupFileTestConfig(t)
	createServer(t, root, "srv-1")

	mgr := &Manager{}
	err := mgr.WriteFile("srv-1", "deep/nested/config.yml", "data", "utf-8")
	if err != nil {
		t.Fatalf("WriteFile() error: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "srv-1", "deep", "nested", "config.yml")); err != nil {
		t.Error("nested file not created")
	}
}

func TestWriteFile_BlocksTraversal(t *testing.T) {
	root := setupFileTestConfig(t)
	createServer(t, root, "srv-1")

	mgr := &Manager{}
	err := mgr.WriteFile("srv-1", "../../evil.txt", "pwned", "utf-8")
	if err == nil {
		t.Fatal("WriteFile() should reject path traversal")
	}
}

// --- DeleteFile tests ---

func TestDeleteFile_RemovesFile(t *testing.T) {
	root := setupFileTestConfig(t)
	srv := createServer(t, root, "srv-1")
	if err := fsperm.WriteFile(filepath.Join(srv, "delete-me.txt"), []byte("x")); err != nil {
		t.Fatal(err)
	}

	mgr := &Manager{}
	if err := mgr.DeleteFile("srv-1", "delete-me.txt"); err != nil {
		t.Fatalf("DeleteFile() error: %v", err)
	}
	if _, err := os.Stat(filepath.Join(srv, "delete-me.txt")); !os.IsNotExist(err) {
		t.Error("file not deleted")
	}
}

func TestDeleteFile_RemovesDirectoryRecursively(t *testing.T) {
	root := setupFileTestConfig(t)
	srv := createServer(t, root, "srv-1")
	if err := fsperm.MkdirAll(filepath.Join(srv, "plugins", "sub")); err != nil {
		t.Fatal(err)
	}
	if err := fsperm.WriteFile(filepath.Join(srv, "plugins", "sub", "file.txt"), []byte("x")); err != nil {
		t.Fatal(err)
	}

	mgr := &Manager{}
	if err := mgr.DeleteFile("srv-1", "plugins"); err != nil {
		t.Fatalf("DeleteFile() error: %v", err)
	}
	if _, err := os.Stat(filepath.Join(srv, "plugins")); !os.IsNotExist(err) {
		t.Error("directory not deleted")
	}
}

func TestDeleteFile_BlocksTraversal(t *testing.T) {
	root := setupFileTestConfig(t)
	createServer(t, root, "srv-1")

	mgr := &Manager{}
	err := mgr.DeleteFile("srv-1", "../../important")
	if err == nil {
		t.Fatal("DeleteFile() should reject path traversal")
	}
}

// --- CreateDirectory tests ---

func TestCreateDirectory_CreatesNested(t *testing.T) {
	root := setupFileTestConfig(t)
	createServer(t, root, "srv-1")

	mgr := &Manager{}
	if err := mgr.CreateDirectory("srv-1", "deep/nested/dir"); err != nil {
		t.Fatalf("CreateDirectory() error: %v", err)
	}
	info, err := os.Stat(filepath.Join(root, "srv-1", "deep", "nested", "dir"))
	if err != nil {
		t.Fatal("directory not created")
	}
	if !info.IsDir() {
		t.Error("created path is not a directory")
	}
}

func TestCreateDirectory_BlocksTraversal(t *testing.T) {
	root := setupFileTestConfig(t)
	createServer(t, root, "srv-1")

	mgr := &Manager{}
	err := mgr.CreateDirectory("srv-1", "../../escape")
	if err == nil {
		t.Fatal("CreateDirectory() should reject path traversal")
	}
}

// --- MoveFile tests ---

func TestMoveFile_RenamesWithinServer(t *testing.T) {
	root := setupFileTestConfig(t)
	srv := createServer(t, root, "srv-1")
	if err := fsperm.WriteFile(filepath.Join(srv, "old.txt"), []byte("content")); err != nil {
		t.Fatal(err)
	}

	mgr := &Manager{}
	if err := mgr.MoveFile("srv-1", "old.txt", "new.txt"); err != nil {
		t.Fatalf("MoveFile() error: %v", err)
	}
	if _, err := os.Stat(filepath.Join(srv, "old.txt")); !os.IsNotExist(err) {
		t.Error("old file still exists")
	}
	data, err := os.ReadFile(filepath.Join(srv, "new.txt"))
	if err != nil || string(data) != "content" {
		t.Error("moved file content incorrect")
	}
}

func TestMoveFile_BlocksTraversalOnSource(t *testing.T) {
	root := setupFileTestConfig(t)
	createServer(t, root, "srv-1")

	mgr := &Manager{}
	err := mgr.MoveFile("srv-1", "../../etc/passwd", "stolen.txt")
	if err == nil {
		t.Fatal("MoveFile() should reject traversal on source")
	}
}

func TestMoveFile_BlocksTraversalOnDest(t *testing.T) {
	root := setupFileTestConfig(t)
	srv := createServer(t, root, "srv-1")
	if err := fsperm.WriteFile(filepath.Join(srv, "legit.txt"), []byte("x")); err != nil {
		t.Fatal(err)
	}

	mgr := &Manager{}
	err := mgr.MoveFile("srv-1", "legit.txt", "../../escaped.txt")
	if err == nil {
		t.Fatal("MoveFile() should reject traversal on dest")
	}
}

// --- CopyFile tests ---

func TestCopyFile_DuplicatesContent(t *testing.T) {
	root := setupFileTestConfig(t)
	srv := createServer(t, root, "srv-1")
	if err := fsperm.WriteFile(filepath.Join(srv, "original.txt"), []byte("data")); err != nil {
		t.Fatal(err)
	}

	mgr := &Manager{}
	if err := mgr.CopyFile("srv-1", "original.txt", "copy.txt"); err != nil {
		t.Fatalf("CopyFile() error: %v", err)
	}
	data, _ := os.ReadFile(filepath.Join(srv, "copy.txt"))
	if string(data) != "data" {
		t.Error("copied content incorrect")
	}
	// Original should still exist.
	if _, err := os.Stat(filepath.Join(srv, "original.txt")); err != nil {
		t.Error("original file should still exist")
	}
}

// --- isTextFile tests ---

func TestIsTextFile(t *testing.T) {
	textFiles := []string{
		"config.yml", "server.properties", "eula.txt", "data.ae",
		"config.json", "script.sh", "run.bat", "notes.md",
		"plugin.toml", "config.cfg", "settings.ini",
	}
	binaryFiles := []string{
		"plugin.jar", "data.dat", "world.mca", "image.png",
		"archive.tar.gz", "lib.so", "app.exe",
	}

	for _, f := range textFiles {
		if !isTextFile(f) {
			t.Errorf("isTextFile(%q) = false, want true", f)
		}
	}
	for _, f := range binaryFiles {
		if isTextFile(f) {
			t.Errorf("isTextFile(%q) = true, want false", f)
		}
	}
}

func TestIsTextFile_CaseInsensitive(t *testing.T) {
	if !isTextFile("CONFIG.YML") {
		t.Error("isTextFile should be case-insensitive")
	}
	if !isTextFile("Server.Properties") {
		t.Error("isTextFile should be case-insensitive")
	}
}

// --- Edge cases ---

func TestReadFile_NonexistentFile(t *testing.T) {
	root := setupFileTestConfig(t)
	createServer(t, root, "srv-1")

	mgr := &Manager{}
	_, err := mgr.ReadFile("srv-1", "nonexistent.txt")
	if err == nil {
		t.Fatal("ReadFile() should error for nonexistent file")
	}
}

func TestListDirectory_NonexistentPath(t *testing.T) {
	root := setupFileTestConfig(t)
	createServer(t, root, "srv-1")

	mgr := &Manager{}
	_, err := mgr.ListDirectory("srv-1", "nonexistent")
	if err == nil {
		t.Fatal("ListDirectory() should error for nonexistent path")
	}
}

func TestListDirectory_EmptyDirectory(t *testing.T) {
	root := setupFileTestConfig(t)
	createServer(t, root, "srv-1")

	mgr := &Manager{}
	entries, err := mgr.ListDirectory("srv-1", "")
	if err != nil {
		t.Fatalf("ListDirectory() error: %v", err)
	}
	if len(entries) != 0 {
		t.Errorf("entries count = %d, want 0", len(entries))
	}
}

func TestListDirectory_UsesForwardSlashInPath(t *testing.T) {
	root := setupFileTestConfig(t)
	srv := createServer(t, root, "srv-1")
	if err := fsperm.MkdirAll(filepath.Join(srv, "sub")); err != nil {
		t.Fatal(err)
	}
	if err := fsperm.WriteFile(filepath.Join(srv, "sub", "file.txt"), []byte("x")); err != nil {
		t.Fatal(err)
	}

	mgr := &Manager{}
	entries, err := mgr.ListDirectory("srv-1", "sub")
	if err != nil {
		t.Fatalf("ListDirectory() error: %v", err)
	}
	if len(entries) != 1 {
		t.Fatalf("entries count = %d, want 1", len(entries))
	}
	if strings.Contains(entries[0].Path, "\\") {
		t.Errorf("entry path contains backslash: %q", entries[0].Path)
	}
}
