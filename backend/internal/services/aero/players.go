// players.go ports backend/services/aero/players.ts: panel -> daemon ->
// Aero control API kick/transfer/list players.
package aero

import (
	"context"
	"encoding/json"
	"errors"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/domain/serverguards"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/generated/mappers"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/controls"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/common"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/topology"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
	types "github.com/Aelion-Solutions/aelion-cloud/gen/go/aelion/cloud/v2/types"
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
	// LeaveServer keeps ServerID itself from being picked as the target of a group
	// transfer. Set it when the player has to get off that server.
	LeaveServer bool
}

// AeroPlayerEntry ports AeroPlayerEntry and carries optional Wave E telemetry.
type AeroPlayerEntry struct {
	UUID               string `json:"uuid"`
	Name               string `json:"name"`
	PingMs             *int64 `json:"pingMs,omitempty"`
	ProtocolVersion    *int32 `json:"protocolVersion,omitempty"`
	ConnectedAtEpochMs *int64 `json:"connectedAtEpochMs,omitempty"`
}

// LivePlayerEntry is one deduplicated network player returned by GET /api/players.
type LivePlayerEntry struct {
	UUID            string  `json:"uuid"`
	Username        string  `json:"username"`
	ServerID        string  `json:"serverId"`
	ServerName      string  `json:"serverName"`
	GroupID         *string `json:"groupId,omitempty"`
	GroupName       *string `json:"groupName,omitempty"`
	ProxyServerID   *string `json:"proxyServerId,omitempty"`
	ProxyServerName *string `json:"proxyServerName,omitempty"`
	PingMs          *int64  `json:"pingMs,omitempty"`
	ProtocolVersion *int32  `json:"protocolVersion,omitempty"`
	ConnectedAt     *string `json:"connectedAt,omitempty"`
}

// LivePlayersFilter narrows GET /api/players results after proxy/backend deduplication.
type LivePlayersFilter struct {
	Search   string
	ServerID string
	GroupID  string
}

// LivePlayersResult is the data envelope for GET /api/players.
type LivePlayersResult struct {
	Total   int               `json:"total"`
	Players []LivePlayerEntry `json:"players"`
}

// LivePlayerServer describes one accessible running Aero-capable server to query.
type LivePlayerServer struct {
	ID        string
	Name      string
	NodeID    string
	Software  db.ServerSoftware
	GroupID   *string
	GroupName *string
}

// ServerPlayerSnapshot pairs one queried server with its reported Aero players.
type ServerPlayerSnapshot struct {
	Server  LivePlayerServer
	Players []AeroPlayerEntry
}

// FindServerByIDOrName ports findServer.
func FindServerByIDOrName(list []AeroServerInfoPayload, idOrName string) *AeroServerInfoPayload {
	key := strings.ToLower(strings.TrimSpace(idOrName))
	for i := range list {
		if strings.ToLower(list[i].ID) == key || strings.ToLower(list[i].Name) == key {
			return &list[i]
		}
	}
	return nil
}

// MayBeNamedOnProxy reports whether a proxy could know the server by this name.
func MayBeNamedOnProxy(server AeroServerInfoPayload, name string) bool {
	name = strings.TrimSpace(name)
	if strings.EqualFold(server.ID, name) || strings.EqualFold(server.Name, name) || strings.EqualFold(server.ProxyName, name) {
		return true
	}
	cleaned := topology.SanitizeBackendName(name)
	return strings.EqualFold(topology.SanitizeBackendName(server.Name), cleaned) ||
		strings.EqualFold(topology.SanitizeBackendName(server.ProxyName), cleaned)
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
		match := FindServerByIDOrName(listed, targetServerKey)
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
	members := group.Members
	if input.LeaveServer {
		members = make([]AeroGroupMemberPayload, 0, len(group.Members))
		for _, m := range group.Members {
			if m.ID != input.ServerID {
				members = append(members, m)
			}
		}
	}
	member := pickJoinableMember(members, strategy, s.rr, group.ID)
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
		entry := AeroPlayerEntry{
			UUID: uuid,
			Name: strings.TrimSpace(p.Name),
		}
		if p.PingMs != nil && *p.PingMs >= 0 {
			v := *p.PingMs
			entry.PingMs = &v
		}
		if p.ProtocolVersion != nil && *p.ProtocolVersion > 0 {
			v := *p.ProtocolVersion
			entry.ProtocolVersion = &v
		}
		if p.ConnectedAtEpochMs != nil && *p.ConnectedAtEpochMs > 0 {
			v := *p.ConnectedAtEpochMs
			entry.ConnectedAtEpochMs = &v
		}
		players = append(players, entry)
	}
	return players, nil
}

