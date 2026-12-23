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

	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/config"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/fsperm"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/paths"
)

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
	IncludeWorlds bool
	IncludeLogs   bool
	IncludeCache  bool
}

type Manager struct {
	mu               sync.Mutex
	schedules        map[string]*time.Ticker
	scheduleStop     map[string]chan struct{}
	inProgress       map[string]struct{}
	onStarted        func(serverID, serverName string)
	onCompleted      func(Info)
	onFailed         func(serverID string, err error)
	onRestoreStarted func(serverID, snapshotID string)
	onRestoreDone    func(serverID, snapshotID string)
	onRestoreFailed  func(serverID, snapshotID string, err error)
	onDeleted        func(serverID, snapshotID string)
}

var Default = &Manager{
	schedules:    make(map[string]*time.Ticker),
	scheduleStop: make(map[string]chan struct{}),
	inProgress:   make(map[string]struct{}),
}

func (m *Manager) SetHandlers(
	onStarted func(string, string),
	onCompleted func(Info),
	onFailed func(string, error),
) {
	m.onStarted = onStarted
	m.onCompleted = onCompleted
	m.onFailed = onFailed
}

func (m *Manager) StartAutoSnapshot(serverID, serverName string, interval time.Duration) {
	m.StopAutoSnapshot(serverID)
	stop := make(chan struct{})
	ticker := time.NewTicker(interval)
	m.mu.Lock()
	m.schedules[serverID] = ticker
	m.scheduleStop[serverID] = stop
	m.mu.Unlock()

	go func() {
		for {
			select {
			case <-ticker.C:
				log.Info("running automatic snapshot", "serverId", serverID)
				if _, err := m.CreateSnapshot(serverID, serverName, &Options{Compress: boolPtr(true)}); err != nil {
					log.Error("automatic snapshot failed", "serverId", serverID, "error", err)
					if m.onFailed != nil {
						m.onFailed(serverID, err)
					}
				}
			case <-stop:
				return
			}
		}
	}()
	log.Info("automatic snapshot scheduled", "serverId", serverID, "interval", interval)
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
	m.mu.Lock()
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

	if m.onStarted != nil {
		m.onStarted(serverID, serverName)
	}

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
		size, err = m.copyDirectory(serverPath, snapshotPath, opts)
	}
	if err != nil {
		return nil, err
	}

	info := &Info{
		ID: snapshotID, ServerID: serverID, ServerName: serverName,
		Timestamp: ts, Size: size, Compressed: compress, Path: snapshotPath,
	}
	_ = m.rotateSnapshots(serverID)
	if m.onCompleted != nil {
		m.onCompleted(*info)
	}
	log.Info("snapshot created", "serverId", serverID, "path", snapshotPath, "sizeMB", float64(size)/(1024*1024))
	return info, nil
}

func (m *Manager) createCompressedArchive(sourcePath, archivePath string, opts *Options) (int64, error) {
	tmpDir := archivePath + ".tmpdir"
	if _, err := m.copyDirectory(sourcePath, tmpDir, opts); err != nil {
		return 0, err
	}
	defer func() { _ = os.RemoveAll(tmpDir) }()

	f, err := fsperm.CreateFile(archivePath)
	if err != nil {
		return 0, err
	}
	defer func() { _ = f.Close() }()
	gw := gzip.NewWriter(f)
	tw := tar.NewWriter(gw)
	if err := addToTar(tw, tmpDir, ""); err != nil {
		_ = tw.Close()
		_ = gw.Close()
		return 0, err
	}
	if err := tw.Close(); err != nil {
		return 0, err
	}
	if err := gw.Close(); err != nil {
		return 0, err
	}
	st, err := os.Stat(archivePath)
	if err != nil {
		return 0, err
	}
	return st.Size(), nil
}

func addToTar(tw *tar.Writer, root, base string) error {
	return filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		if rel == "." {
			return nil
		}
		rel = filepath.ToSlash(rel)
		hdr, err := tar.FileInfoHeader(info, "")
		if err != nil {
			return err
		}
		hdr.Name = rel
		if err := tw.WriteHeader(hdr); err != nil {
			return err
		}
		if info.IsDir() {
			return nil
		}
		f, err := os.Open(path)
		if err != nil {
			return err
		}
		defer func() { _ = f.Close() }()
		_, err = io.Copy(tw, f)
		return err
	})
}

func (m *Manager) copyDirectory(sourcePath, destPath string, opts *Options) (int64, error) {
	ignore := ignorePatterns(opts)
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
			srcPath := filepath.Join(src, entry.Name())
			destPath := filepath.Join(dest, entry.Name())
			relPath := filepath.ToSlash(filepath.Join(rel, entry.Name()))
			if shouldIgnore(relPath, ignore) {
				continue
			}
			if entry.IsDir() {
				if err := fsperm.MkdirAll(destPath); err != nil {
					return err
				}
				if err := walk(srcPath, destPath, relPath); err != nil {
					return err
				}
			} else {
				if err := copyFile(srcPath, destPath); err != nil {
					return err
				}
				st, _ := os.Stat(srcPath)
				if st != nil {
					total += st.Size()
				}
			}
		}
		return nil
	}
	return total, walk(sourcePath, destPath, "")
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer func() { _ = in.Close() }()
	if err := fsperm.MkdirAll(filepath.Dir(dst)); err != nil {
		return err
	}
	out, err := fsperm.CreateFile(dst)
	if err != nil {
		return err
	}
	defer func() { _ = out.Close() }()
	_, err = io.Copy(out, in)
	return err
}

