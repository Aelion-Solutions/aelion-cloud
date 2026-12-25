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

const unknownLabel = "Unknown"

func firstNonEmptyStr(candidates ...string) string {
	for _, c := range candidates {
		if v, ok := nonEmpty(c); ok {
			return v
		}
	}
	return ""
}

func mapHardwareCPU(persisted *db.NodeHardware, liveCpu *types.CpuInfo) RestNodeCPU {
	cpu := RestNodeCPU{Model: unknownLabel, Architecture: "unknown"}
	if liveCpu != nil {
		if v := firstNonEmptyStr(liveCpu.GetModel(), strPtrVal(persisted.CpuModel)); v != "" {
			cpu.Model = v
		}
		cpu.Cores = float64(liveCpu.GetCores())
		cpu.Threads = float64(liveCpu.GetThreads())
		cpu.Speed = float64(liveCpu.GetSpeed())
		if v := firstNonEmptyStr(liveCpu.GetArchitecture(), strPtrVal(persisted.Architecture)); v != "" {
			cpu.Architecture = v
		}
		return cpu
	}
	if v, ok := nonEmpty(strPtrVal(persisted.CpuModel)); ok {
		cpu.Model = v
	}
	cpu.Cores = floatFromInt32Ptr(persisted.CpuCores)
	cpu.Threads = floatFromInt32Ptr(persisted.CpuThreads)
	cpu.Speed = floatFromInt32Ptr(persisted.CpuFrequencyMhz)
	if v, ok := nonEmpty(strPtrVal(persisted.Architecture)); ok {
		cpu.Architecture = v
	}
	return cpu
}

func mapHardwareMemory(persisted *db.NodeHardware, liveMemory *types.MemoryInfo) RestNodeMemory {
	if liveMemory != nil {
		mem := RestNodeMemory{
			Total:     float64(liveMemory.GetTotal()),
			Available: float64(liveMemory.GetAvailable()),
		}
		if v, ok := nonEmpty(strPtrVal(liveMemory.Type)); ok {
			mem.Type = &v
		}
		if liveMemory.Speed != nil && *liveMemory.Speed != 0 {
			s := float64(*liveMemory.Speed)
			mem.Speed = &s
		}
		return mem
	}
	total := floatFromInt32Ptr(persisted.TotalMemoryMb)
	avail := total
	if persisted.AvailableMemoryMb != nil {
		avail = float64(*persisted.AvailableMemoryMb)
	}
	return RestNodeMemory{Total: total, Available: avail}
}

func mapHardwareStorage(persisted *db.NodeHardware, liveStorage *types.StorageInfo) RestNodeStorage {
	if liveStorage != nil {
		storage := RestNodeStorage{
			Total:     float64(liveStorage.GetTotal()),
			Available: float64(liveStorage.GetAvailable()),
			Path:      liveStorage.GetPath(),
		}
		if v := firstNonEmptyStr(strPtrVal(liveStorage.Type), strPtrVal(persisted.DiskType)); v != "" {
			storage.Type = &v
		}
		return storage
	}
	total := floatFromInt64Ptr(persisted.TotalDiskMb)
	avail := total
	if persisted.AvailableDiskMb != nil {
		avail = float64(*persisted.AvailableDiskMb)
	}
	storage := RestNodeStorage{Total: total, Available: avail}
	if v, ok := nonEmpty(strPtrVal(persisted.DiskType)); ok {
		storage.Type = &v
	}
	return storage
}

func mapHardwareSystem(persisted *db.NodeHardware, liveSystem *types.SystemInfo, fallbackHostname string) RestNodeSystem {
	osLabel := buildOsLabel(strPtrVal(persisted.Platform), strPtrVal(persisted.PlatformVersion), strPtrVal(persisted.Architecture))
	platformVersion := strPtrVal(persisted.PlatformVersion)
	persistedHost := strPtrVal(persisted.Hostname)

	system := RestNodeSystem{OS: unknownLabel, Hostname: fallbackHostname}
	liveOS, liveKernel, liveHost := "", "", ""
	if liveSystem != nil {
		liveOS = liveSystem.GetOs()
		liveKernel = liveSystem.GetKernel()
		liveHost = liveSystem.GetHostname()
		system.Uptime = float64(liveSystem.GetUptime())
	}
	if v := firstNonEmptyStr(liveOS, osLabel); v != "" {
		system.OS = v
	}
	if v := firstNonEmptyStr(liveKernel, platformVersion); v != "" {
		system.Kernel = v
	}
	if v := firstNonEmptyStr(liveHost, persistedHost); v != "" {
		system.Hostname = v
	}
	return system
}

