package servers

import (
	"context"
	"errors"
	"log/slog"
	"math"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"google.golang.org/protobuf/proto"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/domain/serverguards"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/generated/mappers"
	applog "github.com/Aelion-Solutions/aelion-cloud/backend/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/controls"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/events"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/console"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/ha"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/nodes"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
	types "github.com/Aelion-Solutions/aelion-cloud/gen/go/aelion/cloud/v2/types"
)

var validServerStatuses = map[types.ServerStatus]bool{
	types.ServerStatus_SERVER_STATUS_RUNNING:    true,
	types.ServerStatus_SERVER_STATUS_STOPPED:    true,
	types.ServerStatus_SERVER_STATUS_STARTING:   true,
	types.ServerStatus_SERVER_STATUS_STOPPING:   true,
	types.ServerStatus_SERVER_STATUS_RESTARTING: true,
	types.ServerStatus_SERVER_STATUS_CRASHED:    true,
	types.ServerStatus_SERVER_STATUS_ERROR:      true,
}

const (
	orphanSweepDebounce = 1 * time.Second

	// DefaultStartupReconnectGrace suppresses offline-node ephemeral group
	// purges triggered by the first node reconnecting after a panel restart,
	// preventing Node A from wiping live ephemeral servers on Node B before
	// Node B finishes reconnecting.
	DefaultStartupReconnectGrace = 60 * time.Second

	nodeServerMembershipTTL   = 30 * time.Second
	maxNodeServerCachePerNode = 1024
	maxOrphanWarnedPerNode    = 512
)

type TopologySyncer interface {
	SyncProxyBackends(ctx context.Context, proxyServerID string)
	SyncProxiesForChild(ctx context.Context, childServerID string)
}

type NopTopologySyncer struct{}

func (NopTopologySyncer) SyncProxyBackends(context.Context, string)   {}
func (NopTopologySyncer) SyncProxiesForChild(context.Context, string) {}

type TemplateSyncProgressHandler interface {
	HandleTemplateSyncProgress(ctx context.Context, templateID, nodeID, stage string, message *string)
}

type Events struct {
	events.Nop

	q              *db.Queries
	nodes          *nodes.Manager
	stats          *StatsCache
	orphans        *OrphanSuppressor
	console        *console.Service
	desired        *DesiredSync
	topology       TopologySyncer
	fleet          FleetNotifier
	aero           AeroInjector
	proxyMode      ChildProxyModeEnsurer
	publisher      events.Publisher
	templateSync   TemplateSyncProgressHandler
	groupScaler    GroupScalerTrigger
	groupLife      EphemeralPurgeLifecycle
	groupPurge     OfflineEphemeralPurger
	templateRec    NodeTemplateReconciler
	plugins        PluginInstaller
	mods           ModuleSyncer
	sftpSync       SftpAccountSyncer
	leader         *ha.Manager
	onFleetMutated func()
	log            *slog.Logger

	startedAt    time.Time
	startupGrace time.Duration
	now          func() time.Time

	mu              sync.Mutex
	orphanWarned    map[string]map[string]bool // nodeID -> serverID -> warned (bounded)
	orphanSweep     map[string]*time.Timer
	lastRunningIDs  map[string][]string             // nodeID -> last known heartbeat running list (for the debounced sweep)
	nodeServerCache map[string]map[string]time.Time // nodeID -> serverID -> expiresAt

	playerPersistMu     sync.Mutex
	pendingPlayerCounts map[string]int32
	playerPersistActive map[string]bool
}

type ChildProxyModeEnsurer interface {
	EnsureChildForwarding(ctx context.Context, childServerID string) error
}

type NopChildProxyModeEnsurer struct{}

func (NopChildProxyModeEnsurer) EnsureChildForwarding(context.Context, string) error { return nil }

type SftpAccountSyncer interface {
	SyncNode(ctx context.Context, nodeID string)
}

