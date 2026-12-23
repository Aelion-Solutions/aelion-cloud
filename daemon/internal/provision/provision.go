package provision

import (
	"encoding/json"
	"fmt"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/fsperm"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	cloudv2 "github.com/Aelion-Solutions/aelion-cloud/daemon/gen/go/aelion/cloud/v2/types"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/aero"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/config"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/profile"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/servermetadata"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/template"
)

const (
	startupConfigFile = ".aelion-start.ae"
)

type SetupRequest struct {
	ServerID         string
	Name             string
	Software         cloudv2.ServerSoftware
	Version          string
	ProxyMode        bool
	ForwardingSecret string
	LegacyBungee     bool
	Memory           int
	Port             int
	MaxPlayers       int
	TemplateID       string
	CustomJarURL     string
	Environment      map[string]string
	ManagementType   cloudv2.ServerManagementType
	GroupName        string
	JvmArgs          []string
}

type SetupProgress struct {
	ServerID string
	Stage    string
	Progress int
	Message  string
}

type TemplateApplyProgress struct {
	Stage          string
	Progress       int
	Message        string
	FilesProcessed int
	TotalFiles     int
}

type Manager struct {
	mu         sync.Mutex
	inProgress map[string]struct{}
	onProgress func(SetupProgress)
}

var Default = &Manager{inProgress: make(map[string]struct{})}

func (m *Manager) SetProgressHandler(h func(SetupProgress)) {
	m.onProgress = h
}

func (m *Manager) emitProgress(p SetupProgress) {
	if m.onProgress != nil {
		m.onProgress(p)
	}
	log.Debug("server setup progress", "serverId", p.ServerID, "stage", p.Stage, "progress", p.Progress)
}

type SetupResult struct {
	Success bool
	Error   string
}

