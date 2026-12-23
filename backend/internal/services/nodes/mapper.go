package nodes

import (
	"encoding/json"
	"math"
	"time"

	types "github.com/Aelion-Solutions/aelion-cloud/backend/gen/go/aelion/cloud/v2/types"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/common"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

// Bundle carries a node row with its (optional) satellite rows, mirroring the
// Prisma include { resources, security, hardware, config }.
type Bundle struct {
	Node      db.Node
	Resources *db.NodeResource
	Security  *db.NodeSecurity
	Hardware  *db.NodeHardware
	Config    *db.NodeConfig
}

// persistedStatusToJSON ports persistedNodeStatusToJSON ('maintenance'/'error'/null).
func persistedStatusToJSON(status *db.PersistedNodeStatus) *string {
	if status == nil {
		return nil
	}
	switch *status {
	case db.PersistedNodeStatusMAINTENANCE:
		s := "maintenance"
		return &s
	case db.PersistedNodeStatusERROR:
		s := "error"
		return &s
	default:
		return nil
	}
}

// liveStatus ports getLiveStatus.
func liveStatus(status *db.PersistedNodeStatus, isConnected bool) string {
	if status != nil && (*status == db.PersistedNodeStatusMAINTENANCE || *status == db.PersistedNodeStatusERROR) {
		if s := persistedStatusToJSON(status); s != nil {
			return *s
		}
	}
	if isConnected {
		return "online"
	}
	return "offline"
}

func jsonArray(raw []byte) []any {
	var out []any
	if len(raw) == 0 {
		return []any{}
	}
	if err := json.Unmarshal(raw, &out); err != nil || out == nil {
		return []any{}
	}
	return out
}

func jsonObject(raw []byte) map[string]any {
	out := map[string]any{}
	if len(raw) == 0 {
		return out
	}
	_ = json.Unmarshal(raw, &out)
	if out == nil {
		out = map[string]any{}
	}
	return out
}

func isoOrNil(t *time.Time) any {
	if t == nil {
		return nil
	}
	return common.ISO(*t)
}

func nonEmpty(s string) (string, bool) { return s, s != "" }

func strPtrVal(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

func strPtr(s string) *string { return &s }

func buildOsLabel(platform, version, architecture string) string {
	label := ""
	for _, part := range []string{platform, version, architecture} {
		if part == "" {
			continue
		}
		if label != "" {
			label += " "
		}
		label += part
	}
	return label
}

// hasMeaningfulHardware ports the persisted-columns-or-live check.
func hasMeaningfulHardware(hw *db.NodeHardware, live *types.DetectedHardware) bool {
	if live != nil {
		return true
	}
	if hw == nil {
		return false
	}
	return hw.CpuModel != nil || hw.CpuCores != nil || hw.CpuThreads != nil || hw.CpuFrequencyMhz != nil ||
		hw.TotalMemoryMb != nil || hw.AvailableMemoryMb != nil || hw.TotalDiskMb != nil || hw.AvailableDiskMb != nil ||
		hw.DiskType != nil || hw.Platform != nil || hw.PlatformVersion != nil || hw.Architecture != nil ||
		hw.Hostname != nil || hw.DaemonVersion != nil
}

func floatFromInt32Ptr(p *int32) float64 {
	if p == nil {
		return 0
	}
	return float64(*p)
}

func floatFromInt64Ptr(p *int64) float64 {
	if p == nil {
		return 0
	}
	return float64(*p)
}

func float64Ptr(v float64) *float64 { return &v }

// mapHardware ports mapHardware (live snapshot values win; persisted fills gaps).
func mapHardware(hw *db.NodeHardware, live *types.DetectedHardware, fallbackHostname string, fallbackDetectedAt time.Time) *RestNodeHardware {
	if !hasMeaningfulHardware(hw, live) {
		return nil
	}

	persisted := hw
	if persisted == nil {
		persisted = &db.NodeHardware{}
	}

	var liveCpu *types.CpuInfo
	var liveMemory *types.MemoryInfo
	var liveStorage *types.StorageInfo
	var liveSystem *types.SystemInfo
	var liveNetwork *types.NetworkInfo
	var liveJava []*types.JavaInstallation
	liveDetectedAt := ""
	if live != nil {
		liveCpu = live.GetCpu()
		liveMemory = live.GetMemory()
		liveStorage = live.GetStorage()
		liveSystem = live.GetSystem()
		liveNetwork = live.GetNetwork()
		liveJava = live.GetJava()
		liveDetectedAt = live.GetDetectedAt()
	}

	cpu := RestNodeCPU{Model: "Unknown", Architecture: "unknown"}
	if liveCpu != nil {
		if v, ok := nonEmpty(liveCpu.GetModel()); ok {
			cpu.Model = v
		} else if v, ok := nonEmpty(strPtrVal(persisted.CpuModel)); ok {
			cpu.Model = v
		}
		cpu.Cores = float64(liveCpu.GetCores())
		cpu.Threads = float64(liveCpu.GetThreads())
		cpu.Speed = float64(liveCpu.GetSpeed())
		if v, ok := nonEmpty(liveCpu.GetArchitecture()); ok {
			cpu.Architecture = v
		} else if v, ok := nonEmpty(strPtrVal(persisted.Architecture)); ok {
			cpu.Architecture = v
		}
	} else {
		if v, ok := nonEmpty(strPtrVal(persisted.CpuModel)); ok {
			cpu.Model = v
		}
		cpu.Cores = floatFromInt32Ptr(persisted.CpuCores)
		cpu.Threads = floatFromInt32Ptr(persisted.CpuThreads)
		cpu.Speed = floatFromInt32Ptr(persisted.CpuFrequencyMhz)
		if v, ok := nonEmpty(strPtrVal(persisted.Architecture)); ok {
			cpu.Architecture = v
		}
	}

	memory := RestNodeMemory{}
	if liveMemory != nil {
		memory.Total = float64(liveMemory.GetTotal())
		memory.Available = float64(liveMemory.GetAvailable())
		if v, ok := nonEmpty(strPtrVal(liveMemory.Type)); ok {
			memory.Type = &v
		}
		if liveMemory.Speed != nil && *liveMemory.Speed != 0 {
			s := float64(*liveMemory.Speed)
			memory.Speed = &s
		}
	} else {
		memory.Total = floatFromInt32Ptr(persisted.TotalMemoryMb)
		if persisted.AvailableMemoryMb != nil {
			memory.Available = float64(*persisted.AvailableMemoryMb)
		} else {
			memory.Available = memory.Total
		}
	}

	storage := RestNodeStorage{}
	if liveStorage != nil {
		storage.Total = float64(liveStorage.GetTotal())
		storage.Available = float64(liveStorage.GetAvailable())
		storage.Path = liveStorage.GetPath()
		if v, ok := nonEmpty(strPtrVal(liveStorage.Type)); ok {
			storage.Type = &v
		} else if v, ok := nonEmpty(strPtrVal(persisted.DiskType)); ok {
			storage.Type = &v
		}
	} else {
		storage.Total = floatFromInt64Ptr(persisted.TotalDiskMb)
		if persisted.AvailableDiskMb != nil {
			storage.Available = float64(*persisted.AvailableDiskMb)
		} else {
			storage.Available = storage.Total
		}
		if v, ok := nonEmpty(strPtrVal(persisted.DiskType)); ok {
			storage.Type = &v
		}
	}

	platform := strPtrVal(persisted.Platform)
	platformVersion := strPtrVal(persisted.PlatformVersion)
	architecture := strPtrVal(persisted.Architecture)

	system := RestNodeSystem{OS: "Unknown", Hostname: fallbackHostname}
	if liveSystem != nil {
		if v, ok := nonEmpty(liveSystem.GetOs()); ok {
			system.OS = v
		} else if v, ok := nonEmpty(buildOsLabel(platform, platformVersion, architecture)); ok {
			system.OS = v
		}
		if v, ok := nonEmpty(liveSystem.GetKernel()); ok {
			system.Kernel = v
		} else if v, ok := nonEmpty(platformVersion); ok {
			system.Kernel = v
		}
		if v, ok := nonEmpty(liveSystem.GetHostname()); ok {
			system.Hostname = v
		} else if v, ok := nonEmpty(strPtrVal(persisted.Hostname)); ok {
			system.Hostname = v
		}
		system.Uptime = float64(liveSystem.GetUptime())
	} else {
		if v, ok := nonEmpty(buildOsLabel(platform, platformVersion, architecture)); ok {
			system.OS = v
		}
		if v, ok := nonEmpty(platformVersion); ok {
			system.Kernel = v
		}
		if v, ok := nonEmpty(strPtrVal(persisted.Hostname)); ok {
			system.Hostname = v
		}
	}

	interfaces := []RestNodeNetIface{}
	if liveNetwork != nil {
		for _, iface := range liveNetwork.GetInterfaces() {
			if iface == nil {
				continue
			}
			entry := RestNodeNetIface{Name: "unknown", IP: "0.0.0.0", IsInternal: iface.GetIsInternal()}
			if v, ok := nonEmpty(iface.GetName()); ok {
				entry.Name = v
			}
			if v, ok := nonEmpty(iface.GetIp()); ok {
				entry.IP = v
			}
			if v, ok := nonEmpty(strPtrVal(iface.Mac)); ok {
				entry.MAC = &v
			}
			interfaces = append(interfaces, entry)
		}
	}

	java := []RestNodeJavaInstall{}
	for _, install := range liveJava {
		if install == nil {
			continue
		}
		version := install.GetVersion()
		if version == "" {
			version = "Unknown"
		}
		vendor := install.GetVendor()
		if vendor == "" {
			vendor = "Unknown"
		}
		path := install.GetPath()
		if path == "" && version == "Unknown" {
			continue
		}
		java = append(java, RestNodeJavaInstall{
			Version: version, Vendor: vendor, Path: path, IsDefault: install.GetIsDefault(),
		})
	}

	detectedAt := liveDetectedAt
	if detectedAt == "" {
		detectedAt = common.ISO(fallbackDetectedAt)
	}

	return &RestNodeHardware{
		CPU: cpu, Memory: memory, Storage: storage, System: system,
		Network: RestNodeNetwork{Interfaces: interfaces},
		Java:    java, DetectedAt: detectedAt,
	}
}

// MapNodeToResponse ports mapNodeToResponse (REST shape, camelCase keys,
// ISO-8601 timestamps with milliseconds).
func MapNodeToResponse(bundle *Bundle, isConnected bool, connection *Connection) RestNode {
	node := bundle.Node
	res := bundle.Resources
	sec := bundle.Security
	cfg := bundle.Config

	var liveHW *types.DetectedHardware
	if connection != nil {
		liveHW = connection.LastHardwareSnapshot
	}
	mappedHardware := mapHardware(bundle.Hardware, liveHW, node.Hostname, node.UpdatedAt)

	var totalCpu, totalMemory, totalDisk float64
	if res != nil {
		totalCpu = res.TotalCpuCores
		totalMemory = float64(res.TotalMemoryMb)
		totalDisk = float64(res.TotalDiskMb)
	}
	if mappedHardware != nil {
		if totalCpu == 0 {
			totalCpu = mappedHardware.CPU.Cores
		}
		if totalMemory == 0 {
			totalMemory = mappedHardware.Memory.Total
		}
		if totalDisk == 0 {
			totalDisk = mappedHardware.Storage.Total
		}
	}

	resources := RestNodeResources{
		CPU: totalCpu, CPUCores: totalCpu, Memory: totalMemory, Disk: totalDisk,
	}
	allocated := RestAllocatedResources{}
	var maxAllocatableRam, maxAllocatableDisk, maxAllocatableCores any
	reservedRam := 1024.0
	reservedDisk := 10240.0
	reservedCores := 1.0
	allowCpuOver := true
	allowMemoryOver := false
	portRangeStart := 25565.0
	portRangeEnd := 25665.0
	reservedPorts := []any{}
	if res != nil {
		resources.CPUWarningThreshold = float64Ptr(float64(res.CpuWarningThreshold))
		resources.MemoryWarningThreshold = float64Ptr(float64(res.MemoryWarningThreshold))
		resources.DiskWarningThreshold = float64Ptr(float64(res.DiskWarningThreshold))
		allocated.CPU = math.Max(0, res.AllocatedCpuCores)
		allocated.Memory = math.Max(0, float64(res.AllocatedMemoryMb))
		allocated.Disk = math.Max(0, float64(res.AllocatedDiskMb))
		if res.MaxAllocatableMemoryMb != nil {
			maxAllocatableRam = *res.MaxAllocatableMemoryMb
		}
		if res.MaxAllocatableDiskMb != nil {
			maxAllocatableDisk = *res.MaxAllocatableDiskMb
		}
		if res.MaxAllocatableCpuCores != nil {
			maxAllocatableCores = *res.MaxAllocatableCpuCores
		}
		if res.ReservedMemoryMb != 0 {
			reservedRam = float64(res.ReservedMemoryMb)
		}
		if res.ReservedDiskMb != 0 {
			reservedDisk = float64(res.ReservedDiskMb)
		}
		if res.ReservedCpuCores != 0 {
			reservedCores = res.ReservedCpuCores
		}
		allowCpuOver = res.AllowCpuOverallocation
		allowMemoryOver = res.AllowMemoryOverallocation
		if res.PortRangeStart != 0 {
			portRangeStart = float64(res.PortRangeStart)
		}
		if res.PortRangeEnd != 0 {
			portRangeEnd = float64(res.PortRangeEnd)
		}
		reservedPorts = jsonArray(res.ReservedPorts)
	}

	now := time.Now()
	isRegistered := false
	var lastAuthAt, keyRotationDue any
	authFailures := int32(0)
	isLocked := false
	var keyFingerprint any
	if sec != nil {
		isRegistered = sec.IsRegistered
		lastAuthAt = isoOrNil(sec.LastAuthAt)
		authFailures = sec.AuthFailures
		isLocked = sec.LockedUntil != nil && sec.LockedUntil.After(now)
		if sec.KeyFingerprint != nil {
			keyFingerprint = *sec.KeyFingerprint
		}
		keyRotationDue = isoOrNil(sec.KeyRotationDue)
	}

	var lastHeartbeat any
	heartbeatCount := 0
	missedHeartbeats := 0
	var sessionConnectedAt any
	var sessionUptimeSeconds any
	if connection != nil {
		lastHeartbeat = common.ISO(connection.LastHeartbeat)
		heartbeatCount = connection.HeartbeatCount
		missedHeartbeats = connection.MissedHeartbeats
		sessionConnectedAt = common.ISO(connection.ConnectedAt)
		if isConnected {
			sessionUptimeSeconds = int64(math.Max(0, math.Floor(now.Sub(connection.ConnectedAt).Seconds())))
		}
	} else {
		lastHeartbeat = isoOrNil(node.LastHeartbeat)
	}

	remoteConfig := map[string]any{}
	remoteConfigVersion := int32(0)
	var remoteConfigPushedAt any
	if cfg != nil {
		remoteConfig = jsonObject(cfg.Config)
		remoteConfigVersion = cfg.ConfigVersion
		remoteConfigPushedAt = isoOrNil(cfg.PushedAt)
	}

	out := RestNode{
		ID: node.ID, Name: node.Name, Hostname: node.Hostname,
		Status:                    persistedStatusToJSON(node.Status),
		LiveStatus:                liveStatus(node.Status, isConnected),
		IsDraining:                node.IsDraining,
		DrainStartedAt:            nil,
		DrainReason:               nil,
		Location:                  nil,
		Tags:                      jsonArray(node.Tags),
		LastHeartbeat:             lastHeartbeat,
		HeartbeatCount:            heartbeatCount,
		MissedHeartbeats:          missedHeartbeats,
		CreatedAt:                 common.ISO(node.CreatedAt),
		UpdatedAt:                 common.ISO(node.UpdatedAt),
		Resources:                 resources,
		AllocatedResources:        allocated,
		MaxAllocatableRam:         maxAllocatableRam,
		MaxAllocatableDisk:        maxAllocatableDisk,
		MaxAllocatableCores:       maxAllocatableCores,
		ReservedRam:               reservedRam,
		ReservedDisk:              reservedDisk,
		ReservedCores:             reservedCores,
		AllowCPUOverallocation:    allowCpuOver,
		AllowMemoryOverallocation: allowMemoryOver,
		PortRangeStart:            portRangeStart,
		PortRangeEnd:              portRangeEnd,
		ReservedPorts:             reservedPorts,
		IsRegistered:              isRegistered,
		LastAuthAt:                lastAuthAt,
		AuthFailures:              authFailures,
		IsLocked:                  isLocked,
		KeyFingerprint:            keyFingerprint,
		KeyRotationDue:            keyRotationDue,
		IsConnected:               isConnected,
		SessionConnectedAt:        sessionConnectedAt,
		SessionUptimeSeconds:      sessionUptimeSeconds,
		RemoteConfig:              remoteConfig,
		RemoteConfigVersion:       remoteConfigVersion,
		RemoteConfigPushedAt:      remoteConfigPushedAt,
		Hardware:                  mappedHardware,
	}
	if drainAt := isoOrNil(node.DrainStartedAt); drainAt != nil {
		if s, ok := drainAt.(string); ok {
			out.DrainStartedAt = &s
		}
	}
	if node.DrainReason != nil {
		out.DrainReason = node.DrainReason
	}
	if node.Location != nil {
		out.Location = node.Location
	}
	if mappedHardware != nil {
		out.HardwareUpdatedAt = mappedHardware.DetectedAt
	}
	if connection != nil && connection.LastHeartbeatData != nil {
		hb := connection.LastHeartbeatData
		if hb.SFTPEnabled || hb.SFTPListening || hb.SFTPPort > 0 || hb.SFTPFingerprint != "" {
			out.Sftp = &RestNodeSftp{
				Enabled:     hb.SFTPEnabled,
				Listening:   hb.SFTPListening,
				Port:        hb.SFTPPort,
				Fingerprint: hb.SFTPFingerprint,
			}
		}
	}
	return out
}

func valueOrNil(p *string) any {
	if p == nil {
		return nil
	}
	return *p
}
