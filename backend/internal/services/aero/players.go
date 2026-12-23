// players.go ports backend/services/aero/players.ts: panel -> daemon ->
// Aero control API kick/transfer/list players.
package aero

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"

	types "github.com/Aelion-Solutions/aelion-cloud/backend/gen/go/aelion/cloud/v2/types"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/controls"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/common"
)

// AeroKickPlayerInput ports AeroKickPlayerInput.
type AeroKickPlayerInput struct {
	ServerID string
	UUID     string
	Message  string
}

// AeroTransferPlayerInput ports AeroTransferPlayerInput.
type AeroTransferPlayerInput struct {
	ServerID        string
	UUID            string
	ProxyServerName string
	ServerIDTarget  string
	ServerName      string
	GroupID         string
	GroupName       string
}

// AeroPlayerEntry ports AeroPlayerEntry.
type AeroPlayerEntry struct {
	UUID string `json:"uuid"`
	Name string `json:"name"`
}

// findServerByIDOrName ports findServer.
func findServerByIDOrName(list []AeroServerInfoPayload, idOrName string) *AeroServerInfoPayload {
	key := strings.ToLower(strings.TrimSpace(idOrName))
	for i := range list {
		if strings.ToLower(list[i].ID) == key || strings.ToLower(list[i].Name) == key {
			return &list[i]
		}
	}
	return nil
}

