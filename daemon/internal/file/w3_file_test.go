package file

import (
	"archive/zip"
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/config"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/fsperm"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/log"
)

func w3SetupFileManager(t *testing.T) (*Manager, string, string) {
	t.Helper()
	log.InitTest()
	orig := config.C.Paths.Servers
	t.Cleanup(func() { config.C.Paths.Servers = orig })
	root := t.TempDir()
	config.C.Paths.Servers = root
	srvID := "srv-w3"
	srvRoot := filepath.Join(root, srvID)
	if err := fsperm.MkdirAll(srvRoot); err != nil {
		t.Fatal(err)
	}
	return &Manager{}, srvID, srvRoot
}

func TestW3FileOperationsErrorAndEdgeBranches(t *testing.T) {
	m, srvID, srvRoot := w3SetupFileManager(t)

	// ResolvePath on existing and not-yet-created nested paths.
	if err := m.WriteFile(srvID, "sub/hello.txt", "world", "utf-8"); err != nil {
		t.Fatal(err)
	}
	if _, err := m.ResolvePath(srvID, "sub/hello.txt"); err != nil {
		t.Fatalf("ResolvePath existing: %v", err)
	}
	if _, err := m.ResolvePath(srvID, "newdir/deep/file.txt"); err != nil {
		t.Fatalf("ResolvePath missing nested: %v", err)
	}
	if _, err := m.ResolvePath(srvID, "../../outside.txt"); err == nil {
		t.Fatal("expected traversal rejection")
	}

	// ReadFile: binary base64 encoding, too large (> maxReadSize), missing, traversal.
	if err := m.WriteFile(srvID, "blob.bin", "AQID", "base64"); err != nil {
		t.Fatal(err)
	}
	binContent, err := m.ReadFile(srvID, "blob.bin")
	if err != nil || binContent.Encoding != "base64" || binContent.Content != "AQID" {
		t.Fatalf("ReadFile binary = %+v err=%v", binContent, err)
	}
	bigFile := filepath.Join(srvRoot, "huge.txt")
	if err := os.WriteFile(bigFile, make([]byte, maxReadSize+1), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := m.ReadFile(srvID, "huge.txt"); err == nil || !strings.Contains(err.Error(), "too large") {
		t.Fatalf("expected file too large error, got %v", err)
	}
	if _, err := m.ReadFile(srvID, "../escape"); err == nil {
		t.Fatal("expected ReadFile traversal error")
	}
	if _, err := m.ReadFile(srvID, "missing.txt"); err == nil {
		t.Fatal("expected ReadFile missing error")
	}

	// WriteFile: traversal, bad base64, blocked parent dir, target is existing directory.
	if err := m.WriteFile(srvID, "../escape.txt", "x", "utf-8"); err == nil {
		t.Fatal("expected WriteFile traversal error")
	}
	if err := m.WriteFile(srvID, "bad.bin", "!!!", "base64"); err == nil {
		t.Fatal("expected WriteFile bad base64 error")
	}
	if err := m.WriteFile(srvID, "sub/hello.txt/child.txt", "x", "utf-8"); err == nil {
		t.Fatal("expected WriteFile MkdirAll error over file")
	}
	if err := m.WriteFile(srvID, "sub", "x", "utf-8"); err == nil {
		t.Fatal("expected WriteFile error targeting existing dir")
	}

	// WriteChunk: traversal, negative offset, exceeds maxFileSize, parent blocked, offset>0 missing file, target is dir, valid multi-chunk + final.
	if err := m.WriteChunk(srvID, "../escape", 0, []byte("a"), false); err == nil {
		t.Fatal("expected WriteChunk traversal error")
	}
	if err := m.WriteChunk(srvID, "c.bin", -1, []byte("a"), false); err == nil {
		t.Fatal("expected negative offset error")
	}
	if err := m.WriteChunk(srvID, "c.bin", maxFileSize, []byte("a"), false); err == nil {
		t.Fatal("expected maxFileSize error")
	}
	if err := m.WriteChunk(srvID, "sub/hello.txt/c.bin", 0, []byte("a"), false); err == nil {
		t.Fatal("expected WriteChunk MkdirAll error")
	}
	if err := m.WriteChunk(srvID, "missing-chunk.bin", 5, []byte("a"), false); err == nil {
		t.Fatal("expected WriteChunk offset>0 missing file error")
	}
	if err := m.WriteChunk(srvID, "sub", 0, []byte("a"), false); err == nil {
		t.Fatal("expected WriteChunk dir collision error")
	}
	if err := m.WriteChunk(srvID, "chunks.txt", 0, []byte("hello "), false); err != nil {
		t.Fatalf("WriteChunk part 1: %v", err)
	}
	if err := m.WriteChunk(srvID, "chunks.txt", 6, []byte("world"), true); err != nil {
		t.Fatalf("WriteChunk part 2: %v", err)
	}

	// ReadChunk: traversal, missing, directory, negative offset, zero length, clamped >maxChunkSize, offset>=total EOF, partial read.
	if _, err := m.ReadChunk(srvID, "../escape", 0, 5); err == nil {
		t.Fatal("expected ReadChunk traversal error")
	}
	if _, err := m.ReadChunk(srvID, "missing.txt", 0, 5); err == nil {
		t.Fatal("expected ReadChunk missing error")
	}
	if _, err := m.ReadChunk(srvID, "sub", 0, 5); err == nil {
		t.Fatal("expected ReadChunk directory error")
	}
	if _, err := m.ReadChunk(srvID, "chunks.txt", -1, 5); err == nil {
		t.Fatal("expected ReadChunk negative offset error")
	}
	if _, err := m.ReadChunk(srvID, "chunks.txt", 0, 0); err == nil {
		t.Fatal("expected ReadChunk zero length error")
	}
	eofChunk, err := m.ReadChunk(srvID, "chunks.txt", 999, 10)
	if err != nil || !eofChunk.EOF || eofChunk.Length != 0 {
		t.Fatalf("ReadChunk EOF = %+v err=%v", eofChunk, err)
	}
	clampedChunk, err := m.ReadChunk(srvID, "chunks.txt", 0, maxChunkSize+100)
	if err != nil || !clampedChunk.EOF || clampedChunk.Length != 11 {
		t.Fatalf("ReadChunk clamped = %+v err=%v", clampedChunk, err)
	}

	// ListDirectory sorting (dirs before files, case-insensitive) + errors.
	if err := m.CreateDirectory(srvID, "zdir"); err != nil {
		t.Fatal(err)
	}
	if err := m.CreateDirectory(srvID, "adir"); err != nil {
		t.Fatal(err)
	}
	entries, err := m.ListDirectory(srvID, "")
	if err != nil || len(entries) < 3 || entries[0].Type != "directory" {
		t.Fatalf("ListDirectory = %+v err=%v", entries, err)
	}
	if _, err := m.ListDirectory(srvID, "missing-dir"); err == nil {
		t.Fatal("expected ListDirectory missing error")
	}

	// CreateDirectory errors.
	if err := m.CreateDirectory(srvID, "../escape"); err == nil {
		t.Fatal("expected CreateDirectory traversal error")
	}
	if err := m.CreateDirectory(srvID, "chunks.txt/nested"); err == nil {
		t.Fatal("expected CreateDirectory blocked-by-file error")
	}

	// MoveFile errors (invalid src, invalid dst, blocked dst parent, missing src).
	if err := m.MoveFile(srvID, "../a", "b"); err == nil {
		t.Fatal("expected MoveFile src traversal error")
	}
	if err := m.MoveFile(srvID, "chunks.txt", "../b"); err == nil {
		t.Fatal("expected MoveFile dst traversal error")
	}
	if err := m.MoveFile(srvID, "chunks.txt", "chunks.txt/dst"); err == nil {
		t.Fatal("expected MoveFile dst parent error")
	}
	if err := m.MoveFile(srvID, "nope.txt", "moved.txt"); err == nil {
		t.Fatal("expected MoveFile missing src error")
	}

	// CopyFile & copyDir & copyFile (valid recursive dir copy + error branches).
	if err := m.WriteFile(srvID, "tree/nested/f.txt", "deep", "utf-8"); err != nil {
		t.Fatal(err)
	}
	if err := m.CopyFile(srvID, "tree", "tree-copy"); err != nil {
		t.Fatalf("CopyFile dir: %v", err)
	}
	if err := m.CopyFile(srvID, "../a", "b"); err == nil {
		t.Fatal("expected CopyFile src traversal error")
	}
	if err := m.CopyFile(srvID, "tree", "../b"); err == nil {
		t.Fatal("expected CopyFile dst traversal error")
	}
	if err := m.CopyFile(srvID, "missing-src", "dst"); err == nil {
		t.Fatal("expected CopyFile missing src error")
	}
	if err := copyDir(filepath.Join(srvRoot, "missing"), filepath.Join(srvRoot, "dst")); err == nil {
		t.Fatal("expected copyDir missing src error")
	}
	if err := copyDir(filepath.Join(srvRoot, "tree"), filepath.Join(srvRoot, "chunks.txt", "dst")); err == nil {
		t.Fatal("expected copyDir MkdirAll error")
	}
	// Block nested file copy inside copyDir.
	if err := fsperm.MkdirAll(filepath.Join(srvRoot, "tree-blocked", "nested", "f.txt")); err != nil {
		t.Fatal(err)
	}
	if err := copyDir(filepath.Join(srvRoot, "tree"), filepath.Join(srvRoot, "tree-blocked")); err == nil {
		t.Fatal("expected copyDir nested file-over-dir error")
	}
	if err := copyFile(filepath.Join(srvRoot, "missing"), filepath.Join(srvRoot, "out")); err == nil {
		t.Fatal("expected copyFile missing src error")
	}
	if err := copyFile(filepath.Join(srvRoot, "chunks.txt"), filepath.Join(srvRoot, "chunks.txt", "out")); err == nil {
		t.Fatal("expected copyFile MkdirAll error")
	}
	if err := copyFile(filepath.Join(srvRoot, "chunks.txt"), filepath.Join(srvRoot, "sub")); err == nil {
		t.Fatal("expected copyFile dst-is-dir error")
	}

	// DeleteFile on dir, file, missing, traversal.
	if err := m.DeleteFile(srvID, "tree-copy"); err != nil {
		t.Fatalf("DeleteFile dir: %v", err)
	}
	if err := m.DeleteFile(srvID, "../escape"); err == nil {
		t.Fatal("expected DeleteFile traversal error")
	}
	if err := m.DeleteFile(srvID, "missing.txt"); err == nil {
		t.Fatal("expected DeleteFile missing error")
	}

	// Symlink escape checks (run when host allows creating symlinks).
	outside := t.TempDir()
	outsideFile := filepath.Join(outside, "secret.txt")
	if err := os.WriteFile(outsideFile, []byte("secret"), 0o600); err != nil {
		t.Fatal(err)
	}
	symFile := filepath.Join(srvRoot, "link.txt")
	if err := os.Symlink(outsideFile, symFile); err == nil {
		if _, err := m.ResolvePath(srvID, "link.txt"); err == nil {
			t.Fatal("expected symlink file escape rejection")
		}
	}
	symDir := filepath.Join(srvRoot, "linkdir")
	if err := os.Symlink(outside, symDir); err == nil {
		if _, err := m.ResolvePath(srvID, "linkdir/newfile.txt"); err == nil {
			t.Fatal("expected symlink ancestor escape rejection")
		}
	}
}

func TestW3ZipCompressAndExtractErrorBranches(t *testing.T) {
	m, srvID, srvRoot := w3SetupFileManager(t)

	if err := m.WriteFile(srvID, "a.txt", "alpha", "utf-8"); err != nil {
		t.Fatal(err)
	}
	if err := m.WriteFile(srvID, "b.txt", "beta", "utf-8"); err != nil {
		t.Fatal(err)
	}

	// Compress: empty paths, traversal, missing, multiple paths, dot path.
	if _, _, err := m.Compress(srvID, nil); err == nil {
		t.Fatal("expected empty paths error")
	}
	if _, _, err := m.Compress(srvID, []string{"../escape"}); err == nil {
		t.Fatal("expected traversal Compress error")
	}
	if _, _, err := m.Compress(srvID, []string{"missing.txt"}); err == nil {
		t.Fatal("expected missing Compress error")
	}
	name, data, err := m.Compress(srvID, []string{"a.txt", "b.txt"})
	if err != nil || name != "files.zip" || len(data) == 0 {
		t.Fatalf("Compress multi: name=%q len=%d err=%v", name, len(data), err)
	}
	dotName, _, err := m.Compress(srvID, []string{"."})
	if err != nil || dotName != "files.zip" {
		t.Fatalf("Compress dot: name=%q err=%v", dotName, err)
	}

	// clearDirectoryContents on missing directory returns nil.
	if err := m.clearDirectoryContents(srvRoot, filepath.Join(srvRoot, "does-not-exist")); err != nil {
		t.Fatalf("clearDirectoryContents missing: %v", err)
	}
	// clearDirectoryContents on invalid path with NUL returns non-IsNotExist ReadDir error.
	if err := m.clearDirectoryContents(srvRoot, filepath.Join(srvRoot, "bad\x00dir")); err == nil {
		t.Fatal("expected clearDirectoryContents error on invalid path")
	}

	// ExtractZip: traversal targetPath, dest blocked by file, corrupt zip.
	if err := m.ExtractZip(srvID, "../escape", data, false); err == nil {
		t.Fatal("expected targetPath traversal error")
	}
	if err := m.ExtractZip(srvID, "a.txt/sub", data, false); err == nil {
		t.Fatal("expected dest MkdirAll error")
	}
	if err := m.ExtractZip(srvID, "out-corrupt", []byte("not-a-zip"), false); err == nil {
		t.Fatal("expected corrupt zip error")
	}

	// Zip with directory entry + normal file.
	var dirZip bytes.Buffer
	zw := zip.NewWriter(&dirZip)
	if _, err := zw.Create("folder/"); err != nil {
		t.Fatal(err)
	}
	fw, err := zw.Create("folder/inside.txt")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = fw.Write([]byte("inside"))
	_ = zw.Close()
	if err := m.ExtractZip(srvID, "dir-out", dirZip.Bytes(), false); err != nil {
		t.Fatalf("ExtractZip with dir entry: %v", err)
	}

	// Zip with path traversal entry.
	var evilZip bytes.Buffer
	ew := zip.NewWriter(&evilZip)
	ef, _ := ew.Create("../evil.txt")
	_, _ = ef.Write([]byte("x"))
	_ = ew.Close()
	if err := m.ExtractZip(srvID, "evil-out", evilZip.Bytes(), false); err == nil {
		t.Fatal("expected zip entry traversal error")
	}

	// Zip with drive-colon entry.
	var colonZip bytes.Buffer
	cw := zip.NewWriter(&colonZip)
	cf, _ := cw.Create("C:evil.txt")
	_, _ = cf.Write([]byte("x"))
	_ = cw.Close()
	if err := m.ExtractZip(srvID, "colon-out", colonZip.Bytes(), false); err == nil {
		t.Fatal("expected zip entry colon rejection")
	}

	// Zip with suspiciously high compression ratio (>100x).
	var bombZip bytes.Buffer
	bw := zip.NewWriter(&bombZip)
	bf, _ := bw.Create("zeros.bin")
	_, _ = bf.Write(make([]byte, 2*1024*1024))
	_ = bw.Close()
	if err := m.ExtractZip(srvID, "bomb-out", bombZip.Bytes(), false); err == nil || !strings.Contains(err.Error(), "compression ratio") {
		t.Fatalf("expected high compression ratio rejection, got %v", err)
	}

	// Zip entry colliding with existing directory fails CreateFile.
	if err := fsperm.MkdirAll(filepath.Join(srvRoot, "collide-out", "folder", "inside.txt")); err != nil {
		t.Fatal(err)
	}
	if err := m.ExtractZip(srvID, "collide-out", dirZip.Bytes(), false); err == nil {
		t.Fatal("expected CreateFile error over existing dir")
	}

	// ExtractZipFile targeting a directory fails zip reader.
	if err := m.ExtractZipFile(srvID, "out", "dir-out", false); err == nil {
		t.Fatal("expected ExtractZipFile error when zip path is a directory")
	}

	// Extra edge branches pushing file package cleanly past 90%:
	// 1. pathWithin returns false when filepath.Rel fails (abs vs relative).
	absBase := "/abs/base"
	if runtime.GOOS == "windows" {
		absBase = `C:\abs\base`
	}
	if pathWithin(absBase, "rel/path") {
		t.Fatal("expected pathWithin false for abs vs relative")
	}
	// 2. validatePath when basePath does not exist yet allows contained paths (so ReadFile
	// returns os.ErrNotExist during pre-provision probes) while still blocking traversal & NUL.
	missingBase := filepath.Join(t.TempDir(), "not-created-yet")
	if _, err := validatePath(missingBase, filepath.Join(missingBase, "child.txt")); err != nil {
		t.Fatalf("expected contained path under missing base to validate cleanly, got: %v", err)
	}
	if _, err := validatePath(missingBase, filepath.Join(missingBase, "..", "escape.txt")); err == nil {
		t.Fatal("expected traversal outside missing base to fail")
	}
	if _, err := validatePath(srvRoot, filepath.Join(srvRoot, "bad\x00name")); err == nil {
		t.Fatal("expected validatePath error on NUL byte path")
	}
	// 3. ReadFile on an existing directory fails os.ReadFile.
	if _, err := m.ReadFile(srvID, "dir-out"); err == nil {
		t.Fatal("expected ReadFile error on directory")
	}
	// 4. Zip with dir entry blocked by existing file & file parent blocked by existing file.
	_ = m.WriteFile(srvID, "blk-dir/folder", "file-blocker", "utf-8")
	if err := m.ExtractZip(srvID, "blk-dir", dirZip.Bytes(), false); err == nil {
		t.Fatal("expected MkdirAll error for zip dir entry over file")
	}
	var nestedOnlyZip bytes.Buffer
	nw := zip.NewWriter(&nestedOnlyZip)
	nf, _ := nw.Create("pfile/child.txt")
	_, _ = nf.Write([]byte("hi"))
	_ = nw.Close()
	_ = m.WriteFile(srvID, "blk-parent/pfile", "file-blocker", "utf-8")
	if err := m.ExtractZip(srvID, "blk-parent", nestedOnlyZip.Bytes(), false); err == nil {
		t.Fatal("expected MkdirAll error for zip parent dir over file")
	}
	// 5. Zip with corrupted CRC/deflate payload fails io.Copy during extraction (<1ms).
	var crcZip bytes.Buffer
	cw2 := zip.NewWriter(&crcZip)
	cf2, err := cw2.Create("corrupt.txt")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = cf2.Write([]byte("deterministic payload for crc check"))
	_ = cw2.Close()
	corruptBytes := append([]byte(nil), crcZip.Bytes()...)
	// Flip a byte inside the stored/compressed payload (after the 30-byte local header + filename).
	corruptBytes[30+len("corrupt.txt")+2] ^= 0xff
	if err := m.ExtractZip(srvID, "crc-out", corruptBytes, false); err == nil {
		t.Fatal("expected checksum/corrupt payload error during zip extraction")
	}
}