// playerSwitchWait limits how long a server waits for moved players to leave it.
const playerSwitchWait = 5 * time.Second

// PlayerLister lists the players on a server.
type PlayerLister interface {
	ListAeroPlayers(ctx context.Context, serverID string) ([]AeroPlayerEntry, *common.ServiceError)
}

// WaitForPlayersToLeave gives moved players a moment to switch servers before their old
// one stops, because a transfer only reports that the proxy accepted it. The stay players
// who could not be moved are expected to remain. It returns how many were still there at
// the end, which is everyone when the list could not be read.
func WaitForPlayersToLeave(ctx context.Context, lister PlayerLister, serverID string, moved, stay int) int {
	deadline := time.Now().Add(playerSwitchWait)
	remaining := moved + stay
	for {
		if players, svcErr := lister.ListAeroPlayers(ctx, serverID); svcErr == nil {
			remaining = len(players)
			if remaining <= stay {
				return remaining
			}
		}
		if !time.Now().Before(deadline) {
			return remaining
		}
		select {
		case <-ctx.Done():
			return remaining
		case <-time.After(250 * time.Millisecond):
		}
	}
}

const (
	livePlayersMaxConcurrency = 8
	livePlayersServerTimeout  = 4 * time.Second
)

func isProxyServerSoftware(sw db.ServerSoftware) bool {
	return serverguards.IsProxySoftware(mappers.ServerSoftwareFromDb(string(sw)))
}

// AggregateLivePlayers deduplicates players seen on both Aero proxies and
// backend servers by UUID while preserving BOTH proxyServerId/proxyServerName
// and backend serverId/serverName/groupId/groupName, then applies filters and
// deterministic sorting.
func AggregateLivePlayers(snapshots []ServerPlayerSnapshot, filter LivePlayersFilter) LivePlayersResult {
	type mergedPlayer struct {
		entry       LivePlayerEntry
		hasBackend  bool
		connectedMs int64
	}

	byUUID := make(map[string]*mergedPlayer)
	for _, snap := range snapshots {
		isProxy := isProxyServerSoftware(snap.Server.Software)
		for _, p := range snap.Players {
			uuid := strings.TrimSpace(p.UUID)
			if uuid == "" {
				continue
			}
			key := strings.ToLower(uuid)
			m, exists := byUUID[key]
			if !exists {
				m = &mergedPlayer{
					entry: LivePlayerEntry{
						UUID:     uuid,
						Username: strings.TrimSpace(p.Name),
					},
				}
				byUUID[key] = m
			} else if m.entry.Username == "" && strings.TrimSpace(p.Name) != "" {
				m.entry.Username = strings.TrimSpace(p.Name)
			}

			if isProxy {
				pid := snap.Server.ID
				pname := snap.Server.Name
				m.entry.ProxyServerID = &pid
				m.entry.ProxyServerName = &pname
				if !m.hasBackend && m.entry.ServerID == "" {
					m.entry.ServerID = snap.Server.ID
					m.entry.ServerName = snap.Server.Name
					m.entry.GroupID = snap.Server.GroupID
					m.entry.GroupName = snap.Server.GroupName
				}
			} else {
				m.hasBackend = true
				m.entry.ServerID = snap.Server.ID
				m.entry.ServerName = snap.Server.Name
				m.entry.GroupID = snap.Server.GroupID
				m.entry.GroupName = snap.Server.GroupName
			}

			if p.PingMs != nil && *p.PingMs >= 0 {
				if m.entry.PingMs == nil || !isProxy {
					v := *p.PingMs
					m.entry.PingMs = &v
				}
			}
			if p.ProtocolVersion != nil && *p.ProtocolVersion > 0 {
				if m.entry.ProtocolVersion == nil || isProxy {
					v := *p.ProtocolVersion
					m.entry.ProtocolVersion = &v
				}
			}
			if p.ConnectedAtEpochMs != nil && *p.ConnectedAtEpochMs > 0 {
				if m.connectedMs == 0 || *p.ConnectedAtEpochMs < m.connectedMs {
					m.connectedMs = *p.ConnectedAtEpochMs
					iso := time.UnixMilli(m.connectedMs).UTC().Format(time.RFC3339)
					m.entry.ConnectedAt = &iso
				}
			}
		}
	}

	search := strings.ToLower(strings.TrimSpace(filter.Search))
	serverFilter := strings.TrimSpace(filter.ServerID)
	groupFilter := strings.TrimSpace(filter.GroupID)

	players := make([]LivePlayerEntry, 0, len(byUUID))
	for _, m := range byUUID {
		e := m.entry
		if serverFilter != "" {
			matchesServer := e.ServerID == serverFilter || (e.ProxyServerID != nil && *e.ProxyServerID == serverFilter)
			if !matchesServer {
				continue
			}
		}
		if groupFilter != "" {
			if e.GroupID == nil || *e.GroupID != groupFilter {
				continue
			}
		}
		if search != "" {
			if !matchesPlayerSearch(e, search) {
				continue
			}
		}
		players = append(players, e)
	}

	sort.Slice(players, func(i, j int) bool {
		li := strings.ToLower(players[i].Username)
		lj := strings.ToLower(players[j].Username)
		if li != lj {
			return li < lj
		}
		return players[i].UUID < players[j].UUID
	})

	return LivePlayersResult{
		Total:   len(players),
		Players: players,
	}
}

