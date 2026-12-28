package server

import (
	"archive/zip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/config"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/modules"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/paths"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/servermetadata"
)

const (
	// maxPluginScanJarBytes caps single JAR reads when computing SHA256 digests.
	maxPluginScanJarBytes = 256 << 20 // 256 MiB
	// maxPluginDescriptorBytes strictly bounds uncompressed descriptor reads
	// inside JAR archives to neutralize zip-bomb attacks.
	maxPluginDescriptorBytes = 256 * 1024 // 256 KiB
	// maxPluginZipEntries caps the number of zip central-directory entries inspected.
	maxPluginZipEntries = 50000
	// maxScannedPluginsPerServer bounds directory scans against pathological folders.
	maxScannedPluginsPerServer = 1024
)

// ScannedPlugin describes an installed JAR discovered under <serverDir>/plugins/.
type ScannedPlugin struct {
	Filename  string `json:"filename"`
	Name      string `json:"name,omitempty"`
	Version   string `json:"version,omitempty"`
	SHA256    string `json:"sha256"`
	SizeBytes int64  `json:"sizeBytes"`
}

// ScanServerPlugins inspects <serversRoot>/<serverID>/plugins/*.jar and extracts
// filename, size, SHA256 digest, and plugin metadata (name/version) safely.
func (m *Manager) ScanServerPlugins(serverID string) ([]ScannedPlugin, error) {
	return ScanServerPluginsUnderRoot(config.C.Paths.Servers, serverID)
}