func NewEvents(
	q *db.Queries,
	nodeManager *nodes.Manager,
	stats *StatsCache,
	orphans *OrphanSuppressor,
	consoleSvc *console.Service,
	desired *DesiredSync,
	topology TopologySyncer,
	fleet FleetNotifier,
	aero AeroInjector,
	publisher events.Publisher,
) *Events {
	if publisher == nil {
		publisher = events.NopPublisher{}
	}
	if topology == nil {
		topology = NopTopologySyncer{}
	}
	if fleet == nil {
		fleet = NopFleetNotifier{}
	}
	if aero == nil {
		aero = NopAeroInjector{}
	}
	now := time.Now
	return &Events{
		q:                   q,
		nodes:               nodeManager,
		stats:               stats,
		orphans:             orphans,
		console:             consoleSvc,
		desired:             desired,
		topology:            topology,
		fleet:               fleet,
		aero:                aero,
		proxyMode:           NopChildProxyModeEnsurer{},
		publisher:           publisher,
		log:                 applog.With("rpc"),
		startedAt:           now(),
		startupGrace:        DefaultStartupReconnectGrace,
		now:                 now,
		orphanWarned:        map[string]map[string]bool{},
		orphanSweep:         map[string]*time.Timer{},
		lastRunningIDs:      map[string][]string{},
		nodeServerCache:     map[string]map[string]time.Time{},
		pendingPlayerCounts: map[string]int32{},
		playerPersistActive: map[string]bool{},
	}
}

// SetLeader attaches an optional HA distributed leader manager.
func (e *Events) SetLeader(leader *ha.Manager) {
	if e != nil {
		e.leader = leader
	}
}

// SetStartupGrace overrides the post-boot reconnect grace window (primarily for tests).
func (e *Events) SetStartupGrace(grace time.Duration) {
	if e != nil {
		e.startupGrace = grace
	}
}

// SetFleetCacheInvalidator registers a callback invoked when server stats
// player counts or deletions invalidate cached Aero fleet snapshots.
func (e *Events) SetFleetCacheInvalidator(fn func()) {
	if e != nil {
		e.onFleetMutated = fn
	}
}

// OnServerDeleted clears cached stats, orphan warning state, node-membership
// cache entries, and suppresses spurious post-delete orphan warnings for a
// deleted server.
func (e *Events) OnServerDeleted(serverID string) {
	if e == nil || serverID == "" {
		return
	}
	if e.stats != nil {
		e.stats.Clear(serverID)
	}
	if e.orphans != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		e.orphans.NoteServerDeleted(ctx, serverID)
		cancel()
	}
	e.mu.Lock()
	for _, warned := range e.orphanWarned {
		delete(warned, serverID)
	}
	for _, cached := range e.nodeServerCache {
		delete(cached, serverID)
	}
	e.mu.Unlock()
	if e.onFleetMutated != nil {
		e.onFleetMutated()
	}
}

func (e *Events) SetProxyModeEnsurer(ensurer ChildProxyModeEnsurer) {
	if ensurer == nil {
		e.proxyMode = NopChildProxyModeEnsurer{}
		return
	}
	e.proxyMode = ensurer
}

func (e *Events) SetTemplateSyncHandler(h TemplateSyncProgressHandler) {
	e.templateSync = h
}

func (e *Events) SetGroupHooks(scaler GroupScalerTrigger, life EphemeralPurgeLifecycle, purger OfflineEphemeralPurger) {
	e.groupScaler = scaler
	e.groupLife = life
	e.groupPurge = purger
}

func (e *Events) SetTemplateReconciler(r NodeTemplateReconciler) {
	e.templateRec = r
}

// SetModuleSyncer wires the module list check before post-provision starts.
func (e *Events) SetModuleSyncer(m ModuleSyncer) { e.mods = m }

func (e *Events) SetPluginInstaller(p PluginInstaller) {
	e.plugins = p
}

func (e *Events) SetSftpSyncer(s SftpAccountSyncer) {
	e.sftpSync = s
}

var _ events.Events = (*Events)(nil)

func clampProgress(p int32) int32 {
	if p < 0 {
		return 0
	}
	if p > 100 {
		return 100
	}
	return p
}

func roundProgress(p float64) int32 {
	return clampProgress(int32(math.Round(p)))
}

func (e *Events) currentTime() time.Time {
	if e != nil && e.now != nil {
		return e.now()
	}
	return time.Now()
}

func (e *Events) withinStartupGrace() bool {
	if e == nil || e.startupGrace <= 0 {
		return false
	}
	return e.currentTime().Sub(e.startedAt) < e.startupGrace
}

