package servers

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"strings"
	"time"

	types "github.com/Aelion-Solutions/aelion-cloud/backend/gen/go/aelion/cloud/v2/types"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/domain/serverguards"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/generated/mappers"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/controls"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/common"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/nodes"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

const (
	proxyStopWaitTimeout    = 60 * time.Second
	proxyStopPollInterval   = 500 * time.Millisecond
	proxyStartRetryAttempts = 4
	proxyStartRetryDelay    = 1 * time.Second
)

var errProxyNodeOffline = errors.New("node is unavailable for server config updates")

type proxyConfigError struct{ msg string }

func (e proxyConfigError) Error() string { return e.msg }

func errProxyConfigRead(msg string) error       { return proxyConfigError{msg: msg} }
func errProxyConfigWrite(msg string) error      { return proxyConfigError{msg: msg} }
func errProxyForwardingConfig(msg string) error { return proxyConfigError{msg: msg} }

// ProxyForwardingOptions mirrors ProxyForwardingOptions from proxy-mode-helpers.ts.
type ProxyForwardingOptions struct {
	ForwardingSecret   string
	VelocityOnlineMode bool
	LegacyBungee       bool
}

type daemonFileContent struct {
	Content  string `json:"content"`
	Encoding string `json:"encoding"`
}

// OnlineModeDesired ports onlineModeDesired.
func OnlineModeDesired(proxyMode bool) string {
	if proxyMode {
		return "false"
	}
	return "true"
}

// UpsertPropertiesValue ports upsertPropertiesValue.
func UpsertPropertiesValue(content, key, value string) string {
	line := key + "=" + value
	pattern := regexp.MustCompile(`(?m)^` + regexp.QuoteMeta(key) + `=.*$`)
	if pattern.MatchString(content) {
		return pattern.ReplaceAllString(content, line)
	}
	trimmed := strings.TrimRight(content, " \t\r\n")
	if trimmed == "" {
		return line + "\n"
	}
	return trimmed + "\n" + line + "\n"
}

func propertiesHasOnlineMode(content, value string) bool {
	normalized := strings.ReplaceAll(content, "\r\n", "\n")
	pattern := regexp.MustCompile(`(?m)^online-mode=` + regexp.QuoteMeta(value) + `\s*$`)
	return pattern.MatchString(normalized)
}

// NeedsForwardingConfig ports needsForwardingConfig.
func NeedsForwardingConfig(opts ProxyForwardingOptions) bool {
	return strings.TrimSpace(opts.ForwardingSecret) != "" || opts.LegacyBungee
}

func readServerProperties(ctx context.Context, nodes *nodes.Manager, nodeID, serverID string) (string, error) {
	result := nodes.RequestNodeControl(ctx, nodeID, controls.ReadFile(&types.ReadFileRequest{
		ServerId: serverID,
		Path:     "server.properties",
	}), 0, false)
	if result == nil {
		return "", errProxyNodeOffline
	}
	if !result.Success {
		if result.Error != "" {
			return "", errProxyConfigRead(result.Error)
		}
		return "", errProxyConfigRead("Failed to read server.properties")
	}
	var body daemonFileContent
	if err := json.Unmarshal(result.Data, &body); err != nil {
		return "", errProxyConfigRead("Failed to parse server.properties response")
	}
	if body.Encoding != "utf-8" {
		return "", errProxyConfigRead("server.properties is not readable as text")
	}
	return body.Content, nil
}

func writeServerProperties(ctx context.Context, nodes *nodes.Manager, nodeID, serverID, content string) error {
	encoding := "utf-8"
	result := nodes.RequestNodeControl(ctx, nodeID, controls.WriteFile(&types.WriteFileRequest{
		ServerId: serverID,
		Path:     "server.properties",
		Content:  content,
		Encoding: &encoding,
	}), 0, false)
	if result == nil {
		return errProxyNodeOffline
	}
	if !result.Success {
		if result.Error != "" {
			return errProxyConfigWrite(result.Error)
		}
		return errProxyConfigWrite("Failed to write server.properties")
	}
	return nil
}

// SyncServerProxyModeFile ports syncServerProxyModeFile.
func SyncServerProxyModeFile(ctx context.Context, nodes *nodes.Manager, serverID, nodeID, software string, proxyMode bool) error {
	if !serverguards.SupportsProxyMode(mappers.ServerSoftwareFromDb(software)) {
		return nil
	}
	content, err := readServerProperties(ctx, nodes, nodeID, serverID)
	if err != nil {
		return err
	}
	desired := OnlineModeDesired(proxyMode)
	if propertiesHasOnlineMode(content, desired) {
		return nil
	}
	updated := UpsertPropertiesValue(content, "online-mode", desired)
	return writeServerProperties(ctx, nodes, nodeID, serverID, updated)
}

func configureBackendForwarding(ctx context.Context, nodes *nodes.Manager, server db.Server, opts ProxyForwardingOptions) error {
	secret := strings.TrimSpace(opts.ForwardingSecret)
	velocityOnline := opts.VelocityOnlineMode
	if !opts.LegacyBungee && secret != "" && !opts.VelocityOnlineMode {
		velocityOnline = true
	}
	result := nodes.RequestNodeControl(ctx, server.NodeID, controls.ConfigureBackendProxyMode(&types.ConfigureBackendProxyModeRequest{
		ServerId:           server.ID,
		Enabled:            true,
		ForwardingSecret:   secret,
		VelocityOnlineMode: velocityOnline,
	}), 30*time.Second, true)
	if result == nil {
		return errProxyNodeOffline
	}
	if !result.Success {
		if result.Error != "" {
			return errProxyForwardingConfig(result.Error)
		}
		return errProxyForwardingConfig("Failed to configure proxy forwarding")
	}
	return nil
}

func clearBackendForwarding(ctx context.Context, nodes *nodes.Manager, server db.Server) error {
	result := nodes.RequestNodeControl(ctx, server.NodeID, controls.ConfigureBackendProxyMode(&types.ConfigureBackendProxyModeRequest{
		ServerId:           server.ID,
		Enabled:            false,
		ForwardingSecret:   "",
		VelocityOnlineMode: false,
	}), 30*time.Second, true)
	if result == nil {
		return errProxyNodeOffline
	}
	if !result.Success {
		if result.Error != "" {
			return errProxyForwardingConfig(result.Error)
		}
		return errProxyForwardingConfig("Failed to clear proxy forwarding")
	}
	return nil
}

func buildProxyStartConfig(server db.Server) *types.ServerStartConfig {
	javaPath := "java"
	if server.JavaPath != nil && strings.TrimSpace(*server.JavaPath) != "" {
		javaPath = strings.TrimSpace(*server.JavaPath)
	}
	return &types.ServerStartConfig{
		Id:             server.ID,
		Name:           server.Name,
		Port:           server.Port,
		Memory:         server.Memory,
		JavaPath:       javaPath,
		JvmArgs:        common.StringsFromJSON(server.JvmArgs),
		ServerArgs:     common.StringsFromJSON(server.ServerArgs),
		Environment:    map[string]string{},
		RestartOnCrash: server.RestartOnCrash,
		MaxRestarts:    server.MaxRestarts,
	}
}
