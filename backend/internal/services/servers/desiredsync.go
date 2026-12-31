// desiredsync.go ports backend/services/servers/desired-sync.ts:
// reconciling DB desired state against the daemon's reported running
// servers on node connect (and the debounced orphan sweep), plus
// cleanupDaemonOrphans (the daemon-side cleanup_orphans RPC).
//
// Scope note (phase 3b): Aero config/JAR injection before a reconnect
// auto-start (injectAeroConfigOnDaemon / injectInstallablePluginJarsOnDaemon
// in ensureDesiredServersRunning) is the AeroInjector seam - see
// aeroinjector.go - and is a no-op here; TODO(aero).
package servers

import (
	"context"
	"encoding/json"
	"log/slog"
	"time"

	applog "github.com/Aelion-Solutions/aelion-cloud/backend/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/controls"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/events"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/nodes"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
	types "github.com/Aelion-Solutions/aelion-cloud/gen/go/aelion/cloud/v2/types"
)

// DesiredSyncServer mirrors DesiredSyncServer (SERVER_DESIRED_SYNC_SELECT).
type DesiredSyncServer = db.ListServersForDesiredSyncRow

// DesiredSyncIssue mirrors an entry in DesiredSyncResult.issues.
type DesiredSyncIssue struct {
	Type     string // "autostarted" | "orphaned"
	ServerID string
	Reason   string
}

// DesiredSyncResult mirrors DesiredSyncResult.
type DesiredSyncResult struct {
	Timestamp         time.Time
	NodeID            string
	Autostarted       int
	Orphaned          int
	OrphanDirsRemoved int
	Issues            []DesiredSyncIssue
}

// CleanupOrphanResult mirrors parseCleanupOrphanResponse's return shape.
type CleanupOrphanResult struct {
	FoundServerIDs   []string
	RemovedServerIDs []string
	Failed           []struct {
		ServerID string
		Error    string
	}
}

// ParseCleanupOrphanResponse ports parseCleanupOrphanResponse: tolerates
// camelCase (dispatch JSON) or snake_case (legacy proto marshal) keys.
func ParseCleanupOrphanResponse(data json.RawMessage) CleanupOrphanResult {
	var raw map[string]any
	_ = json.Unmarshal(data, &raw)
	if raw == nil {
		raw = map[string]any{}
	}

	result := CleanupOrphanResult{}
	result.FoundServerIDs = stringSliceFromAny(firstNonNil(raw["foundServerIds"], raw["found_server_ids"]))
	result.RemovedServerIDs = stringSliceFromAny(firstNonNil(raw["removedServerIds"], raw["removed_server_ids"]))

	if arr, ok := raw["failed"].([]any); ok {
		for _, entry := range arr {
			row, ok := entry.(map[string]any)
			if !ok {
				continue
			}
			serverID, _ := firstNonNil(row["serverId"], row["server_id"]).(string)
			errMsg, _ := row["error"].(string)
			if serverID != "" && errMsg != "" {
				result.Failed = append(result.Failed, struct {
					ServerID string
					Error    string
				}{ServerID: serverID, Error: errMsg})
			}
		}
	}
	return result
}

func firstNonNil(values ...any) any {
	for _, v := range values {
		if v != nil {
			return v
		}
	}
	return nil
}

func stringSliceFromAny(v any) []string {
	arr, ok := v.([]any)
	if !ok {
		return []string{}
	}
	out := make([]string, 0, len(arr))
	for _, item := range arr {
		if s, ok := item.(string); ok {
			out = append(out, s)
		}
	}
	return out
}

// DesiredSync ports the desired-sync.ts module functions bundled behind
// their nodes/queries dependencies.
type DesiredSync struct {
	q     *db.Queries
	nodes *nodes.Manager
	aero  AeroInjector
	mods  ModuleSyncer
	pub   events.Publisher
	log   *slog.Logger
}

// SetModuleSyncer wires the module list check before reconnect starts.
func (d *DesiredSync) SetModuleSyncer(m ModuleSyncer) { d.mods = m }