// resolveProxyServerName ports resolveProxyServerName: prefer resolving
// group/server targets to proxyServerName on the panel so proxies without
// panel config still receive an explicit Connect target.
func (s *Service) resolveProxyServerName(ctx context.Context, actorServerID string, input AeroTransferPlayerInput) (string, *common.ServiceError) {
	if explicit := strings.TrimSpace(input.ProxyServerName); explicit != "" {
		return explicit, nil
	}

	targetServerKey := strings.TrimSpace(firstNonEmpty(input.ServerIDTarget, input.ServerName))
	targetGroupKey := strings.TrimSpace(firstNonEmpty(input.GroupID, input.GroupName))
	if targetServerKey == "" && targetGroupKey == "" {
		return "", common.Err("proxyServerName or serverId/serverName or groupId/groupName required", "VALIDATION_ERROR")
	}

	if targetServerKey != "" {
		listed, svcErr := s.ListAeroServersForActor(ctx, actorServerID)
		if svcErr != nil {
			// Fall through - daemon/plugin may still resolve via panel or registry.
			return "", nil
		}
		match := findServerByIDOrName(listed, targetServerKey)
		if match == nil {
			return "", common.Err("server not found: "+targetServerKey, "NOT_FOUND")
		}
		return match.ProxyName, nil
	}

	groups, svcErr := s.ListAeroGroupsForActor(ctx, actorServerID)
	if svcErr != nil {
		return "", common.Err(firstNonEmpty(svcErr.Message, "Failed to list Aero groups for transfer target"), firstNonEmpty(svcErr.Code, "AERO_LIST_GROUPS_ERROR"))
	}
	key := strings.ToLower(targetGroupKey)
	var group *AeroGroupInfoPayload
	for i := range groups {
		if strings.ToLower(groups[i].ID) == key || strings.ToLower(groups[i].Name) == key {
			group = &groups[i]
			break
		}
	}
	if group == nil {
		return "", common.Err("group not found: "+targetGroupKey, "NOT_FOUND")
	}
	strategy := group.PlayerDistribution
	if strategy == "" {
		strategy = "balance"
	}
	member := pickJoinableMember(group.Members, strategy, s.rr, group.ID)
	if member == nil {
		return "", common.Err("no joinable member for group: "+targetGroupKey, "NO_CAPACITY")
	}
	return member.ProxyName, nil
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

// ListAeroPlayers ports listAeroPlayers.
func (s *Service) ListAeroPlayers(ctx context.Context, serverID string) ([]AeroPlayerEntry, *common.ServiceError) {
	server, err := s.q.GetServerByID(ctx, serverID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, common.Err("Server not found", "NOT_FOUND")
	}
	if err != nil {
		return nil, common.Err(err.Error(), "AERO_LIST_PLAYERS_ERROR")
	}
	if server.NodeID == "" {
		return nil, common.Err("Server has no node", "NO_NODE")
	}

	result := s.nodes.RequestNodeControl(ctx, server.NodeID, controls.AeroListPlayers(server.ID), 0, false)
	if result == nil || !result.Success {
		msg := "List players failed"
		if result != nil && result.Error != "" {
			msg = result.Error
		}
		return nil, common.Err(msg, "AERO_LIST_PLAYERS_ERROR")
	}

	var parsed struct {
		Players []AeroPlayerEntry `json:"players"`
	}
	_ = json.Unmarshal(result.Data, &parsed)

	players := make([]AeroPlayerEntry, 0, len(parsed.Players))
	for _, p := range parsed.Players {
		uuid := strings.TrimSpace(p.UUID)
		if uuid == "" {
			continue
		}
		players = append(players, AeroPlayerEntry{UUID: uuid, Name: p.Name})
	}
	return players, nil
}

// KickAeroPlayer ports kickAeroPlayer.
func (s *Service) KickAeroPlayer(ctx context.Context, input AeroKickPlayerInput) *common.ServiceError {
	uuid := strings.TrimSpace(input.UUID)
	if uuid == "" {
		return common.Err("uuid is required", "VALIDATION_ERROR")
	}

	server, err := s.q.GetServerByID(ctx, input.ServerID)
	if errors.Is(err, pgx.ErrNoRows) {
		return common.Err("Server not found", "NOT_FOUND")
	}
	if err != nil {
		return common.Err(err.Error(), "AERO_KICK_ERROR")
	}
	if server.NodeID == "" {
		return common.Err("Server has no node", "NO_NODE")
	}

	result := s.nodes.RequestNodeControl(ctx, server.NodeID, controls.AeroKickPlayer(&types.AeroKickPlayerRequest{
		ServerId:   server.ID,
		PlayerUuid: uuid,
		Message:    input.Message,
	}), 0, false)
	if result == nil || !result.Success {
		msg := "Kick failed"
		if result != nil && result.Error != "" {
			msg = result.Error
		}
		return common.Err(msg, "AERO_KICK_ERROR")
	}
	return nil
}

// TransferAeroPlayerResult ports transferAeroPlayer's success payload.
type TransferAeroPlayerResult struct {
	ProxyServerName string
}

// TransferAeroPlayer ports transferAeroPlayer.
func (s *Service) TransferAeroPlayer(ctx context.Context, input AeroTransferPlayerInput) (TransferAeroPlayerResult, *common.ServiceError) {
	uuid := strings.TrimSpace(input.UUID)
	if uuid == "" {
		return TransferAeroPlayerResult{}, common.Err("uuid is required", "VALIDATION_ERROR")
	}

	server, err := s.q.GetServerByID(ctx, input.ServerID)
	if errors.Is(err, pgx.ErrNoRows) {
		return TransferAeroPlayerResult{}, common.Err("Server not found", "NOT_FOUND")
	}
	if err != nil {
		return TransferAeroPlayerResult{}, common.Err(err.Error(), "AERO_TRANSFER_ERROR")
	}
	if server.NodeID == "" {
		return TransferAeroPlayerResult{}, common.Err("Server has no node", "NO_NODE")
	}

	// Ensure actor exists for fleet resolution (same owner scope as Aero plugin API).
	if _, svcErr := s.GetAeroServerInfo(ctx, server.ID); svcErr != nil {
		return TransferAeroPlayerResult{}, svcErr
	}

	proxyServerName, svcErr := s.resolveProxyServerName(ctx, server.ID, input)
	if svcErr != nil {
		return TransferAeroPlayerResult{}, svcErr
	}

	result := s.nodes.RequestNodeControl(ctx, server.NodeID, controls.AeroTransferPlayer(&types.AeroTransferPlayerRequest{
		ServerId:         server.ID,
		PlayerUuid:       uuid,
		ProxyServerName:  proxyServerName,
		TargetServerId:   input.ServerIDTarget,
		TargetServerName: input.ServerName,
		TargetGroupId:    input.GroupID,
		TargetGroupName:  input.GroupName,
	}), 0, false)
	if result == nil || !result.Success {
		msg := "Transfer failed"
		if result != nil && result.Error != "" {
			msg = result.Error
		}
		return TransferAeroPlayerResult{}, common.Err(msg, "AERO_TRANSFER_ERROR")
	}
	return TransferAeroPlayerResult{ProxyServerName: proxyServerName}, nil
}
