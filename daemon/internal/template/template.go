package template

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/archive"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/config"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/fsperm"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/paths"
)

var errEmptyTemplateID = errors.New("template id is required")

type CachedTemplateFile struct {
	Path        string `json:"path"`
	Size        int64  `json:"size"`
	Checksum    string `json:"checksum"`
	IsDirectory bool   `json:"isDirectory,omitempty"`
	MimeType    string `json:"mimeType,omitempty"`
	UploadedAt  string `json:"uploadedAt,omitempty"`
}

type CachedTemplateManifest struct {
	TemplateID    string               `json:"templateId"`
	TemplateName  string               `json:"templateName"`
	Version       string               `json:"version"`
	Files         []CachedTemplateFile `json:"files"`
	TotalSize     int64                `json:"totalSize"`
	Checksum      string               `json:"checksum"`
	EntryPointJar string               `json:"entryPointJar,omitempty"`
	GeneratedAt   string               `json:"generatedAt"`
}

type SyncProgress struct {
	TemplateID      string
	Stage           string
	Progress        int
	Message         string
	FilesDownloaded int
	TotalFiles      int
}

type ProgressHandler func(SyncProgress)

type refTemplateRWMutex struct {
	mu   sync.RWMutex
	refs int
}

type Manager struct {
	mu             sync.Mutex
	cbMu           sync.RWMutex
	syncInProgress map[string]struct{}
	keyLocks       map[string]*refTemplateRWMutex
	onProgress     ProgressHandler
}

var Default = &Manager{
	syncInProgress: make(map[string]struct{}),
	keyLocks:       make(map[string]*refTemplateRWMutex),
}

// acquireTemplateLock returns a ref-counted per-template RWMutex and a release
// callback that evicts idle entries from keyLocks so the map stays bounded.
func (m *Manager) acquireTemplateLock(templateID string) (*refTemplateRWMutex, func()) {
	m.mu.Lock()
	if m.keyLocks == nil {
		m.keyLocks = make(map[string]*refTemplateRWMutex)
	}
	lk, ok := m.keyLocks[templateID]
	if !ok {
		lk = &refTemplateRWMutex{}
		m.keyLocks[templateID] = lk
	}
	lk.refs++
	m.mu.Unlock()

	return lk, func() {
		m.mu.Lock()
		lk.refs--
		if lk.refs == 0 && m.keyLocks[templateID] == lk {
			delete(m.keyLocks, templateID)
		}
		m.mu.Unlock()
	}
}

// WithTemplateReadLock runs fn while holding the per-template read lock so
// concurrent commitStagedTemplate or DeleteTemplate swaps cannot race readers
// (e.g. ApplyTemplateToServer / restoreTemplateWorldDirs).
func (m *Manager) WithTemplateReadLock(templateID string, fn func() error) error {
	templateID = strings.TrimSpace(templateID)
	if templateID == "" {
		return fn()
	}
	lk, release := m.acquireTemplateLock(templateID)
	defer release()
	lk.mu.RLock()
	defer lk.mu.RUnlock()
	return fn()
}

