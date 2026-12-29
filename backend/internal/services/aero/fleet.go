// fleet.go ports backend/services/aero/servers.ts: Aero panel API
// server/group lookups for plugins (fleet bridge) - GET /servers,
// GET /servers/:id, GET /groups, with short-TTL fleet caching, batch Redis
// MGET self-status lookups, and drain-aware joinability (R2).
package aero

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/generated/mappers"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/project"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/common"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/servers"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/servers/livestatus"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/topology"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
	types "github.com/Aelion-Solutions/aelion-cloud/gen/go/aelion/cloud/v2/types"
)

// PanelVersion is derived from spec/project.tsp with VCS source-build metadata.
var PanelVersion = project.ResolvedVersion()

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
	ID              string   `json:"id"`
	Name            string   `json:"name"`
	Status          string   `json:"status"`
	Software        string   `json:"software"`
	LiveStatus      string   `json:"liveStatus"`
	CurrentPlayers  int32    `json:"currentPlayers"`
	MaxPlayers      int32    `json:"maxPlayers"`
	GroupID         *string  `json:"groupId"`
	GroupName       *string  `json:"groupName"`
	Joinable        bool     `json:"joinable"`
	Draining        bool     `json:"draining"`
	ProxyName       string   `json:"proxyName"`
	Motd            *string  `json:"motd,omitempty"`
	Tps             *float64 `json:"tps,omitempty"`
	Mspt            *float64 `json:"mspt,omitempty"`
	CustomState     *string  `json:"customState,omitempty"`
	GameGroup       *string  `json:"gameGroup,omitempty"`
	MapName         *string  `json:"mapName,omitempty"`
	ReadinessState  *string  `json:"readinessState,omitempty"`
	ReadinessReason *string  `json:"readinessReason,omitempty"`
}

// AeroGroupMemberPayload ports AeroGroupMemberPayload.
type AeroGroupMemberPayload struct {
	ID              string  `json:"id"`
	Name            string  `json:"name"`
	ProxyName       string  `json:"proxyName"`
	LiveStatus      string  `json:"liveStatus"`
	CurrentPlayers  int32   `json:"currentPlayers"`
	MaxPlayers      int32   `json:"maxPlayers"`
	Joinable        bool    `json:"joinable"`
	Draining        bool    `json:"draining"`
	Motd            *string `json:"motd,omitempty"`
	CustomState     *string `json:"customState,omitempty"`
	GameGroup       *string `json:"gameGroup,omitempty"`
	MapName         *string `json:"mapName,omitempty"`
	ReadinessState  *string `json:"readinessState,omitempty"`
	ReadinessReason *string `json:"readinessReason,omitempty"`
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
	ID   string
	Name string
	// ProxyConfigName is the custom name on the proxy, if the server has one.
	ProxyConfigName      *string
	Status               db.ServerStatus
	Software             db.ServerSoftware
	NodeID               string
	MaxPlayers           int32
	CurrentPlayers       int32
	GroupID              *string
	GroupName            *string
	Draining             bool
	ReadinessGateEnabled bool
	SelfStatusLoaded     bool
	SelfStatus           aeroSelfStatus
	RuntimeMap           livestatus.RuntimeMap
}