func NewDesiredSync(q *db.Queries, nodeManager *nodes.Manager, aeroSvc AeroInjector, pub events.Publisher) *DesiredSync {
	if aeroSvc == nil {
		aeroSvc = NopAeroInjector{}
	}
	if pub == nil {
		pub = events.NopPublisher{}
	}
	return &DesiredSync{q: q, nodes: nodeManager, aero: aeroSvc, pub: pub, log: applog.With("server")}
}

func (d *DesiredSync) publishStatus(serverID string, status types.ServerStatus) {
	d.pub.PublishServerStatusChanged(serverID, status, "")
}

func (d *DesiredSync) updateStatusOnly(ctx context.Context, serverID string, status db.ServerStatus) {
	if ctx == nil {
		ctx = context.Background()
	}
	opCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	_ = d.q.UpdateServerStatusOnly(opCtx, db.UpdateServerStatusOnlyParams{ID: serverID, Status: status})
}

// recordOrphanedDaemonServers ports recordOrphanedDaemonServers.
func recordOrphanedDaemonServers(dbServerIDs map[string]bool, daemonRunningServers []string, result *DesiredSyncResult) {
	for _, id := range daemonRunningServers {
		if dbServerIDs[id] {
			continue
		}
		result.Orphaned++
		result.Issues = append(result.Issues, DesiredSyncIssue{
			Type:     "orphaned",
			ServerID: id,
			Reason:   "Daemon reports server as running, but it does not exist in the database. Will be removed via cleanup_orphans.",
		})
	}
}

// startingOnNode returns the servers the node reported as not ready yet.
func (d *DesiredSync) startingOnNode(nodeID string) map[string]bool {
	starting := map[string]bool{}
	if d.nodes == nil {
		return starting
	}
	if hb := d.nodes.LastHeartbeat(nodeID); hb != nil {
		for _, id := range hb.StartingServers {
			starting[id] = true
		}
	}
	return starting
}

// daemonReconnected tells whether the node only lost its connection to the
// panel, so its daemon has been running since before.
func (d *DesiredSync) daemonReconnected(nodeID string) bool {
	if d.nodes == nil {
		return false
	}
	hb := d.nodes.LastHeartbeat(nodeID)
	return hb != nil && hb.Reconnected
}

// reconcileObservedRuntime brings stored statuses in line with the processes
// the node reports. A process that is still booting stays STARTING: marking it
// RUNNING would hide a server that never becomes ready.
func (d *DesiredSync) reconcileObservedRuntime(ctx context.Context, dbServers []DesiredSyncServer, daemonRunningServers []string, starting map[string]bool) {
	daemonSet := map[string]bool{}
	for _, id := range daemonRunningServers {
		daemonSet[id] = true
	}

	for _, server := range dbServers {
		if daemonSet[server.ID] {
			if starting[server.ID] {
				switch server.Status {
				case db.ServerStatusSTARTING, db.ServerStatusRESTARTING, db.ServerStatusRUNNING:
					// RUNNING may come from a ready event newer than the heartbeat.
				default:
					d.updateStatusOnly(ctx, server.ID, db.ServerStatusSTARTING)
					d.publishStatus(server.ID, types.ServerStatus_SERVER_STATUS_STARTING)
				}
				continue
			}
			if server.Status != db.ServerStatusRUNNING {
				d.updateStatusOnly(ctx, server.ID, db.ServerStatusRUNNING)
				d.publishStatus(server.ID, types.ServerStatus_SERVER_STATUS_RUNNING)
			}
			continue
		}
		if server.Status == db.ServerStatusSTOPPING {
			d.updateStatusOnly(ctx, server.ID, db.ServerStatusSTOPPED)
			d.publishStatus(server.ID, types.ServerStatus_SERVER_STATUS_STOPPED)
		}
	}
}

func buildDesiredSyncStartConfig(server DesiredSyncServer) *types.ServerStartConfig {
	return buildStartConfigFromFields(startConfigFields{
		id: server.ID, name: server.Name, port: server.Port, memory: server.Memory,
		javaPath: server.JavaPath, jvmArgs: server.JvmArgs, serverArgs: server.ServerArgs,
		environment: server.Environment, restartOnCrash: server.RestartOnCrash, maxRestarts: server.MaxRestarts,
	})
}

// ensureRunningDecision mirrors one branch of the decision matrix in
// ensureDesiredServersRunning: whether a DB server missing from the
// daemon's running list should be clean-started, and why.
type ensureRunningDecision struct {
	ShouldStart bool
	Reason      string
}