func (e *Events) serverBelongsToNode(ctx context.Context, serverID, nodeID string) bool {
	if serverID == "" || nodeID == "" {
		return false
	}
	now := e.currentTime()
	e.mu.Lock()
	if nodeMap := e.nodeServerCache[nodeID]; nodeMap != nil {
		if exp, ok := nodeMap[serverID]; ok && now.Before(exp) {
			e.mu.Unlock()
			return true
		}
	}
	e.mu.Unlock()

	_, err := e.q.FindServerIDOnNode(ctx, db.FindServerIDOnNodeParams{ID: serverID, NodeID: nodeID})
	if err != nil {
		e.mu.Lock()
		if nodeMap := e.nodeServerCache[nodeID]; nodeMap != nil {
			delete(nodeMap, serverID)
		}
		e.mu.Unlock()
		return false
	}

	e.mu.Lock()
	nodeMap := e.nodeServerCache[nodeID]
	if nodeMap == nil {
		nodeMap = make(map[string]time.Time)
		e.nodeServerCache[nodeID] = nodeMap
	}
	if len(nodeMap) >= maxNodeServerCachePerNode {
		clear(nodeMap)
	}
	nodeMap[serverID] = now.Add(nodeServerMembershipTTL)
	e.mu.Unlock()
	return true
}

func (e *Events) warnOrphanServerOnce(ctx context.Context, nodeID, serverID, message string) {
	if e.orphans != nil && e.orphans.IsSuppressed(ctx, serverID) {
		e.scheduleOrphanSweep(nodeID)
		return
	}

	e.mu.Lock()
	warned := e.orphanWarned[nodeID]
	if warned == nil {
		warned = map[string]bool{}
		e.orphanWarned[nodeID] = warned
	}
	alreadyWarned := warned[serverID]
	if !alreadyWarned {
		if len(warned) >= maxOrphanWarnedPerNode {
			clear(warned)
		}
		warned[serverID] = true
	}
	e.mu.Unlock()

	if !alreadyWarned {
		e.log.Warn(message, "nodeId", nodeID, "serverId", serverID)
	}
	e.scheduleOrphanSweep(nodeID)
}

func (e *Events) scheduleOrphanSweep(nodeID string) {
	e.mu.Lock()
	if existing := e.orphanSweep[nodeID]; existing != nil {
		existing.Stop()
	}
	e.orphanSweep[nodeID] = time.AfterFunc(orphanSweepDebounce, func() {
		e.mu.Lock()
		delete(e.orphanSweep, nodeID)
		running := append([]string{}, e.lastRunningIDs[nodeID]...)
		e.mu.Unlock()
		if e.desired != nil {
			e.desired.SweepOrphanedServers(context.Background(), nodeID, running)
		}
	})
	e.mu.Unlock()
}

func clampInt64ToInt32(v int64) int32 {
	if v <= 0 {
		return 0
	}
	if v > math.MaxInt32 {
		return math.MaxInt32
	}
	return int32(v)
}

// resolvePanelHeartbeat clones a daemon heartbeat and replaces its
// AllocatedResources with the panel DB's authoritative booked totals so daemon
// runtime-only zeroes never overwrite booked CPU/memory/disk on panel clients.
func (e *Events) resolvePanelHeartbeat(ctx context.Context, nodeID string, hb *types.NodeHeartbeat) *types.NodeHeartbeat {
	if hb == nil {
		return nil
	}
	panelHB, ok := proto.Clone(hb).(*types.NodeHeartbeat)
	if !ok {
		return hb
	}
	panelHB.AllocatedResources = nil
	if e.q == nil {
		return panelHB
	}
	if ctx == nil {
		ctx = context.Background()
	}
	res, err := e.q.GetNodeResourcesByNodeID(ctx, nodeID)
	if err != nil {
		if !errors.Is(err, pgx.ErrNoRows) {
			e.log.Warn("Failed to load authoritative node allocated resources for heartbeat", "nodeId", nodeID, "error", err)
		}
		return panelHB
	}
	panelHB.AllocatedResources = &types.NodeResources{
		Cpu:    math.Max(0, res.AllocatedCpuCores),
		Memory: clampInt64ToInt32(int64(res.AllocatedMemoryMb)),
		Disk:   clampInt64ToInt32(res.AllocatedDiskMb),
	}
	return panelHB
}

func (e *Events) OnHeartbeat(ctx context.Context, nodeID string, hb *types.NodeHeartbeat, at time.Time) {
	e.mu.Lock()
	e.lastRunningIDs[nodeID] = append([]string{}, hb.GetRunningServers()...)
	e.mu.Unlock()
	e.publisher.PublishNodeHeartbeat(nodeID, e.resolvePanelHeartbeat(ctx, nodeID, hb), at)
}

