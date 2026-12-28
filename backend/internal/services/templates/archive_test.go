package templates

import (
	"archive/tar"
	"compress/gzip"
	"io"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

func TestBuildTemplateArchiveRoundTrip(t *testing.T) {
	StorageDir = t.TempDir()
	templateID := "tpl-archive"
	root := filepath.Join(StorageDir, templateID)
	if err := os.MkdirAll(filepath.Join(root, "plugins"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "server.jar"), []byte("jar"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "plugins", "WorldEdit.jar"), []byte("plugin"), 0o644); err != nil {
		t.Fatal(err)
	}
	checksum := ComputeManifestChecksum([]FileMeta{
		{Path: "server.jar", Checksum: "abc", IsDirectory: false},
	})
	path1, err := BuildTemplateArchive(templateID, checksum)
	if err != nil || path1 == "" {
		t.Fatalf("first build: path=%q err=%v", path1, err)
	}
	path2, err := BuildTemplateArchive(templateID, checksum)
	if err != nil || path2 != path1 {
		t.Fatalf("cache miss on second build: %q vs %q err=%v", path2, path1, err)
	}
	info, err := os.Stat(path1)
	if err != nil || info.Size() == 0 {
		t.Fatalf("archive stat: %v size=%d", err, info.Size())
	}

	// Verify archive is a valid tar.gz containing expected files.
	f, err := os.Open(path1)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	gz, err := gzip.NewReader(f)
	if err != nil {
		t.Fatalf("gzip reader: %v", err)
	}
	defer func() { _ = gz.Close() }()
	tr := tar.NewReader(gz)
	seen := map[string]bool{}
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatalf("tar next: %v", err)
		}
		seen[hdr.Name] = true
	}
	if !seen["server.jar"] || !seen["plugins/WorldEdit.jar"] {
		t.Fatalf("missing archive entries: %+v", seen)
	}
}

func TestBuildTemplateArchiveSingleflightAndPruning(t *testing.T) {
	StorageDir = t.TempDir()
	templateID := "tpl-sf"
	root := filepath.Join(StorageDir, templateID)
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "server.jar"), []byte("payload-bytes"), 0o644); err != nil {
		t.Fatal(err)
	}

	// Build 4 sequential checksums with staggered modtimes; only current + 1 previous should remain.
	for i, csum := range []string{"csum1", "csum2", "csum3", "csum4"} {
		p, err := BuildTemplateArchive(templateID, csum)
		if err != nil || p == "" {
			t.Fatalf("build %s: path=%q err=%v", csum, p, err)
		}
		ts := time.Now().Add(time.Duration(i) * time.Minute)
		_ = os.Chtimes(p, ts, ts)
	}

	archiveDir := filepath.Join(root, ".archives")
	entries, err := os.ReadDir(archiveDir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 2 {
		t.Fatalf("expected 2 retained archives (current + 1 previous), got %d", len(entries))
	}
	if _, err := os.Stat(filepath.Join(archiveDir, "csum4.tar.gz")); err != nil {
		t.Fatalf("expected csum4 retained: %v", err)
	}
	if _, err := os.Stat(filepath.Join(archiveDir, "csum3.tar.gz")); err != nil {
		t.Fatalf("expected csum3 retained: %v", err)
	}

	// Concurrent singleflight callers for a new checksum all succeed cleanly without leaving .tmp files.
	var wg sync.WaitGroup
	errs := make(chan error, 8)
	paths := make(chan string, 8)
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			p, err := BuildTemplateArchive(templateID, "csum-concurrent")
			if err != nil {
				errs <- err
				return
			}
			paths <- p
		}()
	}
	wg.Wait()
	close(errs)
	close(paths)
	for err := range errs {
		t.Fatalf("concurrent BuildTemplateArchive error: %v", err)
	}
	var first string
	for p := range paths {
		if first == "" {
			first = p
		} else if p != first {
			t.Fatalf("inconsistent path: %q vs %q", p, first)
		}
	}

	// CleanupOrphanArchives removes leftover .tmp and trims excess archives on startup.
	tmpOrphan := filepath.Join(archiveDir, ".archive-stale.tmp")
	extraOld := filepath.Join(archiveDir, "old1.tar.gz")
	extraOld2 := filepath.Join(archiveDir, "old2.tar.gz")
	for _, p := range []string{tmpOrphan, extraOld, extraOld2} {
		if err := os.WriteFile(p, []byte("old"), 0o644); err != nil {
			t.Fatal(err)
		}
		oldTS := time.Now().Add(-2 * time.Hour)
		_ = os.Chtimes(p, oldTS, oldTS)
	}
	removed := CleanupOrphanArchives(StorageDir)
	if removed < 3 {
		t.Fatalf("expected at least 3 orphan/excess files removed, got %d", removed)
	}
	if _, err := os.Stat(tmpOrphan); !os.IsNotExist(err) {
		t.Fatalf("expected orphan temp file removed")
	}
	if CleanupOrphanArchives("") != 0 {
		t.Fatal("empty storageDir should remove 0")
	}
	if PruneTemplateArchives("../bad", "abc", 1) != 0 {
		t.Fatal("invalid templateID should prune 0")
	}
}

func TestCopyTemplateFileStreaming(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "src.bin")
	payload := []byte("streaming-copy-payload-0123456789")
	if err := os.WriteFile(src, payload, 0o644); err != nil {
		t.Fatal(err)
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = root.Close() }()
	var copied int64
	if err := copyTemplateFileInRoot(root, "src.bin", "dst.bin", &copied); err != nil {
		t.Fatalf("copyTemplateFileInRoot: %v", err)
	}
	got, err := os.ReadFile(filepath.Join(dir, "dst.bin"))
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(payload) {
		t.Fatalf("got %q, want %q", string(got), string(payload))
	}
}
