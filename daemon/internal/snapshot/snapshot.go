package snapshot

import (
	"archive/tar"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/archive"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/config"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/fsperm"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/paths"
)

var errSymlinkNotAllowed = errors.New("symlinks are not allowed in server snapshots")

type Info struct {
	ID         string    `json:"id"`
	ServerID   string    `json:"serverId"`
	ServerName string    `json:"serverName"`
	Timestamp  time.Time `json:"timestamp"`
	Size       int64     `json:"size"`
	Compressed bool      `json:"compressed"`
	Path       string    `json:"path"`
}

type Options struct {
	Compress      *bool
	IncludeWorlds *bool
	IncludeLogs   bool
	IncludeCache  bool
}

type Manager struct {
	mu               sync.Mutex
	cbMu             sync.RWMutex
	schedules        map[string]*time.Ticker
	scheduleStop     map[string]chan struct{}
	inProgress       map[string]struct{}
	isServerRunning  func(serverID string) bool
	onStarted        func(serverID, serverName string)
	onCompleted      func(Info)
	onRestoreStarted func(serverID, snapshotID string)
	onRestoreDone    func(serverID, snapshotID string)
	onRestoreFailed  func(serverID, snapshotID string, err error)
	onDeleted        func(serverID, snapshotID string)
}

// SetServerRunningChecker configures a predicate used by RestoreSnapshot to
// refuse swapping a server directory while its JVM process is running.
func (m *Manager) SetServerRunningChecker(fn func(serverID string) bool) {
	m.cbMu.Lock()
	m.isServerRunning = fn
	m.cbMu.Unlock()
}

func (m *Manager) checkServerRunning(serverID string) bool {
	m.cbMu.RLock()
	fn := m.isServerRunning
	m.cbMu.RUnlock()
	return fn != nil && fn(serverID)
}

var Default = &Manager{
	schedules:    make(map[string]*time.Ticker),
	scheduleStop: make(map[string]chan struct{}),
	inProgress:   make(map[string]struct{}),
}

func (m *Manager) emitStarted(serverID, serverName string) {
	m.cbMu.RLock()
	fn := m.onStarted
	m.cbMu.RUnlock()
	if fn != nil {
		fn(serverID, serverName)
	}
}

func (m *Manager) emitCompleted(info Info) {
	m.cbMu.RLock()
	fn := m.onCompleted
	m.cbMu.RUnlock()
	if fn != nil {
		fn(info)
	}
}

func (m *Manager) emitRestoreStarted(serverID, snapshotID string) {
	m.cbMu.RLock()
	fn := m.onRestoreStarted
	m.cbMu.RUnlock()
	if fn != nil {
		fn(serverID, snapshotID)
	}
}

func (m *Manager) emitRestoreDone(serverID, snapshotID string) {
	m.cbMu.RLock()
	fn := m.onRestoreDone
	m.cbMu.RUnlock()
	if fn != nil {
		fn(serverID, snapshotID)
	}
}

func (m *Manager) emitRestoreFailed(serverID, snapshotID string, err error) {
	m.cbMu.RLock()
	fn := m.onRestoreFailed
	m.cbMu.RUnlock()
	if fn != nil {
		fn(serverID, snapshotID, err)
	}
}

func (m *Manager) emitDeleted(serverID, snapshotID string) {
	m.cbMu.RLock()
	fn := m.onDeleted
	m.cbMu.RUnlock()
	if fn != nil {
		fn(serverID, snapshotID)
	}
}

func (m *Manager) StopAutoSnapshot(serverID string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if ticker, ok := m.schedules[serverID]; ok {
		ticker.Stop()
		delete(m.schedules, serverID)
	}
	if stop, ok := m.scheduleStop[serverID]; ok {
		close(stop)
		delete(m.scheduleStop, serverID)
	}
}