// SyncTemplateStream syncs a template by streaming each file directly into a
// staging directory via fetchFile while verifying SHA-256 on the fly, avoiding
// whole-template RAM buffering.
func (m *Manager) SyncTemplateStream(manifest CachedTemplateManifest, fetchFile func(relPath string, dst io.Writer) error) SyncResult {
	return m.withSyncLock(manifest, func(templateID, templatePath string) SyncResult {
		m.emitProgress(SyncProgress{TemplateID: templateID, Stage: "manifest", Progress: 0, Message: "Starting template sync..."})

		if len(manifest.Files) == 0 {
			if st, err := os.Stat(templatePath); err == nil && st.IsDir() {
				lk, release := m.acquireTemplateLock(templateID)
				lk.mu.Lock()
				res := m.saveManifestAtomic(templateID, templatePath, manifest, 0)
				lk.mu.Unlock()
				release()
				return res
			}
		}

		stageDir, err := createStagingDir(templateID)
		if err != nil {
			return m.fail(templateID, err)
		}
		defer func() {
			if stageDir != "" {
				_ = os.RemoveAll(stageDir)
			}
		}()

		m.emitProgress(SyncProgress{TemplateID: templateID, Stage: "downloading", Progress: 10, Message: "Streaming template files..."})
		filesWritten := 0
		total := len(manifest.Files)
		for _, file := range manifest.Files {
			targetPath, err := paths.JoinUnderPath(stageDir, file.Path)
			if err != nil {
				return m.fail(templateID, fmt.Errorf("invalid template file path %q: %w", file.Path, err))
			}
			if file.IsDirectory {
				if err := fsperm.MkdirAll(targetPath); err != nil {
					return m.fail(templateID, err)
				}
				continue
			}
			if err := fsperm.MkdirAll(filepath.Dir(targetPath)); err != nil {
				return m.fail(templateID, err)
			}
			out, err := fsperm.CreateFile(targetPath)
			if err != nil {
				return m.fail(templateID, err)
			}
			hasher := sha256.New()
			fetchErr := fetchFile(file.Path, io.MultiWriter(out, hasher))
			closeErr := out.Close()
			if fetchErr != nil {
				return m.fail(templateID, fetchErr)
			}
			if closeErr != nil {
				return m.fail(templateID, closeErr)
			}
			if strings.TrimSpace(file.Checksum) == "" {
				return m.fail(templateID, fmt.Errorf("missing checksum for %s", file.Path))
			}
			if sum := hex.EncodeToString(hasher.Sum(nil)); sum != file.Checksum {
				return m.fail(templateID, fmt.Errorf("checksum mismatch for %s", file.Path))
			}
			filesWritten++
			progress := 10
			if total > 0 {
				progress = 10 + (filesWritten*80)/total
			}
			m.emitProgress(SyncProgress{
				TemplateID: templateID, Stage: "downloading", Progress: progress,
				Message:         fmt.Sprintf("Writing files... %d/%d", filesWritten, total),
				FilesDownloaded: filesWritten, TotalFiles: total,
			})
		}

		res := m.commitStagedTemplate(templateID, stageDir, templatePath, manifest, total)
		if res.Success {
			stageDir = ""
		}
		return res
	})
}

func (m *Manager) isSyncing(templateID string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	_, ok := m.syncInProgress[templateID]
	return ok
}

func (m *Manager) SetProgressHandler(h ProgressHandler) {
	m.cbMu.Lock()
	m.onProgress = h
	m.cbMu.Unlock()
}

func (m *Manager) emitProgress(p SyncProgress) {
	m.cbMu.RLock()
	fn := m.onProgress
	m.cbMu.RUnlock()
	if fn != nil {
		fn(p)
	}
	log.Debug("template sync progress", "templateId", p.TemplateID, "stage", p.Stage, "progress", p.Progress, "message", p.Message)
}

type SyncResult struct {
	Success bool
	Error   string
}

func (m *Manager) SyncTemplate(manifest CachedTemplateManifest, fileData map[string][]byte) SyncResult {
	return m.withSyncLock(manifest, func(templateID, templatePath string) SyncResult {
		m.emitProgress(SyncProgress{TemplateID: templateID, Stage: "manifest", Progress: 0, Message: "Starting template sync..."})

		// Manifest-only sync (no file entries) on an already-existing template
		// directory updates .manifest.ae atomically in-place without wiping files.
		if len(manifest.Files) == 0 {
			if st, err := os.Stat(templatePath); err == nil && st.IsDir() {
				lk, release := m.acquireTemplateLock(templateID)
				lk.mu.Lock()
				res := m.saveManifestAtomic(templateID, templatePath, manifest, 0)
				lk.mu.Unlock()
				release()
				return res
			}
		}

		stageDir, err := createStagingDir(templateID)
		if err != nil {
			return m.fail(templateID, err)
		}
		defer func() {
			if stageDir != "" {
				_ = os.RemoveAll(stageDir)
			}
		}()

		m.emitProgress(SyncProgress{TemplateID: templateID, Stage: "downloading", Progress: 10, Message: "Writing template files..."})
		filesWritten := 0
		total := len(manifest.Files)
		for _, file := range manifest.Files {
			targetPath, err := paths.JoinUnderPath(stageDir, file.Path)
			if err != nil {
				return m.fail(templateID, fmt.Errorf("invalid template file path %q: %w", file.Path, err))
			}
			if file.IsDirectory {
				if err := fsperm.MkdirAll(targetPath); err != nil {
					return m.fail(templateID, err)
				}
				continue
			}
			data, ok := fileData[file.Path]
			if !ok {
				return m.fail(templateID, fmt.Errorf("missing file data for: %s", file.Path))
			}
			if err := fsperm.MkdirAll(filepath.Dir(targetPath)); err != nil {
				return m.fail(templateID, err)
			}
			if err := fsperm.WriteFile(targetPath, data); err != nil {
				return m.fail(templateID, err)
			}
			if err := m.verifyChecksum(templateID, targetPath, file.Checksum, file.Path); err != nil {
				return *err
			}
			filesWritten++
			progress := 10
			if total > 0 {
				progress = 10 + (filesWritten*80)/total
			}
			m.emitProgress(SyncProgress{
				TemplateID: templateID, Stage: "downloading", Progress: progress,
				Message:         fmt.Sprintf("Writing files... %d/%d", filesWritten, total),
				FilesDownloaded: filesWritten, TotalFiles: total,
			})
		}

		res := m.commitStagedTemplate(templateID, stageDir, templatePath, manifest, total)
		if res.Success {
			stageDir = ""
		}
		return res
	})
}

