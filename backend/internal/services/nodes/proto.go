package nodes

import (
	"encoding/json"

	types "github.com/Aelion-Solutions/aelion-cloud/backend/gen/go/aelion/cloud/v2/types"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
	"google.golang.org/protobuf/types/known/timestamppb"
)

func liveStatusProto(status *db.PersistedNodeStatus, isConnected bool) types.NodeLiveStatus {
	if status != nil {
		switch *status {
		case db.PersistedNodeStatusMAINTENANCE:
			return types.NodeLiveStatus_NODE_LIVE_STATUS_MAINTENANCE
		case db.PersistedNodeStatusERROR:
			return types.NodeLiveStatus_NODE_LIVE_STATUS_ERROR
		}
	}
	if isConnected {
		return types.NodeLiveStatus_NODE_LIVE_STATUS_ONLINE
	}
	return types.NodeLiveStatus_NODE_LIVE_STATUS_OFFLINE
}

// ToProto maps a node bundle + connection state to the panel Node proto
// (ports mapRestNodeToProto / publishNodeUpdated).
func ToProto(bundle *Bundle, isConnected bool, connection *Connection) *types.Node {
	if bundle == nil {
		return nil
	}
	node := bundle.Node
	var persisted *types.PersistedNodeStatus
	if node.Status != nil {
		switch *node.Status {
		case db.PersistedNodeStatusMAINTENANCE:
			v := types.PersistedNodeStatus_PERSISTED_NODE_STATUS_MAINTENANCE
			persisted = &v
		case db.PersistedNodeStatusERROR:
			v := types.PersistedNodeStatus_PERSISTED_NODE_STATUS_ERROR
			persisted = &v
		}
	}
	live := liveStatusProto(node.Status, isConnected)
	out := &types.Node{
		Id:         node.ID,
		Name:       node.Name,
		Hostname:   node.Hostname,
		Status:     persisted,
		LiveStatus: &live,
		CreatedAt:  timestamppb.New(node.CreatedAt),
		UpdatedAt:  timestamppb.New(node.UpdatedAt),
	}
	if node.Location != nil {
		out.Location = node.Location
	}
	if node.LastHeartbeat != nil {
		out.LastHeartbeat = timestamppb.New(*node.LastHeartbeat)
	}
	if len(node.Tags) > 0 {
		var tags []string
		_ = json.Unmarshal(node.Tags, &tags)
		out.Tags = tags
	}
	if bundle.Resources != nil {
		out.Resources = &types.NodeResources{
			Cpu:    bundle.Resources.TotalCpuCores,
			Memory: int32(bundle.Resources.TotalMemoryMb),
			Disk:   int32(bundle.Resources.TotalDiskMb),
		}
	}
	connected := isConnected
	out.IsConnected = &connected
	if connection != nil && connection.LastHardwareSnapshot != nil {
		out.Hardware = connection.LastHardwareSnapshot
	}
	return out
}