func (m *Manager) SetupServer(req SetupRequest) SetupResult {
	m.mu.Lock()
	if _, ok := m.inProgress[req.ServerID]; ok {
		m.mu.Unlock()
		return SetupResult{Success: false, Error: "setup already in progress"}
	}
	m.inProgress[req.ServerID] = struct{}{}
	m.mu.Unlock()
	defer func() {
		m.mu.Lock()
		delete(m.inProgress, req.ServerID)
		m.mu.Unlock()
	}()

	m.emitProgress(SetupProgress{ServerID: req.ServerID, Stage: "download", Progress: 0, Message: "Starting server setup..."})

	serverPath := filepath.Join(config.C.Paths.Servers, req.ServerID)
	isGroupServer := req.ManagementType == cloudv2.ServerManagementType_SERVER_MANAGEMENT_TYPE_GROUP

	// For group servers, try to restore from a cached golden image.
	if isGroupServer {
		cacheKey := imageCacheKey(req.Software, req.Version, req.TemplateID)
		if hasCachedImage(cacheKey) {
			m.emitProgress(SetupProgress{ServerID: req.ServerID, Stage: "cache", Progress: 20, Message: "Restoring from cached image..."})
			if err := restoreFromCache(cacheKey, serverPath); err != nil {
				log.Warn("cache restore failed, falling through to full setup", "error", err, "key", cacheKey)
			} else {
				if req.TemplateID != "" {
					if err := m.restoreTemplateWorldDirs(req.TemplateID, serverPath); err != nil {
						log.Warn("template world restore failed after cache restore", "error", err, "templateId", req.TemplateID)
					}
				}
				if err := m.writeInstanceConfig(req, serverPath); err != nil {
					return m.fail(req.ServerID, err)
				}
				if err := applyProvisionProxyForwarding(req, serverPath); err != nil {
					return m.fail(req.ServerID, err)
				}
				interpolateTextFiles(serverPath, varsFromSetup(req))
				m.emitProgress(SetupProgress{ServerID: req.ServerID, Stage: "complete", Progress: 100, Message: "Server setup complete (cached)!"})
				log.Info("server provisioned from cache", "name", req.Name, "id", req.ServerID, "cacheKey", cacheKey)
				return SetupResult{Success: true}
			}
		}
	}

	var templateManifest *template.CachedTemplateManifest
	var templateEntry string
	if req.TemplateID != "" {
		templateManifest, _ = template.Default.GetManifest(req.TemplateID)
		if templateManifest != nil && templateManifest.EntryPointJar != "" {
			entry, err := normalizeStartupJar(templateManifest.EntryPointJar)
			if err != nil {
				return m.fail(req.ServerID, err)
			}
			templateEntry = entry
		}
	}

	if err := fsperm.MkdirAll(serverPath); err != nil {
		return m.fail(req.ServerID, err)
	}

	startupJar := "server.jar"
	if templateEntry == "" {
		m.emitProgress(SetupProgress{ServerID: req.ServerID, Stage: "download", Progress: 10, Message: "Downloading server software..."})
		jar, err := m.downloadServerJar(req, serverPath)
		if err != nil {
			return m.fail(req.ServerID, err)
		}
		if jar != "" {
			startupJar = jar
		}
	} else {
		m.emitProgress(SetupProgress{ServerID: req.ServerID, Stage: "download", Progress: 10, Message: "Using template entry point jar..."})
	}

	if req.TemplateID != "" {
		m.emitProgress(SetupProgress{ServerID: req.ServerID, Stage: "template", Progress: 50, Message: "Applying template..."})
		if err := m.ApplyTemplateToServer(req.TemplateID, serverPath, false, false, nil); err != nil {
			log.Warn("template apply failed during setup", "error", err)
		}
	}

	m.emitProgress(SetupProgress{ServerID: req.ServerID, Stage: "configure", Progress: 70, Message: "Creating configuration files..."})
	prof := profile.ForSoftware(req.Software)
	if prof.RequiresEula {
		if err := m.createEula(serverPath); err != nil {
			return m.fail(req.ServerID, err)
		}
	}
	if err := prof.EnsureInstanceConfig(profile.ConfigRequest{
		ServerID: req.ServerID, Name: req.Name, Software: req.Software,
		Port: req.Port, MaxPlayers: req.MaxPlayers, ProxyMode: req.ProxyMode,
	}, serverPath); err != nil {
		return m.fail(req.ServerID, err)
	}
	if err := servermetadata.Write(req.ServerID, servermetadata.Record{
		Software: req.Software, Port: req.Port, MaxPlayers: req.MaxPlayers,
		ManagementType: req.ManagementType,
	}); err != nil {
		return m.fail(req.ServerID, err)
	}

	// Apply forwarding after template so template files cannot wipe paper-global.yml / spigot.yml.
	if err := applyProvisionProxyForwarding(req, serverPath); err != nil {
		return m.fail(req.ServerID, err)
	}

	if templateEntry != "" {
		if _, err := os.Stat(filepath.Join(serverPath, templateEntry)); err != nil {
			return m.fail(req.ServerID, err)
		}
		if err := m.writeStartupConfig(serverPath, templateEntry, "template-entrypoint"); err != nil {
			return m.fail(req.ServerID, err)
		}
	} else if err := m.writeStartupConfig(serverPath, startupJar, "default"); err != nil {
		return m.fail(req.ServerID, err)
	}

	if err := m.createDirectories(serverPath); err != nil {
		return m.fail(req.ServerID, err)
	}
	m.writeEnvironmentAndAero(req, serverPath)

	// For group servers, cache the freshly provisioned image for future use.
	if isGroupServer {
		cacheKey := imageCacheKey(req.Software, req.Version, req.TemplateID)
		if err := saveToCache(cacheKey, req, serverPath); err != nil {
			log.Warn("failed to cache group server image", "error", err, "key", cacheKey)
		} else {
			log.Info("cached group server golden image", "key", cacheKey)
		}
	}

	interpolateTextFiles(serverPath, varsFromSetup(req))

	m.emitProgress(SetupProgress{ServerID: req.ServerID, Stage: "complete", Progress: 100, Message: "Server setup complete!"})
	log.Info("server provisioned", "name", req.Name, "id", req.ServerID)
	return SetupResult{Success: true}
}

// writeInstanceConfig writes all per-instance configuration files.
// Used after cache restore to apply instance-specific settings (port, name, metadata, env).
func (m *Manager) writeInstanceConfig(req SetupRequest, serverPath string) error {
	prof := profile.ForSoftware(req.Software)
	if prof.RequiresEula {
		if err := m.createEula(serverPath); err != nil {
			return err
		}
	}
	if err := prof.EnsureInstanceConfig(profile.ConfigRequest{
		ServerID: req.ServerID, Name: req.Name, Software: req.Software,
		Port: req.Port, MaxPlayers: req.MaxPlayers, ProxyMode: req.ProxyMode,
	}, serverPath); err != nil {
		return err
	}
	if err := servermetadata.Write(req.ServerID, servermetadata.Record{
		Software: req.Software, Port: req.Port, MaxPlayers: req.MaxPlayers,
		ManagementType: req.ManagementType,
	}); err != nil {
		return err
	}
	m.writeEnvironmentAndAero(req, serverPath)
	if err := m.createDirectories(serverPath); err != nil {
		return err
	}

	// Resolve startup jar from cached files.
	var templateEntry string
	if req.TemplateID != "" {
		manifest, _ := template.Default.GetManifest(req.TemplateID)
		if manifest != nil && manifest.EntryPointJar != "" {
			entry, err := normalizeStartupJar(manifest.EntryPointJar)
			if err != nil {
				return err
			}
			templateEntry = entry
		}
	}
	if templateEntry != "" {
		return m.writeStartupConfig(serverPath, templateEntry, "template-entrypoint")
	}
	return m.writeStartupConfig(serverPath, "server.jar", "default")
}