// decideEnsureRunning ports the pure decision logic of
// ensureDesiredServersRunning (autoStartOnBoot semantics + desired-up
// statuses), separated out for table-driven testing. autoStartOnBoot only counts
// when the daemon was started, not when it reconnects after a panel restart.
func decideEnsureRunning(server DesiredSyncServer, daemonHasServer, daemonReconnected bool) ensureRunningDecision {
	if daemonHasServer {
		return ensureRunningDecision{}
	}
	if server.Status == db.ServerStatusPROVISIONING {
		return ensureRunningDecision{}
	}

	// STOPPING without a process is a stop whose end the panel never saw, for
	// example because the whole machine was restarted.
	autoStartOnBootStale := server.AutoStartOnBoot && !daemonReconnected &&
		(server.Status == db.ServerStatusSTOPPED || server.Status == db.ServerStatusSTOPPING || server.Status == db.ServerStatusCRASHED || server.Status == db.ServerStatusERROR)
	desiredUp := server.Status == db.ServerStatusRUNNING ||
		server.Status == db.ServerStatusSTARTING ||
		server.Status == db.ServerStatusRESTARTING ||
		autoStartOnBootStale
	if !desiredUp {
		return ensureRunningDecision{}
	}

	reason := "Desired-up server missing from daemon after reconnect. Clean-started."
	if autoStartOnBootStale && (server.Status == db.ServerStatusSTOPPED || server.Status == db.ServerStatusSTOPPING) {
		reason = "autoStartOnBoot server found stopped/crashed on node connect. Re-started."
	}
	return ensureRunningDecision{ShouldStart: true, Reason: reason}
}

const maxConcurrentDesiredSyncStarts = 4

// ensureDesiredServersRunning ports ensureDesiredServersRunning with bounded
// concurrency so a node reconnecting with many servers cannot cause an RPC
// thundering herd.
func (d *DesiredSync) ensureDesiredServersRunning(nodeID string, dbServers []DesiredSyncServer, daemonRunningServers []string, result *DesiredSyncResult) {
	daemonSet := map[string]bool{}
	for _, id := range daemonRunningServers {
		daemonSet[id] = true
	}

	reconnected := d.daemonReconnected(nodeID)
	var toStart []DesiredSyncServer
	for _, server := range dbServers {
		decision := decideEnsureRunning(server, daemonSet[server.ID], reconnected)
		if !decision.ShouldStart {
			continue
		}

		d.updateStatusOnly(context.Background(), server.ID, db.ServerStatusSTARTING)
		d.publishStatus(server.ID, types.ServerStatus_SERVER_STATUS_STARTING)
		toStart = append(toStart, server)
		result.Autostarted++
		result.Issues = append(result.Issues, DesiredSyncIssue{Type: "autostarted", ServerID: server.ID, Reason: decision.Reason})
	}

	if len(toStart) == 0 {
		return
	}

	session, _ := d.nodes.SessionGeneration(nodeID)
	go func(batch []DesiredSyncServer) {
		sem := make(chan struct{}, maxConcurrentDesiredSyncStarts)
		for _, srv := range batch {
			sem <- struct{}{}
			go func(server DesiredSyncServer) {
				defer func() { <-sem }()
				// Has its own time limit, so the start below keeps its full 20 seconds.
				syncModulesBeforeStart(context.Background(), d.mods, d.log, server.ID)
				ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
				defer cancel()
				if err := d.aero.EnsureRuntimeConfig(ctx, server.ID); err != nil {
					d.log.Warn("Aero runtime config inject before reconnect auto-start failed", "source", "server", "serverId", server.ID, "error", err)
				}
				res := d.nodes.RequestNodeControl(ctx, nodeID, controls.StartServerFromConfig(buildDesiredSyncStartConfig(server)), 0, false)
				if res == nil || !res.Success {
					// Without the session nobody refused the start. The server stays
					// STARTING, so the sync of the next session tries it again.
					if current, ok := d.nodes.SessionGeneration(nodeID); !ok || current != session {
						d.log.Warn("Node disconnected during a reconnect start", "source", "server", "serverId", server.ID, "nodeId", nodeID)
						return
					}
				}
				if res == nil {
					d.log.Warn("Desired-sync reconnect start skipped (transient control failure)", "source", "server", "serverId", server.ID, "nodeId", nodeID)
					d.updateStatusOnly(context.Background(), server.ID, db.ServerStatusSTOPPED)
					d.publishStatus(server.ID, types.ServerStatus_SERVER_STATUS_STOPPED)
					return
				}
				if !res.Success {
					reason := res.Error
					if reason == "" {
						reason = "Daemon rejected reconnect start"
					}
					d.setError(server.ID, reason)
					return
				}
			}(srv)
		}
	}(toStart)
}