func (e *Events) OnServerStatusChanged(ctx context.Context, nodeID string, ev *types.ServerStatusEvent) {
	status := ev.GetStatus()
	if !validServerStatuses[status] {
		e.log.Warn("Daemon sent invalid server status event", "nodeId", nodeID, "serverId", ev.GetServerId(), "status", status)
		return
	}

	if !e.serverBelongsToNode(ctx, ev.GetServerId(), nodeID) {
		e.warnOrphanServerOnce(ctx, nodeID, ev.GetServerId(), "Daemon reported server status for server not on this node")
		return
	}

	safeReason := ev.GetReason()
	if len(safeReason) > 500 {
		safeReason = safeReason[:500]
	}

	existing, err := e.q.GetServerByIDWithGroup(ctx, ev.GetServerId())
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		e.log.Error("Failed to load server for status update", "serverId", ev.GetServerId(), "error", err)
		return
	}
	hasExisting := err == nil

	if hasExisting && existing.Status == db.ServerStatusPROVISIONING {
		allowed := status == types.ServerStatus_SERVER_STATUS_STARTING ||
			status == types.ServerStatus_SERVER_STATUS_RUNNING ||
			status == types.ServerStatus_SERVER_STATUS_ERROR ||
			status == types.ServerStatus_SERVER_STATUS_CRASHED
		if !allowed {
			return
		}
	}

	// Restart stop-phase: daemon emits STOPPING/STOPPED before starting again.
	// Keep RESTARTING so the group healer does not treat this as a dead member.
	midRestartStop := hasExisting && existing.Status == db.ServerStatusRESTARTING &&
		(status == types.ServerStatus_SERVER_STATUS_STOPPING || status == types.ServerStatus_SERVER_STATUS_STOPPED)

	effectiveStatus := status
	if midRestartStop {
		effectiveStatus = types.ServerStatus_SERVER_STATUS_RESTARTING
	}

	switch status {
	case types.ServerStatus_SERVER_STATUS_RUNNING:
		e.nodes.AddServerToHeartbeat(nodeID, ev.GetServerId())
	case types.ServerStatus_SERVER_STATUS_STOPPING,
		types.ServerStatus_SERVER_STATUS_STOPPED,
		types.ServerStatus_SERVER_STATUS_CRASHED,
		types.ServerStatus_SERVER_STATUS_ERROR,
		types.ServerStatus_SERVER_STATUS_RESTARTING:
		// Heartbeats are ~30s apart; clear immediately so live status does not
		// stay Running.
		e.nodes.RemoveServerFromHeartbeat(nodeID, ev.GetServerId())
	}

	statusPersisted := e.persistStatusLifecycle(ctx, ev, effectiveStatus, safeReason) == nil

	switch {
	case status == types.ServerStatus_SERVER_STATUS_RUNNING:
		if hasExisting && serverguards.IsProxySoftware(mappers.ServerSoftwareFromDb(string(existing.Software))) {
			go e.topology.SyncProxyBackends(context.Background(), ev.GetServerId())
		} else {
			go e.topology.SyncProxiesForChild(context.Background(), ev.GetServerId())
		}
	case !midRestartStop && (status == types.ServerStatus_SERVER_STATUS_STOPPED ||
		status == types.ServerStatus_SERVER_STATUS_CRASHED ||
		status == types.ServerStatus_SERVER_STATUS_ERROR ||
		status == types.ServerStatus_SERVER_STATUS_STOPPING):
		go e.topology.SyncProxiesForChild(context.Background(), ev.GetServerId())
	}

	e.publisher.PublishServerStatusChanged(ev.GetServerId(), effectiveStatus, safeReason)

	if !midRestartStop && hasExisting && statusPersisted {
		e.fleet.PushFleetNotify(ctx, FleetNotifyEvent{
			ID:        ev.GetServerId(),
			Name:      existing.Name,
			Status:    mappers.ServerStatusToJSON(effectiveStatus),
			GroupID:   existing.GroupID,
			GroupName: existing.GroupName,
			OwnerID:   existing.OwnerID,
		})
		if existing.GroupID != nil && *existing.GroupID != "" && e.groupScaler != nil &&
			(status == types.ServerStatus_SERVER_STATUS_STOPPED ||
				status == types.ServerStatus_SERVER_STATUS_CRASHED ||
				status == types.ServerStatus_SERVER_STATUS_ERROR) {
			e.groupScaler.TriggerForGroup(*existing.GroupID, "server_terminal")
		}
	}
}