func (m *Manager) CreateSnapshot(serverID, serverName string, opts *Options) (*Info, error) {
	if err := paths.ValidateResourceID(serverID); err != nil {
		return nil, fmt.Errorf("invalid server id: %w", err)
	}
	m.mu.Lock()
	if m.inProgress == nil {
		m.inProgress = make(map[string]struct{})
	}
	if _, ok := m.inProgress[serverID]; ok {
		m.mu.Unlock()
		return nil, errors.New("snapshot already in progress for this server")
	}
	m.inProgress[serverID] = struct{}{}
	m.mu.Unlock()
	defer func() {
		m.mu.Lock()
		delete(m.inProgress, serverID)
		m.mu.Unlock()
	}()

	m.emitStarted(serverID, serverName)

	compress := true
	if opts != nil && opts.Compress != nil {
		compress = *opts.Compress
	}
	if opts == nil {
		opts = &Options{}
	}

	serverPath := filepath.Join(config.C.Paths.Servers, serverID)
	snapshotDir := filepath.Join(config.C.Paths.Backups, serverID)
	if err := fsperm.MkdirAll(snapshotDir); err != nil {
		return nil, err
	}

	ts := time.Now().UTC()
	snapshotID := fmt.Sprintf("%s_%s", serverID, ts.Format("2006-01-02T15-04-05.000000000Z"))
	snapshotID = strings.ReplaceAll(snapshotID, ":", "-")
	var snapshotPath string
	var size int64
	var err error

	if compress {
		snapshotPath = filepath.Join(snapshotDir, snapshotID+".tar.gz")
		size, err = m.createCompressedArchive(serverPath, snapshotPath, opts)
	} else {
		snapshotPath = filepath.Join(snapshotDir, snapshotID)
		tmpDir := snapshotPath + ".tmp"
		size, err = m.copyDirectory(serverPath, tmpDir, opts)
		if err != nil {
			_ = os.RemoveAll(tmpDir)
		} else if renameErr := os.Rename(tmpDir, snapshotPath); renameErr != nil {
			_ = os.RemoveAll(tmpDir)
			err = renameErr
		}
	}
	if err != nil {
		return nil, err
	}

	info := &Info{
		ID: snapshotID, ServerID: serverID, ServerName: serverName,
		Timestamp: ts, Size: size, Compressed: compress, Path: snapshotPath,
	}
	_ = m.rotateSnapshots(serverID)
	m.emitCompleted(*info)
	log.Info("snapshot created", "serverId", serverID, "path", snapshotPath, "sizeMB", float64(size)/(1024*1024))
	return info, nil
}

// createCompressedArchive streams sourcePath directly into a temporary .tar.gz
// archive via os.OpenRoot (rejecting symlinks and skipping ignored files), and
// atomically renames it to archivePath only after all writers close cleanly.
// Any partial archive is removed on error so corrupt snapshots are never listed.
func (m *Manager) createCompressedArchive(sourcePath, archivePath string, opts *Options) (int64, error) {
	if st, err := os.Stat(archivePath); err == nil && st.IsDir() {
		return 0, fmt.Errorf("archive path is a directory: %s", archivePath)
	}
	srcLstat, err := os.Lstat(sourcePath)
	if err != nil {
		return 0, err
	}
	if srcLstat.Mode()&os.ModeSymlink != 0 {
		return 0, errSymlinkNotAllowed
	}

	srcRoot, err := os.OpenRoot(sourcePath)
	if err != nil {
		return 0, err
	}
	defer func() { _ = srcRoot.Close() }()

	tmpArchive := archivePath + ".tmp"
	cleanupTmp := true
	defer func() {
		if cleanupTmp {
			_ = os.Remove(tmpArchive)
		}
	}()

	f, err := fsperm.CreateFile(tmpArchive)
	if err != nil {
		return 0, err
	}
	gw := gzip.NewWriter(f)
	tw := tar.NewWriter(gw)

	ignore := ignorePatterns(opts)
	excludeWorlds := shouldExcludeWorlds(opts)
	if err := addFilteredToTar(tw, srcRoot, sourcePath, "", ignore, excludeWorlds); err != nil {
		_ = tw.Close()
		_ = gw.Close()
		_ = f.Close()
		return 0, err
	}
	if err := tw.Close(); err != nil {
		_ = gw.Close()
		_ = f.Close()
		return 0, err
	}
	if err := gw.Close(); err != nil {
		_ = f.Close()
		return 0, err
	}
	if err := f.Close(); err != nil {
		return 0, err
	}
	if err := os.Rename(tmpArchive, archivePath); err != nil {
		return 0, err
	}
	cleanupTmp = false

	st, err := os.Stat(archivePath)
	if err != nil {
		return 0, err
	}
	return st.Size(), nil
}

