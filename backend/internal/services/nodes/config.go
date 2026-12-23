package nodes

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/common"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

// RemoteConfig ports config.getRemoteConfig.
func (s *Service) RemoteConfig(ctx context.Context, id string) (map[string]any, *common.ServiceError) {
	node, err := s.q.GetNodeByID(ctx, id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, common.Err("Node not found", "NOT_FOUND")
		}
		s.log.Error("getRemoteConfig error", "error", err)
		return nil, common.Err("Failed to fetch remote configuration", "FETCH_ERROR")
	}

	var cfgRow *db.NodeConfig
	if row, err := s.q.GetNodeConfigByNodeID(ctx, id); err == nil {
		cfgRow = &row
	} else if !errors.Is(err, pgx.ErrNoRows) {
		s.log.Error("getRemoteConfig error", "error", err)
		return nil, common.Err("Failed to fetch remote configuration", "FETCH_ERROR")
	}

	config := map[string]any{}
	version := int32(0)
	var pushedAt any
	if cfgRow != nil {
		config = jsonObject(cfgRow.Config)
		version = cfgRow.ConfigVersion
		pushedAt = isoOrNil(cfgRow.PushedAt)
	}
	return map[string]any{
		"nodeId":   node.ID,
		"nodeName": node.Name,
		"config":   config,
		"version":  version,
		"pushedAt": pushedAt,
	}, nil
}

// UpdateRemoteConfig ports config.updateRemoteConfig.
func (s *Service) UpdateRemoteConfig(ctx context.Context, id string, configData map[string]any) (map[string]any, *common.ServiceError) {
	node, err := s.q.GetNodeByID(ctx, id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, common.Err("Node not found", "NOT_FOUND")
		}
		s.log.Error("updateRemoteConfig error", "error", err)
		return nil, common.Err("Failed to update remote configuration", "UPDATE_ERROR")
	}

	currentVersion := int32(0)
	if row, err := s.q.GetNodeConfigByNodeID(ctx, id); err == nil {
		currentVersion = row.ConfigVersion
	} else if !errors.Is(err, pgx.ErrNoRows) {
		s.log.Error("updateRemoteConfig error", "error", err)
		return nil, common.Err("Failed to update remote configuration", "UPDATE_ERROR")
	}

	newVersion := currentVersion + 1
	configWithMeta := make(map[string]any, len(configData)+2)
	for k, v := range configData {
		configWithMeta[k] = v
	}
	configWithMeta["version"] = newVersion
	configWithMeta["updatedAt"] = common.ISO(time.Now())

	rawConfig, err := json.Marshal(configWithMeta)
	if err != nil {
		s.log.Error("updateRemoteConfig error", "error", err)
		return nil, common.Err("Failed to update remote configuration", "UPDATE_ERROR")
	}

	updated, err := s.q.UpsertNodeConfig(ctx, db.UpsertNodeConfigParams{
		ID:            store.NewID(),
		NodeID:        id,
		Config:        rawConfig,
		ConfigVersion: newVersion,
	})
	if err != nil {
		s.log.Error("updateRemoteConfig error", "error", err)
		return nil, common.Err("Failed to update remote configuration", "UPDATE_ERROR")
	}

	pushed := false
	if s.manager.GetConnection(id) != nil {
		s.manager.PushConfigUpdate(ctx, id, rawConfig)
		s.log.Info(fmt.Sprintf("Pushed remote config v%d to node %s", newVersion, node.Name))
		pushed = true

		now := time.Now()
		if err := s.q.SetNodeConfigPushedAt(ctx, db.SetNodeConfigPushedAtParams{NodeID: id, PushedAt: &now}); err != nil {
			s.log.Error("updateRemoteConfig error", "error", err)
			return nil, common.Err("Failed to update remote configuration", "UPDATE_ERROR")
		}
	}

	var pushedAt any
	if pushed {
		pushedAt = common.ISO(time.Now())
	}
	return map[string]any{
		"nodeId":   id,
		"nodeName": node.Name,
		"config":   jsonObject(updated.Config),
		"version":  updated.ConfigVersion,
		"pushed":   pushed,
		"pushedAt": pushedAt,
	}, nil
}

