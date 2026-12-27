// proxysync.go ports backend/services/topology/proxy-sync.ts:
// syncProxyBackends / resyncProxyBackends / syncProxiesForChild plus the
// attach/update/unlink flows that trigger a resync.
package topology

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	apicommon "github.com/Aelion-Solutions/aelion-cloud/backend/internal/common"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/domain/serverguards"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/generated/mappers"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/controls"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/common"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
	types "github.com/Aelion-Solutions/aelion-cloud/gen/go/aelion/cloud/v2/types"
)

const (
	proxySyncTimeout        = 30 * time.Second
	proxySyncControlTimeout = 15 * time.Second
)

// proxySyncRetryDelays defines bounded backoff delays when a proxy is mid-startup
// and its local Aero control API transiently refuses connections (overridable in tests).
var proxySyncRetryDelays = []time.Duration{
	500 * time.Millisecond,
	1500 * time.Millisecond,
}

func isTransientProxyApplyError(msg string) bool {
	lower := strings.ToLower(strings.TrimSpace(msg))
	if lower == "" {
		return false
	}
	return strings.Contains(lower, "failed to apply backends to running proxy") ||
		strings.Contains(lower, "connection refused") ||
		strings.Contains(lower, "connect: connection refused") ||
		strings.Contains(lower, "eof") ||
		strings.Contains(lower, "timed out")
}

func isTransientProxySyncErr(svcErr *common.ServiceError) bool {
	if svcErr == nil {
		return false
	}
	if svcErr.Code == "NODE_OFFLINE" || svcErr.Code == "SYNC_CANCELLED" {
		return true
	}
	return svcErr.Code == "DAEMON_ERROR" && isTransientProxyApplyError(svcErr.Message)
}

func sleepWithContext(ctx context.Context, d time.Duration) bool {
	if d <= 0 {
		return ctx.Err() == nil
	}
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}

var proxyLogSanitizer = strings.NewReplacer("\r", "", "\n", "")

func sanitizeProxyLog(s string) string {
	return proxyLogSanitizer.Replace(s)
}

func withBoundedTimeout(ctx context.Context, d time.Duration) (context.Context, context.CancelFunc) {
	if ctx == nil {
		ctx = context.Background()
	}
	if deadline, ok := ctx.Deadline(); ok && time.Until(deadline) <= d {
		return ctx, func() {}
	}
	return context.WithTimeout(ctx, d)
}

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

func (s *Service) enterProxySyncSlot(proxyServerID string) (*proxySyncSlot, <-chan proxySyncOutcome) {
	s.syncMu.Lock()
	defer s.syncMu.Unlock()
	if s.syncSlots == nil {
		s.syncSlots = make(map[string]*proxySyncSlot)
	}
	if slot, running := s.syncSlots[proxyServerID]; running {
		slot.dirty = true
		ch := make(chan proxySyncOutcome, 1)
		slot.nextWaiters = append(slot.nextWaiters, ch)
		return nil, ch
	}
	slot := &proxySyncSlot{}
	s.syncSlots[proxyServerID] = slot
	return slot, nil
}

func (s *Service) takeNextDirtyWaiters(proxyServerID string, slot *proxySyncSlot) ([]chan proxySyncOutcome, bool) {
	s.syncMu.Lock()
	defer s.syncMu.Unlock()
	if !slot.dirty {
		if s.syncSlots[proxyServerID] == slot {
			delete(s.syncSlots, proxyServerID)
		}
		return nil, false
	}
	slot.dirty = false
	waiters := slot.nextWaiters
	slot.nextWaiters = nil
	return waiters, true
}

func (s *Service) abortProxySyncSlot(proxyServerID string, slot *proxySyncSlot) {
	s.syncMu.Lock()
	waiters := slot.nextWaiters
	slot.nextWaiters = nil
	if s.syncSlots[proxyServerID] == slot {
		delete(s.syncSlots, proxyServerID)
	}
	s.syncMu.Unlock()
	notifyProxySyncWaiters(waiters, proxySyncOutcome{err: common.Err("Proxy sync aborted", "DAEMON_ERROR")})
}

func notifyProxySyncWaiters(waiters []chan proxySyncOutcome, out proxySyncOutcome) {
	for _, ch := range waiters {
		ch <- out
	}
}

// syncProxyBackends serializes and coalesces backend registry pushes per
// proxyServerID (single-flight + dirty-rerun + 30s timeout) so concurrent
// child lifecycle events can never push stale topology out of order.
func (s *Service) syncProxyBackends(ctx context.Context, proxyServerID string) (SyncResult, *common.ServiceError) {
	if ctx == nil {
		ctx = context.Background()
	}
	slot, waiter := s.enterProxySyncSlot(proxyServerID)
	if waiter != nil {
		select {
		case out := <-waiter:
			return out.res, out.err
		case <-ctx.Done():
			return SyncResult{}, common.Err("Proxy sync cancelled", "SYNC_CANCELLED")
		}
	}

	completed := false
	defer func() {
		if !completed {
			s.abortProxySyncSlot(proxyServerID, slot)
		}
	}()

	syncCtx, cancel := withBoundedTimeout(ctx, proxySyncTimeout)
	firstRes, firstErr := s.syncProxyBackendsOnce(syncCtx, proxyServerID)
	cancel()

	for {
		waiters, rerun := s.takeNextDirtyWaiters(proxyServerID, slot)
		if !rerun {
			completed = true
			return firstRes, firstErr
		}
		rerunCtx, rerunCancel := context.WithTimeout(context.Background(), proxySyncTimeout)
		res, svcErr := s.syncProxyBackendsOnce(rerunCtx, proxyServerID)
		rerunCancel()
		notifyProxySyncWaiters(waiters, proxySyncOutcome{res: res, err: svcErr})
	}
}

