// config.go ports backend/services/aero/config.ts: Aelion Aero identity
// (aero.ae) generation and daemon file injection via EnsureAeroConfig.
//
// CONTRACT-FROZEN: hashAeroPluginConfig's canonical JSON must be
// byte-identical to the TS algorithm (deployed plugins depend on it). Field
// order is fixed: panelUrl, serverId, token, panelInsecureSsl,
// control.{enabled,bind,port,token}. Go's json.Marshal preserves declared
// struct-field order (matching V8's insertion-order JSON.stringify), but
// HTML-escapes '<', '>', '&' by default - disabled below via
// Encoder.SetEscapeHTML(false) so output matches JSON.stringify exactly.
package aero

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/controls"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/common"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/servers"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
	types "github.com/Aelion-Solutions/aelion-cloud/gen/go/aelion/cloud/v2/types"
)

const aeroEnvPrefix = "AELION_AERO_"

// AeroControlConfig ports the `control` sub-object of AeroPluginConfig.
type AeroControlConfig struct {
	Enabled bool   `json:"enabled"`
	Bind    string `json:"bind"`
	Port    int32  `json:"port"`
	Token   string `json:"token"`
}

// AeroPluginConfig ports AeroPluginConfig. Field order is contract-frozen -
// see the package doc comment. Optional readinessGate is omitted when nil so
// servers without a readinessGate keep byte-identical legacy hashes.
type AeroPluginConfig struct {
	PanelURL         string                       `json:"panelUrl"`
	ServerID         string                       `json:"serverId"`
	Token            string                       `json:"token"`
	PanelInsecureSSL bool                         `json:"panelInsecureSsl"`
	Control          AeroControlConfig            `json:"control"`
	ReadinessGate    *servers.ReadinessGateConfig `json:"readinessGate,omitempty"`
}

func canonicalJSONValue(v any) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return bytes.TrimRight(buf.Bytes(), "\n"), nil
}

const (
	AeroSidecarPath  = ".aelion-aero.ae"
	AeroIdentityFile = "aero.ae"
)

// canonicalConfigJSON marshals cfg with disabled HTML-escaping and no
// trailing newline - the exact byte sequence JSON.stringify(cfg) produces.
func canonicalConfigJSON(cfg AeroPluginConfig) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(cfg); err != nil {
		return nil, err
	}
	return bytes.TrimRight(buf.Bytes(), "\n"), nil
}

// HashAeroPluginConfig ports hashAeroPluginConfig.
func HashAeroPluginConfig(cfg AeroPluginConfig) (string, error) {
	data, err := canonicalConfigJSON(cfg)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:]), nil
}

var trailingSlashesRe = regexp.MustCompile(`/+$`)
var trailingAPIRe = regexp.MustCompile(`(?i)/api$`)

// NormalizePanelPublicUrl ports normalizePanelPublicUrl.
func NormalizePanelPublicUrl(raw string) string {
	url := trailingSlashesRe.ReplaceAllString(strings.TrimSpace(raw), "")
	if trailingAPIRe.MatchString(url) {
		url = trailingAPIRe.ReplaceAllString(url, "")
	}
	return url
}

// ResolvePanelPublicUrl ports resolvePanelPublicUrl.
func (s *Service) ResolvePanelPublicUrl(ctx context.Context) string {
	fromSettings := strings.TrimSpace(s.settings.GetString(ctx, "urls.backendUrl", ""))
	if fromSettings != "" {
		return NormalizePanelPublicUrl(fromSettings)
	}
	for _, key := range []string{"API_URL", "BACKEND_URL", "AELION_PUBLIC_URL"} {
		if envVal := strings.TrimSpace(os.Getenv(key)); envVal != "" {
			return NormalizePanelPublicUrl(envVal)
		}
	}
	return ""
}

// ResolvePanelInsecureSsl ports resolvePanelInsecureSsl.
func (s *Service) ResolvePanelInsecureSsl(ctx context.Context) bool {
	return s.settings.GetBool(ctx, "aero.panelInsecureSsl", false)
}

// BuildAeroProvisionEnv ports buildAeroProvisionEnv.
func BuildAeroProvisionEnv(cfg AeroPluginConfig) map[string]string {
	boolStr := func(b bool) string {
		if b {
			return "true"
		}
		return "false"
	}
	env := map[string]string{
		aeroEnvPrefix + "PANEL_URL":          cfg.PanelURL,
		aeroEnvPrefix + "SERVER_ID":          cfg.ServerID,
		aeroEnvPrefix + "TOKEN":              cfg.Token,
		aeroEnvPrefix + "PANEL_INSECURE_SSL": boolStr(cfg.PanelInsecureSSL),
		aeroEnvPrefix + "CONTROL_ENABLED":    boolStr(cfg.Control.Enabled),
		aeroEnvPrefix + "CONTROL_BIND":       cfg.Control.Bind,
		aeroEnvPrefix + "CONTROL_PORT":       strconv.FormatInt(int64(cfg.Control.Port), 10),
		aeroEnvPrefix + "CONTROL_TOKEN":      cfg.Control.Token,
	}
	if cfg.ReadinessGate != nil {
		if raw, err := canonicalJSONValue(cfg.ReadinessGate); err == nil {
			env[aeroEnvPrefix+"READINESS_GATE"] = string(raw)
		}
	}
	return env
}