func (e *Events) persistStatusLifecycle(ctx context.Context, ev *types.ServerStatusEvent, status types.ServerStatus, safeReason string) error {
	serverID := ev.GetServerId()
	switch status {
	case types.ServerStatus_SERVER_STATUS_RUNNING:
		update := BuildServerStatusLifecycleUpdate(status, StatusLifecycleOpts{BootDurationMs: bootDurationPtr(ev)})
		if err := e.q.UpdateServerStatusRunning(ctx, db.UpdateServerStatusRunningParams{
			ID:             serverID,
			StartedAt:      update.StartedAt,
			BootDurationMs: update.LastBootDurationMs,
		}); err != nil {
			e.log.Error("Failed to update server status:", "error", err)
			return err
		}
	case types.ServerStatus_SERVER_STATUS_STARTING:
		if err := e.q.UpdateServerStatusStarting(ctx, serverID); err != nil {
			e.log.Error("Failed to update server status:", "error", err)
			return err
		}
	case types.ServerStatus_SERVER_STATUS_STOPPED, types.ServerStatus_SERVER_STATUS_CRASHED, types.ServerStatus_SERVER_STATUS_ERROR:
		update := BuildServerStatusLifecycleUpdate(status, StatusLifecycleOpts{})
		var lastError *string
		if (status == types.ServerStatus_SERVER_STATUS_CRASHED || status == types.ServerStatus_SERVER_STATUS_ERROR) && safeReason != "" {
			trimmed := safeReason
			if len(trimmed) > 2000 {
				trimmed = trimmed[:2000]
			}
			lastError = &trimmed
		}
		if err := e.q.UpdateServerStatusTerminal(ctx, db.UpdateServerStatusTerminalParams{
			ID:        serverID,
			StoppedAt: update.StoppedAt,
			Status:    mappers.ServerStatusToDb(status),
			LastError: lastError,
		}); err != nil {
			e.log.Error("Failed to update server status:", "error", err)
			return err
		}
		if e.stats != nil {
			e.stats.Clear(serverID)
		}
	default: // STOPPING, RESTARTING
		if err := e.q.UpdateServerStatusOnly(ctx, db.UpdateServerStatusOnlyParams{ID: serverID, Status: mappers.ServerStatusToDb(status)}); err != nil {
			e.log.Error("Failed to update server status:", "error", err)
			return err
		}
	}
	return nil
}

func bootDurationPtr(ev *types.ServerStatusEvent) *int64 {
	if ev.BootDurationMs == nil {
		return nil
	}
	v := *ev.BootDurationMs
	return &v
}

func (e *Events) OnServerStats(ctx context.Context, nodeID string, stats *types.ServerStats) {
	if !e.serverBelongsToNode(ctx, stats.GetServerId(), nodeID) {
		e.warnOrphanServerOnce(ctx, nodeID, stats.GetServerId(), "Daemon reported server stats for server not on this node")
		return
	}

	prev := e.stats.Get(stats.GetServerId())
	playersChanged := prev == nil || prev.GetPlayers() != stats.GetPlayers()

	e.stats.Remember(stats)
	e.publisher.PublishServerStats(stats)

	if !playersChanged {
		return
	}
	if e.onFleetMutated != nil {
		e.onFleetMutated()
	}

	e.enqueuePlayerCountPersist(stats.GetServerId(), stats.GetPlayers())
}