// syncProxyBackendsOnce executes a single proxy backend push + disk rewrite
// (no software validation - see ResyncProxyBackends for the validated entry).
func (s *Service) syncProxyBackendsOnce(ctx context.Context, proxyServerID string) (SyncResult, *common.ServiceError) {
	proxy, err := s.q.GetServerByID(ctx, proxyServerID)
	if err != nil {
		return SyncResult{}, common.Err("Proxy server not found", "NOT_FOUND")
	}

	children, svcErr := s.ListChildrenOfProxy(ctx, proxyServerID)
	if svcErr != nil {
		return SyncResult{}, svcErr
	}

	backends, activeCount := buildProxyBackendList(children)

	req := &types.UpdateProxyBackendsRequest{
		ServerId: proxy.ID,
		Backends: backends,
	}
	result := s.nodes.RequestNodeControl(ctx, proxy.NodeID, controls.UpdateProxyBackends(req), proxySyncControlTimeout, false)
	for attempt := 0; result != nil && !result.Success && isTransientProxyApplyError(result.Error) && attempt < len(proxySyncRetryDelays); attempt++ {
		if !sleepWithContext(ctx, proxySyncRetryDelays[attempt]) {
			break
		}
		result = s.nodes.RequestNodeControl(ctx, proxy.NodeID, controls.UpdateProxyBackends(req), proxySyncControlTimeout, false)
	}
	if result == nil {
		s.log.Warn("Proxy backend sync skipped - node offline", "proxyServerId", sanitizeProxyLog(proxyServerID), "nodeId", sanitizeProxyLog(proxy.NodeID))
		return SyncResult{}, common.Err("Proxy node unavailable", "NODE_OFFLINE")
	}
	if !result.Success {
		s.log.Warn("Proxy backend sync failed", "proxyServerId", sanitizeProxyLog(proxyServerID), "error", sanitizeProxyLog(result.Error))
		msg := result.Error
		if msg == "" {
			msg = "Daemon rejected proxy backend update"
		}
		return SyncResult{}, common.Err(msg, "DAEMON_ERROR")
	}

	var aeroApplied *bool
	var diskSynced bool
	if len(result.Data) > 0 {
		var body struct {
			AeroApplied *bool `json:"aeroApplied"`
			DiskSynced  bool  `json:"diskSynced"`
		}
		if err := json.Unmarshal(result.Data, &body); err == nil {
			aeroApplied = body.AeroApplied
			diskSynced = body.DiskSynced
		}
	}

	// Modern daemons atomically persist the full backend registry inside
	// UpdateProxyBackends (diskSynced=true), eliminating the two-RPC empty
	// velocity.toml window. Fall back to WriteFile only for legacy daemons.
	if !diskSynced {
		if diskErr := s.writeProxyRegistryToDisk(ctx, proxy, children, ""); diskErr != nil {
			s.log.Warn("Proxy registry disk write failed", "proxyServerId", sanitizeProxyLog(proxyServerID), "error", sanitizeProxyLog(diskErr.Message))
			return SyncResult{}, diskErr
		}
	}

	s.log.Info("Synced proxy backends", "proxyServerId", sanitizeProxyLog(proxyServerID), "proxyName", sanitizeProxyLog(proxy.Name), "count", len(backends), "activeCount", activeCount)
	return SyncResult{Count: len(backends), ActiveCount: activeCount, AeroApplied: aeroApplied}, nil
}

// SyncProxyBackends is the fire-and-forget entry point used by
// servers.Events (satisfies servers.TopologySyncer structurally): errors are
// logged, not returned, matching the TS `.catch(err => logger.error(...))`
// call sites in daemon-service.ts.
func (s *Service) SyncProxyBackends(ctx context.Context, proxyServerID string) {
	if _, svcErr := s.syncProxyBackends(ctx, proxyServerID); svcErr != nil {
		if isTransientProxySyncErr(svcErr) {
			s.log.Warn("Proxy backend sync deferred after proxy start (transient)", "proxyServerId", sanitizeProxyLog(proxyServerID), "error", sanitizeProxyLog(svcErr.Message))
			return
		}
		s.log.Error("Failed to sync proxy backends after proxy start", "proxyServerId", sanitizeProxyLog(proxyServerID), "error", sanitizeProxyLog(svcErr.Message))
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
	listCtx, cancel := withBoundedTimeout(ctx, proxySyncTimeout)
	parents, svcErr := s.ListParentsOfServer(listCtx, childServerID)
	cancel()
	if svcErr != nil {
		return
	}
	for _, parent := range parents {
		if _, syncErr := s.syncProxyBackends(ctx, parent.ParentID); syncErr != nil {
			if isTransientProxySyncErr(syncErr) {
				s.log.Warn("Proxy backend sync deferred after server state change (transient)", "parentId", sanitizeProxyLog(parent.ParentID), "childServerId", sanitizeProxyLog(childServerID), "error", sanitizeProxyLog(syncErr.Message))
				continue
			}
			s.log.Error("Failed to sync proxies after server stop", "parentId", sanitizeProxyLog(parent.ParentID), "childServerId", sanitizeProxyLog(childServerID), "error", sanitizeProxyLog(syncErr.Message))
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