func ignorePatterns(opts *Options) []string {
	var patterns []string
	if opts == nil || !opts.IncludeLogs {
		patterns = append(patterns, "logs/", "*.log")
	}
	if opts == nil || !opts.IncludeCache {
		patterns = append(patterns, "cache/", ".cache/", "tmp/", "temp/")
	}
	patterns = append(patterns, "server.pid", "*.lock", ".tmp", "session.lock")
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

func (m *Manager) RestoreSnapshot(serverID, snapshotID string) error {
	snapshotDir := filepath.Join(config.C.Paths.Backups, serverID)
	serverPath := filepath.Join(config.C.Paths.Servers, serverID)
	files, err := os.ReadDir(snapshotDir)
	if err != nil {
		return err
	}
	var snapshotFile string
	for _, f := range files {
		if strings.HasPrefix(f.Name(), snapshotID) {
			snapshotFile = f.Name()
			break
		}
	}
	if snapshotFile == "" {
		return fmt.Errorf("snapshot not found: %s", snapshotID)
	}
	snapshotPath := filepath.Join(snapshotDir, snapshotFile)
	isCompressed := strings.HasSuffix(snapshotFile, ".tar.gz")
	log.Info("restoring snapshot", "serverId", serverID, "snapshotId", snapshotID)
	if m.onRestoreStarted != nil {
		m.onRestoreStarted(serverID, snapshotID)
	}
	_ = os.RemoveAll(serverPath)
	if err := fsperm.MkdirAll(serverPath); err != nil {
		if m.onRestoreFailed != nil {
			m.onRestoreFailed(serverID, snapshotID, err)
		}
		return err
	}
	var restoreErr error
	if isCompressed {
		restoreErr = extractTarGz(snapshotPath, serverPath)
	} else {
		_, restoreErr = m.copyDirectory(snapshotPath, serverPath, &Options{IncludeLogs: true, IncludeCache: true})
	}
	if restoreErr != nil {
		if m.onRestoreFailed != nil {
			m.onRestoreFailed(serverID, snapshotID, restoreErr)
		}
		return restoreErr
	}
	if m.onRestoreDone != nil {
		m.onRestoreDone(serverID, snapshotID)
	}
	log.Info("snapshot restored", "serverId", serverID)
	return nil
}

func extractTarGz(gzPath, destPath string) error {
	f, err := os.Open(gzPath)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	gr, err := gzip.NewReader(f)
	if err != nil {
		return err
	}
	defer func() { _ = gr.Close() }()
	tr := tar.NewReader(gr)
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		target, err := paths.JoinUnderPath(destPath, hdr.Name)
		if err != nil {
			return fmt.Errorf("invalid tar path: %s: %w", hdr.Name, err)
		}
		switch hdr.Typeflag {
		case tar.TypeDir:
			if err := fsperm.MkdirAll(target); err != nil {
				return err
			}
		case tar.TypeReg:
			if err := fsperm.MkdirAll(filepath.Dir(target)); err != nil {
				return err
			}
			out, err := fsperm.CreateFile(target)
			if err != nil {
				return err
			}
			if _, err := io.Copy(out, tr); err != nil {
				_ = out.Close()
				return err
			}
			_ = out.Close()
		}
	}
}

func (m *Manager) ListSnapshots(serverID string) ([]Info, error) {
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
		if entry.IsDir() && !strings.HasSuffix(entry.Name(), ".tar.gz") {
			info, err := entry.Info()
			if err != nil {
				continue
			}
			out = append(out, Info{
				ID: entry.Name(), ServerID: serverID, Timestamp: info.ModTime(),
				Size: info.Size(), Compressed: false, Path: filepath.Join(snapshotDir, entry.Name()),
			})
			continue
		}
		if entry.Type().IsRegular() {
			name := entry.Name()
			isCompressed := strings.HasSuffix(name, ".tar.gz")
			id := name
			if isCompressed {
				id = strings.TrimSuffix(name, ".tar.gz")
			}
			info, _ := entry.Info()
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
	snapshotDir := filepath.Join(config.C.Paths.Backups, serverID)
	entries, err := os.ReadDir(snapshotDir)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), snapshotID) {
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
			if m.onDeleted != nil {
				m.onDeleted(serverID, snapshotID)
			}
			return nil
		}
	}
	return fmt.Errorf("snapshot not found: %s", snapshotID)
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
