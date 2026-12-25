package snapshot

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/config"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/fsperm"
)

func w3BuildTarGzFile(t *testing.T, dst string, writeFn func(tw *tar.Writer)) {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	writeFn(tw)
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	if err := fsperm.WriteFile(dst, buf.Bytes()); err != nil {
		t.Fatal(err)
	}
}

func TestW3StartAutoSnapshot_TriggersSuccessAndFailureCallbacks(t *testing.T) {
	setupSnapshotTestConfig(t)
	createTestServerFiles(t, "srv-auto")

	mgr := newTestManager()
	completedCh := make(chan Info, 4)
	failedCh := make(chan error, 4)
	mgr.SetHandlers(
		func(sid, _ string) {
			// Stop schedule as soon as the first automatic snapshot begins so
			// no second in-flight snapshot races t.TempDir() cleanup.
			mgr.StopAutoSnapshot(sid)
		},
		func(info Info) {
			select {
			case completedCh <- info:
			default:
			}
		},
		func(_ string, err error) {
			select {
			case failedCh <- err:
			default:
			}
		},
	)

	// 1. Auto snapshot succeeds on an existing server.
	mgr.StartAutoSnapshot("srv-auto", "AutoServer", 25*time.Millisecond)
	select {
	case info := <-completedCh:
		if info.ServerID != "srv-auto" {
			t.Fatalf("unexpected auto snapshot info: %+v", info)
		}
	case <-time.After(5 * time.Second):
		mgr.StopAutoSnapshot("srv-auto")
		t.Fatal("timed out waiting for auto snapshot success")
	}

	// 2. Auto snapshot fails on a missing server and invokes onFailed.
	mgr.StartAutoSnapshot("srv-missing", "MissingServer", 25*time.Millisecond)
	select {
	case err := <-failedCh:
		if err == nil {
			t.Fatal("expected non-nil error")
		}
	case <-time.After(5 * time.Second):
		mgr.StopAutoSnapshot("srv-missing")
		t.Fatal("timed out waiting for auto snapshot failure callback")
	}
	mgr.StopAll()
}

func TestW3RestoreDeleteListCallbacksAndUncompressedDir(t *testing.T) {
	setupSnapshotTestConfig(t)
	createTestServerFiles(t, "srv-cb")
	mgr := newTestManager()

	var restoreStarted, restoreDone, restoreFailed, deletedCalled bool
	mgr.onRestoreStarted = func(_, _ string) { restoreStarted = true }
	mgr.onRestoreDone = func(_, _ string) { restoreDone = true }
	mgr.onRestoreFailed = func(_, _ string, _ error) { restoreFailed = true }
	mgr.onDeleted = func(_, _ string) { deletedCalled = true }

	// Uncompressed snapshot -> list, restore (callbacks), delete directory (callback).
	info, err := mgr.CreateSnapshot("srv-cb", "CBServer", &Options{Compress: boolPtr(false)})
	if err != nil {
		t.Fatalf("CreateSnapshot uncompressed: %v", err)
	}
	// Also place a plain non-tar.gz file in snapshotDir so ListSnapshots exercises isCompressed=false regular file branch.
	snapDir := filepath.Join(config.C.Paths.Backups, "srv-cb")
	if err := fsperm.WriteFile(filepath.Join(snapDir, "plain.snap"), []byte("raw")); err != nil {
		t.Fatal(err)
	}
	list, err := mgr.ListSnapshots("srv-cb")
	if err != nil || len(list) != 2 {
		t.Fatalf("ListSnapshots = %+v err=%v", list, err)
	}

	if err := mgr.RestoreSnapshot("srv-cb", info.ID); err != nil {
		t.Fatalf("RestoreSnapshot: %v", err)
	}
	if !restoreStarted || !restoreDone || restoreFailed {
		t.Fatalf("callbacks: started=%v done=%v failed=%v", restoreStarted, restoreDone, restoreFailed)
	}

	if err := mgr.DeleteSnapshot("srv-cb", info.ID); err != nil {
		t.Fatalf("DeleteSnapshot dir: %v", err)
	}
	if !deletedCalled {
		t.Fatal("expected onDeleted callback")
	}

	// Corrupt .tar.gz triggers onRestoreFailed.
	if err := fsperm.WriteFile(filepath.Join(snapDir, "corrupt-id.tar.gz"), []byte("not-gzip")); err != nil {
		t.Fatal(err)
	}
	if err := mgr.RestoreSnapshot("srv-cb", "corrupt-id"); err == nil {
		t.Fatal("expected restore failure on corrupt tar.gz")
	}
	if !restoreFailed {
		t.Fatal("expected onRestoreFailed callback on corrupt archive")
	}

	// Missing backup dir errors for RestoreSnapshot and DeleteSnapshot.
	if err := mgr.RestoreSnapshot("no-such-srv", "any"); err == nil {
		t.Fatal("expected RestoreSnapshot error for missing backup dir")
	}
	if err := mgr.DeleteSnapshot("no-such-srv", "any"); err == nil {
		t.Fatal("expected DeleteSnapshot error for missing backup dir")
	}
}

