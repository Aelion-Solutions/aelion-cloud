package template

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/fsperm"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/archive"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/config"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/log"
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

type Manager struct {
	mu             sync.Mutex
	cbMu           sync.RWMutex
	syncInProgress map[string]struct{}
	onProgress     ProgressHandler
}

var Default = &Manager{
	syncInProgress: make(map[string]struct{}),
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

		if err := fsperm.MkdirAll(templatePath); err != nil {
			return m.fail(templateID, err)
		}

		m.emitProgress(SyncProgress{TemplateID: templateID, Stage: "downloading", Progress: 10, Message: "Writing template files..."})
		filesWritten := 0
		total := len(manifest.Files)
		for _, file := range manifest.Files {
			if file.IsDirectory {
				if err := fsperm.MkdirAll(filepath.Join(templatePath, file.Path)); err != nil {
					return m.fail(templateID, err)
				}
				continue
			}
			data, ok := fileData[file.Path]
			if !ok {
				return m.fail(templateID, fmt.Errorf("missing file data for: %s", file.Path))
			}
			filePath := filepath.Join(templatePath, file.Path)
			if err := fsperm.MkdirAll(filepath.Dir(filePath)); err != nil {
				return m.fail(templateID, err)
			}
			if err := fsperm.WriteFile(filePath, data); err != nil {
				return m.fail(templateID, err)
			}
			if err := m.verifyChecksum(templateID, filePath, file.Checksum, file.Path); err != nil {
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
		return m.saveManifest(templateID, templatePath, manifest, total)
	})
}

func (m *Manager) SyncTemplateFromArchive(manifest CachedTemplateManifest, reader io.Reader) SyncResult {
	return m.withSyncLock(manifest, func(templateID, templatePath string) SyncResult {
		m.emitProgress(SyncProgress{TemplateID: templateID, Stage: "manifest", Progress: 0, Message: "Starting archive sync..."})

		if err := os.RemoveAll(templatePath); err != nil && !os.IsNotExist(err) {
			return m.fail(templateID, err)
		}
		if err := fsperm.MkdirAll(templatePath); err != nil {
			return m.fail(templateID, err)
		}

		m.emitProgress(SyncProgress{TemplateID: templateID, Stage: "downloading", Progress: 20, Message: "Extracting archive..."})
		if err := archive.ExtractTarGz(reader, templatePath); err != nil {
			return m.fail(templateID, err)
		}

		m.emitProgress(SyncProgress{TemplateID: templateID, Stage: "verifying", Progress: 80, Message: "Verifying files..."})
		total := 0
		for _, file := range manifest.Files {
			if file.IsDirectory {
				if err := fsperm.MkdirAll(filepath.Join(templatePath, file.Path)); err != nil {
					return m.fail(templateID, err)
				}
				continue
			}
			total++
			filePath := filepath.Join(templatePath, file.Path)
			if _, err := os.Stat(filePath); err != nil {
				return m.fail(templateID, fmt.Errorf("missing file after extract: %s", file.Path))
			}
			if err := m.verifyChecksum(templateID, filePath, file.Checksum, file.Path); err != nil {
				return *err
			}
		}
		return m.saveManifest(templateID, templatePath, manifest, total)
	})
}

func (m *Manager) withSyncLock(manifest CachedTemplateManifest, fn func(templateID, templatePath string) SyncResult) SyncResult {
	templateID := strings.TrimSpace(manifest.TemplateID)
	if templateID == "" {
		return SyncResult{Success: false, Error: errEmptyTemplateID.Error()}
	}
	manifest.TemplateID = templateID
	m.mu.Lock()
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
	_, err := os.Stat(filepath.Join(config.C.Paths.Templates, templateID, ".manifest.ae"))
	return err == nil
}

func (m *Manager) GetManifest(templateID string) (*CachedTemplateManifest, error) {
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
	if strings.Contains(templateID, "..") || strings.ContainsAny(templateID, `/\`) {
		return SyncResult{Success: false, Error: "invalid template id"}
	}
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
		if !entry.IsDir() {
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