// enqueuePlayerCountPersist serializes current_players writes per server and
// coalesces rapid updates to the latest value so out-of-order DB writes (e.g.
// 1 -> 0 persisting 1 last) cannot leave stale non-zero counts in Postgres.
func (e *Events) enqueuePlayerCountPersist(serverID string, players int32) {
	e.playerPersistMu.Lock()
	if e.pendingPlayerCounts == nil {
		e.pendingPlayerCounts = map[string]int32{}
	}
	if e.playerPersistActive == nil {
		e.playerPersistActive = map[string]bool{}
	}
	e.pendingPlayerCounts[serverID] = players
	if e.playerPersistActive[serverID] {
		e.playerPersistMu.Unlock()
		return
	}
	e.playerPersistActive[serverID] = true
	e.playerPersistMu.Unlock()

	go func() {
		for {
			e.playerPersistMu.Lock()
			count, ok := e.pendingPlayerCounts[serverID]
			if !ok {
				delete(e.playerPersistActive, serverID)
				e.playerPersistMu.Unlock()
				return
			}
			delete(e.pendingPlayerCounts, serverID)
			e.playerPersistMu.Unlock()

			bgCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			err := e.q.PersistPlayerCountIfChanged(bgCtx, db.PersistPlayerCountIfChangedParams{
				ID:             serverID,
				CurrentPlayers: count,
			})
			cancel()
			if err != nil {
				e.log.Error("Failed to persist player count:", "error", err)
				continue
			}
			// Server lists show the stored count, so tell open dashboards about it.
			e.publisher.PublishServerUpdated(serverID)
		}
	}()
}

func (e *Events) OnConsoleOutput(ctx context.Context, nodeID string, line *types.ConsoleLine) {
	e.handleConsoleLines(ctx, nodeID, []*types.ConsoleLine{line})
}

func (e *Events) OnConsoleOutputBatch(ctx context.Context, nodeID string, batch *types.ConsoleHistory) {
	e.handleConsoleLines(ctx, nodeID, batch.GetLines())
}

func (e *Events) handleConsoleLines(ctx context.Context, nodeID string, lines []*types.ConsoleLine) {
	accepted := make([]*types.ConsoleLine, 0, len(lines))
	stored := make([]console.Line, 0, len(lines))
	for _, line := range lines {
		if !e.serverBelongsToNode(ctx, line.GetServerId(), nodeID) {
			e.warnOrphanServerOnce(ctx, nodeID, line.GetServerId(), "Daemon reported console output for server not on this node")
			continue
		}
		accepted = append(accepted, line)
		stored = append(stored, console.Line{ServerID: line.GetServerId(), Type: line.GetType(), Content: line.GetContent()})
	}
	if len(accepted) == 0 {
		return
	}
	if err := e.console.AddMessages(ctx, stored); err != nil {
		e.log.Error("Failed to store console messages:", "source", "database", "nodeId", nodeID, "error", err)
	}
	for _, line := range accepted {
		e.publisher.PublishConsoleLine(line)
	}
}

func (e *Events) OnProvisionProgress(ctx context.Context, nodeID string, ev *types.ProvisionProgress) {
	if !e.serverBelongsToNode(ctx, ev.GetServerId(), nodeID) {
		e.warnOrphanServerOnce(ctx, nodeID, ev.GetServerId(), "Daemon reported provision progress for server not on this node")
		return
	}

	progress := roundProgress(float64(ev.GetProgress()))

	switch ev.GetStage() {
	case "complete":
		e.handleProvisionComplete(ctx, nodeID, ev.GetServerId(), ev.GetMessage())
	case "error":
		e.handleProvisionError(ctx, nodeID, ev.GetServerId(), ev.GetMessage())
	}

	e.publisher.PublishProvisionProgress(&types.ProvisionProgress{
		NodeId:   nodeID,
		ServerId: ev.GetServerId(),
		Stage:    ev.Stage,
		Progress: progress,
		Message:  ev.Message,
	})
}