// toServerPayload constructs the Aero fleet payload for one server, respecting
// drain-aware joinability (R2), plugin-reported customState / localJoinable,
// fail-closed readiness gates, and pre-batched self-status lookups when provided.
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

	selfStatus := in.SelfStatus
	if !in.SelfStatusLoaded {
		if loaded, ok := s.GetAeroSelfStatus(ctx, in.ID); ok {
			selfStatus = loaded
		}
	}

	joinable := liveStatusEnum == types.ServerStatus_SERVER_STATUS_RUNNING &&
		currentPlayers < maxPlayers &&
		!in.Draining
	if selfStatus.LocalJoinable != nil && !*selfStatus.LocalJoinable {
		joinable = false
	}
	if selfStatus.ReadinessState == servers.ReadinessStatePending ||
		selfStatus.ReadinessState == servers.ReadinessStateFailed {
		joinable = false
	}
	if in.ReadinessGateEnabled && selfStatus.ReadinessState != servers.ReadinessStateReady {
		joinable = false
	}

	payload := AeroServerInfoPayload{
		ID:              in.ID,
		Name:            in.Name,
		Status:          mappers.ServerStatusToJSON(mappers.ServerStatusFromDb(string(in.Status))),
		Software:        mappers.ServerSoftwareToJSON(mappers.ServerSoftwareFromDb(string(in.Software))),
		LiveStatus:      mappers.ServerStatusToJSON(liveStatusEnum),
		CurrentPlayers:  currentPlayers,
		MaxPlayers:      maxPlayers,
		GroupID:         in.GroupID,
		GroupName:       in.GroupName,
		Joinable:        joinable,
		Draining:        in.Draining,
		ProxyName:       proxyNameOf(in.Name, in.ProxyConfigName),
		Motd:            optionalNonEmptyString(selfStatus.Motd),
		CustomState:     optionalNonEmptyString(selfStatus.CustomState),
		GameGroup:       optionalNonEmptyString(selfStatus.GameGroup),
		MapName:         optionalNonEmptyString(selfStatus.MapName),
		ReadinessState:  optionalNonEmptyString(selfStatus.ReadinessState),
		ReadinessReason: optionalNonEmptyString(selfStatus.ReadinessReason),
	}
	if selfStatus.Tps != nil {
		v := *selfStatus.Tps
		payload.Tps = &v
	}
	if selfStatus.Mspt != nil {
		v := *selfStatus.Mspt
		payload.Mspt = &v
	}
	return payload
}

// proxyNameOf returns the name a server goes by on its proxy. Without a custom
// name that is the plain server name, which Aero cleans up itself.
func proxyNameOf(name string, configName *string) string {
	if configName == nil || strings.TrimSpace(*configName) == "" {
		return name
	}
	return topology.ResolveRegistryName(configName, name)
}

func optionalNonEmptyString(s string) *string {
	if s == "" {
		return nil
	}
	v := s
	return &v
}