func (d *DesiredSync) setError(serverID, reason string) {
	if len(reason) > 2000 {
		reason = reason[:2000]
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = d.q.SetServerErrorStatus(ctx, db.SetServerErrorStatusParams{ID: serverID, LastError: &reason})
	}()
	d.publishStatus(serverID, types.ServerStatus_SERVER_STATUS_ERROR)
}

// CleanupDaemonOrphans ports cleanupDaemonOrphans.
func (d *DesiredSync) CleanupDaemonOrphans(ctx context.Context, nodeID string, activeServerIDs []string) (removedCount int, removedIDs []string) {
	result := d.nodes.RequestNodeControl(ctx, nodeID, controls.CleanupOrphans(activeServerIDs, false), 60*time.Second, false)
	if result == nil || !result.Success {
		errMsg := ""
		if result != nil {
			errMsg = result.Error
		}
		d.log.Warn("Daemon orphan cleanup failed", "source", "server", "nodeId", nodeID, "error", errMsg)
		return 0, nil
	}

	parsed := ParseCleanupOrphanResponse(result.Data)
	if len(parsed.FoundServerIDs) > 0 && len(parsed.RemovedServerIDs) == 0 && len(parsed.Failed) == 0 {
		d.log.Warn("Daemon orphan cleanup found servers but removed none", "source", "server", "nodeId", nodeID, "foundServerIds", parsed.FoundServerIDs)
	}
	if len(parsed.Failed) > 0 {
		d.log.Warn("Daemon orphan cleanup had failures", "source", "server", "nodeId", nodeID, "failed", parsed.Failed)
	}
	if len(parsed.RemovedServerIDs) > 0 {
		d.log.Info("Daemon orphan cleanup removed server directories", "source", "server", "nodeId", nodeID, "removedIds", parsed.RemovedServerIDs, "removedCount", len(parsed.RemovedServerIDs))
	}
	return len(parsed.RemovedServerIDs), parsed.RemovedServerIDs
}

// SyncDesiredState ports syncDesiredState.
func (d *DesiredSync) SyncDesiredState(ctx context.Context, nodeID string, dbServers []DesiredSyncServer, daemonRunningServers []string) DesiredSyncResult {
	result := DesiredSyncResult{Timestamp: time.Now(), NodeID: nodeID}

	dbServerIDs := map[string]bool{}
	for _, s := range dbServers {
		dbServerIDs[s.ID] = true
	}
	recordOrphanedDaemonServers(dbServerIDs, daemonRunningServers, &result)
	d.reconcileObservedRuntime(ctx, dbServers, daemonRunningServers, d.startingOnNode(nodeID))
	d.ensureDesiredServersRunning(nodeID, dbServers, daemonRunningServers, &result)

	if len(result.Issues) > 0 {
		d.log.Info("Desired sync completed", "source", "server", "nodeId", nodeID, "autostarted", result.Autostarted, "orphaned", result.Orphaned)
	}
	return result
}

// SyncOnNodeConnect ports syncDesiredOnNodeConnect. Implements
// events.Events.OnNodeConnectSync's contract (see events.go).
func (d *DesiredSync) SyncOnNodeConnect(ctx context.Context, nodeID string, daemonRunningServers []string) (DesiredSyncResult, error) {
	dbServers, err := d.q.ListServersForDesiredSync(ctx, nodeID)
	if err != nil {
		return DesiredSyncResult{}, err
	}

	activeServerIDs := make([]string, 0, len(dbServers))
	for _, s := range dbServers {
		activeServerIDs = append(activeServerIDs, s.ID)
	}
	removedCount, removedIDs := d.CleanupDaemonOrphans(ctx, nodeID, activeServerIDs)

	result := d.SyncDesiredState(ctx, nodeID, dbServers, daemonRunningServers)
	result.OrphanDirsRemoved = removedCount

	if removedCount > 0 || result.Orphaned > 0 {
		d.log.Info("Desired sync orphan cleanup completed", "source", "server", "nodeId", nodeID, "orphanedRunners", result.Orphaned, "orphanDirsRemoved", removedCount, "removedIds", removedIDs)
	}
	return result, nil
}

