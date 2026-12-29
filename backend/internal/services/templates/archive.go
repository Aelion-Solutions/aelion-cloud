// archive.go ports backend/services/templates/archive.ts.
package templates

import (
	"archive/tar"
	"compress/gzip"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

const (
	// maxRetainedPreviousArchives bounds disk usage in <template>/.archives by
	// keeping the active checksum archive plus at most 1 previous archive.
	maxRetainedPreviousArchives = 1

	// staleArchiveTempMaxAge is how old a leftover .archive-*.tmp file must be
	// before periodic/startup cleanup removes it (avoids deleting active builds).
	staleArchiveTempMaxAge = 10 * time.Minute
)

type archiveFlightCall struct {
	wg   sync.WaitGroup
	path string
	err  error
}

type archiveSingleflight struct {
	mu    sync.Mutex
	calls map[string]*archiveFlightCall
}

func (g *archiveSingleflight) do(key string, fn func() (string, error)) (string, error) {
	g.mu.Lock()
	if g.calls == nil {
		g.calls = make(map[string]*archiveFlightCall)
	}
	if c, ok := g.calls[key]; ok {
		g.mu.Unlock()
		c.wg.Wait()
		return c.path, c.err
	}
	c := &archiveFlightCall{}
	c.wg.Add(1)
	g.calls[key] = c
	g.mu.Unlock()

	c.path, c.err = fn()
	c.wg.Done()

	g.mu.Lock()
	delete(g.calls, key)
	g.mu.Unlock()
	return c.path, c.err
}

var buildArchiveFlight archiveSingleflight

// BuildTemplateArchive returns a cached .archives/<checksum>.tar.gz path.
// Concurrent callers for the same (templateID, checksum) share a single
// streaming build via singleflight, write atomically through a temp file +
// os.Rename, use fast gzip compression (BestSpeed), and prune older archives.
func BuildTemplateArchive(templateID, checksum string) (string, error) {
	if checksum == "" {
		return "", nil
	}
	if templateID == "" || strings.Contains(templateID, "..") || strings.ContainsAny(templateID, `/\`+"\x00") || filepath.Base(templateID) != templateID {
		return "", fmt.Errorf("invalid template id")
	}
	if strings.Contains(checksum, "..") || strings.ContainsAny(checksum, `/\`+"\x00") || filepath.Base(checksum) != checksum {
		return "", fmt.Errorf("invalid template checksum")
	}
	rootAbs, err := filepath.Abs(StorageDir)
	if err != nil {
		return "", err
	}
	templatePath := filepath.Clean(filepath.Join(rootAbs, filepath.Base(templateID)))
	if !strings.HasPrefix(templatePath, rootAbs+string(filepath.Separator)) {
		return "", fmt.Errorf("invalid template path")
	}
	archiveDir := filepath.Clean(filepath.Join(templatePath, ".archives"))
	if !strings.HasPrefix(archiveDir, templatePath+string(filepath.Separator)) {
		return "", fmt.Errorf("invalid archive directory")
	}
	archivePath := filepath.Clean(filepath.Join(archiveDir, filepath.Base(checksum)+".tar.gz"))
	if !strings.HasPrefix(archivePath, archiveDir+string(filepath.Separator)) {
		return "", fmt.Errorf("invalid archive path")
	}

	if _, err := os.Stat(templatePath); err != nil {
		return "", fmt.Errorf("template directory not found: %w", err)
	}
	if _, err := os.Stat(archivePath); err == nil {
		return archivePath, nil
	}

	flightKey := templatePath + ":" + checksum
	return buildArchiveFlight.do(flightKey, func() (string, error) {
		mu := lockTemplate(templateID)
		mu.RLock()
		defer mu.RUnlock()
		if _, err := os.Stat(archivePath); err == nil {
			return archivePath, nil
		}
		return buildTemplateArchiveAtomic(templateID, checksum, templatePath, archiveDir, archivePath)
	})
}

func buildTemplateArchiveAtomic(templateID, checksum, templatePath, archiveDir, archivePath string) (string, error) {
	entries, err := collectArchiveEntries(templatePath, "")
	if err != nil {
		return "", err
	}
	if len(entries) == 0 {
		return "", nil
	}
	if err := os.MkdirAll(archiveDir, 0o755); err != nil {
		return "", err
	}

	tmpFile, err := os.CreateTemp(archiveDir, ".archive-"+filepath.Base(checksum)+"-*.tmp")
	if err != nil {
		return "", err
	}
	tmpPath := tmpFile.Name()
	cleanupTmp := true
	defer func() {
		if cleanupTmp {
			_ = os.Remove(tmpPath)
		}
	}()

	gz, err := gzip.NewWriterLevel(tmpFile, gzip.BestSpeed)
	if err != nil {
		_ = tmpFile.Close()
		return "", err
	}
	tw := tar.NewWriter(gz)
	copyBuf := make([]byte, 32*1024)
	if err := writeArchiveEntries(tw, templatePath, entries, copyBuf); err != nil {
		_ = tw.Close()
		_ = gz.Close()
		_ = tmpFile.Close()
		return "", err
	}
	if err := tw.Close(); err != nil {
		_ = gz.Close()
		_ = tmpFile.Close()
		return "", err
	}
	if err := gz.Close(); err != nil {
		_ = tmpFile.Close()
		return "", err
	}
	if err := tmpFile.Close(); err != nil {
		return "", err
	}
	if err := os.Rename(tmpPath, archivePath); err != nil {
		return "", err
	}
	cleanupTmp = false
	PruneTemplateArchives(templateID, checksum, maxRetainedPreviousArchives)
	return archivePath, nil
}

func writeArchiveEntries(tw *tar.Writer, templatePath string, entries []string, copyBuf []byte) error {
	for _, rel := range entries {
		full := filepath.Clean(filepath.Join(templatePath, filepath.FromSlash(rel)))
		if !strings.HasPrefix(full, templatePath+string(filepath.Separator)) {
			return fmt.Errorf("invalid archive entry path")
		}
		info, err := os.Lstat(full)
		if err != nil {
			return err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			continue
		}
		hdr, err := tar.FileInfoHeader(info, "")
		if err != nil {
			return err
		}
		hdr.Name = rel
		if err := tw.WriteHeader(hdr); err != nil {
			return err
		}
		if info.IsDir() {
			continue
		}
		f, err := os.Open(full)
		if err != nil {
			return err
		}
		_, copyErr := io.CopyBuffer(tw, f, copyBuf)
		_ = f.Close()
		if copyErr != nil {
			return copyErr
		}
	}
	return nil
}

// PruneTemplateArchives removes superseded .tar.gz archives inside
// <StorageDir>/<templateID>/.archives, keeping <keepChecksum>.tar.gz (when
// non-empty) plus at most maxPrevious most-recently-modified older archives,
// and cleaning up stale temp files. Returns the count of removed files.
func PruneTemplateArchives(templateID, keepChecksum string, maxPrevious int) int {
	if templateID == "" || strings.Contains(templateID, "..") || strings.ContainsAny(templateID, `/\`+"\x00") || filepath.Base(templateID) != templateID {
		return 0
	}
	rootAbs, err := filepath.Abs(StorageDir)
	if err != nil {
		return 0
	}
	archiveDir := filepath.Clean(filepath.Join(rootAbs, filepath.Base(templateID), ".archives"))
	if !strings.HasPrefix(archiveDir, rootAbs+string(filepath.Separator)) {
		return 0
	}
	return pruneArchiveDir(archiveDir, keepChecksum, maxPrevious, staleArchiveTempMaxAge)
}

// CleanupOrphanArchives scans all template directories under storageDir on
// startup and removes orphaned temp files and excess historical archives so
// .archives never leaks disk or kernel page cache across restarts.
func CleanupOrphanArchives(storageDir string) int {
	if strings.TrimSpace(storageDir) == "" {
		return 0
	}
	entries, err := os.ReadDir(storageDir)
	if err != nil {
		return 0
	}
	removed := 0
	for _, entry := range entries {
		if !entry.IsDir() || strings.HasPrefix(entry.Name(), ".") {
			continue
		}
		archiveDir := filepath.Join(storageDir, entry.Name(), ".archives")
		// Keep at most 2 newest archives (current + 1 previous) and remove all leftover temp files.
		removed += pruneArchiveDir(archiveDir, "", maxRetainedPreviousArchives+1, 0)
	}
	return removed
}

func pruneArchiveDir(archiveDir, keepChecksum string, maxKeepOthers int, tempMaxAge time.Duration) int {
	entries, err := os.ReadDir(archiveDir)
	if err != nil {
		return 0
	}
	if maxKeepOthers < 0 {
		maxKeepOthers = 0
	}
	keepName := ""
	if keepChecksum != "" {
		keepName = filepath.Base(keepChecksum) + ".tar.gz"
	}

	type archiveEntry struct {
		name    string
		modTime time.Time
	}
	saved := savedRevisionChecksums(archiveDir)
	var others []archiveEntry
	removed := 0
	now := time.Now()

	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		fullPath := filepath.Join(archiveDir, name)
		if strings.HasSuffix(name, ".tmp") {
			info, statErr := entry.Info()
			if statErr == nil && (tempMaxAge <= 0 || now.Sub(info.ModTime()) >= tempMaxAge) {
				if os.Remove(fullPath) == nil {
					removed++
				}
			}
			continue
		}
		if !strings.HasSuffix(name, ".tar.gz") {
			continue
		}
		if keepName != "" && name == keepName {
			continue
		}
		if _, needed := saved[strings.TrimSuffix(name, ".tar.gz")]; needed {
			continue
		}
		modTime := time.Time{}
		if info, statErr := entry.Info(); statErr == nil {
			modTime = info.ModTime()
		}
		others = append(others, archiveEntry{name: name, modTime: modTime})
	}

	sort.Slice(others, func(i, j int) bool {
		if others[i].modTime.Equal(others[j].modTime) {
			return others[i].name > others[j].name
		}
		return others[i].modTime.After(others[j].modTime)
	})

	for i := maxKeepOthers; i < len(others); i++ {
		if os.Remove(filepath.Join(archiveDir, others[i].name)) == nil {
			removed++
		}
	}
	return removed
}

func collectArchiveEntries(templatePath, relativePath string) ([]string, error) {
	rootAbs, err := filepath.Abs(StorageDir)
	if err != nil {
		return nil, err
	}
	cleanDir, err := filepath.Abs(templatePath)
	if err != nil || !strings.HasPrefix(cleanDir, rootAbs+string(filepath.Separator)) {
		return nil, fmt.Errorf("invalid template path")
	}
	entries, err := os.ReadDir(cleanDir)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, entry := range entries {
		if entry.Type()&os.ModeSymlink != 0 {
			continue
		}
		if _, hidden := HiddenTemplateEntries[entry.Name()]; hidden || strings.HasPrefix(entry.Name(), ".extract-staging-") {
			continue
		}
		rel := entry.Name()
		if relativePath != "" {
			rel = relativePath + "/" + entry.Name()
		}
		rel = filepath.ToSlash(rel)
		if entry.IsDir() {
			out = append(out, rel)
			nested, err := collectArchiveEntries(filepath.Join(cleanDir, entry.Name()), rel)
			if err != nil {
				return nil, err
			}
			out = append(out, nested...)
			continue
		}
		out = append(out, rel)
	}
	return out, nil
}