func (m *Manager) fail(serverID string, err error) SetupResult {
	msg := err.Error()
	m.emitProgress(SetupProgress{ServerID: serverID, Stage: "error", Progress: 0, Message: "Setup failed: " + msg})
	log.Error("server provisioning failed", "serverId", serverID, "error", err)
	return SetupResult{Success: false, Error: msg}
}

// writeEnvironmentAndAero extracts AELION_AERO_* keys, writes Aero plugin config,
// and persists the remaining environment for the JVM (without Aero secrets).
func (m *Manager) writeEnvironmentAndAero(req SetupRequest, serverPath string) {
	aeroCfg, remaining := aero.ExtractFromEnv(req.Environment)
	if aeroCfg != nil && aero.SoftwareSupportsAero(req.Software) {
		if err := aero.WriteConfig(serverPath, req.Software, *aeroCfg); err != nil {
			log.Warn("failed to write Aero config during provision", "serverId", req.ServerID, "error", err)
		} else {
			log.Info("wrote Aelion Aero plugin config", "serverId", req.ServerID)
		}
	}
	if len(remaining) > 0 {
		raw, _ := json.MarshalIndent(remaining, "", "  ")
		_ = fsperm.WriteFile(filepath.Join(serverPath, ".aelion-environment.ae"), raw)
	}
}

func (m *Manager) restoreTemplateWorldDirs(templateID, serverPath string) error {
	templatePath := filepath.Join(config.C.Paths.Templates, templateID)
	entries, err := os.ReadDir(templatePath)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	for _, entry := range entries {
		if !shouldSkipWorldDir(entry.Name(), entry.IsDir()) {
			continue
		}
		src := filepath.Join(templatePath, entry.Name())
		dst := filepath.Join(serverPath, entry.Name())
		if err := fsperm.MkdirAll(dst); err != nil {
			return err
		}
		if err := copyDirectory(src, dst, false, func() {}); err != nil {
			return err
		}
	}
	return nil
}

func (m *Manager) ApplyTemplateToServer(templateID, serverPath string, overwrite, strict bool, onProgress func(TemplateApplyProgress)) error {
	templatePath := filepath.Join(config.C.Paths.Templates, templateID)
	if _, err := os.Stat(templatePath); err != nil {
		if strict {
			return fmt.Errorf("template not found: %s", templateID)
		}
		log.Warn("template not found", "templateId", templateID)
		return nil
	}
	if onProgress != nil {
		onProgress(TemplateApplyProgress{Stage: "preparing", Progress: 0, Message: "Scanning template files..."})
	}
	total, _ := countFiles(templatePath)
	processed := 0
	err := copyDirectory(templatePath, serverPath, !overwrite, func() {
		processed++
		pct := 100
		if total > 0 {
			pct = (processed * 100) / total
		}
		if onProgress != nil {
			onProgress(TemplateApplyProgress{
				Stage: "applying_files", Progress: pct,
				Message:        fmt.Sprintf("Applying template files... %d/%d", processed, total),
				FilesProcessed: processed, TotalFiles: total,
			})
		}
	})
	if err != nil {
		return err
	}
	if onProgress != nil {
		onProgress(TemplateApplyProgress{Stage: "complete", Progress: 100, Message: "Template apply completed"})
	}
	log.Info("applied template", "templateId", templateID, "serverPath", serverPath)
	return nil
}

func (m *Manager) createEula(serverPath string) error {
	content := fmt.Sprintf("# Automatically accepted by Aelion Cloud\neula=true\n# Generated: %s\n", time.Now().UTC().Format(time.RFC3339))
	return fsperm.WriteFile(filepath.Join(serverPath, "eula.txt"), []byte(content))
}

func (m *Manager) createDirectories(serverPath string) error {
	for _, dir := range []string{"plugins", "logs"} {
		if err := fsperm.MkdirAll(filepath.Join(serverPath, dir)); err != nil {
			return err
		}
	}
	return nil
}

func (m *Manager) writeStartupConfig(serverPath, jar, source string) error {
	cfg := map[string]string{
		"startupJar": jar, "source": source, "generatedAt": time.Now().UTC().Format(time.RFC3339),
	}
	raw, _ := json.MarshalIndent(cfg, "", "  ")
	return fsperm.WriteFile(filepath.Join(serverPath, startupConfigFile), raw)
}

