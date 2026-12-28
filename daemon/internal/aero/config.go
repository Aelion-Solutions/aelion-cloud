// Package aero writes and reads Aelion Aero plugin identity on disk.
package aero

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/config"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/fsperm"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/paths"
	cloudv2 "github.com/Aelion-Solutions/aelion-cloud/gen/go/aelion/cloud/v2/types"
)

const (
	EnvPrefix          = "AELION_AERO_"
	SidecarName        = ".aelion-aero.ae"
	IdentityName       = "aero.ae"
	maxLegacySidecarSz = 64 * 1024
)

// Control holds localhost control API settings (Velocity proxies).
type Control struct {
	Enabled bool   `json:"enabled"`
	Bind    string `json:"bind"`
	Port    int    `json:"port"`
	Token   string `json:"token"`
}

// ReadinessGate holds optional startup readiness gate enforcement injected from
// panel group serverConfig into aero.ae. Field order is canonical for hashing.
type ReadinessGate struct {
	Enabled               bool     `json:"enabled"`
	RequiredPlugins       []string `json:"requiredPlugins,omitempty"`
	RequireSignals        []string `json:"requireSignals,omitempty"`
	TimeoutSeconds        int      `json:"timeoutSeconds,omitempty"`
	ActionOnFailure       string   `json:"actionOnFailure,omitempty"`
	BlockLoginsUntilReady *bool    `json:"blockLoginsUntilReady,omitempty"`
	UnreadyKickMessage    string   `json:"unreadyKickMessage,omitempty"`
	FailedKickMessage     string   `json:"failedKickMessage,omitempty"`
}

// Config is the Aero plugin identity written to aero.ae (+ daemon-private sidecar).
type Config struct {
	PanelURL         string         `json:"panelUrl"`
	ServerID         string         `json:"serverId"`
	Token            string         `json:"token"`
	PanelInsecureSsl bool           `json:"panelInsecureSsl"`
	Control          Control        `json:"control"`
	ReadinessGate    *ReadinessGate `json:"readinessGate,omitempty"`
}

// canonicalConfigJSON matches panel hashAeroPluginConfig field order exactly.
type canonicalConfigJSON struct {
	PanelURL         string `json:"panelUrl"`
	ServerID         string `json:"serverId"`
	Token            string `json:"token"`
	PanelInsecureSsl bool   `json:"panelInsecureSsl"`
	Control          struct {
		Enabled bool   `json:"enabled"`
		Bind    string `json:"bind"`
		Port    int    `json:"port"`
		Token   string `json:"token"`
	} `json:"control"`
	ReadinessGate *ReadinessGate `json:"readinessGate,omitempty"`
}

// IdentityRelativePath returns the plugin data-folder aero.ae path.
func IdentityRelativePath(software cloudv2.ServerSoftware) string {
	if software == cloudv2.ServerSoftware_SERVER_SOFTWARE_VELOCITY {
		return filepath.Join("plugins", "aelionaero", IdentityName)
	}
	return filepath.Join("plugins", "AelionAero", IdentityName)
}

// SidecarPath returns the daemon-private sidecar path for serverPath.
// Sidecar metadata (including control port and tokens) is stored outside the
// user-accessible server directory so File Manager / SFTP users cannot read or
// tamper with daemon control targets.
func SidecarPath(serverPath string) string {
	cleanServer := filepath.Clean(serverPath)
	if abs, err := filepath.Abs(cleanServer); err == nil {
		cleanServer = abs
	}

	stateDir := StateDir(cleanServer, "aero")
	sum := sha256.Sum256([]byte(filepath.ToSlash(cleanServer)))
	prefix := sanitizeKeyComponent(filepath.Base(cleanServer))
	filename := fmt.Sprintf("%s-%s.ae", prefix, hex.EncodeToString(sum[:8]))
	return filepath.Join(stateDir, filename)
}