func isWorldDir(absDir string) bool {
	if st, err := os.Lstat(filepath.Join(absDir, "level.dat")); err == nil && !st.IsDir() && st.Mode()&os.ModeSymlink == 0 {
		return true
	}
	return false
}

type zeroReader struct{}

func (zeroReader) Read(p []byte) (int, error) {
	clear(p)
	return len(p), nil
}

func writeTarRegularFile(tw *tar.Writer, srcRoot *os.Root, childOSRel, relPath string) error {
	f, err := srcRoot.Open(childOSRel)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	defer func() { _ = f.Close() }()

	fst, err := f.Stat()
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	if !fst.Mode().IsRegular() {
		return nil
	}

	hdr, err := tar.FileInfoHeader(fst, "")
	if err != nil {
		return err
	}
	hdr.Name = relPath
	expectedSize := fst.Size()
	hdr.Size = expectedSize
	if err := tw.WriteHeader(hdr); err != nil {
		return err
	}
	written, copyErr := io.Copy(tw, io.LimitReader(f, expectedSize))
	if copyErr != nil {
		return copyErr
	}
	if written < expectedSize {
		// File shrank concurrently on a live server; pad remaining bytes with
		// zeros so the tar archive framing remains valid for subsequent entries.
		log.Warn("snapshot file shrank during tar capture; padding remaining bytes",
			"path", relPath, "expected", expectedSize, "read", written)
		if _, padErr := io.CopyN(tw, zeroReader{}, expectedSize-written); padErr != nil {
			return padErr
		}
	}
	return nil
}

func addFilteredToTar(tw *tar.Writer, srcRoot *os.Root, absRoot, relDir string, ignore []string, excludeWorlds bool) error {
	curAbs := absRoot
	if relDir != "" {
		curAbs = filepath.Join(absRoot, filepath.FromSlash(relDir))
	}
	entries, err := os.ReadDir(curAbs)
	if err != nil {
		if relDir != "" && os.IsNotExist(err) {
			return nil
		}
		return err
	}
	for _, entry := range entries {
		if entry.Type()&os.ModeSymlink != 0 {
			return errSymlinkNotAllowed
		}
		relPath := entry.Name()
		if relDir != "" {
			relPath = relDir + "/" + entry.Name()
		}
		if shouldIgnore(relPath, ignore) {
			continue
		}
		childOSRel := filepath.FromSlash(relPath)
		st, err := srcRoot.Lstat(childOSRel)
		if err != nil {
			if os.IsNotExist(err) {
				continue
			}
			return err
		}
		if st.Mode()&os.ModeSymlink != 0 {
			return errSymlinkNotAllowed
		}
		if st.IsDir() {
			if excludeWorlds && relDir == "" && isWorldDir(filepath.Join(absRoot, childOSRel)) {
				continue
			}
			hdr, err := tar.FileInfoHeader(st, "")
			if err != nil {
				return err
			}
			hdr.Name = relPath
			if err := tw.WriteHeader(hdr); err != nil {
				return err
			}
			if err := addFilteredToTar(tw, srcRoot, absRoot, relPath, ignore, excludeWorlds); err != nil {
				return err
			}
			continue
		}
		if err := writeTarRegularFile(tw, srcRoot, childOSRel, relPath); err != nil {
			return err
		}
	}
	return nil
}

