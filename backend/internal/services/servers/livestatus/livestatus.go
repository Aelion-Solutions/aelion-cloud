// Package livestatus is THE single implementation of the live server status
// computation, ported from shared/src/server-live-status.ts and the runtime
// helpers in backend/services/servers/live-status.ts.
package livestatus

import (
	"math"
	"strings"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/generated/mappers"
	types "github.com/Aelion-Solutions/aelion-cloud/gen/go/aelion/cloud/v2/types"
)

// NodeReconnectGraceMs ports NODE_RECONNECT_GRACE_MS.
const NodeReconnectGraceMs int64 = 30_000

// UnknownReconnectAgeMs is the "not provided" default for NodeReconnectAgeMs
// (ports the Number.MAX_SAFE_INTEGER default).
const UnknownReconnectAgeMs int64 = math.MaxInt64

// Runtime mirrors the TS ServerRuntimeContext.
type Runtime struct {
	NodeConnected      bool
	RunningServerIDs   []string
	StartingServerIDs  []string
	HeartbeatCount     int
	NodeReconnectAgeMs int64
}

// OfflineRuntime ports OFFLINE_RUNTIME.
func OfflineRuntime() Runtime {
	return Runtime{
		NodeConnected:      false,
		RunningServerIDs:   []string{},
		HeartbeatCount:     0,
		NodeReconnectAgeMs: UnknownReconnectAgeMs,
	}
}

// Input mirrors ComputeServerLiveStatusInput. NodeID == "" means unassigned
// (the TS null). Callers that do not know the reconnect age must pass
// UnknownReconnectAgeMs (Go has no optional-arg default).
type Input struct {
	ServerID           string
	NodeID             string
	DesiredStatus      string
	NodeConnected      bool
	RunningServerIDs   []string
	HeartbeatCount     int
	NodeReconnectAgeMs int64
}

func isScreaming(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if (r < 'A' || r > 'Z') && r != '_' {
			return false
		}
	}
	return true
}

// parseDesiredStatus ports parseDesiredStatus: DB (SCREAMING) or wire
// (lowercase) forms.
func parseDesiredStatus(desiredStatus string) types.ServerStatus {
	if isScreaming(desiredStatus) {
		return mappers.ServerStatusFromDb(desiredStatus)
	}
	fromWire := mappers.ServerStatusFromJSON(desiredStatus)
	if fromWire != types.ServerStatus_SERVER_STATUS_UNSPECIFIED {
		return fromWire
	}
	return types.ServerStatus_SERVER_STATUS_STOPPED
}

func desiredKey(desiredStatus string) string {
	return string(mappers.ServerStatusToDb(parseDesiredStatus(desiredStatus)))
}

func contains(list []string, id string) bool {
	for _, item := range list {
		if item == id {
			return true
		}
	}
	return false
}