func TestW3ExtractTarGzAndHelperErrorBranches(t *testing.T) {
	setupSnapshotTestConfig(t)
	mgr := newTestManager()

	// 1. extractTarGz missing file and invalid gzip.
	if err := extractTarGz(filepath.Join(t.TempDir(), "missing.tar.gz"), t.TempDir()); err == nil {
		t.Fatal("expected missing file error")
	}
	badGz := filepath.Join(t.TempDir(), "bad.tar.gz")
	if err := fsperm.WriteFile(badGz, []byte("plain")); err != nil {
		t.Fatal(err)
	}
	if err := extractTarGz(badGz, t.TempDir()); err == nil {
		t.Fatal("expected invalid gzip error")
	}

	// 2. extractTarGz corrupt tar inside valid gzip.
	corruptTarGz := filepath.Join(t.TempDir(), "corrupt-tar.tar.gz")
	var cb bytes.Buffer
	gw := gzip.NewWriter(&cb)
	_, _ = gw.Write(bytes.Repeat([]byte("Z"), 512))
	_ = gw.Close()
	if err := fsperm.WriteFile(corruptTarGz, cb.Bytes()); err != nil {
		t.Fatal(err)
	}
	if err := extractTarGz(corruptTarGz, t.TempDir()); err == nil {
		t.Fatal("expected corrupt tar header error")
	}

	// 3. extractTarGz path traversal rejection.
	evilGz := filepath.Join(t.TempDir(), "evil.tar.gz")
	w3BuildTarGzFile(t, evilGz, func(tw *tar.Writer) {
		_ = tw.WriteHeader(&tar.Header{Name: "../escape.txt", Typeflag: tar.TypeReg, Mode: 0o644, Size: 1})
		_, _ = tw.Write([]byte("x"))
	})
	if err := extractTarGz(evilGz, t.TempDir()); err == nil {
		t.Fatal("expected path traversal rejection")
	}

	// 4. extractTarGz TypeDir and TypeReg filesystem collision errors.
	dirTarGz := filepath.Join(t.TempDir(), "dir.tar.gz")
	w3BuildTarGzFile(t, dirTarGz, func(tw *tar.Writer) {
		_ = tw.WriteHeader(&tar.Header{Name: "sub/", Typeflag: tar.TypeDir, Mode: 0o755})
	})
	blocker := filepath.Join(t.TempDir(), "file-blocker")
	_ = os.WriteFile(blocker, []byte("x"), 0o600)
	if err := extractTarGz(dirTarGz, blocker); err == nil {
		t.Fatal("expected TypeDir MkdirAll error")
	}

	regTarGz := filepath.Join(t.TempDir(), "reg.tar.gz")
	w3BuildTarGzFile(t, regTarGz, func(tw *tar.Writer) {
		_ = tw.WriteHeader(&tar.Header{Name: "parent/f.txt", Typeflag: tar.TypeReg, Mode: 0o644, Size: 2})
		_, _ = tw.Write([]byte("ok"))
	})
	dest1 := t.TempDir()
	_ = os.WriteFile(filepath.Join(dest1, "parent"), []byte("x"), 0o600)
	if err := extractTarGz(regTarGz, dest1); err == nil {
		t.Fatal("expected TypeReg parent dir error")
	}
	dest2 := t.TempDir()
	_ = os.MkdirAll(filepath.Join(dest2, "parent", "f.txt"), 0o755)
	if err := extractTarGz(regTarGz, dest2); err == nil {
		t.Fatal("expected TypeReg file-over-dir error")
	}

	// 5. extractTarGz truncated entry payload triggers io.Copy error.
	truncGz := filepath.Join(t.TempDir(), "trunc.tar.gz")
	var rawTar bytes.Buffer
	tw := tar.NewWriter(&rawTar)
	_ = tw.WriteHeader(&tar.Header{Name: "big.txt", Typeflag: tar.TypeReg, Mode: 0o644, Size: 100})
	_, _ = tw.Write([]byte("tiny"))
	var tb bytes.Buffer
	gw2 := gzip.NewWriter(&tb)
	_, _ = gw2.Write(rawTar.Bytes())
	_ = gw2.Close()
	_ = fsperm.WriteFile(truncGz, tb.Bytes())
	if err := extractTarGz(truncGz, t.TempDir()); err == nil {
		t.Fatal("expected truncated payload copy error")
	}

	// 6. addToTar / copyDirectory / copyFile / createCompressedArchive error branches.
	var tarBuf bytes.Buffer
	closedTW := tar.NewWriter(&tarBuf)
	_ = closedTW.Close()
	srcDir := t.TempDir()
	_ = os.WriteFile(filepath.Join(srcDir, "a.txt"), []byte("a"), 0o600)
	if err := addToTar(closedTW, srcDir, ""); err == nil {
		t.Fatal("expected error writing to closed tar.Writer")
	}
	if err := addToTar(tar.NewWriter(&bytes.Buffer{}), filepath.Join(t.TempDir(), "missing"), ""); err == nil {
		t.Fatal("expected error walking missing dir")
	}

	if _, err := mgr.copyDirectory(srcDir, filepath.Join(blocker, "dst"), nil); err == nil {
		t.Fatal("expected copyDirectory MkdirAll error")
	}
	if _, err := mgr.copyDirectory(filepath.Join(t.TempDir(), "missing"), t.TempDir(), nil); err == nil {
		t.Fatal("expected copyDirectory missing src error")
	}
	nestedSrc := t.TempDir()
	_ = os.MkdirAll(filepath.Join(nestedSrc, "sub"), 0o755)
	_ = os.WriteFile(filepath.Join(nestedSrc, "sub", "f.txt"), []byte("x"), 0o600)
	nestedDst := t.TempDir()
	_ = os.WriteFile(filepath.Join(nestedDst, "sub"), []byte("block"), 0o600)
	if _, err := mgr.copyDirectory(nestedSrc, nestedDst, nil); err == nil {
		t.Fatal("expected copyDirectory subdir collision error")
	}
	fileDst := t.TempDir()
	_ = os.MkdirAll(filepath.Join(fileDst, "sub", "f.txt"), 0o755)
	if _, err := mgr.copyDirectory(nestedSrc, fileDst, nil); err == nil {
		t.Fatal("expected copyDirectory file-over-dir error")
	}

	if err := copyFile(filepath.Join(t.TempDir(), "missing"), filepath.Join(t.TempDir(), "out")); err == nil {
		t.Fatal("expected copyFile missing src error")
	}
	if err := copyFile(filepath.Join(srcDir, "a.txt"), filepath.Join(blocker, "out")); err == nil {
		t.Fatal("expected copyFile MkdirAll error")
	}
	if err := copyFile(filepath.Join(srcDir, "a.txt"), t.TempDir()); err == nil {
		t.Fatal("expected copyFile dst-is-dir error")
	}

	// createCompressedArchive error when archivePath is an existing directory.
	existingDir := t.TempDir()
	if _, err := mgr.createCompressedArchive(srcDir, existingDir, nil); err == nil {
		t.Fatal("expected createCompressedArchive CreateFile error")
	}
	if _, err := mgr.createCompressedArchive(filepath.Join(t.TempDir(), "missing"), filepath.Join(t.TempDir(), "out.tar.gz"), nil); err == nil {
		t.Fatal("expected createCompressedArchive missing src error")
	}

	// CreateSnapshot / ListSnapshots / GetSnapshotStats / rotateSnapshots / RestoreSnapshot errors.
	backupsFile := filepath.Join(t.TempDir(), "backups-file")
	_ = os.WriteFile(backupsFile, []byte("x"), 0o600)
	config.C.Paths.Backups = backupsFile
	if _, err := mgr.CreateSnapshot("s1", "S1", nil); err == nil {
		t.Fatal("expected CreateSnapshot MkdirAll error")
	}
	// NUL byte causes non-IsNotExist ReadDir error on both Windows and Linux.
	config.C.Paths.Backups = filepath.Join(t.TempDir(), "bad\x00backups")
	if _, err := mgr.ListSnapshots("s1"); err == nil {
		t.Fatal("expected ListSnapshots error on invalid Backups path")
	}
	if _, _, err := mgr.GetSnapshotStats("s1"); err == nil {
		t.Fatal("expected GetSnapshotStats error")
	}
	if err := mgr.rotateSnapshots("s1"); err == nil {
		t.Fatal("expected rotateSnapshots error")
	}

	// RestoreSnapshot MkdirAll failure when Servers is a file.
	setupSnapshotTestConfig(t)
	createTestServerFiles(t, "srv-rfail")
	rInfo, err := mgr.CreateSnapshot("srv-rfail", "RF", nil)
	if err != nil {
		t.Fatal(err)
	}
	serversFile := filepath.Join(t.TempDir(), "servers-file")
	_ = os.WriteFile(serversFile, []byte("x"), 0o600)
	config.C.Paths.Servers = serversFile
	failedCb := false
	mgr.onRestoreFailed = func(_, _ string, _ error) { failedCb = true }
	if err := mgr.RestoreSnapshot("srv-rfail", rInfo.ID); err == nil {
		t.Fatal("expected RestoreSnapshot MkdirAll error")
	}
	if !failedCb {
		t.Fatal("expected onRestoreFailed on MkdirAll error")
	}
}
