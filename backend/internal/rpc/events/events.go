// Package events defines the hook surface between the daemon control plane
// (phase 2) and the server/group/template domains (phases 3/4). The set is
// derived from handleDaemonEvent in backend/rpc/daemon-service.ts plus the
// panel publish calls in node-manager.ts / daemon-auth.ts. Phase 2 wires the
// no-op implementation; later phases provide the real one.
package events

import (
	"context"
	"time"

	types "github.com/Aelion-Solutions/aelion-cloud/backend/gen/go/aelion/cloud/v2/types"
)

// Events receives daemon telemetry and node lifecycle notifications.
type Events interface {
	// --- Daemon telemetry (ports handleDaemonEvent cases) ---

	// OnHeartbeat fires after the heartbeat cache/DB updates (panel broadcast).
	OnHeartbeat(ctx context.Context, nodeID string, hb *types.NodeHeartbeat, at time.Time)
	// OnServerStatusChanged ports the 'serverStatusChanged' case (server
	// lifecycle persistence, proxy sync, group scaler, fleet notify).
	OnServerStatusChanged(ctx context.Context, nodeID string, ev *types.ServerStatusEvent)
	// OnServerStats ports the 'serverStats' case (stats cache, player counts).
	OnServerStats(ctx context.Context, nodeID string, stats *types.ServerStats)
	// OnConsoleOutput ports the 'consoleOutput' case (console persistence + stream).
	OnConsoleOutput(ctx context.Context, nodeID string, line *types.ConsoleLine)
	// OnConsoleOutputBatch ports the 'consoleOutputBatch' case.
	OnConsoleOutputBatch(ctx context.Context, nodeID string, batch *types.ConsoleHistory)
	// OnProvisionProgress ports the 'provisionProgress' case (job tracking,
	// provision complete/error handling).
	OnProvisionProgress(ctx context.Context, nodeID string, ev *types.ProvisionProgress)
	// OnTemplateSyncProgress ports the 'templateSyncProgress' case.
	OnTemplateSyncProgress(ctx context.Context, nodeID string, ev *types.TemplateSyncProgress)
	// OnTemplateApplyProgress ports the 'templateApplyProgress' case.
	OnTemplateApplyProgress(ctx context.Context, nodeID string, ev *types.TemplateApplyProgress)
	// OnHardwareUpdate fires after node_hardware persistence (panel broadcast).
	OnHardwareUpdate(ctx context.Context, nodeID string, hw *types.DetectedHardware)

	// --- Node lifecycle (ports node-manager / daemon-auth publishes) ---

	// OnNodeConnected ports publishNodeStatus(ONLINE) + nodeConnected +
	// cancelEphemeralPurge.
	OnNodeConnected(nodeID string)
	// OnNodeDisconnected ports publishNodeStatus(OFFLINE) + nodeDisconnected +
	// scheduleEphemeralPurge.
	OnNodeDisconnected(nodeID string)
	// OnNodeConnectSync ports runNodeConnectSync's body (ephemeral purge,
	// desired-state sync, template reconcile, group scaler). Returning an
	// error re-queues the sync for the next heartbeat.
	OnNodeConnectSync(ctx context.Context, nodeID string, runningServers []string) error
	// OnNodeUpdated ports publishNodeUpdated / publishNodeUpdatedById.
	OnNodeUpdated(ctx context.Context, nodeID string)
	// OnNodeRegistered ports publishNodeRegistered.
	OnNodeRegistered(nodeID, hostname string)
	// OnNodeLocked ports publishNodeLocked.
	OnNodeLocked(nodeID, reason string, lockedUntil time.Time)
}

// Nop is the no-op default implementation; embed it to override selectively.
type Nop struct{}

var _ Events = Nop{}

func (Nop) OnHeartbeat(context.Context, string, *types.NodeHeartbeat, time.Time)    {}
func (Nop) OnServerStatusChanged(context.Context, string, *types.ServerStatusEvent) {}
func (Nop) OnServerStats(context.Context, string, *types.ServerStats)               {}
func (Nop) OnConsoleOutput(context.Context, string, *types.ConsoleLine)             {}
func (Nop) OnConsoleOutputBatch(context.Context, string, *types.ConsoleHistory)     {}
func (Nop) OnProvisionProgress(context.Context, string, *types.ProvisionProgress)   {}
func (Nop) OnTemplateSyncProgress(context.Context, string, *types.TemplateSyncProgress) {
}
func (Nop) OnTemplateApplyProgress(context.Context, string, *types.TemplateApplyProgress) {
}
func (Nop) OnHardwareUpdate(context.Context, string, *types.DetectedHardware) {}
func (Nop) OnNodeConnected(string)                                            {}
func (Nop) OnNodeDisconnected(string)                                         {}
func (Nop) OnNodeConnectSync(context.Context, string, []string) error         { return nil }
func (Nop) OnNodeUpdated(context.Context, string)                             {}
func (Nop) OnNodeRegistered(string, string)                                   {}
func (Nop) OnNodeLocked(string, string, time.Time)                            {}