// Compute ports computeServerLiveStatus.
func Compute(in Input) types.ServerStatus {
	key := desiredKey(in.DesiredStatus)

	if in.NodeID == "" {
		return parseDesiredStatus(in.DesiredStatus)
	}

	if !in.NodeConnected {
		return types.ServerStatus_SERVER_STATUS_STOPPED
	}

	if key == "PROVISIONING" || key == "ERROR" {
		return parseDesiredStatus(in.DesiredStatus)
	}

	isDaemonRunning := contains(in.RunningServerIDs, in.ServerID)
	isFreshReconnect := in.HeartbeatCount <= 1 || in.NodeReconnectAgeMs < NodeReconnectGraceMs

	// Sticky transitional statuses only while the process is still present
	// (or briefly after request).
	if key == "STOPPING" {
		if isDaemonRunning {
			return types.ServerStatus_SERVER_STATUS_STOPPING
		}
		// Incomplete first heartbeats after reconnect may omit runners briefly.
		if in.HeartbeatCount <= 1 && isFreshReconnect {
			return types.ServerStatus_SERVER_STATUS_STOPPING
		}
		return types.ServerStatus_SERVER_STATUS_STOPPED
	}

	if key == "STARTING" {
		if isDaemonRunning {
			return types.ServerStatus_SERVER_STATUS_RUNNING
		}
		return types.ServerStatus_SERVER_STATUS_STARTING
	}

	if key == "RESTARTING" {
		if isDaemonRunning {
			return types.ServerStatus_SERVER_STATUS_RUNNING
		}
		if isFreshReconnect {
			return types.ServerStatus_SERVER_STATUS_RESTARTING
		}
		return types.ServerStatus_SERVER_STATUS_STOPPED
	}

	// Desired already stopped/crashed: a stale heartbeat must not flip live
	// back to RUNNING.
	if key == "STOPPED" || key == "CRASHED" {
		if isDaemonRunning {
			return types.ServerStatus_SERVER_STATUS_STOPPING
		}
		return parseDesiredStatus(in.DesiredStatus)
	}

	if isDaemonRunning {
		return types.ServerStatus_SERVER_STATUS_RUNNING
	}

	if key == "RUNNING" {
		if isFreshReconnect {
			return types.ServerStatus_SERVER_STATUS_STARTING
		}
		return types.ServerStatus_SERVER_STATUS_CRASHED
	}

	return parseDesiredStatus(in.DesiredStatus)
}

// ComputeWithRuntime applies a Runtime context to a server row.
func ComputeWithRuntime(serverID, nodeID, desiredStatus string, rt Runtime) types.ServerStatus {
	return Compute(Input{
		ServerID:           serverID,
		NodeID:             nodeID,
		DesiredStatus:      desiredStatus,
		NodeConnected:      rt.NodeConnected,
		RunningServerIDs:   rt.RunningServerIDs,
		HeartbeatCount:     rt.HeartbeatCount,
		NodeReconnectAgeMs: rt.NodeReconnectAgeMs,
	})
}

// RuntimeMap mirrors NodeRuntimeMap (nodeID -> runtime context).
type RuntimeMap map[string]Runtime

// IsReportedStarting tells whether the node itself says that the server's process
// is up but not ready yet. Older nodes never say so.
func (m RuntimeMap) IsReportedStarting(serverID, nodeID string) bool {
	return contains(m.RuntimeFor(nodeID).StartingServerIDs, serverID)
}

// RuntimeFor ports getServerRuntimeContext.
func (m RuntimeMap) RuntimeFor(nodeID string) Runtime {
	if nodeID == "" {
		return OfflineRuntime()
	}
	if rt, ok := m[nodeID]; ok {
		return rt
	}
	return OfflineRuntime()
}

// IsServerLiveStopped ports isServerLiveStopped.
func IsServerLiveStopped(serverID, nodeID, desiredStatus string, m RuntimeMap) bool {
	return ComputeWithRuntime(serverID, nodeID, desiredStatus, m.RuntimeFor(nodeID)) ==
		types.ServerStatus_SERVER_STATUS_STOPPED
}

// IsGroupMemberUnhealthy ports isGroupMemberUnhealthy: terminal / non-serving
// states that must not count toward group capacity.
func IsGroupMemberUnhealthy(serverID, nodeID, desiredStatus string, m RuntimeMap) bool {
	desired := strings.ToUpper(desiredStatus)
	if desired == "CRASHED" || desired == "ERROR" {
		return true
	}
	// Intentional lifecycle transitions (incl. panel restart) are still capacity.
	switch desired {
	case "PROVISIONING", "STARTING", "STOPPING", "RESTARTING":
		return false
	}

	live := ComputeWithRuntime(serverID, nodeID, desiredStatus, m.RuntimeFor(nodeID))
	return live == types.ServerStatus_SERVER_STATUS_CRASHED ||
		live == types.ServerStatus_SERVER_STATUS_ERROR ||
		live == types.ServerStatus_SERVER_STATUS_STOPPED
}