// StateDir returns the daemon-private directory for one kind of per-server state.
// It is never inside the server directory, which users can write to.
func StateDir(cleanServer, kind string) string {
	if envData := strings.TrimSpace(os.Getenv("AELION_DATA_DIR")); envData != "" {
		return filepath.Join(envData, "daemon", "state", kind)
	}
	if !paths.LaunchedFromGoTool() {
		return filepath.Join(paths.DataDir(), "state", kind)
	}
	if serversRoot := strings.TrimSpace(config.C.Paths.Servers); serversRoot != "" {
		absRoot := filepath.Clean(serversRoot)
		if abs, err := filepath.Abs(absRoot); err == nil {
			absRoot = abs
		}
		if rel, err := filepath.Rel(absRoot, cleanServer); err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
			return filepath.Join(filepath.Dir(absRoot), ".daemon-state", kind)
		}
	}
	return filepath.Join(filepath.Dir(cleanServer), ".aelion-daemon-state", kind)
}

func sanitizeKeyComponent(raw string) string {
	var b strings.Builder
	for _, r := range raw {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			b.WriteRune(r)
		}
	}
	out := b.String()
	if out == "" {
		return "server"
	}
	if len(out) > 48 {
		out = out[:48]
	}
	return out
}

// HashConfig returns sha256 hex of the canonical plugin identity JSON
// (same algorithm as the panel hashAeroPluginConfig).
//
// HTML escaping is disabled so `&`, `<`, and `>` inside strings are emitted
// verbatim, matching Node's JSON.stringify.
func HashConfig(cfg Config) string {
	payload := canonicalConfigJSON{
		PanelURL:         cfg.PanelURL,
		ServerID:         cfg.ServerID,
		Token:            cfg.Token,
		PanelInsecureSsl: cfg.PanelInsecureSsl,
	}
	payload.Control.Enabled = cfg.Control.Enabled
	payload.Control.Bind = cfg.Control.Bind
	payload.Control.Port = cfg.Control.Port
	payload.Control.Token = cfg.Control.Token
	payload.ReadinessGate = cfg.ReadinessGate
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(payload); err != nil {
		return ""
	}
	raw := bytes.TrimRight(buf.Bytes(), "\n")
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

// ExtractFromEnv pulls AELION_AERO_* keys out of environment and returns
// (config, remainingEnvWithoutAeroKeys). Returns nil config when required fields missing.
func ExtractFromEnv(environment map[string]string) (*Config, map[string]string) {
	remaining := make(map[string]string, len(environment))
	aeroKeys := make(map[string]string)
	if environment == nil {
		return nil, remaining
	}
	for k, v := range environment {
		if strings.HasPrefix(k, EnvPrefix) {
			aeroKeys[k] = v
		} else {
			remaining[k] = v
		}
	}

	panelURL := strings.TrimSpace(aeroKeys[EnvPrefix+"PANEL_URL"])
	serverID := strings.TrimSpace(aeroKeys[EnvPrefix+"SERVER_ID"])
	token := strings.TrimSpace(aeroKeys[EnvPrefix+"TOKEN"])
	if serverID == "" || token == "" {
		return nil, remaining
	}

	port := 25580
	if raw := strings.TrimSpace(aeroKeys[EnvPrefix+"CONTROL_PORT"]); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n > 0 && n < 65536 {
			port = n
		}
	}
	bind := strings.TrimSpace(aeroKeys[EnvPrefix+"CONTROL_BIND"])
	if bind == "" {
		bind = "127.0.0.1"
	}
	enabled := strings.EqualFold(strings.TrimSpace(aeroKeys[EnvPrefix+"CONTROL_ENABLED"]), "true")
	insecure := strings.EqualFold(strings.TrimSpace(aeroKeys[EnvPrefix+"PANEL_INSECURE_SSL"]), "true")

	var readinessGate *ReadinessGate
	if rawRG := strings.TrimSpace(aeroKeys[EnvPrefix+"READINESS_GATE"]); rawRG != "" {
		var parsed ReadinessGate
		if err := json.Unmarshal([]byte(rawRG), &parsed); err == nil {
			readinessGate = &parsed
		}
	}

	return &Config{
		PanelURL:         panelURL,
		ServerID:         serverID,
		Token:            token,
		PanelInsecureSsl: insecure,
		Control: Control{
			Enabled: enabled,
			Bind:    bind,
			Port:    port,
			Token:   strings.TrimSpace(aeroKeys[EnvPrefix+"CONTROL_TOKEN"]),
		},
		ReadinessGate: readinessGate,
	}, remaining
}