func (m *Manager) saveManifestAtomic(templateID, templatePath string, manifest CachedTemplateManifest, totalFiles int) SyncResult {
	m.emitProgress(SyncProgress{TemplateID: templateID, Stage: "verifying", Progress: 90, Message: "Saving manifest..."})
	raw, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return m.fail(templateID, err)
	}
	tmp, err := os.CreateTemp(templatePath, ".manifest-*.tmp")
	if err != nil {
		return m.fail(templateID, err)
	}
	tmpPath := tmp.Name()
	if _, err := tmp.Write(raw); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpPath)
		return m.fail(templateID, err)
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpPath)
		return m.fail(templateID, err)
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return m.fail(templateID, err)
	}
	fsperm.ChmodFile(tmpPath)
	if err := os.Rename(tmpPath, filepath.Join(templatePath, ".manifest.ae")); err != nil {
		_ = os.Remove(tmpPath)
		return m.fail(templateID, err)
	}
	m.emitProgress(SyncProgress{TemplateID: templateID, Stage: "complete", Progress: 100, Message: fmt.Sprintf("Template synced successfully: %s", manifest.TemplateName)})
	log.Info("template synced", "name", manifest.TemplateName, "id", templateID, "files", totalFiles)
	return SyncResult{Success: true}
}

func (m *Manager) SyncTemplateFromArchive(manifest CachedTemplateManifest, reader io.Reader) SyncResult {
	return m.withSyncLock(manifest, func(templateID, templatePath string) SyncResult {
		m.emitProgress(SyncProgress{TemplateID: templateID, Stage: "manifest", Progress: 0, Message: "Starting archive sync..."})

		stageDir, err := createStagingDir(templateID)
		if err != nil {
			return m.fail(templateID, err)
		}
		defer func() {
			if stageDir != "" {
				_ = os.RemoveAll(stageDir)
			}
		}()

		m.emitProgress(SyncProgress{TemplateID: templateID, Stage: "downloading", Progress: 20, Message: "Extracting archive..."})
		if err := archive.ExtractTarGz(reader, stageDir); err != nil {
			return m.fail(templateID, err)
		}

		m.emitProgress(SyncProgress{TemplateID: templateID, Stage: "verifying", Progress: 80, Message: "Verifying files..."})
		total := 0
		manifestFiles := make(map[string]struct{}, len(manifest.Files))
		for _, file := range manifest.Files {
			targetPath, err := paths.JoinUnderPath(stageDir, file.Path)
			if err != nil {
				return m.fail(templateID, fmt.Errorf("invalid template file path %q: %w", file.Path, err))
			}
			if file.IsDirectory {
				if err := fsperm.MkdirAll(targetPath); err != nil {
					return m.fail(templateID, err)
				}
				continue
			}
			if strings.TrimSpace(file.Checksum) == "" {
				return m.fail(templateID, fmt.Errorf("missing checksum for %s", file.Path))
			}
			total++
			if _, err := os.Stat(targetPath); err != nil {
				return m.fail(templateID, fmt.Errorf("missing file after extract: %s", file.Path))
			}
			if err := m.verifyChecksum(templateID, targetPath, file.Checksum, file.Path); err != nil {
				return *err
			}
			if rel, relErr := filepath.Rel(stageDir, targetPath); relErr == nil {
				manifestFiles[filepath.ToSlash(rel)] = struct{}{}
			}
		}
		if err := verifyNoUnmanifestedFiles(stageDir, manifestFiles); err != nil {
			return m.fail(templateID, err)
		}

		res := m.commitStagedTemplate(templateID, stageDir, templatePath, manifest, total)
		if res.Success {
			stageDir = ""
		}
		return res
	})
}

func createStagingDir(templateID string) (string, error) {
	templatesRoot := config.C.Paths.Templates
	if err := fsperm.MkdirAll(templatesRoot); err != nil {
		return "", err
	}
	stageDir, err := os.MkdirTemp(templatesRoot, ".stage-"+templateID+"-*")
	if err != nil {
		return "", err
	}
	fsperm.ChmodDir(stageDir)
	return stageDir, nil
}