func matchesPlayerSearch(e LivePlayerEntry, lowerSearch string) bool {
	if strings.Contains(strings.ToLower(e.Username), lowerSearch) ||
		strings.Contains(strings.ToLower(e.UUID), lowerSearch) ||
		strings.Contains(strings.ToLower(e.ServerName), lowerSearch) {
		return true
	}
	if e.GroupName != nil && strings.Contains(strings.ToLower(*e.GroupName), lowerSearch) {
		return true
	}
	if e.ProxyServerName != nil && strings.Contains(strings.ToLower(*e.ProxyServerName), lowerSearch) {
		return true
	}
	return false
}

// ListLiveNetworkPlayers queries connected Aero servers in parallel with bounded
// concurrency and returns deduplicated live network players.
func (s *Service) ListLiveNetworkPlayers(ctx context.Context, targets []LivePlayerServer, filter LivePlayersFilter) LivePlayersResult {
	if s == nil || s.nodes == nil || len(targets) == 0 {
		return LivePlayersResult{Total: 0, Players: []LivePlayerEntry{}}
	}

	var (
		mu        sync.Mutex
		wg        sync.WaitGroup
		sem       = make(chan struct{}, livePlayersMaxConcurrency)
		snapshots = make([]ServerPlayerSnapshot, 0, len(targets))
	)

targetLoop:
	for _, target := range targets {
		if target.ID == "" || target.NodeID == "" || !SoftwareSupportsAero(target.Software) {
			continue
		}
		if !s.nodes.IsNodeConnected(target.NodeID) {
			continue
		}
		select {
		case <-ctx.Done():
			break targetLoop
		case sem <- struct{}{}:
		}
		if ctx.Err() != nil {
			<-sem
			break targetLoop
		}
		wg.Add(1)
		go func(srv LivePlayerServer) {
			defer wg.Done()
			defer func() { <-sem }()
			reqCtx, cancel := context.WithTimeout(ctx, livePlayersServerTimeout)
			defer cancel()
			res := s.nodes.RequestNodeControl(reqCtx, srv.NodeID, controls.AeroListPlayers(srv.ID), livePlayersServerTimeout, true)
			if res == nil || !res.Success {
				return
			}
			var parsed struct {
				Players []AeroPlayerEntry `json:"players"`
			}
			if json.Unmarshal(res.Data, &parsed) != nil || len(parsed.Players) == 0 {
				return
			}
			mu.Lock()
			snapshots = append(snapshots, ServerPlayerSnapshot{
				Server:  srv,
				Players: parsed.Players,
			})
			mu.Unlock()
		}(target)
	}
	wg.Wait()

	return AggregateLivePlayers(snapshots, filter)
}

// LocateLivePlayer finds one online player by UUID (case-insensitive) across
// the provided accessible running servers and returns their deduplicated entry.
func (s *Service) LocateLivePlayer(ctx context.Context, targets []LivePlayerServer, playerUUID string) *LivePlayerEntry {
	want := strings.ToLower(strings.TrimSpace(playerUUID))
	if want == "" {
		return nil
	}
	all := s.ListLiveNetworkPlayers(ctx, targets, LivePlayersFilter{})
	for i := range all.Players {
		if strings.ToLower(all.Players[i].UUID) == want {
			found := all.Players[i]
			return &found
		}
	}
	return nil
}

// PreferredControlServerID picks the proxy server ID when known (so proxy-level
// transfer/kick works across the network), falling back to the backend server ID.
func (p LivePlayerEntry) PreferredControlServerID() string {
	if p.ProxyServerID != nil && strings.TrimSpace(*p.ProxyServerID) != "" {
		return strings.TrimSpace(*p.ProxyServerID)
	}
	return strings.TrimSpace(p.ServerID)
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