func (m *Manager) copyDirectory(sourcePath, destPath string, opts *Options) (int64, error) {
	lstat, err := os.Lstat(sourcePath)
	if err != nil {
		return 0, err
	}
	if lstat.Mode()&os.ModeSymlink != 0 {
		return 0, errSymlinkNotAllowed
	}
	srcRoot, err := os.OpenRoot(sourcePath)
	if err != nil {
		return 0, err
	}
	defer func() { _ = srcRoot.Close() }()

	ignore := ignorePatterns(opts)
	excludeWorlds := shouldExcludeWorlds(opts)
	var total int64
	if err := fsperm.MkdirAll(destPath); err != nil {
		return 0, err
	}
	var walk func(src, dest, rel string) error
	walk = func(src, dest, rel string) error {
		entries, err := os.ReadDir(src)
		if err != nil {
			return err
		}
		for _, entry := range entries {
			if entry.Type()&os.ModeSymlink != 0 {
				return errSymlinkNotAllowed
			}
			srcPath := filepath.Join(src, entry.Name())
			dstPath := filepath.Join(dest, entry.Name())
			relPath := filepath.ToSlash(filepath.Join(rel, entry.Name()))
			if shouldIgnore(relPath, ignore) {
				continue
			}
			osRel := filepath.FromSlash(relPath)
			st, err := srcRoot.Lstat(osRel)
			if err != nil {
				if os.IsNotExist(err) {
					continue
				}
				return err
			}
			if st.Mode()&os.ModeSymlink != 0 {
				return errSymlinkNotAllowed
			}
			if st.IsDir() {
				if excludeWorlds && rel == "" && isWorldDir(srcPath) {
					continue
				}
				if err := fsperm.MkdirAll(dstPath); err != nil {
					return err
				}
				if err := walk(srcPath, dstPath, relPath); err != nil {
					if os.IsNotExist(err) {
						continue
					}
					return err
				}
			} else {
				written, err := copyFileFromRoot(srcRoot, osRel, dstPath)
				if err != nil {
					if os.IsNotExist(err) {
						continue
					}
					return err
				}
				total += written
			}
		}
		return nil
	}
	return total, walk(sourcePath, destPath, "")
}

func copyFileFromRoot(srcRoot *os.Root, rel, dst string) (int64, error) {
	st, err := srcRoot.Lstat(rel)
	if err != nil {
		return 0, err
	}
	if st.Mode()&os.ModeSymlink != 0 {
		return 0, errSymlinkNotAllowed
	}
	in, err := srcRoot.Open(rel)
	if err != nil {
		return 0, err
	}
	defer func() { _ = in.Close() }()
	if err := fsperm.MkdirAll(filepath.Dir(dst)); err != nil {
		return 0, err
	}
	out, err := fsperm.CreateFile(dst)
	if err != nil {
		return 0, err
	}
	n, copyErr := io.Copy(out, in)
	closeErr := out.Close()
	if copyErr != nil {
		return 0, copyErr
	}
	if closeErr != nil {
		return 0, closeErr
	}
	return n, nil
}

func shouldExcludeWorlds(opts *Options) bool {
	return opts != nil && opts.IncludeWorlds != nil && !*opts.IncludeWorlds
}

func ignorePatterns(opts *Options) []string {
	var patterns []string
	if shouldExcludeWorlds(opts) {
		patterns = append(patterns, "world/", "world_nether/", "world_the_end/")
	}
	if opts == nil || !opts.IncludeLogs {
		patterns = append(patterns, "logs/", "*.log")
	}
	if opts == nil || !opts.IncludeCache {
		patterns = append(patterns, "cache/", ".cache/", "tmp/", "temp/")
	}
	patterns = append(patterns, "server.pid", ".aelion-runtime.ae", "*.lock", ".tmp", "session.lock")
	return patterns
}

func shouldIgnore(relPath string, patterns []string) bool {
	for _, pattern := range patterns {
		if strings.HasSuffix(pattern, "/") {
			dir := strings.TrimSuffix(pattern, "/")
			if relPath == dir || strings.HasPrefix(relPath, pattern) {
				return true
			}
			continue
		}
		if strings.Contains(pattern, "*") {
			prefix := strings.TrimSuffix(pattern, "*")
			if strings.HasPrefix(relPath, prefix) || strings.HasSuffix(relPath, strings.TrimPrefix(pattern, "*")) {
				return true
			}
		} else if relPath == pattern || strings.HasPrefix(relPath, pattern) {
			return true
		}
	}
	return false
}

