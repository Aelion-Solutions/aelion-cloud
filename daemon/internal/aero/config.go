// Package aero writes and reads Aelion Aero plugin identity on disk.
package aero

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	cloudv2 "github.com/Aelion-Solutions/aelion-cloud/daemon/gen/go/aelion/cloud/v2/types"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/config"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/fsperm"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/paths"
)

const (
	EnvPrefix    = "AELION_AERO_"
	SidecarName  = ".aelion-aero.ae"
	IdentityName = "aero.ae"
)

// Control holds localhost control API settings (Velocity proxies).
type Control struct {
	Enabled bool   `json:"enabled"`
	Bind    string `json:"bind"`
	Port    int    `json:"port"`
	Token   string `json:"token"`
}

// Config is the Aero plugin identity written to aero.ae (+ daemon-private sidecar).
type Config struct {
	PanelURL         string  `json:"panelUrl"`
	ServerID         string  `json:"serverId"`
	Token            string  `json:"token"`
	PanelInsecureSsl bool    `json:"panelInsecureSsl"`
	Control          Control `json:"control"`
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
}

// OperatorConfigRelativePath returns the template-safe operator config.yml path.
func OperatorConfigRelativePath(software cloudv2.ServerSoftware) string {
	if software == cloudv2.ServerSoftware_SERVER_SOFTWARE_VELOCITY {
		return filepath.Join("plugins", "aelionaero", "config.yml")
	}
	return filepath.Join("plugins", "AelionAero", "config.yml")
}

// IdentityRelativePath returns the plugin data-folder aero.ae path.
func IdentityRelativePath(software cloudv2.ServerSoftware) string {
	if software == cloudv2.ServerSoftware_SERVER_SOFTWARE_VELOCITY {
		return filepath.Join("plugins", "aelionaero", IdentityName)
	}
	return filepath.Join("plugins", "AelionAero", IdentityName)
}

// ConfigRelativePath is kept for callers; it now points at identity (aero.ae).
func ConfigRelativePath(software cloudv2.ServerSoftware) string {
	return IdentityRelativePath(software)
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

	stateDir := sidecarStateDir(cleanServer)
	sum := sha256.Sum256([]byte(filepath.ToSlash(cleanServer)))
	prefix := sanitizeKeyComponent(filepath.Base(cleanServer))
	filename := fmt.Sprintf("%s-%s.ae", prefix, hex.EncodeToString(sum[:8]))
	return filepath.Join(stateDir, filename)
}

func sidecarStateDir(cleanServer string) string {
	if envData := strings.TrimSpace(os.Getenv("AELION_DATA_DIR")); envData != "" {
		return filepath.Join(envData, "daemon", "state", "aero")
	}
	if !paths.LaunchedFromGoTool() {
		return filepath.Join(paths.DataDir(), "state", "aero")
	}
	if serversRoot := strings.TrimSpace(config.C.Paths.Servers); serversRoot != "" {
		absRoot := filepath.Clean(serversRoot)
		if abs, err := filepath.Abs(absRoot); err == nil {
			absRoot = abs
		}
		if rel, err := filepath.Rel(absRoot, cleanServer); err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
			return filepath.Join(filepath.Dir(absRoot), ".daemon-state", "aero")
		}
	}
	return filepath.Join(filepath.Dir(cleanServer), ".aelion-daemon-state", "aero")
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
	}, remaining
}

// RenderIdentityJSON builds the identity document for aero.ae / sidecar.
func RenderIdentityJSON(cfg Config) ([]byte, error) {
	return json.MarshalIndent(cfg, "", "  ")
}

// Deprecated: identity is JSON only; kept as alias for callers.
func RenderConfigYAML(cfg Config) string {
	raw, err := RenderIdentityJSON(cfg)
	if err != nil {
		return ""
	}
	return string(raw) + "\n"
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
// It never reads user-writable files inside serverPath.
func ReadSidecar(serverPath string) (Config, error) {
	data, err := os.ReadFile(SidecarPath(serverPath))
	if err != nil {
		return Config{}, err
	}
	var cfg Config
	if err := json.Unmarshal(data, &cfg); err != nil {
		return Config{}, err
	}
	return cfg, nil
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
