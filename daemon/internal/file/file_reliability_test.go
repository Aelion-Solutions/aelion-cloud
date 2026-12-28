package file

import (
	"crypto/rand"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/fsperm"
)

func TestCopyFile_RejectsCopyIntoSelf(t *testing.T) {
	root := setupFileTestConfig(t)
	srv := createServer(t, root, "srv-copy-self")

	worldDir := filepath.Join(srv, "world")
	if err := fsperm.MkdirAll(worldDir); err != nil {
		t.Fatal(err)
	}
	if err := fsperm.WriteFile(filepath.Join(worldDir, "level.dat"), []byte("data")); err != nil {
		t.Fatal(err)
	}

	mgr := &Manager{}
	for _, dst := range []string{"world", "world/copy", "world/nested/deeper"} {
		err := mgr.CopyFile("srv-copy-self", "world", dst)
		if err == nil || !strings.Contains(err.Error(), "cannot copy directory into itself") {
			t.Fatalf("CopyFile(world -> %s) = %v, want copy-into-self rejection", dst, err)
		}
	}

	// Sibling copy with shared prefix ("world" -> "world_backup") must still succeed.
	if err := mgr.CopyFile("srv-copy-self", "world", "world_backup"); err != nil {
		t.Fatalf("CopyFile(world -> world_backup) unexpected error: %v", err)
	}
	if _, err := os.Stat(filepath.Join(srv, "world_backup", "level.dat")); err != nil {
		t.Fatalf("expected copied file in sibling dir: %v", err)
	}
}

func TestCompress_BoundsMemoryViaLimitedWriter(t *testing.T) {
	root := setupFileTestConfig(t)
	srv := createServer(t, root, "srv-zip-bound")

	// Write 512 KiB of incompressible random bytes.
	incompressible := make([]byte, 512*1024)
	if _, err := rand.Read(incompressible); err != nil {
		t.Fatal(err)
	}
	if err := fsperm.WriteFile(filepath.Join(srv, "blob.bin"), incompressible); err != nil {
		t.Fatal(err)
	}

	mgr := &Manager{}
	// Cap compressed output to 64 KiB; limitedZipWriter must abort mid-stream
	// instead of buffering all 512 KiB before checking buf.Len().
	_, _, err := mgr.compressWithLimits("srv-zip-bound", []string{"blob.bin"}, 1024*1024, 64*1024)
	if !errors.Is(err, errZipOutputLimitExceeded) {
		t.Fatalf("expected errZipOutputLimitExceeded, got %v", err)
	}

	// Cumulative uncompressed limit across multiple files is also enforced.
	if err := fsperm.WriteFile(filepath.Join(srv, "a.txt"), []byte(strings.Repeat("a", 4096))); err != nil {
		t.Fatal(err)
	}
	if err := fsperm.WriteFile(filepath.Join(srv, "b.txt"), []byte(strings.Repeat("b", 4096))); err != nil {
		t.Fatal(err)
	}
	_, _, err = mgr.compressWithLimits("srv-zip-bound", []string{"a.txt", "b.txt"}, 5000, 1024*1024)
	if !errors.Is(err, errZipOutputLimitExceeded) {
		t.Fatalf("expected cumulative uncompressed limit error, got %v", err)
	}
}