// ScanServerPluginsUnderRoot validates serverID containment under serversRoot
// and scans <serversRoot>/<serverID>/plugins/*.jar.
func ScanServerPluginsUnderRoot(serversRoot, serverID string) ([]ScannedPlugin, error) {
	cleanID := strings.TrimSpace(serverID)
	if cleanID == "" || strings.Contains(cleanID, "\x00") || strings.ContainsAny(cleanID, `/\`) ||
		cleanID == "." || cleanID == ".." || strings.Contains(cleanID, "..") {
		return nil, errors.New("invalid server id")
	}
	absRoot, err := filepath.Abs(strings.TrimSpace(serversRoot))
	if err != nil {
		return nil, fmt.Errorf("resolve servers root: %w", err)
	}
	serverDir := filepath.Clean(filepath.Join(absRoot, cleanID))
	if !strings.HasPrefix(serverDir, absRoot+string(os.PathSeparator)) {
		return nil, errors.New("server directory escapes servers root")
	}
	if _, err := os.Stat(serverDir); err != nil {
		if os.IsNotExist(err) {
			return nil, fmt.Errorf("server directory not found")
		}
		return nil, err
	}
	return ScanPluginsInDir(filepath.Join(serverDir, "plugins"))
}

// ScanServerModules lists the JARs in Aero's modules folder of a server.
func (m *Manager) ScanServerModules(serverID string) ([]ScannedPlugin, error) {
	if err := paths.ValidateResourceID(serverID); err != nil {
		return nil, err
	}
	software := servermetadata.Load(serverID, 0).Software
	return ScanPluginsInDir(filepath.Join(config.C.Paths.Servers, serverID, modules.Dir(software)))
}

// ScanPluginsInDir scans regular *.jar files directly inside pluginsDir.
// Missing pluginsDir returns an empty slice and nil error.
func ScanPluginsInDir(pluginsDir string) ([]ScannedPlugin, error) {
	entries, err := os.ReadDir(pluginsDir)
	if err != nil {
		if os.IsNotExist(err) {
			return []ScannedPlugin{}, nil
		}
		return nil, err
	}

	absPluginsDir, err := filepath.Abs(pluginsDir)
	if err != nil {
		return nil, err
	}

	out := make([]ScannedPlugin, 0)
	for _, entry := range entries {
		if len(out) >= maxScannedPluginsPerServer {
			break
		}
		if entry.IsDir() || entry.Type()&os.ModeSymlink != 0 {
			continue
		}
		name := entry.Name()
		if !strings.HasSuffix(strings.ToLower(name), ".jar") {
			continue
		}
		jarPath := filepath.Clean(filepath.Join(absPluginsDir, name))
		if !strings.HasPrefix(jarPath, absPluginsDir+string(os.PathSeparator)) {
			continue
		}
		linfo, lerr := os.Lstat(jarPath)
		if lerr != nil || !linfo.Mode().IsRegular() {
			continue
		}
		digest, err := hashFileSHA256Limited(jarPath, maxPluginScanJarBytes)
		if err != nil {
			continue
		}
		pluginName, pluginVersion := extractPluginMetadataFromJar(jarPath)
		out = append(out, ScannedPlugin{
			Filename:  name,
			Name:      pluginName,
			Version:   pluginVersion,
			SHA256:    digest,
			SizeBytes: linfo.Size(),
		})
	}

	sort.Slice(out, func(i, j int) bool {
		return strings.ToLower(out[i].Filename) < strings.ToLower(out[j].Filename)
	})
	return out, nil
}

func hashFileSHA256Limited(filePath string, limit int64) (string, error) {
	f, err := os.Open(filePath)
	if err != nil {
		return "", err
	}
	defer func() { _ = f.Close() }()

	h := sha256.New()
	n, err := io.Copy(h, io.LimitReader(f, limit+1))
	if err != nil {
		return "", err
	}
	if n > limit {
		return "", fmt.Errorf("file exceeds max scan size (%d bytes)", limit)
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

type pluginDescriptorKind int

const (
	descriptorNone pluginDescriptorKind = iota
	descriptorPaperYAML
	descriptorBukkitYAML
	descriptorVelocityJSON
	descriptorBungeeYAML
	descriptorAeroModule
)

func classifyDescriptorEntry(name string) pluginDescriptorKind {
	clean := strings.TrimPrefix(strings.ReplaceAll(strings.TrimSpace(name), `\`, "/"), "./")
	switch clean {
	case "paper-plugin.yml":
		return descriptorPaperYAML
	case "plugin.yml":
		return descriptorBukkitYAML
	case "velocity-plugin.json":
		return descriptorVelocityJSON
	case "bungee.yml":
		return descriptorBungeeYAML
	case "aero-module.json":
		return descriptorAeroModule
	default:
		return descriptorNone
	}
}

func descriptorPriority(kind pluginDescriptorKind) int {
	switch kind {
	case descriptorPaperYAML:
		return 1
	case descriptorBukkitYAML:
		return 2
	case descriptorVelocityJSON:
		return 3
	case descriptorBungeeYAML:
		return 4
	case descriptorAeroModule:
		return 5
	default:
		return 99
	}
}

func extractPluginMetadataFromJar(jarPath string) (name, version string) {
	zr, err := zip.OpenReader(jarPath)
	if err != nil {
		return "", ""
	}
	defer func() { _ = zr.Close() }()

	var (
		bestFile *zip.File
		bestKind pluginDescriptorKind
	)
	limit := len(zr.File)
	if limit > maxPluginZipEntries {
		limit = maxPluginZipEntries
	}
	for i := 0; i < limit; i++ {
		zf := zr.File[i]
		kind := classifyDescriptorEntry(zf.Name)
		if kind == descriptorNone || zf.FileInfo().IsDir() || zf.Mode()&os.ModeSymlink != 0 {
			continue
		}
		if bestFile == nil || descriptorPriority(kind) < descriptorPriority(bestKind) {
			bestFile = zf
			bestKind = kind
		}
	}
	if bestFile == nil {
		return "", ""
	}
	raw, err := readZipEntryCapped(bestFile, maxPluginDescriptorBytes)
	if err != nil {
		return "", ""
	}

	switch bestKind {
	case descriptorVelocityJSON, descriptorAeroModule:
		return parseVelocityPluginJSON(raw)
	default:
		return parsePluginYAML(raw)
	}
}

func readZipEntryCapped(zf *zip.File, maxBytes int64) ([]byte, error) {
	if zf.UncompressedSize64 > uint64(maxBytes) {
		return nil, errors.New("plugin descriptor exceeds maximum allowed uncompressed size")
	}
	rc, err := zf.Open()
	if err != nil {
		return nil, err
	}
	defer func() { _ = rc.Close() }()

	data, err := io.ReadAll(io.LimitReader(rc, maxBytes+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > maxBytes {
		return nil, errors.New("plugin descriptor decompressed stream exceeds maximum allowed size")
	}
	return data, nil
}

func sanitizeMetadataValue(raw string) string {
	s := strings.ReplaceAll(strings.ReplaceAll(strings.TrimSpace(raw), "\r", ""), "\n", "")
	if len(s) > 128 {
		s = s[:128]
	}
	return s
}

func parseVelocityPluginJSON(raw []byte) (string, string) {
	var parsed struct {
		ID      string `json:"id"`
		Name    string `json:"name"`
		Version string `json:"version"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return "", ""
	}
	name := sanitizeMetadataValue(parsed.Name)
	if name == "" {
		name = sanitizeMetadataValue(parsed.ID)
	}
	return name, sanitizeMetadataValue(parsed.Version)
}

func parsePluginYAML(raw []byte) (string, string) {
	var parsed struct {
		Name    string `yaml:"name"`
		Version string `yaml:"version"`
	}
	if err := yaml.Unmarshal(raw, &parsed); err != nil {
		return "", ""
	}
	return sanitizeMetadataValue(parsed.Name), sanitizeMetadataValue(parsed.Version)
}