// ReplaceServerJar downloads a new server JAR into an existing server directory
// without rewriting configs or applying templates.
func (m *Manager) ReplaceServerJar(req SetupRequest) SetupResult {
	if req.ServerID == "" {
		return SetupResult{Success: false, Error: "server_id is required"}
	}
	if strings.TrimSpace(req.Version) == "" && req.Software != cloudv2.ServerSoftware_SERVER_SOFTWARE_CUSTOM {
		return SetupResult{Success: false, Error: "version is required"}
	}

	m.mu.Lock()
	if _, ok := m.inProgress[req.ServerID]; ok {
		m.mu.Unlock()
		return SetupResult{Success: false, Error: "setup already in progress"}
	}
	m.inProgress[req.ServerID] = struct{}{}
	m.mu.Unlock()
	defer func() {
		m.mu.Lock()
		delete(m.inProgress, req.ServerID)
		m.mu.Unlock()
	}()

	serverPath := filepath.Join(config.C.Paths.Servers, req.ServerID)
	if _, err := os.Stat(serverPath); err != nil {
		if os.IsNotExist(err) {
			return SetupResult{Success: false, Error: "server directory not found"}
		}
		return SetupResult{Success: false, Error: err.Error()}
	}

	m.emitProgress(SetupProgress{
		ServerID: req.ServerID, Stage: "download", Progress: 10,
		Message: "Downloading replacement server JAR...",
	})

	jar, err := m.downloadServerJar(req, serverPath)
	if err != nil {
		return m.fail(req.ServerID, err)
	}
	startupJar := jar
	if startupJar == "" {
		startupJar = "server.jar"
	}
	if err := m.writeStartupConfig(serverPath, startupJar, "version-switch"); err != nil {
		return m.fail(req.ServerID, err)
	}

	m.emitProgress(SetupProgress{
		ServerID: req.ServerID, Stage: "complete", Progress: 100,
		Message: "Server JAR replaced",
	})
	log.Info("server jar replaced", "id", req.ServerID, "software", req.Software.String(), "version", req.Version, "jar", startupJar)
	return SetupResult{Success: true}
}

func normalizeStartupJar(jar string) (string, error) {
	n := strings.ReplaceAll(strings.TrimSpace(jar), "\\", "/")
	if n == "" || strings.HasPrefix(n, "/") || strings.Contains(n, "..") {
		return "", fmt.Errorf("invalid startup jar path: %s", jar)
	}
	return n, nil
}

func copyDirectory(src, dest string, skipExisting bool, onFile func()) error {
	entries, err := os.ReadDir(src)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if entry.Name() == ".manifest.ae" {
			continue
		}
		srcPath := filepath.Join(src, entry.Name())
		destPath := filepath.Join(dest, entry.Name())
		if entry.IsDir() {
			if err := fsperm.MkdirAll(destPath); err != nil {
				return err
			}
			if err := copyDirectory(srcPath, destPath, skipExisting, onFile); err != nil {
				return err
			}
		} else {
			if skipExisting {
				if _, err := os.Stat(destPath); err == nil {
					onFile()
					continue
				}
			}
			if err := copyFile(srcPath, destPath); err != nil {
				return err
			}
			onFile()
		}
	}
	return nil
}

func countFiles(dir string) (int, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return 0, err
	}
	total := 0
	for _, e := range entries {
		if e.Name() == ".manifest.ae" {
			continue
		}
		p := filepath.Join(dir, e.Name())
		if e.IsDir() {
			n, err := countFiles(p)
			if err != nil {
				return 0, err
			}
			total += n
		} else {
			total++
		}
	}
	return total, nil
}

func copyFile(src, dest string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer func() { _ = in.Close() }()
	if err := fsperm.MkdirAll(filepath.Dir(dest)); err != nil {
		return err
	}
	out, err := fsperm.CreateFile(dest)
	if err != nil {
		return err
	}
	defer func() { _ = out.Close() }()
	_, err = io.Copy(out, in)
	return err
}

// applyProvisionProxyForwarding writes online-mode=false + Paper Velocity / Bungee
// forwarding before first start (after template/cache so those cannot wipe it).
func applyProvisionProxyForwarding(req SetupRequest, serverPath string) error {
	if !req.ProxyMode {
		return nil
	}
	if err := profile.ApplyServerPropertiesOnlineMode(serverPath, false); err != nil {
		return err
	}
	secret := strings.TrimSpace(req.ForwardingSecret)
	if secret != "" {
		return profile.ApplyPaperVelocitySupport(serverPath, secret, true, true)
	}
	if req.LegacyBungee {
		return profile.ApplySpigotBungeeCord(serverPath, true)
	}
	return nil
}

func (m *Manager) IsSetupInProgress(serverID string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	_, ok := m.inProgress[serverID]
	return ok
}