// PushRemoteConfig ports config.pushRemoteConfig.
func (s *Service) PushRemoteConfig(ctx context.Context, id string) (map[string]any, *common.ServiceError) {
	node, err := s.q.GetNodeByID(ctx, id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, common.Err("Node not found", "NOT_FOUND")
		}
		s.log.Error("pushRemoteConfig error", "error", err)
		return nil, common.Err("Failed to push remote configuration", "PUSH_ERROR")
	}

	if s.manager.GetConnection(id) == nil {
		return nil, common.Err("Node is not currently connected", "NOT_CONNECTED")
	}

	var cfgRow *db.NodeConfig
	if row, err := s.q.GetNodeConfigByNodeID(ctx, id); err == nil {
		cfgRow = &row
	} else if !errors.Is(err, pgx.ErrNoRows) {
		s.log.Error("pushRemoteConfig error", "error", err)
		return nil, common.Err("Failed to push remote configuration", "PUSH_ERROR")
	}

	configJSON := []byte("{}")
	version := int32(0)
	if cfgRow != nil {
		if len(cfgRow.Config) > 0 {
			configJSON = cfgRow.Config
		}
		version = cfgRow.ConfigVersion
	}

	s.manager.PushConfigUpdate(ctx, id, configJSON)

	now := time.Now()
	if err := s.q.UpsertNodeConfigPushedAt(ctx, db.UpsertNodeConfigPushedAtParams{
		ID:            store.NewID(),
		NodeID:        id,
		Config:        configJSON,
		ConfigVersion: version,
		PushedAt:      &now,
	}); err != nil {
		s.log.Error("pushRemoteConfig error", "error", err)
		return nil, common.Err("Failed to push remote configuration", "PUSH_ERROR")
	}

	s.log.Info(fmt.Sprintf("Force-pushed remote config v%d to node %s", version, node.Name))

	return map[string]any{
		"nodeId":   node.ID,
		"nodeName": node.Name,
		"version":  version,
		"pushed":   true,
		"pushedAt": common.ISO(time.Now()),
	}, nil
}

// DaemonSettings ports config.getDaemonSettings (global daemon defaults).
func (s *Service) DaemonSettings(ctx context.Context) (map[string]any, *common.ServiceError) {
	numberOr := func(key string, fallback int) int {
		if v, ok := s.settings.Get(ctx, key).(int); ok {
			return v
		}
		return fallback
	}
	stringOr := func(key, fallback string) string {
		if v, ok := s.settings.Get(ctx, key).(string); ok {
			return v
		}
		return fallback
	}
	return map[string]any{
		"heartbeatInterval":      numberOr("nodes.heartbeatInterval", 30000),
		"resourceReportInterval": numberOr("nodes.resourceReportInterval", 60000),
		"maxReconnectAttempts":   numberOr("nodes.maxReconnectAttempts", 10),
		"reconnectBaseDelay":     numberOr("nodes.reconnectBaseDelay", 3000),
		"logLevel":               stringOr("nodes.logLevel", "info"),
		"serverStartTimeout":     numberOr("servers.startTimeout", 60000),
		"serverStopTimeout":      numberOr("servers.stopTimeout", 30000),
		"serverCrashRetries":     numberOr("servers.crashRetries", 3),
		"serverCrashCooldown":    numberOr("servers.crashCooldown", 60000),
	}, nil
}

// NodeDaemonSettings ports config.getNodeDaemonSettings.
func (s *Service) NodeDaemonSettings(ctx context.Context, id string) (map[string]any, *common.ServiceError) {
	node, err := s.q.GetNodeByID(ctx, id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, common.Err("Node not found", "NOT_FOUND")
		}
		s.log.Error("getNodeDaemonSettings error", "error", err)
		return nil, common.Err("Failed to fetch node daemon settings", "SETTINGS_ERROR")
	}

	nodeConfig := map[string]any{}
	if row, err := s.q.GetNodeConfigByNodeID(ctx, id); err == nil {
		nodeConfig = jsonObject(row.Config)
	} else if !errors.Is(err, pgx.ErrNoRows) {
		s.log.Error("getNodeDaemonSettings error", "error", err)
		return nil, common.Err("Failed to fetch node daemon settings", "SETTINGS_ERROR")
	}

	globalSettings, svcErr := s.DaemonSettings(ctx)
	if svcErr != nil {
		return nil, svcErr
	}

	merged := make(map[string]any, len(globalSettings)+len(nodeConfig))
	for k, v := range globalSettings {
		merged[k] = v
	}
	for k, v := range nodeConfig {
		merged[k] = v
	}

	return map[string]any{
		"nodeId":         node.ID,
		"nodeName":       node.Name,
		"settings":       merged,
		"globalSettings": globalSettings,
		"nodeOverrides":  nodeConfig,
	}, nil
}