func mapHardwareNetwork(liveNetwork *types.NetworkInfo) RestNodeNetwork {
	interfaces := []RestNodeNetIface{}
	if liveNetwork == nil {
		return RestNodeNetwork{Interfaces: interfaces}
	}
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
	return RestNodeNetwork{Interfaces: interfaces}
}

func mapHardwareJava(liveJava []*types.JavaInstallation) []RestNodeJavaInstall {
	java := []RestNodeJavaInstall{}
	for _, install := range liveJava {
		if install == nil {
			continue
		}
		version := install.GetVersion()
		if version == "" {
			version = unknownLabel
		}
		vendor := install.GetVendor()
		if vendor == "" {
			vendor = unknownLabel
		}
		path := install.GetPath()
		if path == "" && version == unknownLabel {
			continue
		}
		java = append(java, RestNodeJavaInstall{
			Version: version, Vendor: vendor, Path: path, IsDefault: install.GetIsDefault(),
		})
	}
	return java
}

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
	detectedAt := ""
	if live != nil {
		liveCpu = live.GetCpu()
		liveMemory = live.GetMemory()
		liveStorage = live.GetStorage()
		liveSystem = live.GetSystem()
		liveNetwork = live.GetNetwork()
		liveJava = live.GetJava()
		detectedAt = live.GetDetectedAt()
	}
	if detectedAt == "" {
		detectedAt = common.ISO(fallbackDetectedAt)
	}

	return &RestNodeHardware{
		CPU:        mapHardwareCPU(persisted, liveCpu),
		Memory:     mapHardwareMemory(persisted, liveMemory),
		Storage:    mapHardwareStorage(persisted, liveStorage),
		System:     mapHardwareSystem(persisted, liveSystem, fallbackHostname),
		Network:    mapHardwareNetwork(liveNetwork),
		Java:       mapHardwareJava(liveJava),
		DetectedAt: detectedAt,
	}
}

func applyNodeResourceFields(out *RestNode, res *db.NodeResource, mappedHardware *RestNodeHardware) {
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

	out.Resources = RestNodeResources{CPU: totalCpu, CPUCores: totalCpu, Memory: totalMemory, Disk: totalDisk}
	out.ReservedRam = 1024.0
	out.ReservedDisk = 10240.0
	out.ReservedCores = 1.0
	out.AllowCPUOverallocation = true
	out.AllowMemoryOverallocation = false
	out.PortRangeStart = 25565.0
	out.PortRangeEnd = 25665.0
	out.ReservedPorts = []any{}
	if res == nil {
		return
	}

	out.Resources.CPUWarningThreshold = float64Ptr(float64(res.CpuWarningThreshold))
	out.Resources.MemoryWarningThreshold = float64Ptr(float64(res.MemoryWarningThreshold))
	out.Resources.DiskWarningThreshold = float64Ptr(float64(res.DiskWarningThreshold))
	out.AllocatedResources = RestAllocatedResources{
		CPU:    math.Max(0, res.AllocatedCpuCores),
		Memory: math.Max(0, float64(res.AllocatedMemoryMb)),
		Disk:   math.Max(0, float64(res.AllocatedDiskMb)),
	}
	if res.MaxAllocatableMemoryMb != nil {
		out.MaxAllocatableRam = *res.MaxAllocatableMemoryMb
	}
	if res.MaxAllocatableDiskMb != nil {
		out.MaxAllocatableDisk = *res.MaxAllocatableDiskMb
	}
	if res.MaxAllocatableCpuCores != nil {
		out.MaxAllocatableCores = *res.MaxAllocatableCpuCores
	}
	if res.ReservedMemoryMb != 0 {
		out.ReservedRam = float64(res.ReservedMemoryMb)
	}
	if res.ReservedDiskMb != 0 {
		out.ReservedDisk = float64(res.ReservedDiskMb)
	}
	if res.ReservedCpuCores != 0 {
		out.ReservedCores = res.ReservedCpuCores
	}
	out.AllowCPUOverallocation = res.AllowCpuOverallocation
	out.AllowMemoryOverallocation = res.AllowMemoryOverallocation
	if res.PortRangeStart != 0 {
		out.PortRangeStart = float64(res.PortRangeStart)
	}
	if res.PortRangeEnd != 0 {
		out.PortRangeEnd = float64(res.PortRangeEnd)
	}
	out.ReservedPorts = jsonArray(res.ReservedPorts)
}