// RenderIdentityJSON builds the identity document for aero.ae / sidecar.
func RenderIdentityJSON(cfg Config) ([]byte, error) {
	return json.MarshalIndent(cfg, "", "  ")
}

func fileEquals(path string, desired []byte) bool {
	existing, err := os.ReadFile(path)
	if err != nil {
		return false
	}
	return bytes.Equal(existing, desired)
}

// writePrivateIfChanged writes data with owner-only perms unless the file
// already contains identical bytes (avoids mtime churn on re-provision).
func writePrivateIfChanged(path string, data []byte) error {
	if fileEquals(path, data) {
		return nil
	}
	return fsperm.WriteFilePrivate(path, data)
}

// WriteConfig writes plugin aero.ae (for the Paper/Velocity Aero plugin) and
// the daemon-private sidecar outside serverPath. Any legacy .aelion-aero.ae
// file inside serverPath is removed so user File Manager / SFTP never exposes it.
// Operator config.yml is never written. Both identity files use owner-only permissions.
func WriteConfig(serverPath string, software cloudv2.ServerSoftware, cfg Config) error {
	desired, err := RenderIdentityJSON(cfg)
	if err != nil {
		return err
	}
	// MarshalIndent has no trailing newline; normalize for stable compares.
	if len(desired) > 0 && desired[len(desired)-1] != '\n' {
		desired = append(desired, '\n')
	}

	identityPath := filepath.Join(serverPath, IdentityRelativePath(software))
	if err := fsperm.MkdirAll(filepath.Dir(identityPath)); err != nil {
		return err
	}
	if err := writePrivateIfChanged(identityPath, desired); err != nil {
		return err
	}

	legacySidecar := filepath.Join(serverPath, SidecarName)
	if st, statErr := os.Lstat(legacySidecar); statErr == nil {
		if st.IsDir() {
			return fmt.Errorf("legacy aero sidecar path %s is a directory", legacySidecar)
		}
		_ = os.Remove(legacySidecar)
	}

	sidecarPath := SidecarPath(serverPath)
	if err := fsperm.MkdirPrivate(filepath.Dir(sidecarPath)); err != nil {
		return err
	}
	return writePrivateIfChanged(sidecarPath, desired)
}

// EnsureConfig compares local aero.ae + daemon-private sidecar to the desired cfg.
// When expectedHash is non-empty it must match HashConfig(cfg).
// Returns written=true when files were created or updated.
// Never touches operator config.yml.
func EnsureConfig(serverPath string, software cloudv2.ServerSoftware, cfg Config, expectedHash string) (written bool, err error) {
	computed := HashConfig(cfg)
	if computed == "" {
		return false, fmt.Errorf("failed to hash aero config")
	}
	if expectedHash != "" && !strings.EqualFold(expectedHash, computed) {
		return false, fmt.Errorf("content hash mismatch: request %q != computed %q", expectedHash, computed)
	}

	desired, err := RenderIdentityJSON(cfg)
	if err != nil {
		return false, err
	}
	if len(desired) > 0 && desired[len(desired)-1] != '\n' {
		desired = append(desired, '\n')
	}

	identityPath := filepath.Join(serverPath, IdentityRelativePath(software))
	sidecarPath := SidecarPath(serverPath)
	legacySidecar := filepath.Join(serverPath, SidecarName)
	_, legacyErr := os.Lstat(legacySidecar)
	legacyPresent := legacyErr == nil

	if !legacyPresent && fileEquals(identityPath, desired) && fileEquals(sidecarPath, desired) {
		return false, nil
	}

	if err := WriteConfig(serverPath, software, cfg); err != nil {
		return false, err
	}
	return true, nil
}