// SweepOrphanedServers ports sweepOrphanedServers.
// OrphanCleanupFailure mirrors one entry of NodeOrphanCleanupResult.failed.
type OrphanCleanupFailure struct {
	ServerID string `json:"serverId"`
	Error    string `json:"error"`
}

// OrphanCleanupResult mirrors one per-node result row from POST
// /servers/orphans/cleanup (ports NodeOrphanCleanupResult + the route's
// per-node result shape).
type OrphanCleanupResult struct {
	NodeID  string                 `json:"nodeId"`
	Success bool                   `json:"success"`
	Found   []string               `json:"found"`
	Removed []string               `json:"removed"`
	Failed  []OrphanCleanupFailure `json:"failed"`
	Error   string                 `json:"error,omitempty"`
}

// CleanupNodeOrphans ports the orphans.ts route's per-node body: list active
// server ids for the node, dispatch cleanup_orphans with the caller's
// dryRun, and parse the daemon's response.
func (d *DesiredSync) CleanupNodeOrphans(ctx context.Context, nodeID string, dryRun bool) OrphanCleanupResult {
	activeServers, err := d.q.ListServersForDesiredSync(ctx, nodeID)
	if err != nil {
		return OrphanCleanupResult{NodeID: nodeID, Success: false, Found: []string{}, Removed: []string{}, Failed: []OrphanCleanupFailure{}, Error: err.Error()}
	}
	activeIDs := make([]string, 0, len(activeServers))
	for _, s := range activeServers {
		activeIDs = append(activeIDs, s.ID)
	}

	result := d.nodes.RequestNodeControl(ctx, nodeID, controls.CleanupOrphans(activeIDs, dryRun), 60*time.Second, false)
	if result == nil {
		return OrphanCleanupResult{NodeID: nodeID, Success: false, Found: []string{}, Removed: []string{}, Failed: []OrphanCleanupFailure{}, Error: "Node is unavailable"}
	}
	if !result.Success {
		errMsg := result.Error
		if errMsg == "" {
			errMsg = "Daemon cleanup failed"
		}
		return OrphanCleanupResult{NodeID: nodeID, Success: false, Found: []string{}, Removed: []string{}, Failed: []OrphanCleanupFailure{}, Error: errMsg}
	}

	parsed := ParseCleanupOrphanResponse(result.Data)
	failed := make([]OrphanCleanupFailure, len(parsed.Failed))
	for i, f := range parsed.Failed {
		failed[i] = OrphanCleanupFailure{ServerID: f.ServerID, Error: f.Error}
	}
	return OrphanCleanupResult{
		NodeID: nodeID, Success: true,
		Found: parsed.FoundServerIDs, Removed: parsed.RemovedServerIDs, Failed: failed,
	}
}

func (d *DesiredSync) SweepOrphanedServers(ctx context.Context, nodeID string, daemonRunningServers []string) int {
	dbServers, err := d.q.ListServersForDesiredSync(ctx, nodeID)
	if err != nil {
		d.log.Error("Orphan sweep failed to list servers", "source", "server", "nodeId", nodeID, "error", err)
		return 0
	}

	dbServerIDs := map[string]bool{}
	activeServerIDs := make([]string, 0, len(dbServers))
	for _, s := range dbServers {
		dbServerIDs[s.ID] = true
		activeServerIDs = append(activeServerIDs, s.ID)
	}

	result := DesiredSyncResult{Timestamp: time.Now(), NodeID: nodeID}
	recordOrphanedDaemonServers(dbServerIDs, daemonRunningServers, &result)

	removedCount, _ := d.CleanupDaemonOrphans(ctx, nodeID, activeServerIDs)
	return removedCount
}