func (m *Manager) commitStagedTemplate(templateID, stageDir, templatePath string, manifest CachedTemplateManifest, totalFiles int) SyncResult {
	m.emitProgress(SyncProgress{TemplateID: templateID, Stage: "verifying", Progress: 90, Message: "Saving manifest..."})
	manifestPath := filepath.Join(stageDir, ".manifest.ae")
	raw, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return m.fail(templateID, err)
	}
	if err := fsperm.WriteFile(manifestPath, raw); err != nil {
		return m.fail(templateID, err)
	}

	lk, release := m.acquireTemplateLock(templateID)
	lk.mu.Lock()
	oldDir, swapErr := swapDirAtomic(stageDir, templatePath, config.C.Paths.Templates, ".old-"+templateID+"-*")
	lk.mu.Unlock()
	release()
	if swapErr != nil {
		return m.fail(templateID, swapErr)
	}
	if oldDir != "" {
		_ = os.RemoveAll(oldDir)
	}

	m.emitProgress(SyncProgress{TemplateID: templateID, Stage: "complete", Progress: 100, Message: fmt.Sprintf("Template synced successfully: %s", manifest.TemplateName)})
	log.Info("template synced", "name", manifest.TemplateName, "id", templateID, "files", totalFiles)
	return SyncResult{Success: true}
}

func swapDirAtomic(stageDir, dest, parentDir, oldPattern string) (string, error) {
	var oldDir string
	if _, err := os.Lstat(dest); err == nil {
		backupDir, err := os.MkdirTemp(parentDir, oldPattern)
		if err != nil {
			return "", err
		}
		_ = os.Remove(backupDir)
		if err := os.Rename(dest, backupDir); err != nil {
			return "", err
		}
		oldDir = backupDir
	}
	if err := os.Rename(stageDir, dest); err != nil {
		if oldDir != "" {
			_ = os.Rename(oldDir, dest)
		}
		return "", err
	}
	return oldDir, nil
}

func verifyNoUnmanifestedFiles(stageDir string, allowed map[string]struct{}) error {
	return filepath.WalkDir(stageDir, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(stageDir, path)
		if err != nil {
			return err
		}
		norm := filepath.ToSlash(rel)
		if _, ok := allowed[norm]; !ok {
			return fmt.Errorf("archive contains unmanifested file: %s", norm)
		}
		return nil
	})
}

// IsValidTemplateID reports whether id is a safe single-segment template identifier.
func IsValidTemplateID(id string) bool {
	return isValidTemplateID(id)
}

func isValidTemplateID(id string) bool {
	return paths.ValidateResourceID(id) == nil
}

func (m *Manager) withSyncLock(manifest CachedTemplateManifest, fn func(templateID, templatePath string) SyncResult) SyncResult {
	templateID := strings.TrimSpace(manifest.TemplateID)
	if templateID == "" {
		return SyncResult{Success: false, Error: errEmptyTemplateID.Error()}
	}
	if !isValidTemplateID(templateID) {
		return SyncResult{Success: false, Error: "invalid template id"}
	}
	manifest.TemplateID = templateID
	m.mu.Lock()
	if m.syncInProgress == nil {
		m.syncInProgress = make(map[string]struct{})
	}
	if _, ok := m.syncInProgress[templateID]; ok {
		m.mu.Unlock()
		return SyncResult{Success: false, Error: "sync already in progress"}
	}
	m.syncInProgress[templateID] = struct{}{}
	m.mu.Unlock()

	defer func() {
		m.mu.Lock()
		delete(m.syncInProgress, templateID)
		m.mu.Unlock()
	}()

	templatePath := filepath.Join(config.C.Paths.Templates, templateID)
	return fn(templateID, templatePath)
}

func (m *Manager) verifyChecksum(templateID, filePath, expected, relativePath string) *SyncResult {
	sum, err := fileChecksum(filePath)
	if err != nil {
		r := m.fail(templateID, err)
		return &r
	}
	if sum != expected {
		r := m.fail(templateID, fmt.Errorf("checksum mismatch for %s", relativePath))
		return &r
	}
	return nil
}