func (e *Events) handleProvisionComplete(ctx context.Context, nodeID, serverID, message string) {
	if !e.serverBelongsToNode(ctx, serverID, nodeID) {
		e.log.Warn("Ignoring provision complete for server not on reporting node", "nodeId", nodeID, "serverId", serverID)
		return
	}

	server, err := e.q.GetServerByIDWithGroup(ctx, serverID)
	if err != nil {
		return
	}
	if server.Status != db.ServerStatusPROVISIONING {
		return
	}

	nextStatus := types.ServerStatus_SERVER_STATUS_STOPPED
	if server.AutoStart {
		nextStatus = types.ServerStatus_SERVER_STATUS_STARTING
	}

	var updateErr error
	if nextStatus == types.ServerStatus_SERVER_STATUS_STARTING {
		updateErr = e.q.UpdateServerStatusStarting(ctx, serverID)
	} else {
		updateErr = e.q.UpdateServerStatusOnly(ctx, db.UpdateServerStatusOnlyParams{ID: serverID, Status: db.ServerStatusSTOPPED})
	}
	if updateErr != nil {
		e.log.Error("Failed to persist provision-complete status", "serverId", serverID, "error", updateErr)
		return
	}

	e.publisher.PublishServerStatusChanged(serverID, nextStatus, "")
	e.publisher.PublishServerUpdated(serverID)
	if nextStatus == types.ServerStatus_SERVER_STATUS_STOPPED {
		e.fleet.PushFleetNotify(ctx, FleetNotifyEvent{
			ID:        serverID,
			Name:      server.Name,
			Status:    mappers.ServerStatusToJSON(nextStatus),
			GroupID:   server.GroupID,
			GroupName: server.GroupName,
			OwnerID:   server.OwnerID,
		})
	}

	if err := e.aero.EnsureRuntimeConfig(ctx, serverID); err != nil {
		e.log.Warn("Aero config inject after provision failed", "serverId", serverID, "error", err)
	}
	if e.plugins != nil {
		if err := e.plugins.InstallAllOnDaemon(ctx, serverID); err != nil {
			e.log.Warn("Plugin JAR install after provision failed", "serverId", serverID, "error", err)
		}
	}
	if e.proxyMode != nil {
		if err := e.proxyMode.EnsureChildForwarding(ctx, serverID); err != nil {
			e.log.Warn("Proxy forwarding ensure after provision failed", "serverId", serverID, "error", err)
		}
	}

	// Coordinate auto-start AFTER Aero config, plugin JARs, and proxy forwarding
	// are fully written to disk so Paper/Velocity never boot mid-injection.
	if server.AutoStart && e.nodes != nil {
		fullSrv, loadErr := e.q.GetServerByID(ctx, serverID)
		if loadErr == nil {
			syncModulesBeforeStart(ctx, e.mods, e.log, serverID)
			startRes := e.nodes.RequestNodeControl(
				ctx,
				nodeID,
				controls.StartServerFromConfig(BuildStartConfig(fullSrv)),
				ActionControlTimeout,
				true,
			)
			if startRes == nil || !startRes.Success {
				errMsg := "daemon did not accept post-provision start"
				if startRes != nil && startRes.Error != "" {
					errMsg = startRes.Error
				}
				e.log.Warn("Post-provision auto-start failed", "serverId", serverID, "nodeId", nodeID, "error", errMsg)
				_ = e.q.UpdateServerStatusOnly(ctx, db.UpdateServerStatusOnlyParams{ID: serverID, Status: db.ServerStatusSTOPPED})
				e.publisher.PublishServerStatusChanged(serverID, types.ServerStatus_SERVER_STATUS_STOPPED, errMsg)
			}
		} else if !errors.Is(loadErr, pgx.ErrNoRows) {
			e.log.Warn("Failed to load server for post-provision auto-start", "serverId", serverID, "error", loadErr)
		}
	}

	_ = message
}

func (e *Events) handleProvisionError(ctx context.Context, nodeID, serverID, message string) {
	if !e.serverBelongsToNode(ctx, serverID, nodeID) {
		e.log.Warn("Ignoring provision error for server not on reporting node", "nodeId", nodeID, "serverId", serverID)
		return
	}

	server, err := e.q.GetServerByIDWithGroup(ctx, serverID)
	if err != nil {
		return
	}
	if server.Status != db.ServerStatusPROVISIONING {
		return
	}

	if message == "" {
		message = "Provisioning failed"
	}
	if len(message) > 2000 {
		message = message[:2000]
	}

	if err := e.q.SetServerErrorStatus(ctx, db.SetServerErrorStatusParams{ID: serverID, LastError: &message}); err != nil {
		e.log.Error("Failed to persist provision-error status", "serverId", serverID, "error", err)
		return
	}
	if err := e.nodes.SyncAllocatedResourcesFromServers(ctx, server.NodeID, serverID); err != nil {
		e.log.Error("Failed to sync allocated resources after provision error", "serverId", serverID, "error", err)
	}

	e.publisher.PublishServerStatusChanged(serverID, types.ServerStatus_SERVER_STATUS_ERROR, message)
	e.publisher.PublishServerUpdated(serverID)
	e.fleet.PushFleetNotify(ctx, FleetNotifyEvent{
		ID:        serverID,
		Name:      server.Name,
		Status:    mappers.ServerStatusToJSON(types.ServerStatus_SERVER_STATUS_ERROR),
		GroupID:   server.GroupID,
		GroupName: server.GroupName,
		OwnerID:   server.OwnerID,
	})
}

