// Package ports ports backend/services/ports/allocations.ts: primary
// port selection for a node and the server_port_allocations bookkeeping.
//
// Scope note (phase 3a): only the PRIMARY allocation path used by servers
// CRUD was ported initially. AERO_CONTROL allocation (Aero control port)
// remains out of scope (phase 3d); EXTRA allocation (visible ports routes)
// is ported below (phase 3c).
package ports

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/common"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

// FindAvailablePort ports the selection loop in findAvailablePortInTx: the
// first free port in [start, end] that is not present in used or extraUsed.
func FindAvailablePort(start, end int32, used map[int32]struct{}, extraUsed ...int32) (int32, bool) {
	all := used
	if len(extraUsed) > 0 {
		all = make(map[int32]struct{}, len(used)+len(extraUsed))
		for p := range used {
			all[p] = struct{}{}
		}
		for _, p := range extraUsed {
			all[p] = struct{}{}
		}
	}
	for port := start; port <= end; port++ {
		if _, taken := all[port]; !taken {
			return port, true
		}
	}
	return 0, false
}

// CollectUsedPorts ports collectUsedPorts: Server.port + allocation rows +
// reserved ports for a node.
func CollectUsedPorts(ctx context.Context, q *db.Queries, nodeID string) (map[int32]struct{}, error) {
	resources, err := q.GetNodeResourcesByNodeID(ctx, nodeID)
	if err != nil {
		return nil, fmt.Errorf("node or resources not found: %w", err)
	}

	used := map[int32]struct{}{}
	for _, p := range common.Int32sFromJSON(resources.ReservedPorts) {
		used[p] = struct{}{}
	}

	serverPorts, err := q.ListServerPortsForNode(ctx, nodeID)
	if err != nil {
		return nil, err
	}
	for _, p := range serverPorts {
		used[p] = struct{}{}
	}

	allocatedPorts, err := q.ListAllocatedPortsForNode(ctx, nodeID)
	if err != nil {
		return nil, err
	}
	for _, p := range allocatedPorts {
		used[p] = struct{}{}
	}

	return used, nil
}

// FindAvailablePortForNode ports findAvailablePortInTx end-to-end.
func FindAvailablePortForNode(ctx context.Context, q *db.Queries, nodeID string, extraUsed ...int32) (int32, error) {
	resources, err := q.GetNodeResourcesByNodeID(ctx, nodeID)
	if err != nil {
		return 0, fmt.Errorf("node or resources not found: %w", err)
	}
	start := resources.PortRangeStart
	if start == 0 {
		start = 25565
	}
	end := resources.PortRangeEnd
	if end == 0 {
		end = 25665
	}

	used, err := CollectUsedPorts(ctx, q, nodeID)
	if err != nil {
		return 0, err
	}

	port, ok := FindAvailablePort(start, end, used, extraUsed...)
	if !ok {
		return 0, fmt.Errorf("no available ports in range %d-%d on node %s", start, end, nodeID)
	}
	return port, nil
}

// EnsurePrimaryPortAllocation ports ensurePrimaryPortAllocation: upsert the
// server's PRIMARY (label="") port allocation row.
func EnsurePrimaryPortAllocation(ctx context.Context, q *db.Queries, serverID, nodeID string, port int32) error {
	return q.UpsertPrimaryPortAllocation(ctx, db.UpsertPrimaryPortAllocationParams{
		ID:       store.NewID(),
		ServerID: serverID,
		NodeID:   nodeID,
		Port:     port,
	})
}

// ==================== visible ports (phase 3c: routes/ports.ts) ====================

// AllocateExtraPort ports allocateExtraPort.
func AllocateExtraPort(ctx context.Context, q *db.Queries, serverID string, label *string) (db.ServerPortAllocation, *common.ServiceError) {
	server, err := q.GetServerByID(ctx, serverID)
	if err != nil {
		return db.ServerPortAllocation{}, common.Err("Server not found", "NOT_FOUND")
	}

	normalizedLabel := "extra-" + strconv.FormatInt(time.Now().UnixMilli(), 10)
	if label != nil {
		if trimmed := strings.TrimSpace(*label); trimmed != "" {
			normalizedLabel = trimmed
		}
	}
	if len(normalizedLabel) > 64 {
		normalizedLabel = normalizedLabel[:64]
	}

	port, err := FindAvailablePortForNode(ctx, q, server.NodeID)
	if err != nil {
		return db.ServerPortAllocation{}, common.Err(err.Error(), "PORT_ALLOC_ERROR")
	}

	row, err := q.CreateExtraPortAllocation(ctx, db.CreateExtraPortAllocationParams{
		ID:       store.NewID(),
		ServerID: serverID,
		NodeID:   server.NodeID,
		Port:     port,
		Label:    normalizedLabel,
	})
	if err != nil {
		return db.ServerPortAllocation{}, common.Err("Failed to allocate extra port", "PORT_ALLOC_ERROR")
	}
	return row, nil
}

// ListVisiblePortAllocations ports listVisiblePortAllocations.
func ListVisiblePortAllocations(ctx context.Context, q *db.Queries, serverID string) ([]db.ServerPortAllocation, *common.ServiceError) {
	rows, err := q.ListVisiblePortAllocations(ctx, serverID)
	if err != nil {
		return nil, common.Err("Failed to list ports", "PORT_LIST_ERROR")
	}
	return rows, nil
}

// ReleaseExtraPort ports releaseExtraPort.
func ReleaseExtraPort(ctx context.Context, q *db.Queries, serverID, allocationID string) *common.ServiceError {
	row, err := q.GetExtraPortAllocation(ctx, db.GetExtraPortAllocationParams{ID: allocationID, ServerID: serverID})
	if err != nil {
		return common.Err("Extra port allocation not found", "NOT_FOUND")
	}
	if err := q.DeletePortAllocationByID(ctx, row.ID); err != nil {
		return common.Err("Failed to release port", "PORT_RELEASE_ERROR")
	}
	return nil
}
