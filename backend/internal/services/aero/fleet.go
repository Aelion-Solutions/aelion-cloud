// fleet.go ports backend/services/aero/servers.ts: Aero panel API
// server/group lookups for plugins (fleet bridge) - GET /servers,
// GET /servers/:id, GET /groups.
//
// Scope note (phase 3d): hasActiveCapacityDrain (group.scaling
// introspection) is phase 6 (groups CRUD) and always evaluates to false
// here; findJoinableLobbyGroupForOwner (phase-6 capacity-drain transfer
// target resolution) is not ported.
package aero

import (
	"context"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"

	types "github.com/Aelion-Solutions/aelion-cloud/backend/gen/go/aelion/cloud/v2/types"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/generated/mappers"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/project"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/common"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/servers"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/servers/livestatus"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

// PanelVersion is generated from spec/project.tsp (see backend/internal/project).
const PanelVersion = project.Version

// AeroHealthPayload ports AeroHealthPayload.
type AeroHealthPayload struct {
	Ok      bool   `json:"ok"`
	Version string `json:"version"`
}

// GetAeroHealthPayload ports getAeroHealthPayload.
func GetAeroHealthPayload() AeroHealthPayload {
	return AeroHealthPayload{Ok: true, Version: PanelVersion}
}

// AeroServerInfoPayload ports AeroServerInfoPayload.
type AeroServerInfoPayload struct {
	ID             string  `json:"id"`
	Name           string  `json:"name"`
	Status         string  `json:"status"`
	Software       string  `json:"software"`
	LiveStatus     string  `json:"liveStatus"`
	CurrentPlayers int32   `json:"currentPlayers"`
	MaxPlayers     int32   `json:"maxPlayers"`
	GroupID        *string `json:"groupId"`
	GroupName      *string `json:"groupName"`
	Joinable       bool    `json:"joinable"`
	ProxyName      string  `json:"proxyName"`
	Motd           *string `json:"motd,omitempty"`
}

// AeroGroupMemberPayload ports AeroGroupMemberPayload.
type AeroGroupMemberPayload struct {
	ID             string  `json:"id"`
	Name           string  `json:"name"`
	ProxyName      string  `json:"proxyName"`
	LiveStatus     string  `json:"liveStatus"`
	CurrentPlayers int32   `json:"currentPlayers"`
	MaxPlayers     int32   `json:"maxPlayers"`
	Joinable       bool    `json:"joinable"`
	Motd           *string `json:"motd,omitempty"`
}

// AeroGroupInfoPayload ports AeroGroupInfoPayload.
type AeroGroupInfoPayload struct {
	ID                 string                   `json:"id"`
	Name               string                   `json:"name"`
	Status             string                   `json:"status"`
	CurrentPlayers     int32                    `json:"currentPlayers"`
	MaxPlayers         int32                    `json:"maxPlayers"`
	MemberCount        int                      `json:"memberCount"`
	LiveStatus         string                   `json:"liveStatus"`
	PlayerDistribution string                   `json:"playerDistribution,omitempty"`
	Members            []AeroGroupMemberPayload `json:"members"`
}

// resolvePlayers ports resolvePlayers (stats-cache override with DB
// fallback).
func (s *Service) resolvePlayers(serverID string, dbCurrent, dbMax int32) (currentPlayers, maxPlayers int32) {
	if stats := s.stats.Get(serverID); stats != nil {
		currentPlayers = stats.GetPlayers()
		if currentPlayers < 0 {
			currentPlayers = 0
		}
	} else {
		currentPlayers = dbCurrent
		if currentPlayers < 0 {
			currentPlayers = 0
		}
	}
	maxPlayers = dbMax
	if maxPlayers < 1 {
		maxPlayers = 1
	}
	return currentPlayers, maxPlayers
}

type serverPayloadInput struct {
	ID             string
	Name           string
	Status         db.ServerStatus
	Software       db.ServerSoftware
	NodeID         string
	MaxPlayers     int32
	CurrentPlayers int32
	GroupID        *string
	GroupName      *string
	RuntimeMap     livestatus.RuntimeMap
}

// toServerPayload ports toServerPayload (capacityDrainActive is always
// false - see package doc).
func (s *Service) toServerPayload(ctx context.Context, in serverPayloadInput) AeroServerInfoPayload {
	runtime := servers.RuntimeFor(in.RuntimeMap, in.NodeID)
	liveStatusEnum := livestatus.Compute(livestatus.Input{
		ServerID:           in.ID,
		NodeID:             in.NodeID,
		DesiredStatus:      string(in.Status),
		NodeConnected:      runtime.NodeConnected,
		RunningServerIDs:   runtime.RunningServerIDs,
		HeartbeatCount:     runtime.HeartbeatCount,
		NodeReconnectAgeMs: runtime.NodeReconnectAgeMs,
	})
	currentPlayers, maxPlayers := s.resolvePlayers(in.ID, in.CurrentPlayers, in.MaxPlayers)
	joinable := liveStatusEnum == types.ServerStatus_SERVER_STATUS_RUNNING && currentPlayers < maxPlayers

	payload := AeroServerInfoPayload{
		ID:             in.ID,
		Name:           in.Name,
		Status:         mappers.ServerStatusToJSON(mappers.ServerStatusFromDb(string(in.Status))),
		Software:       mappers.ServerSoftwareToJSON(mappers.ServerSoftwareFromDb(string(in.Software))),
		LiveStatus:     mappers.ServerStatusToJSON(liveStatusEnum),
		CurrentPlayers: currentPlayers,
		MaxPlayers:     maxPlayers,
		GroupID:        in.GroupID,
		GroupName:      in.GroupName,
		Joinable:       joinable,
		ProxyName:      in.Name,
	}
	if motd, ok := s.GetAeroSelfMotd(ctx, in.ID); ok {
		payload.Motd = &motd
	}
	return payload
}

func toGroupMember(payload AeroServerInfoPayload) AeroGroupMemberPayload {
	return AeroGroupMemberPayload{
		ID:             payload.ID,
		Name:           payload.Name,
		ProxyName:      payload.ProxyName,
		LiveStatus:     payload.LiveStatus,
		CurrentPlayers: payload.CurrentPlayers,
		MaxPlayers:     payload.MaxPlayers,
		Joinable:       payload.Joinable,
		Motd:           payload.Motd,
	}
}

// LobbyTarget is the joinable lobby group target for capacity-drain transfer.
type LobbyTarget struct {
	GroupID   string
	GroupName string
}

// FindJoinableLobbyGroupForOwner ports findJoinableLobbyGroupForOwner.
func (s *Service) FindJoinableLobbyGroupForOwner(ctx context.Context, ownerID, excludeGroupID string) (*LobbyTarget, error) {
	rows, err := s.q.ListOwnerLobbyGroupsForAero(ctx, db.ListOwnerLobbyGroupsForAeroParams{
		OwnerID: &ownerID, ID: excludeGroupID,
	})
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	runtimeMap := servers.BuildRuntimeMap(s.nodes)
	type candidate struct {
		groupID, groupName string
		players            int32
		name               string
	}
	var best *candidate
	byGroup := map[string][]db.ListOwnerLobbyGroupsForAeroRow{}
	groupNames := map[string]string{}
	for _, row := range rows {
		byGroup[row.ID] = append(byGroup[row.ID], row)
		groupNames[row.ID] = row.Name
	}
	for groupID, members := range byGroup {
		if hasActiveCapacityDrainJSON(members[0].Scaling) {
			continue
		}
		for _, row := range members {
			if row.ServerID == nil || row.ServerName == nil || row.Status == nil || row.Software == nil || row.NodeID == nil {
				continue
			}
			maxP, curP := int32(1), int32(0)
			if row.MaxPlayers != nil {
				maxP = *row.MaxPlayers
			}
			if row.CurrentPlayers != nil {
				curP = *row.CurrentPlayers
			}
			gn := groupNames[groupID]
			snap := s.toServerPayload(ctx, serverPayloadInput{
				ID: *row.ServerID, Name: *row.ServerName,
				Status: *row.Status, Software: *row.Software,
				NodeID: *row.NodeID, MaxPlayers: maxP,
				CurrentPlayers: curP, GroupID: &groupID, GroupName: &gn,
				RuntimeMap: runtimeMap,
			})
			if !snap.Joinable {
				continue
			}
			c := &candidate{groupID: groupID, groupName: gn, players: snap.CurrentPlayers, name: snap.Name}
			if best == nil || c.players < best.players || (c.players == best.players && c.name < best.name) {
				best = c
			}
		}
	}
	if best == nil {
		return nil, nil
	}
	return &LobbyTarget{GroupID: best.groupID, GroupName: best.groupName}, nil
}

func hasActiveCapacityDrainJSON(scalingJSON []byte) bool {
	return strings.Contains(string(scalingJSON), `"capacityDrain"`)
}

func aggregateGroupLiveStatus(members []AeroGroupMemberPayload) string {
	if len(members) == 0 {
		return "searching"
	}

	var running []AeroGroupMemberPayload
	var starting int
	for _, m := range members {
		if m.LiveStatus == "RUNNING" || m.LiveStatus == "running" {
			running = append(running, m)
			continue
		}
		switch m.LiveStatus {
		case "STARTING", "starting", "PROVISIONING", "provisioning", "RESTARTING", "restarting":
			starting++
		}
	}

	if len(running) == 0 {
		if starting > 0 {
			return "starting"
		}
		return "searching"
	}

	var totalPlayers int32
	allFull := true
	for _, m := range running {
		totalPlayers += m.CurrentPlayers
		if m.CurrentPlayers < m.MaxPlayers {
			allFull = false
		}
	}
	if allFull {
		return "full"
	}
	if totalPlayers == 0 {
		return "empty"
	}
	return "online"
}

// GetAeroServerInfo ports getAeroServerInfo.
func (s *Service) GetAeroServerInfo(ctx context.Context, serverID string) (*AeroServerInfoPayload, *common.ServiceError) {
	row, err := s.q.GetServerByIDWithGroup(ctx, serverID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, common.Err("Server not found", "NOT_FOUND")
	}
	if err != nil {
		return nil, common.Err(err.Error(), "AERO_SERVER_INFO_ERROR")
	}

	runtimeMap := servers.BuildRuntimeMap(s.nodes)
	payload := s.toServerPayload(ctx, serverPayloadInput{
		ID:             row.ID,
		Name:           row.Name,
		Status:         row.Status,
		Software:       row.Software,
		NodeID:         row.NodeID,
		MaxPlayers:     row.MaxPlayers,
		CurrentPlayers: row.CurrentPlayers,
		GroupID:        row.GroupID,
		GroupName:      row.GroupName,
		RuntimeMap:     runtimeMap,
	})
	return &payload, nil
}

// ListAeroServersForActor ports listAeroServersForActor.
func (s *Service) ListAeroServersForActor(ctx context.Context, actorServerID string) ([]AeroServerInfoPayload, *common.ServiceError) {
	actor, err := s.q.GetAeroActorByID(ctx, actorServerID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, common.Err("Actor server not found", "NOT_FOUND")
	}
	if err != nil {
		return nil, common.Err(err.Error(), "AERO_LIST_SERVERS_ERROR")
	}
	if actor.OwnerID == nil || *actor.OwnerID == "" {
		return []AeroServerInfoPayload{}, nil
	}

	rows, err := s.q.ListServersByOwnerForAero(ctx, actor.OwnerID)
	if err != nil {
		return nil, common.Err(err.Error(), "AERO_LIST_SERVERS_ERROR")
	}

	runtimeMap := servers.BuildRuntimeMap(s.nodes)
	payload := make([]AeroServerInfoPayload, 0, len(rows))
	for _, row := range rows {
		payload = append(payload, s.toServerPayload(ctx, serverPayloadInput{
			ID:             row.ID,
			Name:           row.Name,
			Status:         row.Status,
			Software:       row.Software,
			NodeID:         row.NodeID,
			MaxPlayers:     row.MaxPlayers,
			CurrentPlayers: row.CurrentPlayers,
			GroupID:        row.GroupID,
			GroupName:      row.GroupName,
			RuntimeMap:     runtimeMap,
		}))
	}
	return payload, nil
}

// ListAeroGroupsForActor ports listAeroGroupsForActor.
func (s *Service) ListAeroGroupsForActor(ctx context.Context, actorServerID string) ([]AeroGroupInfoPayload, *common.ServiceError) {
	actor, err := s.q.GetAeroActorByID(ctx, actorServerID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, common.Err("Actor server not found", "NOT_FOUND")
	}
	if err != nil {
		return nil, common.Err(err.Error(), "AERO_LIST_GROUPS_ERROR")
	}
	if actor.OwnerID == nil || *actor.OwnerID == "" {
		return []AeroGroupInfoPayload{}, nil
	}

	groups, err := s.q.ListServerGroupsByOwnerForAero(ctx, actor.OwnerID)
	if err != nil {
		return nil, common.Err(err.Error(), "AERO_LIST_GROUPS_ERROR")
	}
	memberRows, err := s.q.ListServersByOwnerForAero(ctx, actor.OwnerID)
	if err != nil {
		return nil, common.Err(err.Error(), "AERO_LIST_GROUPS_ERROR")
	}

	byGroup := map[string][]db.ListServersByOwnerForAeroRow{}
	for _, row := range memberRows {
		if row.GroupID == nil {
			continue
		}
		byGroup[*row.GroupID] = append(byGroup[*row.GroupID], row)
	}

	runtimeMap := servers.BuildRuntimeMap(s.nodes)
	payload := make([]AeroGroupInfoPayload, 0, len(groups))
	for _, group := range groups {
		groupName := group.Name
		members := make([]AeroGroupMemberPayload, 0, len(byGroup[group.ID]))
		var currentPlayers, maxPlayers int32
		for _, row := range byGroup[group.ID] {
			snap := s.toServerPayload(ctx, serverPayloadInput{
				ID:             row.ID,
				Name:           row.Name,
				Status:         row.Status,
				Software:       row.Software,
				NodeID:         row.NodeID,
				MaxPlayers:     row.MaxPlayers,
				CurrentPlayers: row.CurrentPlayers,
				GroupID:        row.GroupID,
				GroupName:      &groupName,
				RuntimeMap:     runtimeMap,
			})
			member := toGroupMember(snap)
			members = append(members, member)
			currentPlayers += member.CurrentPlayers
			maxPlayers += member.MaxPlayers
		}

		payload = append(payload, AeroGroupInfoPayload{
			ID:             group.ID,
			Name:           group.Name,
			Status:         string(group.Status),
			CurrentPlayers: currentPlayers,
			MaxPlayers:     maxPlayers,
			MemberCount:    len(members),
			LiveStatus:     aggregateGroupLiveStatus(members),
			PlayerDistribution: mappers.PlayerDistributionStrategyToJSON(
				mappers.PlayerDistributionStrategyFromDb(string(group.PlayerDistribution)),
			),
			Members: members,
		})
	}
	return payload, nil
}