// ReadSidecar loads the daemon-private Aero sidecar for serverPath.
// Once present, it never reads user-writable files inside serverPath.
// For seamless one-time upgrades from pre-isolation servers, if the daemon-private
// sidecar does not yet exist, it safely migrates a regular non-symlink legacy
// .aelion-aero.ae only when its content matches a regular non-symlink plugin
// identity file (plugins/{aelionaero|AelionAero}/aero.ae) and validates cleanly.
func ReadSidecar(serverPath string) (Config, error) {
	sidecarPath := SidecarPath(serverPath)
	data, err := os.ReadFile(sidecarPath)
	if err != nil {
		if os.IsNotExist(err) {
			if migrated, ok := tryMigrateLegacySidecar(serverPath, sidecarPath); ok {
				return migrated, nil
			}
		}
		return Config{}, err
	}
	var cfg Config
	if err := json.Unmarshal(data, &cfg); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

func tryMigrateLegacySidecar(serverPath, sidecarPath string) (Config, bool) {
	legacyPath := filepath.Join(serverPath, SidecarName)
	legacyBytes, ok := readRegularNonSymlink(legacyPath, maxLegacySidecarSz)
	if !ok {
		return Config{}, false
	}
	if !legacyMatchesPluginIdentity(serverPath, legacyBytes) {
		return Config{}, false
	}
	var cfg Config
	if err := json.Unmarshal(legacyBytes, &cfg); err != nil {
		return Config{}, false
	}
	if !isValidMigratedConfig(cfg) {
		return Config{}, false
	}
	if err := writePrivateAtomic(sidecarPath, legacyBytes); err != nil {
		return Config{}, false
	}
	_ = os.Remove(legacyPath)
	return cfg, true
}

func readRegularNonSymlink(path string, maxBytes int64) ([]byte, bool) {
	st, err := os.Lstat(path)
	if err != nil || !st.Mode().IsRegular() || st.Size() <= 0 || st.Size() > maxBytes {
		return nil, false
	}
	data, err := os.ReadFile(path)
	if err != nil || int64(len(data)) > maxBytes {
		return nil, false
	}
	return data, true
}

func legacyMatchesPluginIdentity(serverPath string, legacyBytes []byte) bool {
	trimmedLegacy := bytes.TrimSpace(legacyBytes)
	if len(trimmedLegacy) == 0 {
		return false
	}
	pluginsDir := filepath.Join(serverPath, "plugins")
	if st, err := os.Lstat(pluginsDir); err != nil || !st.IsDir() || st.Mode()&os.ModeSymlink != 0 {
		return false
	}
	for _, folder := range []string{"aelionaero", "AelionAero"} {
		folderPath := filepath.Join(pluginsDir, folder)
		if st, err := os.Lstat(folderPath); err != nil || !st.IsDir() || st.Mode()&os.ModeSymlink != 0 {
			continue
		}
		identPath := filepath.Join(folderPath, IdentityName)
		identBytes, ok := readRegularNonSymlink(identPath, maxLegacySidecarSz)
		if !ok {
			continue
		}
		if bytes.Equal(trimmedLegacy, bytes.TrimSpace(identBytes)) {
			return true
		}
	}
	return false
}

func isValidMigratedConfig(cfg Config) bool {
	if strings.TrimSpace(cfg.ServerID) == "" || strings.TrimSpace(cfg.Token) == "" {
		return false
	}
	if cfg.Control.Enabled {
		if cfg.Control.Port <= 0 || cfg.Control.Port >= 65536 {
			return false
		}
		bind := strings.TrimSpace(cfg.Control.Bind)
		if bind != "" && !strings.EqualFold(bind, "localhost") {
			ip := net.ParseIP(bind)
			if ip == nil || !ip.IsLoopback() {
				return false
			}
		}
	}
	return true
}

func writePrivateAtomic(destPath string, data []byte) error {
	dir := filepath.Dir(destPath)
	if err := fsperm.MkdirPrivate(dir); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".aero-migrate-*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	if err := tmp.Chmod(fsperm.PrivateFile); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpPath)
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpPath)
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpPath)
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}
	if err := os.Rename(tmpPath, destPath); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}
	_ = os.Chmod(destPath, fsperm.PrivateFile)
	return nil
}

// SoftwareSupportsAero reports whether we inject Aero identity for this software.
func SoftwareSupportsAero(software cloudv2.ServerSoftware) bool {
	switch software {
	case cloudv2.ServerSoftware_SERVER_SOFTWARE_PAPER,
		cloudv2.ServerSoftware_SERVER_SOFTWARE_SPIGOT,
		cloudv2.ServerSoftware_SERVER_SOFTWARE_VELOCITY,
		cloudv2.ServerSoftware_SERVER_SOFTWARE_BUNGEECORD:
		return true
	default:
		return false
	}
}