func (e *Events) OnTemplateSyncProgress(ctx context.Context, nodeID string, ev *types.TemplateSyncProgress) {
	progress := roundProgress(float64(ev.GetProgress()))
	e.publisher.PublishTemplateSyncProgress(&types.TemplateSyncProgress{
		TemplateId: ev.TemplateId,
		NodeId:     nodeID,
		Stage:      ev.Stage,
		Progress:   progress,
		Message:    ev.Message,
	})
	if e.templateSync != nil && ev != nil && ev.GetTemplateId() != "" {
		stage := ev.GetStage()
		e.templateSync.HandleTemplateSyncProgress(ctx, ev.GetTemplateId(), nodeID, stage, ev.Message)
	}
}

func (e *Events) OnTemplateApplyProgress(_ context.Context, nodeID string, ev *types.TemplateApplyProgress) {
	progress := roundProgress(float64(ev.GetProgress()))
	e.publisher.PublishTemplateApplyProgress(&types.TemplateApplyProgress{
		ServerId:       ev.ServerId,
		NodeId:         nodeID,
		Stage:          ev.Stage,
		Progress:       progress,
		Message:        ev.Message,
		TemplateId:     ev.TemplateId,
		FilesProcessed: ev.FilesProcessed,
		TotalFiles:     ev.TotalFiles,
	})
}

func (e *Events) OnHardwareUpdate(_ context.Context, nodeID string, hw *types.DetectedHardware) {
	e.publisher.PublishNodeHardware(nodeID, hw)
}

func (e *Events) OnNodeConnected(nodeID string) {
	e.publisher.PublishNodeConnected(nodeID)
	if e.groupLife != nil {
		e.groupLife.CancelEphemeralPurge(nodeID)
	}
}

func (e *Events) OnNodeDisconnected(nodeID string) {
	e.mu.Lock()
	delete(e.orphanWarned, nodeID)
	delete(e.nodeServerCache, nodeID)
	delete(e.lastRunningIDs, nodeID)
	e.mu.Unlock()
	e.publisher.PublishNodeDisconnected(nodeID)
	if e.groupLife != nil {
		e.groupLife.ScheduleEphemeralPurge(nodeID)
	}
	if e.onFleetMutated != nil {
		e.onFleetMutated()
	}
}

func (e *Events) OnNodeConnectSync(ctx context.Context, nodeID string, runningServers []string) error {
	if e.groupPurge != nil {
		if e.withinStartupGrace() {
			e.log.Info("Skipping offline ephemeral purge during startup reconnect grace period",
				"nodeId", nodeID,
			)
		} else if e.leader != nil && e.leader.Enabled() && !e.leader.IsLeader(ha.LockReconciliation) {
			e.log.Debug("Skipping offline ephemeral purge on non-leader HA replica",
				"nodeId", nodeID,
			)
		} else {
			connected, err := e.nodes.ClusterConnectedNodeIDs(ctx)
			if err != nil {
				e.log.Warn("Skipping offline ephemeral purge: failed to resolve cluster-wide online nodes",
					"nodeId", nodeID, "error", err)
			} else {
				_ = e.groupPurge.PurgeOfflineEphemeral(ctx, connected)
			}
		}
	}
	if e.desired != nil {
		if _, err := e.desired.SyncOnNodeConnect(ctx, nodeID, runningServers); err != nil {
			return err
		}
	}
	if e.templateRec != nil {
		e.templateRec.ReconcileNodeTemplates(ctx, nodeID)
	}
	if e.groupScaler != nil {
		e.groupScaler.TriggerOnNodeConnect()
	}
	if e.sftpSync != nil {
		e.sftpSync.SyncNode(ctx, nodeID)
	}
	return nil
}

func (e *Events) OnNodeUpdated(_ context.Context, nodeID string) {
	e.publisher.PublishNodeUpdated(nodeID)
}

func (e *Events) OnNodeRegistered(nodeID, hostname string) {
	e.publisher.PublishNodeRegistered(nodeID, hostname)
}

func (e *Events) OnNodeLocked(nodeID, reason string, lockedUntil time.Time) {
	until := lockedUntil
	e.publisher.PublishNodeLocked(nodeID, reason, &until)
}