func (m *Manager) saveManifest(templateID, templatePath string, manifest CachedTemplateManifest, totalFiles int) SyncResult {
	m.emitProgress(SyncProgress{TemplateID: templateID, Stage: "verifying", Progress: 90, Message: "Saving manifest..."})
	manifestPath := filepath.Join(templatePath, ".manifest.ae")
	raw, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return m.fail(templateID, err)
	}
	if err := fsperm.WriteFile(manifestPath, raw); err != nil {
		return m.fail(templateID, err)
	}
	m.emitProgress(SyncProgress{TemplateID: templateID, Stage: "complete", Progress: 100, Message: fmt.Sprintf("Template synced successfully: %s", manifest.TemplateName)})
	log.Info("template synced", "name", manifest.TemplateName, "id", templateID, "files", totalFiles)
	return SyncResult{Success: true}
}

func (m *Manager) fail(templateID string, err error) SyncResult {
	msg := err.Error()
	log.Error("template sync failed", "templateId", templateID, "error", err)
	m.emitProgress(SyncProgress{TemplateID: templateID, Stage: "error", Progress: 0, Message: "Sync failed: " + msg})
	return SyncResult{Success: false, Error: msg}
}

// FailSync reports a background sync failure via progress events.
func (m *Manager) FailSync(templateID, message string) SyncResult {
	return m.fail(templateID, fmt.Errorf("%s", message))
}

func (m *Manager) HasTemplate(templateID string) bool {
	if !isValidTemplateID(templateID) {
		return false
	}
	lk, release := m.acquireTemplateLock(templateID)
	defer release()
	lk.mu.RLock()
	defer lk.mu.RUnlock()
	_, err := os.Stat(filepath.Join(config.C.Paths.Templates, templateID, ".manifest.ae"))
	return err == nil
}

func (m *Manager) GetManifest(templateID string) (*CachedTemplateManifest, error) {
	if !isValidTemplateID(templateID) {
		return nil, errors.New("invalid template id")
	}
	lk, release := m.acquireTemplateLock(templateID)
	defer release()
	lk.mu.RLock()
	defer lk.mu.RUnlock()
	path := filepath.Join(config.C.Paths.Templates, templateID, ".manifest.ae")
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var manifest CachedTemplateManifest
	if err := json.Unmarshal(data, &manifest); err != nil {
		return nil, err
	}
	return &manifest, nil
}

func (m *Manager) IsOutdated(templateID, backendChecksum string) bool {
	manifest, err := m.GetManifest(templateID)
	if err != nil || manifest == nil {
		return true
	}
	return manifest.Checksum != backendChecksum
}

func (m *Manager) DeleteTemplate(templateID string) SyncResult {
	templateID = strings.TrimSpace(templateID)
	if templateID == "" {
		return SyncResult{Success: false, Error: errEmptyTemplateID.Error()}
	}
	if !isValidTemplateID(templateID) {
		return SyncResult{Success: false, Error: "invalid template id"}
	}
	lk, release := m.acquireTemplateLock(templateID)
	defer release()
	lk.mu.Lock()
	defer lk.mu.Unlock()
	templatePath := filepath.Join(config.C.Paths.Templates, templateID)
	if err := os.RemoveAll(templatePath); err != nil {
		log.Error("failed to delete template", "templateId", templateID, "error", err)
		return SyncResult{Success: false, Error: err.Error()}
	}
	log.Info("deleted template", "templateId", templateID)
	return SyncResult{Success: true}
}

type CachedEntry struct {
	TemplateID string
	Manifest   CachedTemplateManifest
}

func (m *Manager) ListCached() []CachedEntry {
	templatesPath := config.C.Paths.Templates
	entries, err := os.ReadDir(templatesPath)
	if err != nil {
		if os.IsNotExist(err) {
			if mkErr := fsperm.MkdirAll(templatesPath); mkErr != nil {
				return nil
			}
			return nil
		}
		log.Error("failed to list cached templates", "error", err)
		return nil
	}
	var out []CachedEntry
	for _, entry := range entries {
		if !entry.IsDir() || strings.HasPrefix(entry.Name(), ".") || m.isSyncing(entry.Name()) {
			continue
		}
		manifest, err := m.GetManifest(entry.Name())
		if err != nil || manifest == nil {
			log.Info("cleaning up corrupted template directory", "templateId", entry.Name())
			_ = os.RemoveAll(filepath.Join(templatesPath, entry.Name()))
			continue
		}
		out = append(out, CachedEntry{TemplateID: entry.Name(), Manifest: *manifest})
	}
	return out
}

func (m *Manager) GetTemplatePath(templateID string) string {
	if !isValidTemplateID(templateID) {
		return ""
	}
	return filepath.Join(config.C.Paths.Templates, templateID)
}

func fileChecksum(filePath string) (string, error) {
	f, err := os.Open(filePath)
	if err != nil {
		return "", err
	}
	defer func() { _ = f.Close() }()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
