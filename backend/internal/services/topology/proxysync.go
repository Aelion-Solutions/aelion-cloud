// proxysync.go ports backend/services/topology/proxy-sync.ts:
// syncProxyBackends / resyncProxyBackends / syncProxiesForChild plus the
// attach/update/unlink flows that trigger a resync.
package topology

import (
	"context"
	"encoding/json"
	"strings"

	types "github.com/Aelion-Solutions/aelion-cloud/backend/gen/go/aelion/cloud/v2/types"
	apicommon "github.com/Aelion-Solutions/aelion-cloud/backend/internal/common"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/domain/serverguards"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/generated/mappers"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/controls"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/common"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

// SyncResult ports ProxySyncResultData.
type SyncResult struct {
	Count       int
	ActiveCount int
	AeroApplied *bool
}

// isChildBackendActive ports isChildBackendActive.
func isChildBackendActive(wireStatus string) bool {
	status := mappers.ServerStatusFromJSON(wireStatus)
	return status == types.ServerStatus_SERVER_STATUS_RUNNING || status == types.ServerStatus_SERVER_STATUS_STARTING
}

// buildProxyBackendList ports the backend-list assembly portion of
// syncProxyBackends: only children whose live status is RUNNING/STARTING
// keep their configured role, everyone else is demoted to "backend" and
// excluded from activeCount (matches TS's inactive-children-stay-listed-
// but-idle behavior).
func buildProxyBackendList(children []Relation) ([]*types.ProxyBackend, int) {
	backends := make([]*types.ProxyBackend, 0, len(children))
	activeCount := 0
	for _, c := range children {
		active := isChildBackendActive(c.ChildStatus)
		role := "backend"
		if active {
			role = c.Role
			activeCount++
		}
		name := c.RegistryName
		if name == "" {
			name = SanitizeBackendName(c.ChildName)
		}
		maxPlayers := c.ChildMaxPlayers
		if maxPlayers < 1 {
			maxPlayers = 1
		}
		currentPlayers := c.ChildCurrentPlayers
		if currentPlayers < 0 {
			currentPlayers = 0
		}
		// Match Aero fleet joinability: running (not merely starting) and under max.
		joinable := c.ChildStatus == "running" && currentPlayers < maxPlayers
		pb := &types.ProxyBackend{
			Name:           name,
			Address:        c.Address,
			Role:           mappers.ProxyRelationRoleFromJSON(role),
			MaxPlayers:     &maxPlayers,
			CurrentPlayers: &currentPlayers,
			Joinable:       &joinable,
		}
		if c.ChildGroupID != nil && strings.TrimSpace(*c.ChildGroupID) != "" {
			gid := strings.TrimSpace(*c.ChildGroupID)
			pb.GroupId = &gid
		}
		if dist := strings.TrimSpace(c.ChildPlayerDistribution); dist != "" {
			pb.PlayerDistribution = &dist
		}
		backends = append(backends, pb)
	}
	return backends, activeCount
}

// syncProxyBackends ports syncProxyBackends (no software validation - see
// ResyncProxyBackends for the validated public entry point).
func (s *Service) syncProxyBackends(ctx context.Context, proxyServerID string) (SyncResult, *common.ServiceError) {
	proxy, err := s.q.GetServerByID(ctx, proxyServerID)
	if err != nil {
		return SyncResult{}, common.Err("Proxy server not found", "NOT_FOUND")
	}

	children, svcErr := s.ListChildrenOfProxy(ctx, proxyServerID)
	if svcErr != nil {
		return SyncResult{}, svcErr
	}

	backends, activeCount := buildProxyBackendList(children)

	preSyncConfig := s.readPreSyncProxyConfig(ctx, proxy)

	result := s.nodes.RequestNodeControl(ctx, proxy.NodeID, controls.UpdateProxyBackends(&types.UpdateProxyBackendsRequest{
		ServerId: proxy.ID,
		Backends: backends,
	}), 0, false)
	if result == nil {
		s.log.Warn("Proxy backend sync skipped - node offline", "proxyServerId", proxyServerID, "nodeId", proxy.NodeID)
		return SyncResult{}, common.Err("Proxy node unavailable", "NODE_OFFLINE")
	}
	if !result.Success {
		s.log.Warn("Proxy backend sync failed", "proxyServerId", proxyServerID, "error", result.Error)
		msg := result.Error
		if msg == "" {
			msg = "Daemon rejected proxy backend update"
		}
		return SyncResult{}, common.Err(msg, "DAEMON_ERROR")
	}

	// Daemon UpdateProxyBackends clears on-disk server maps (Aero owns live
	// registry while running). Re-write the full registry so cold boots and
	// E2E disk assertions match panel topology - same contract as TS.
	if diskErr := s.writeProxyRegistryToDisk(ctx, proxy, children, preSyncConfig); diskErr != nil {
		s.log.Warn("Proxy registry disk write failed", "proxyServerId", proxyServerID, "error", diskErr.Message)
		return SyncResult{}, diskErr
	}

	var aeroApplied *bool
	if len(result.Data) > 0 {
		var body struct {
			AeroApplied *bool `json:"aeroApplied"`
		}
		if err := json.Unmarshal(result.Data, &body); err == nil {
			aeroApplied = body.AeroApplied
		}
	}

	s.log.Info("Synced proxy backends", "proxyServerId", proxyServerID, "proxyName", proxy.Name, "count", len(backends), "activeCount", activeCount)
	return SyncResult{Count: len(backends), ActiveCount: activeCount, AeroApplied: aeroApplied}, nil
}

// SyncProxyBackends is the fire-and-forget entry point used by
// servers.Events (satisfies servers.TopologySyncer structurally): errors are
// logged, not returned, matching the TS `.catch(err => logger.error(...))`
// call sites in daemon-service.ts.
func (s *Service) SyncProxyBackends(ctx context.Context, proxyServerID string) {
	if _, svcErr := s.syncProxyBackends(ctx, proxyServerID); svcErr != nil {
		s.log.Error("Failed to sync proxy backends after proxy start", "proxyServerId", proxyServerID, "error", svcErr.Message)
	}
}

// ResyncProxyBackends ports resyncProxyBackends (validates proxy software,
// used by the POST /:id/proxy-resync route).
func (s *Service) ResyncProxyBackends(ctx context.Context, proxyServerID string) (SyncResult, *common.ServiceError) {
	proxy, err := s.q.GetServerByID(ctx, proxyServerID)
	if err != nil {
		return SyncResult{}, common.Err("Proxy server not found", "NOT_FOUND")
	}
	if !serverguards.IsProxySoftware(mappers.ServerSoftwareFromDb(string(proxy.Software))) {
		return SyncResult{}, common.Err("Only proxy servers can resync backends", "INVALID_PROXY")
	}
	return s.syncProxyBackends(ctx, proxyServerID)
}

// SyncProxiesForChild ports syncProxiesForChild: re-push the registry for
// every proxy currently listing this child (e.g. after it stops). Errors are
// logged per-parent, matching the TS fire-and-forget call sites.
func (s *Service) SyncProxiesForChild(ctx context.Context, childServerID string) {
	parents, svcErr := s.ListParentsOfServer(ctx, childServerID)
	if svcErr != nil {
		return
	}
	for _, parent := range parents {
		if _, syncErr := s.syncProxyBackends(ctx, parent.ParentID); syncErr != nil {
			s.log.Error("Failed to sync proxies after server stop", "parentId", parent.ParentID, "childServerId", childServerID, "error", syncErr.Message)
		}
	}
}

// AttachProxyChild ports attachProxyChild (validates proxy software then
// links).
func (s *Service) AttachProxyChild(ctx context.Context, proxyServerID, childID string, role *string, configName apicommon.OptionalString) (SyncResult, *common.ServiceError) {
	proxy, err := s.q.GetServerByID(ctx, proxyServerID)
	if err != nil {
		return SyncResult{}, common.Err("Proxy server not found", "NOT_FOUND")
	}
	if !serverguards.IsProxySoftware(mappers.ServerSoftwareFromDb(string(proxy.Software))) {
		return SyncResult{}, common.Err("Only proxy servers can attach backends", "INVALID_PROXY")
	}
	return s.LinkChildToProxy(ctx, childID, proxyServerID, role, configName)
}

// LinkChildToProxy ports linkChildToProxy.
func (s *Service) LinkChildToProxy(ctx context.Context, childServerID, proxyServerID string, role *string, configName apicommon.OptionalString) (SyncResult, *common.ServiceError) {
	if _, svcErr := s.UpsertRelation(ctx, UpsertRelationInput{
		ParentID:   proxyServerID,
		ChildID:    childServerID,
		Role:       role,
		ConfigName: configName,
	}); svcErr != nil {
		return SyncResult{}, svcErr
	}

	if err := s.proxyMode.Enable(ctx, childServerID, proxyServerID); err != nil {
		return SyncResult{}, common.Err(err.Error(), "FORWARDING_SETUP_FAILED")
	}

	return s.syncProxyBackends(ctx, proxyServerID)
}

// UpdateProxyChildRelation ports updateProxyChildRelation.
func (s *Service) UpdateProxyChildRelation(ctx context.Context, proxyServerID, childServerID string, role *string, configName, addressOverride apicommon.OptionalString) (SyncResult, *common.ServiceError) {
	if _, err := s.q.GetServerRelation(ctx, db.GetServerRelationParams{ParentID: proxyServerID, ChildID: childServerID}); err != nil {
		return SyncResult{}, common.Err("Proxy relation not found", "NOT_FOUND")
	}

	if _, svcErr := s.UpsertRelation(ctx, UpsertRelationInput{
		ParentID:        proxyServerID,
		ChildID:         childServerID,
		Role:            role,
		ConfigName:      configName,
		AddressOverride: addressOverride,
	}); svcErr != nil {
		return SyncResult{}, svcErr
	}

	return s.syncProxyBackends(ctx, proxyServerID)
}

// UnlinkChildFromProxy ports unlinkChildFromProxy.
func (s *Service) UnlinkChildFromProxy(ctx context.Context, childServerID, proxyServerID string) (SyncResult, *common.ServiceError) {
	_, _ = s.RemoveRelation(ctx, proxyServerID, childServerID)
	result, svcErr := s.syncProxyBackends(ctx, proxyServerID)

	remaining, listErr := s.ListParentsOfServer(ctx, childServerID)
	if listErr == nil && len(remaining) == 0 {
		if err := s.proxyMode.Disable(ctx, childServerID); err != nil {
			s.log.Warn("Failed to disable proxyMode after detach", "childServerId", childServerID, "proxyServerId", proxyServerID, "error", err)
		}
	}

	return result, svcErr
}
