package groups

import (
	"context"
	"fmt"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/servers"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/servers/livestatus"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
	types "github.com/Aelion-Solutions/aelion-cloud/gen/go/aelion/cloud/v2/types"
)

func shouldReclaimGroupMember(currentPlayers int, liveStopped bool) bool {
	return currentPlayers == 0 && liveStopped
}

func countReclaimableStaleMembers(rows []db.ListGroupServersForScalerRow, runtimeMap livestatus.RuntimeMap) int {
	count := 0
	for _, srv := range rows {
		if !runtimeMap.RuntimeFor(srv.NodeID).NodeConnected {
			continue
		}
		if shouldReclaimGroupMember(int(srv.CurrentPlayers),
			livestatus.IsServerLiveStopped(srv.ID, srv.NodeID, string(srv.Status), runtimeMap)) {
			count++
		}
	}
	return count
}

// membersOnOfflineNodes splits the RUNNING members whose node this panel can't
// reach but whose game servers normally keep running. Both count as capacity.
//
//   - awaitingNode: the node is inside its reconnect grace.
//   - onPeerPanel: the node sent a heartbeat to another panel recently, but that
//     panel doesn't answer, so the member can't be controlled.
func (s *Service) membersOnOfflineNodes(ctx context.Context, rows []db.ListGroupServersForScalerRow, runtimeMap livestatus.RuntimeMap) (awaitingNode, onPeerPanel []db.ListGroupServersForScalerRow, err error) {
	if s.nodes == nil {
		return nil, nil, nil
	}
	peerNodes := map[string]bool{}
	for _, srv := range rows {
		if srv.Status != db.ServerStatusRUNNING || srv.NodeID == "" || runtimeMap.RuntimeFor(srv.NodeID).NodeConnected {
			continue
		}
		if s.nodes.InReconnectGrace(srv.NodeID) {
			awaitingNode = append(awaitingNode, srv)
			continue
		}
		peer, checked := peerNodes[srv.NodeID]
		if !checked {
			if peer, err = s.nodes.IsOnPeerPanel(ctx, srv.NodeID); err != nil {
				return nil, nil, err
			}
			peerNodes[srv.NodeID] = peer
		}
		if peer {
			onPeerPanel = append(onPeerPanel, srv)
		}
	}
	return awaitingNode, onPeerPanel, nil
}

func filterGroupManagedMembers(rows []db.ListGroupServersForScalerRow) []db.ListGroupServersForScalerRow {
	out := make([]db.ListGroupServersForScalerRow, 0, len(rows))
	for _, srv := range rows {
		if srv.ManagementType == db.ServerManagementTypeGROUP {
			out = append(out, srv)
		}
	}
	return out
}

// ReclaimStaleGroupMembers deletes empty live-stopped GROUP-managed members.
func (s *Service) ReclaimStaleGroupMembers(ctx context.Context, groupID string) (cleaned, failed int) {
	return s.reclaimStaleGroupMembers(ctx, groupID, nil)
}

func (s *Service) reclaimStaleGroupMembers(ctx context.Context, groupID string, keep func(db.ListGroupServersForScalerRow) bool) (cleaned, failed int) {
	includeStandalone := false
	rows, err := s.q.ListGroupServersForScaler(ctx, db.ListGroupServersForScalerParams{
		GroupID:           &groupID,
		IncludeStandalone: &includeStandalone,
	})
	if err != nil {
		s.log.Warn("Failed to list group servers for reclaim",
			"source", "groups", "groupId", groupID, "error", err)
		return 0, 0
	}
	if err := s.nodes.RefreshPeers(ctx); err != nil {
		s.log.Warn("Skipping reclaim: another panel did not answer",
			"source", "groups", "groupId", groupID, "error", err)
		return 0, 0
	}
	runtimeMap := servers.BuildRuntimeMap(s.nodes)
	members := make([]db.ListGroupServersForScalerRow, 0, len(rows))
	for _, srv := range filterGroupManagedMembers(rows) {
		if keep == nil || !keep(srv) {
			members = append(members, srv)
		}
	}
	return s.reclaimStaleMembers(ctx, groupID, members, runtimeMap)
}

func (s *Service) reclaimStaleMembers(ctx context.Context, groupID string, members []db.ListGroupServersForScalerRow, runtimeMap livestatus.RuntimeMap) (cleaned, failed int) {
	for _, srv := range members {
		// Never treat an unreachable/not-yet-connected node as live-stopped;
		// offline node cleanup belongs exclusively to NodeLifecycle after grace.
		if !runtimeMap.RuntimeFor(srv.NodeID).NodeConnected {
			continue
		}
		if !shouldReclaimGroupMember(int(srv.CurrentPlayers),
			livestatus.IsServerLiveStopped(srv.ID, srv.NodeID, string(srv.Status), runtimeMap)) {
			continue
		}
		s.withNodePurgeLock(srv.NodeID, func() {
			if s.nodes != nil && !s.nodes.IsNodeConnected(srv.NodeID) {
				return
			}
			if err := s.servers.Delete(ctx, srv.ID, true); err != nil {
				s.log.Warn("Failed to reclaim stale group server",
					"source", "groups", "groupId", groupID, "serverId", srv.ID, "error", err)
				failed++
				return
			}
			cleaned++
		})
	}
	if cleaned > 0 || failed > 0 {
		s.log.Info("Reclaimed stale group servers",
			"source", "groups", "groupId", groupID, "cleaned", cleaned, "failed", failed)
	}
	return cleaned, failed
}

type capacityDegradationInput struct {
	ScalingEnabled bool
	MinInstances   int
	TotalMembers   int
	HealthyCount   int
	ReclaimFailed  int
	StaleRemaining int
}

type capacityDegradationDecision struct {
	Action         string
	Message        string
	SetErrorStatus bool
}

func decideCapacityDegradation(in capacityDegradationInput) capacityDegradationDecision {
	if in.ScalingEnabled && in.TotalMembers > 0 && in.HealthyCount == 0 {
		return capacityDegradationDecision{
			Action: "error",
			Message: fmt.Sprintf("Capacity degraded: all group members stopped (0 healthy, %d assigned)",
				in.TotalMembers),
			SetErrorStatus: true,
		}
	}

	if in.ReclaimFailed > 0 {
		msg := fmt.Sprintf("Capacity degraded: %d stopped group server(s) could not be reclaimed", in.ReclaimFailed)
		if in.HealthyCount < in.MinInstances || in.HealthyCount == 0 {
			return capacityDegradationDecision{
				Action:         "error",
				Message:        msg,
				SetErrorStatus: true,
			}
		}
		return capacityDegradationDecision{
			Action:  "warning",
			Message: msg,
		}
	}

	if in.StaleRemaining > 0 && in.HealthyCount >= in.MinInstances {
		return capacityDegradationDecision{
			Action: "warning",
			Message: fmt.Sprintf("Capacity degraded: %d stopped group server(s) pending cleanup",
				in.StaleRemaining),
		}
	}

	return capacityDegradationDecision{}
}

// hasStartedMember reports whether a server has finished its start and its process
// still exists.
func hasStartedMember(rows []db.ListGroupServersForScalerRow, m livestatus.RuntimeMap) bool {
	for _, srv := range rows {
		if srv.Status == db.ServerStatusRUNNING &&
			livestatus.ComputeWithRuntime(srv.ID, srv.NodeID, string(srv.Status), m.RuntimeFor(srv.NodeID)) == types.ServerStatus_SERVER_STATUS_RUNNING {
			return true
		}
	}
	return false
}
