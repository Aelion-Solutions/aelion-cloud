package nodes

import (
	"encoding/json"
	"math"
	"time"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/common"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
	types "github.com/Aelion-Solutions/aelion-cloud/gen/go/aelion/cloud/v2/types"
	"google.golang.org/protobuf/types/known/timestamppb"
)

func clampInt64ToInt32(v int64) int32 {
	if v <= 0 {
		return 0
	}
	if v > math.MaxInt32 {
		return math.MaxInt32
	}
	return int32(v)
}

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
	if connection != nil && !connection.LastHeartbeat.IsZero() {
		out.LastHeartbeat = timestamppb.New(connection.LastHeartbeat)
	} else if node.LastHeartbeat != nil {
		out.LastHeartbeat = timestamppb.New(*node.LastHeartbeat)
	}
	if len(node.Tags) > 0 {
		var tags []string
		_ = json.Unmarshal(node.Tags, &tags)
		out.Tags = tags
	}
	if bundle.Resources != nil {
		res := bundle.Resources
		out.Resources = &types.NodeResources{
			Cpu:    res.TotalCpuCores,
			Memory: int32(res.TotalMemoryMb),
			Disk:   clampInt64ToInt32(res.TotalDiskMb),
		}
		out.AllocatedResources = &types.NodeResources{
			Cpu:    math.Max(0, res.AllocatedCpuCores),
			Memory: clampInt64ToInt32(int64(res.AllocatedMemoryMb)),
			Disk:   clampInt64ToInt32(res.AllocatedDiskMb),
		}
		if res.MaxAllocatableMemoryMb != nil {
			v := *res.MaxAllocatableMemoryMb
			out.MaxAllocatableRam = &v
		}
		if res.MaxAllocatableDiskMb != nil {
			v := clampInt64ToInt32(*res.MaxAllocatableDiskMb)
			out.MaxAllocatableDisk = &v
		}
		if res.MaxAllocatableCpuCores != nil {
			v := *res.MaxAllocatableCpuCores
			out.MaxAllocatableCores = &v
		}
		out.ReservedRam = 1024
		if res.ReservedMemoryMb != 0 {
			out.ReservedRam = res.ReservedMemoryMb
		}
		out.ReservedDisk = 10240
		if res.ReservedDiskMb != 0 {
			out.ReservedDisk = clampInt64ToInt32(res.ReservedDiskMb)
		}
		out.ReservedCores = 1.0
		if res.ReservedCpuCores != 0 {
			out.ReservedCores = res.ReservedCpuCores
		}
		out.PortRangeStart = 25565
		if res.PortRangeStart != 0 {
			out.PortRangeStart = res.PortRangeStart
		}
		out.PortRangeEnd = 25665
		if res.PortRangeEnd != 0 {
			out.PortRangeEnd = res.PortRangeEnd
		}
		out.ReservedPorts = common.Int32sFromJSON(res.ReservedPorts)
	}
	if bundle.Security != nil {
		sec := bundle.Security
		isRegistered := sec.IsRegistered
		out.IsRegistered = &isRegistered
		if sec.LastAuthAt != nil {
			out.LastAuthAt = timestamppb.New(*sec.LastAuthAt)
		}
		authFailures := sec.AuthFailures
		out.AuthFailures = &authFailures
		isLocked := sec.LockedUntil != nil && sec.LockedUntil.After(time.Now())
		out.IsLocked = &isLocked
	}
	connected := isConnected
	out.IsConnected = &connected
	if connection != nil && connection.LastHardwareSnapshot != nil {
		out.Hardware = connection.LastHardwareSnapshot
		if detectedAt := connection.LastHardwareSnapshot.GetDetectedAt(); detectedAt != "" {
			if parsed, err := time.Parse(time.RFC3339Nano, detectedAt); err == nil {
				out.HardwareUpdatedAt = timestamppb.New(parsed)
			}
		}
	} else if bundle.Hardware != nil {
		out.Hardware = persistedHardwareToProto(bundle.Hardware, node.Hostname)
	}
	if out.HardwareUpdatedAt == nil && bundle.Hardware != nil {
		switch {
		case !bundle.Hardware.DetectedAt.IsZero():
			out.HardwareUpdatedAt = timestamppb.New(bundle.Hardware.DetectedAt)
		case !bundle.Hardware.UpdatedAt.IsZero():
			out.HardwareUpdatedAt = timestamppb.New(bundle.Hardware.UpdatedAt)
		}
	}
	return out
}

func persistedHardwareToProto(hw *db.NodeHardware, fallbackHostname string) *types.DetectedHardware {
	if !hasMeaningfulHardware(hw, nil) {
		return nil
	}
	model := unknownLabel
	if v := strPtrVal(hw.CpuModel); v != "" {
		model = v
	}
	arch := "unknown"
	if v := strPtrVal(hw.Architecture); v != "" {
		arch = v
	}
	var cores, threads, speed int32
	if hw.CpuCores != nil {
		cores = *hw.CpuCores
	}
	if hw.CpuThreads != nil {
		threads = *hw.CpuThreads
	}
	if hw.CpuFrequencyMhz != nil {
		speed = *hw.CpuFrequencyMhz
	}

	var memTotal, memAvail int32
	if hw.TotalMemoryMb != nil {
		memTotal = *hw.TotalMemoryMb
		memAvail = memTotal
	}
	if hw.AvailableMemoryMb != nil {
		memAvail = *hw.AvailableMemoryMb
	}

	var diskTotal, diskAvail int32
	if hw.TotalDiskMb != nil {
		diskTotal = clampInt64ToInt32(*hw.TotalDiskMb)
		diskAvail = diskTotal
	}
	if hw.AvailableDiskMb != nil {
		diskAvail = clampInt64ToInt32(*hw.AvailableDiskMb)
	}

	osLabel := buildOsLabel(strPtrVal(hw.Platform), strPtrVal(hw.PlatformVersion), strPtrVal(hw.Architecture))
	if osLabel == "" {
		osLabel = unknownLabel
	}
	host := firstNonEmptyStr(strPtrVal(hw.Hostname), fallbackHostname)

	detectedAt := ""
	switch {
	case !hw.DetectedAt.IsZero():
		detectedAt = common.ISO(hw.DetectedAt)
	case !hw.UpdatedAt.IsZero():
		detectedAt = common.ISO(hw.UpdatedAt)
	}

	return &types.DetectedHardware{
		Cpu: &types.CpuInfo{
			Model:        model,
			Cores:        cores,
			Threads:      threads,
			Speed:        speed,
			Architecture: arch,
		},
		Memory: &types.MemoryInfo{
			Total:     memTotal,
			Available: memAvail,
		},
		Storage: &types.StorageInfo{
			Total:     diskTotal,
			Available: diskAvail,
			Type:      hw.DiskType,
		},
		System: &types.SystemInfo{
			Os:       osLabel,
			Kernel:   strPtrVal(hw.PlatformVersion),
			Hostname: host,
		},
		DetectedAt: detectedAt,
	}
}