// BuildAeroPluginConfig ports buildAeroPluginConfig. Returns (nil, nil) when
// the software does not support Aero.
func (s *Service) BuildAeroPluginConfig(ctx context.Context, serverID string) (*AeroPluginConfig, *common.ServiceError) {
	server, err := s.q.GetServerByID(ctx, serverID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, common.Err("Server not found", "NOT_FOUND")
	}
	if err != nil {
		return nil, common.Err(err.Error(), "AERO_CONFIG_ERROR")
	}
	if !SoftwareSupportsAero(server.Software) {
		return nil, nil
	}

	tokens, svcErr := s.EnsureServerAeroTokens(ctx, serverID)
	if svcErr != nil {
		return nil, svcErr
	}
	if tokens == nil {
		return nil, nil
	}

	panelURL := s.ResolvePanelPublicUrl(ctx)
	panelInsecureSSL := s.ResolvePanelInsecureSsl(ctx)
	controlEnabled := AeroControlEnabledForSoftware(server.Software)

	var readinessGate *servers.ReadinessGateConfig
	if server.GroupID != nil && *server.GroupID != "" {
		if grp, grpErr := s.q.GetServerGroupByID(ctx, *server.GroupID); grpErr == nil {
			readinessGate = servers.ParseReadinessGateFromServerConfig(grp.ServerConfig)
		}
	}

	return &AeroPluginConfig{
		PanelURL:         panelURL,
		ServerID:         server.ID,
		Token:            tokens.AeroPanelToken,
		PanelInsecureSSL: panelInsecureSSL,
		Control: AeroControlConfig{
			Enabled: controlEnabled,
			Bind:    "127.0.0.1",
			Port:    tokens.AeroControlPort,
			Token:   tokens.AeroControlToken,
		},
		ReadinessGate: readinessGate,
	}, nil
}

// InjectAeroConfigResult ports injectAeroConfigOnDaemon's { written }.
type InjectAeroConfigResult struct {
	Written bool
}

type ensureAeroConfigResult struct {
	Written     *bool   `json:"written"`
	ContentHash *string `json:"contentHash"`
}

// InjectAeroConfigOnDaemon ports injectAeroConfigOnDaemon: ensures the Aero
// aero.ae + root sidecar on the daemon via EnsureAeroConfig, skipping the
// RPC when Server.aeroConfigHash already matches the desired config.
func (s *Service) InjectAeroConfigOnDaemon(ctx context.Context, serverID string) (InjectAeroConfigResult, *common.ServiceError) {
	server, err := s.q.GetServerByID(ctx, serverID)
	if errors.Is(err, pgx.ErrNoRows) {
		return InjectAeroConfigResult{}, common.Err("Server not found", "NOT_FOUND")
	}
	if err != nil {
		return InjectAeroConfigResult{}, common.Err(err.Error(), "AERO_INJECT_ERROR")
	}
	if !SoftwareSupportsAero(server.Software) {
		return InjectAeroConfigResult{Written: false}, nil
	}

	built, svcErr := s.BuildAeroPluginConfig(ctx, serverID)
	if svcErr != nil {
		return InjectAeroConfigResult{}, svcErr
	}
	if built == nil {
		return InjectAeroConfigResult{Written: false}, nil
	}

	contentHash, err := HashAeroPluginConfig(*built)
	if err != nil {
		return InjectAeroConfigResult{}, common.Err("Failed to inject Aero config", "AERO_INJECT_ERROR")
	}
	if server.AeroConfigHash != nil && *server.AeroConfigHash == contentHash {
		return InjectAeroConfigResult{Written: false}, nil
	}

	req := &types.EnsureAeroConfigRequest{
		ServerId:         server.ID,
		ContentHash:      contentHash,
		PanelUrl:         built.PanelURL,
		Token:            built.Token,
		PanelInsecureSsl: built.PanelInsecureSSL,
		ControlEnabled:   built.Control.Enabled,
		ControlBind:      built.Control.Bind,
		ControlPort:      built.Control.Port,
		ControlToken:     built.Control.Token,
	}
	if built.ReadinessGate != nil {
		rawRG, err := canonicalJSONValue(built.ReadinessGate)
		if err != nil {
			return InjectAeroConfigResult{}, common.Err("Failed to serialize readinessGate", "AERO_INJECT_ERROR")
		}
		rgStr := string(rawRG)
		req.ReadinessGateJson = &rgStr
	}

	result := s.nodes.RequestNodeControl(ctx, server.NodeID, controls.EnsureAeroConfig(req), 15*time.Second, true)
	if result == nil || !result.Success {
		lastError := "Daemon rejected Aero config ensure"
		if result != nil && result.Error != "" {
			lastError = result.Error
		}
		s.log.Warn("Failed to ensure Aero config on daemon", "serverId", serverID, "error", lastError)
		return InjectAeroConfigResult{}, common.Err(lastError, "AERO_WRITE_FAILED")
	}

	if err := s.q.SetServerAeroConfigHash(ctx, db.SetServerAeroConfigHashParams{ID: server.ID, AeroConfigHash: &contentHash}); err != nil {
		s.log.Error("Failed to persist Aero config hash", "serverId", serverID, "error", err)
	}

	var parsed ensureAeroConfigResult
	_ = json.Unmarshal(result.Data, &parsed)
	written := parsed.Written != nil && *parsed.Written

	s.log.Info("Ensured Aelion Aero identity on daemon",
		"serverId", serverID,
		"written", written,
		"controlEnabled", built.Control.Enabled,
		"panelUrlConfigured", built.PanelURL != "",
		"panelInsecureSsl", built.PanelInsecureSSL,
	)
	return InjectAeroConfigResult{Written: written}, nil
}