func toGroupMember(payload AeroServerInfoPayload) AeroGroupMemberPayload {
	return AeroGroupMemberPayload{
		ID:              payload.ID,
		Name:            payload.Name,
		ProxyName:       payload.ProxyName,
		LiveStatus:      payload.LiveStatus,
		CurrentPlayers:  payload.CurrentPlayers,
		MaxPlayers:      payload.MaxPlayers,
		Joinable:        payload.Joinable,
		Draining:        payload.Draining,
		Motd:            payload.Motd,
		CustomState:     payload.CustomState,
		GameGroup:       payload.GameGroup,
		MapName:         payload.MapName,
		ReadinessState:  payload.ReadinessState,
		ReadinessReason: payload.ReadinessReason,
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
	drainingNodes := s.loadDrainingNodeSet(ctx)
	lobbyGroupIDs := make([]string, 0, len(byGroup))
	for groupID := range byGroup {
		lobbyGroupIDs = append(lobbyGroupIDs, groupID)
	}
	readinessGatedGroups := s.loadReadinessGatedGroupSet(ctx, lobbyGroupIDs)
	var lobbyServerIDs []string
	for _, row := range rows {
		if row.ServerID != nil {
			lobbyServerIDs = append(lobbyServerIDs, *row.ServerID)
		}
	}
	selfStatuses := s.GetAeroSelfStatuses(ctx, lobbyServerIDs)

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
				Draining:             drainingNodes[*row.NodeID],
				ReadinessGateEnabled: readinessGatedGroups[groupID],
				SelfStatusLoaded:     true,
				SelfStatus:           selfStatuses[*row.ServerID],
				RuntimeMap:           runtimeMap,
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

type capacityDrainProbe struct {
	CapacityDrain *struct {
		StartedAt string `json:"startedAt"`
	} `json:"capacityDrain"`
}

func hasActiveCapacityDrainJSON(scalingJSON []byte) bool {
	if len(scalingJSON) == 0 {
		return false
	}
	var probe capacityDrainProbe
	if json.Unmarshal(scalingJSON, &probe) != nil {
		return false
	}
	return probe.CapacityDrain != nil && strings.TrimSpace(probe.CapacityDrain.StartedAt) != ""
}

type gradualRolloutTarget struct {
	TemplateID string
	Revision   int
}

type templateDeployProbe struct {
	Rollout *struct {
		Mode             string `json:"mode"`
		TargetTemplateID string `json:"targetTemplateId"`
		TargetRevision   int    `json:"targetRevision"`
	} `json:"rollout"`
}

func parseActiveGradualRollout(deployJSON []byte) (gradualRolloutTarget, bool) {
	if len(deployJSON) == 0 {
		return gradualRolloutTarget{}, false
	}
	var probe templateDeployProbe
	if json.Unmarshal(deployJSON, &probe) != nil || probe.Rollout == nil {
		return gradualRolloutTarget{}, false
	}
	if !strings.EqualFold(strings.TrimSpace(probe.Rollout.Mode), "gradual") {
		return gradualRolloutTarget{}, false
	}
	return gradualRolloutTarget{
		TemplateID: probe.Rollout.TargetTemplateID,
		Revision:   probe.Rollout.TargetRevision,
	}, true
}

func isRolloutServerStale(templateID *string, templateRevision *int32, target gradualRolloutTarget) bool {
	if templateID == nil || *templateID != target.TemplateID {
		return true
	}
	if templateRevision == nil {
		return true
	}
	return int(*templateRevision) < target.Revision
}

func isNodeDrainingOrMaintenance(node db.Node) bool {
	if node.IsDraining {
		return true
	}
	return node.Status != nil && *node.Status == db.PersistedNodeStatusMAINTENANCE
}

type fleetDrainContext struct {
	drainingNodes        map[string]bool
	drainingGroups       map[string]bool
	readinessGatedGroups map[string]bool
	staleRolloutServers  map[string]bool
	isGracefullyDraining func(serverID string) bool
}

func (c fleetDrainContext) isServerDraining(serverID, nodeID string, groupID *string) bool {
	if c.isGracefullyDraining != nil && c.isGracefullyDraining(serverID) {
		return true
	}
	if c.drainingNodes[nodeID] {
		return true
	}
	if groupID != nil && *groupID != "" && c.drainingGroups[*groupID] {
		return true
	}
	return c.staleRolloutServers[serverID]
}

func (c fleetDrainContext) isReadinessGateEnabled(groupID *string) bool {
	if groupID == nil || *groupID == "" {
		return false
	}
	return c.readinessGatedGroups[*groupID]
}

func (s *Service) loadReadinessGatedGroupSet(ctx context.Context, groupIDs []string) map[string]bool {
	out := make(map[string]bool)
	if len(groupIDs) == 0 {
		return out
	}
	groups, err := s.q.ListServerGroups(ctx, groupIDs)
	if err != nil {
		return out
	}
	for _, g := range groups {
		if servers.IsReadinessGateEnabled(g.ServerConfig) {
			out[g.ID] = true
		}
	}
	return out
}

func (s *Service) loadDrainingNodeSet(ctx context.Context) map[string]bool {
	out := make(map[string]bool)
	nodes, err := s.q.ListNodes(ctx)
	if err != nil {
		return out
	}
	for _, n := range nodes {
		if isNodeDrainingOrMaintenance(n) {
			out[n.ID] = true
		}
	}
	return out
}

func (s *Service) loadFleetDrainContext(ctx context.Context, groupIDs []string) fleetDrainContext {
	dc := fleetDrainContext{
		drainingNodes:        s.loadDrainingNodeSet(ctx),
		drainingGroups:       make(map[string]bool),
		readinessGatedGroups: make(map[string]bool),
		staleRolloutServers:  make(map[string]bool),
		isGracefullyDraining: s.isGracefullyDraining,
	}
	if len(groupIDs) == 0 {
		return dc
	}
	groups, err := s.q.ListServerGroups(ctx, groupIDs)
	if err != nil {
		return dc
	}
	for _, g := range groups {
		if servers.IsReadinessGateEnabled(g.ServerConfig) {
			dc.readinessGatedGroups[g.ID] = true
		}
		if hasActiveCapacityDrainJSON(g.Scaling) {
			dc.drainingGroups[g.ID] = true
			continue
		}
		target, gradual := parseActiveGradualRollout(g.TemplateDeploy)
		if !gradual {
			continue
		}
		gid := g.ID
		summaries, sumErr := s.q.ListGroupServerSummaries(ctx, &gid)
		if sumErr != nil {
			continue
		}
		for _, srv := range summaries {
			if isRolloutServerStale(srv.TemplateID, srv.TemplateRevision, target) {
				dc.staleRolloutServers[srv.ID] = true
			}
		}
	}
	return dc
}

func (s *Service) singleServerGroupFlags(ctx context.Context, row db.GetServerByIDWithGroupRow) (draining, readinessGateEnabled bool) {
	if s.isGracefullyDraining != nil && s.isGracefullyDraining(row.ID) {
		draining = true
	}
	if !draining {
		if node, err := s.q.GetNodeByID(ctx, row.NodeID); err == nil && isNodeDrainingOrMaintenance(node) {
			draining = true
		}
	}
	if row.GroupID == nil || *row.GroupID == "" {
		return draining, false
	}
	grp, err := s.q.GetServerGroupByID(ctx, *row.GroupID)
	if err != nil {
		return draining, false
	}
	readinessGateEnabled = servers.IsReadinessGateEnabled(grp.ServerConfig)
	if draining {
		return true, readinessGateEnabled
	}
	if hasActiveCapacityDrainJSON(grp.Scaling) {
		return true, readinessGateEnabled
	}
	target, gradual := parseActiveGradualRollout(grp.TemplateDeploy)
	if !gradual {
		return false, readinessGateEnabled
	}
	srv, err := s.q.GetServerByID(ctx, row.ID)
	if err != nil {
		return false, readinessGateEnabled
	}
	return isRolloutServerStale(srv.TemplateID, srv.TemplateRevision, target), readinessGateEnabled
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

	proxies, err := s.q.ListParentsOfServer(ctx, serverID)
	if err != nil {
		return nil, common.Err(err.Error(), "AERO_SERVER_INFO_ERROR")
	}
	var proxyConfigName *string
	if len(proxies) > 0 {
		proxyConfigName = proxies[0].ConfigName
	}

	runtimeMap := servers.BuildRuntimeMap(s.nodes)
	draining, readinessGateEnabled := s.singleServerGroupFlags(ctx, row)
	payload := s.toServerPayload(ctx, serverPayloadInput{
		ID:                   row.ID,
		Name:                 row.Name,
		ProxyConfigName:      proxyConfigName,
		Status:               row.Status,
		Software:             row.Software,
		NodeID:               row.NodeID,
		MaxPlayers:           row.MaxPlayers,
		CurrentPlayers:       row.CurrentPlayers,
		GroupID:              row.GroupID,
		GroupName:            row.GroupName,
		Draining:             draining,
		ReadinessGateEnabled: readinessGateEnabled,
		RuntimeMap:           runtimeMap,
	})
	return &payload, nil
}

func (s *Service) resolveActorOwnerID(ctx context.Context, actorServerID string, errCode string) (string, bool, *common.ServiceError) {
	now := time.Now()
	if s.cache != nil {
		s.cache.mu.RLock()
		ttl := s.cache.tokenTTL
		entry, ok := s.cache.actorOwner[actorServerID]
		s.cache.mu.RUnlock()
		if ok && ttl > 0 && now.Before(entry.expiresAt) {
			return entry.ownerID, entry.hasOwner, nil
		}
	}

	actor, err := s.q.GetAeroActorByID(ctx, actorServerID)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", false, common.Err("Actor server not found", "NOT_FOUND")
	}
	if err != nil {
		return "", false, common.Err(err.Error(), errCode)
	}
	ownerID := ""
	hasOwner := actor.OwnerID != nil && *actor.OwnerID != ""
	if hasOwner {
		ownerID = *actor.OwnerID
	}
	if s.cache != nil {
		s.cache.mu.Lock()
		if s.cache.tokenTTL > 0 {
			s.cache.actorOwner[actorServerID] = cachedActorOwnerEntry{
				ownerID:   ownerID,
				hasOwner:  hasOwner,
				expiresAt: now.Add(s.cache.tokenTTL),
			}
		}
		s.cache.mu.Unlock()
	}
	return ownerID, hasOwner, nil
}

func cloneServerPayloads(in []AeroServerInfoPayload) []AeroServerInfoPayload {
	out := make([]AeroServerInfoPayload, len(in))
	copy(out, in)
	return out
}

func cloneGroupPayloads(in []AeroGroupInfoPayload) []AeroGroupInfoPayload {
	out := make([]AeroGroupInfoPayload, len(in))
	for i, g := range in {
		g.Members = append([]AeroGroupMemberPayload(nil), g.Members...)
		out[i] = g
	}
	return out
}

func uniqueGroupIDsFromServers(rows []db.ListServersByOwnerForAeroRow) []string {
	seen := make(map[string]struct{})
	out := make([]string, 0)
	for _, r := range rows {
		if r.GroupID == nil || *r.GroupID == "" {
			continue
		}
		if _, ok := seen[*r.GroupID]; !ok {
			seen[*r.GroupID] = struct{}{}
			out = append(out, *r.GroupID)
		}
	}
	return out
}

// ListAeroServersForActor ports listAeroServersForActor with short-TTL
// owner-scoped caching, singleflight coalescing, batch Redis MGET, and R2
// drain-aware joinability.
func (s *Service) ListAeroServersForActor(ctx context.Context, actorServerID string) ([]AeroServerInfoPayload, *common.ServiceError) {
	ownerID, hasOwner, svcErr := s.resolveActorOwnerID(ctx, actorServerID, "AERO_LIST_SERVERS_ERROR")
	if svcErr != nil {
		return nil, svcErr
	}
	if !hasOwner {
		return []AeroServerInfoPayload{}, nil
	}

	now := time.Now()
	if s.cache != nil {
		s.cache.mu.RLock()
		ttl := s.cache.fleetTTL
		entry, ok := s.cache.serversByOwn[ownerID]
		s.cache.mu.RUnlock()
		if ok && ttl > 0 && now.Before(entry.expiresAt) {
			return cloneServerPayloads(entry.items), nil
		}

		val, errVal := s.cache.doFlight("servers:"+ownerID, func() (any, any) {
			items, err := s.fetchAeroServersForOwner(ctx, ownerID)
			if err != nil {
				return nil, err
			}
			s.cache.mu.Lock()
			if s.cache.fleetTTL > 0 {
				s.cache.serversByOwn[ownerID] = cachedServersEntry{
					items:     items,
					expiresAt: time.Now().Add(s.cache.fleetTTL),
				}
			}
			s.cache.mu.Unlock()
			return items, nil
		})
		if errVal != nil {
			return nil, errVal.(*common.ServiceError)
		}
		return cloneServerPayloads(val.([]AeroServerInfoPayload)), nil
	}
	return s.fetchAeroServersForOwner(ctx, ownerID)
}

func (s *Service) fetchAeroServersForOwner(ctx context.Context, ownerID string) ([]AeroServerInfoPayload, *common.ServiceError) {
	rows, err := s.q.ListServersByOwnerForAero(ctx, &ownerID)
	if err != nil {
		return nil, common.Err(err.Error(), "AERO_LIST_SERVERS_ERROR")
	}

	serverIDs := make([]string, len(rows))
	for i, row := range rows {
		serverIDs[i] = row.ID
	}
	selfStatuses := s.GetAeroSelfStatuses(ctx, serverIDs)
	drainCtx := s.loadFleetDrainContext(ctx, uniqueGroupIDsFromServers(rows))
	runtimeMap := servers.BuildRuntimeMap(s.nodes)

	payload := make([]AeroServerInfoPayload, 0, len(rows))
	for _, row := range rows {
		payload = append(payload, s.toServerPayload(ctx, serverPayloadInput{
			ID:                   row.ID,
			Name:                 row.Name,
			ProxyConfigName:      row.ProxyConfigName,
			Status:               row.Status,
			Software:             row.Software,
			NodeID:               row.NodeID,
			MaxPlayers:           row.MaxPlayers,
			CurrentPlayers:       row.CurrentPlayers,
			GroupID:              row.GroupID,
			GroupName:            row.GroupName,
			Draining:             drainCtx.isServerDraining(row.ID, row.NodeID, row.GroupID),
			ReadinessGateEnabled: drainCtx.isReadinessGateEnabled(row.GroupID),
			SelfStatusLoaded:     true,
			SelfStatus:           selfStatuses[row.ID],
			RuntimeMap:           runtimeMap,
		}))
	}
	return payload, nil
}

// ListAeroGroupsForActor ports listAeroGroupsForActor with short-TTL
// owner-scoped caching, singleflight coalescing, batch Redis MGET, and R2
// drain-aware joinability.
func (s *Service) ListAeroGroupsForActor(ctx context.Context, actorServerID string) ([]AeroGroupInfoPayload, *common.ServiceError) {
	ownerID, hasOwner, svcErr := s.resolveActorOwnerID(ctx, actorServerID, "AERO_LIST_GROUPS_ERROR")
	if svcErr != nil {
		return nil, svcErr
	}
	if !hasOwner {
		return []AeroGroupInfoPayload{}, nil
	}

	now := time.Now()
	if s.cache != nil {
		s.cache.mu.RLock()
		ttl := s.cache.fleetTTL
		entry, ok := s.cache.groupsByOwn[ownerID]
		s.cache.mu.RUnlock()
		if ok && ttl > 0 && now.Before(entry.expiresAt) {
			return cloneGroupPayloads(entry.items), nil
		}

		val, errVal := s.cache.doFlight("groups:"+ownerID, func() (any, any) {
			items, err := s.fetchAeroGroupsForOwner(ctx, ownerID)
			if err != nil {
				return nil, err
			}
			s.cache.mu.Lock()
			if s.cache.fleetTTL > 0 {
				s.cache.groupsByOwn[ownerID] = cachedGroupsEntry{
					items:     items,
					expiresAt: time.Now().Add(s.cache.fleetTTL),
				}
			}
			s.cache.mu.Unlock()
			return items, nil
		})
		if errVal != nil {
			return nil, errVal.(*common.ServiceError)
		}
		return cloneGroupPayloads(val.([]AeroGroupInfoPayload)), nil
	}
	return s.fetchAeroGroupsForOwner(ctx, ownerID)
}

func (s *Service) fetchAeroGroupsForOwner(ctx context.Context, ownerID string) ([]AeroGroupInfoPayload, *common.ServiceError) {
	groups, err := s.q.ListServerGroupsByOwnerForAero(ctx, &ownerID)
	if err != nil {
		return nil, common.Err(err.Error(), "AERO_LIST_GROUPS_ERROR")
	}
	memberRows, err := s.q.ListServersByOwnerForAero(ctx, &ownerID)
	if err != nil {
		return nil, common.Err(err.Error(), "AERO_LIST_GROUPS_ERROR")
	}

	byGroup := map[string][]db.ListServersByOwnerForAeroRow{}
	memberServerIDs := make([]string, 0, len(memberRows))
	for _, row := range memberRows {
		if row.GroupID == nil {
			continue
		}
		byGroup[*row.GroupID] = append(byGroup[*row.GroupID], row)
		memberServerIDs = append(memberServerIDs, row.ID)
	}

	groupIDs := make([]string, len(groups))
	for i, g := range groups {
		groupIDs[i] = g.ID
	}
	selfStatuses := s.GetAeroSelfStatuses(ctx, memberServerIDs)
	drainCtx := s.loadFleetDrainContext(ctx, groupIDs)
	runtimeMap := servers.BuildRuntimeMap(s.nodes)

	payload := make([]AeroGroupInfoPayload, 0, len(groups))
	for _, group := range groups {
		groupName := group.Name
		members := make([]AeroGroupMemberPayload, 0, len(byGroup[group.ID]))
		var currentPlayers, maxPlayers int32
		for _, row := range byGroup[group.ID] {
			snap := s.toServerPayload(ctx, serverPayloadInput{
				ID:                   row.ID,
				Name:                 row.Name,
				ProxyConfigName:      row.ProxyConfigName,
				Status:               row.Status,
				Software:             row.Software,
				NodeID:               row.NodeID,
				MaxPlayers:           row.MaxPlayers,
				CurrentPlayers:       row.CurrentPlayers,
				GroupID:              row.GroupID,
				GroupName:            &groupName,
				Draining:             drainCtx.isServerDraining(row.ID, row.NodeID, row.GroupID),
				ReadinessGateEnabled: drainCtx.isReadinessGateEnabled(row.GroupID),
				SelfStatusLoaded:     true,
				SelfStatus:           selfStatuses[row.ID],
				RuntimeMap:           runtimeMap,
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