func isValidSnapshotID(snapshotID string) bool {
	if snapshotID == "" || snapshotID == "." || snapshotID == ".." {
		return false
	}
	if strings.ContainsAny(snapshotID, `/\`) || strings.ContainsRune(snapshotID, '\x00') || strings.Contains(snapshotID, "..") {
		return false
	}
	return true
}

func findExactSnapshotEntry(files []os.DirEntry, snapshotID string) (os.DirEntry, bool) {
	if !isValidSnapshotID(snapshotID) {
		return nil, false
	}
	tarName := snapshotID + ".tar.gz"
	for _, f := range files {
		if f.Name() == snapshotID || f.Name() == tarName {
			return f, true
		}
	}
	return nil, false
}

// RestoreSnapshot extracts the snapshot into a sibling staging directory first,
// verifies full extraction succeeds, and only then swaps the live server
// directory (with rollback if the swap fails).
func (m *Manager) RestoreSnapshot(serverID, snapshotID string) error {
	if err := paths.ValidateResourceID(serverID); err != nil {
		return fmt.Errorf("invalid server id: %w", err)
	}
	if m.checkServerRunning(serverID) {
		return errors.New("cannot restore snapshot while server is running; stop the server first")
	}
	m.mu.Lock()
	if m.inProgress == nil {
		m.inProgress = make(map[string]struct{})
	}
	if _, ok := m.inProgress[serverID]; ok {
		m.mu.Unlock()
		return errors.New("snapshot operation already in progress for this server")
	}
	m.inProgress[serverID] = struct{}{}
	m.mu.Unlock()
	defer func() {
		m.mu.Lock()
		delete(m.inProgress, serverID)
		m.mu.Unlock()
	}()

	snapshotDir := filepath.Join(config.C.Paths.Backups, serverID)
	serverPath := filepath.Join(config.C.Paths.Servers, serverID)
	files, err := os.ReadDir(snapshotDir)
	if err != nil {
		return err
	}
	entry, found := findExactSnapshotEntry(files, snapshotID)
	if !found {
		return fmt.Errorf("snapshot not found: %s", snapshotID)
	}
	snapshotFile := entry.Name()
	snapshotPath := filepath.Join(snapshotDir, snapshotFile)
	isCompressed := strings.HasSuffix(snapshotFile, ".tar.gz")
	log.Info("restoring snapshot", "serverId", serverID, "snapshotId", snapshotID)
	m.emitRestoreStarted(serverID, snapshotID)

	fail := func(err error) error {
		m.emitRestoreFailed(serverID, snapshotID, err)
		return err
	}

	serversRoot := filepath.Dir(serverPath)
	if err := fsperm.MkdirAll(serversRoot); err != nil {
		return fail(err)
	}
	stageDir, err := os.MkdirTemp(serversRoot, ".restore-stage-*")
	if err != nil {
		return fail(err)
	}
	cleanupStage := true
	defer func() {
		if cleanupStage {
			_ = os.RemoveAll(stageDir)
		}
	}()
	fsperm.ChmodDir(stageDir)

	var restoreErr error
	if isCompressed {
		restoreErr = extractTarGz(snapshotPath, stageDir)
	} else {
		_, restoreErr = m.copyDirectory(snapshotPath, stageDir, &Options{
			IncludeWorlds: boolPtr(true),
			IncludeLogs:   true,
			IncludeCache:  true,
		})
	}
	if restoreErr != nil {
		return fail(restoreErr)
	}

	// Atomically swap staged restore into place; roll back on swap error.
	if _, statErr := os.Lstat(serverPath); statErr == nil {
		backupPath := filepath.Join(serversRoot, fmt.Sprintf(".restore-prev-%s-%d", serverID, time.Now().UnixNano()))
		if err := os.Rename(serverPath, backupPath); err != nil {
			return fail(err)
		}
		if err := os.Rename(stageDir, serverPath); err != nil {
			_ = os.Rename(backupPath, serverPath)
			return fail(err)
		}
		cleanupStage = false
		_ = os.RemoveAll(backupPath)
	} else if os.IsNotExist(statErr) {
		if err := os.Rename(stageDir, serverPath); err != nil {
			return fail(err)
		}
		cleanupStage = false
	} else {
		return fail(statErr)
	}

	m.emitRestoreDone(serverID, snapshotID)
	log.Info("snapshot restored", "serverId", serverID)
	return nil
}

func extractTarGz(gzPath, destPath string) error {
	f, err := os.Open(gzPath)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	return archive.ExtractTarGz(f, destPath)
}

func (m *Manager) ListSnapshots(serverID string) ([]Info, error) {
	if err := paths.ValidateResourceID(serverID); err != nil {
		return nil, fmt.Errorf("invalid server id: %w", err)
	}
	snapshotDir := filepath.Join(config.C.Paths.Backups, serverID)
	entries, err := os.ReadDir(snapshotDir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var out []Info
	for _, entry := range entries {
		name := entry.Name()
		if strings.HasSuffix(name, ".tmp") || strings.HasSuffix(name, ".tmpdir") {
			continue
		}
		if entry.IsDir() && !strings.HasSuffix(name, ".tar.gz") {
			info, err := entry.Info()
			if err != nil {
				continue
			}
			out = append(out, Info{
				ID: name, ServerID: serverID, Timestamp: info.ModTime(),
				Size: info.Size(), Compressed: false, Path: filepath.Join(snapshotDir, name),
			})
			continue
		}
		if entry.Type().IsRegular() {
			isCompressed := strings.HasSuffix(name, ".tar.gz")
			id := name
			if isCompressed {
				id = strings.TrimSuffix(name, ".tar.gz")
			}
			info, err := entry.Info()
			if err != nil {
				continue
			}
			ts := info.ModTime()
			out = append(out, Info{
				ID: id, ServerID: serverID, Timestamp: ts, Size: info.Size(),
				Compressed: isCompressed, Path: filepath.Join(snapshotDir, name),
			})
		}
	}
	for i := 0; i < len(out); i++ {
		for j := i + 1; j < len(out); j++ {
			if out[j].Timestamp.After(out[i].Timestamp) {
				out[i], out[j] = out[j], out[i]
			}
		}
	}
	return out, nil
}

func (m *Manager) DeleteSnapshot(serverID, snapshotID string) error {
	if err := paths.ValidateResourceID(serverID); err != nil {
		return fmt.Errorf("invalid server id: %w", err)
	}
	snapshotDir := filepath.Join(config.C.Paths.Backups, serverID)
	entries, err := os.ReadDir(snapshotDir)
	if err != nil {
		return err
	}
	entry, found := findExactSnapshotEntry(entries, snapshotID)
	if !found {
		return fmt.Errorf("snapshot not found: %s", snapshotID)
	}
	path := filepath.Join(snapshotDir, entry.Name())
	if entry.IsDir() {
		err = os.RemoveAll(path)
	} else {
		err = os.Remove(path)
	}
	if err != nil {
		return err
	}
	log.Info("deleted snapshot", "snapshotId", snapshotID, "serverId", serverID)
	m.emitDeleted(serverID, snapshotID)
	return nil
}

func (m *Manager) GetSnapshotStats(serverID string) (count int, totalSize int64, err error) {
	snapshots, err := m.ListSnapshots(serverID)
	if err != nil {
		return 0, 0, err
	}
	for _, s := range snapshots {
		totalSize += s.Size
	}
	return len(snapshots), totalSize, nil
}

func (m *Manager) rotateSnapshots(serverID string) error {
	max := config.C.Backups.MaxBackups
	if max <= 0 {
		return nil
	}
	snapshots, err := m.ListSnapshots(serverID)
	if err != nil {
		return err
	}
	if len(snapshots) <= max {
		return nil
	}
	for _, s := range snapshots[max:] {
		if err := m.DeleteSnapshot(serverID, s.ID); err != nil {
			log.Error("failed to rotate snapshot", "id", s.ID, "error", err)
		}
	}
	return nil
}

func (m *Manager) StopAll() {
	m.mu.Lock()
	ids := make([]string, 0, len(m.schedules))
	for id := range m.schedules {
		ids = append(ids, id)
	}
	m.mu.Unlock()
	for _, id := range ids {
		m.StopAutoSnapshot(id)
	}
}

func boolPtr(v bool) *bool { return &v }