func applyNodeRuntimeAndSecurityFields(out *RestNode, node db.Node, sec *db.NodeSecurity, cfg *db.NodeConfig, isConnected bool, connection *Connection, now time.Time) {
	if sec != nil {
		out.IsRegistered = sec.IsRegistered
		out.LastAuthAt = isoOrNil(sec.LastAuthAt)
		out.AuthFailures = sec.AuthFailures
		out.IsLocked = sec.LockedUntil != nil && sec.LockedUntil.After(now)
		if sec.KeyFingerprint != nil {
			out.KeyFingerprint = *sec.KeyFingerprint
		}
		out.KeyRotationDue = isoOrNil(sec.KeyRotationDue)
	}

	if connection != nil {
		out.LastHeartbeat = common.ISO(connection.LastHeartbeat)
		out.HeartbeatCount = connection.HeartbeatCount
		out.MissedHeartbeats = connection.MissedHeartbeats
		out.SessionConnectedAt = common.ISO(connection.ConnectedAt)
		if isConnected {
			out.SessionUptimeSeconds = int64(math.Max(0, math.Floor(now.Sub(connection.ConnectedAt).Seconds())))
		}
		if hb := connection.LastHeartbeatData; hb != nil && (hb.SFTPEnabled || hb.SFTPListening || hb.SFTPPort > 0 || hb.SFTPFingerprint != "") {
			out.Sftp = &RestNodeSftp{
				Enabled:     hb.SFTPEnabled,
				Listening:   hb.SFTPListening,
				Port:        hb.SFTPPort,
				Fingerprint: hb.SFTPFingerprint,
			}
		}
	} else {
		out.LastHeartbeat = isoOrNil(node.LastHeartbeat)
	}

	out.RemoteConfig = map[string]any{}
	if cfg != nil {
		out.RemoteConfig = jsonObject(cfg.Config)
		out.RemoteConfigVersion = cfg.ConfigVersion
		out.RemoteConfigPushedAt = isoOrNil(cfg.PushedAt)
	}
}

// MapNodeToResponse ports mapNodeToResponse (REST shape, camelCase keys,
// ISO-8601 timestamps with milliseconds).
func MapNodeToResponse(bundle *Bundle, isConnected bool, connection *Connection) RestNode {
	node := bundle.Node
	var liveHW *types.DetectedHardware
	if connection != nil {
		liveHW = connection.LastHardwareSnapshot
	}
	mappedHardware := mapHardware(bundle.Hardware, liveHW, node.Hostname, node.UpdatedAt)

	out := RestNode{
		ID:          node.ID,
		Name:        node.Name,
		Hostname:    node.Hostname,
		Status:      persistedStatusToJSON(node.Status),
		LiveStatus:  liveStatus(node.Status, isConnected),
		IsDraining:  node.IsDraining,
		DrainReason: node.DrainReason,
		Location:    node.Location,
		Tags:        jsonArray(node.Tags),
		CreatedAt:   common.ISO(node.CreatedAt),
		UpdatedAt:   common.ISO(node.UpdatedAt),
		IsConnected: isConnected,
		Hardware:    mappedHardware,
	}
	if drainAt := isoOrNil(node.DrainStartedAt); drainAt != nil {
		if s, ok := drainAt.(string); ok {
			out.DrainStartedAt = &s
		}
	}
	if mappedHardware != nil {
		out.HardwareUpdatedAt = mappedHardware.DetectedAt
	}

	applyNodeResourceFields(&out, bundle.Resources, mappedHardware)
	applyNodeRuntimeAndSecurityFields(&out, node, bundle.Security, bundle.Config, isConnected, connection, time.Now())
	return out
}

func valueOrNil(p *string) any {
	if p == nil {
		return nil
	}
	return *p
}
