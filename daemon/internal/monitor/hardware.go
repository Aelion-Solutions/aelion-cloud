package monitor

import (
	"os"
	"runtime"
	"time"

	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/config"
	cloudv2 "github.com/Aelion-Solutions/aelion-cloud/gen/go/aelion/cloud/v2/types"
)

// CollectDetectedHardware gathers host CPU, memory, storage, and system metadata for RPC telemetry.
func CollectDetectedHardware() *cloudv2.DetectedHardware {
	cpuCount := runtime.NumCPU()
	if cpuCount < 1 {
		cpuCount = 1
	}

	memTotal, memAvailable := hostMemoryMb()
	diskTotal, diskAvailable := hostDiskMb(config.C.Paths.Servers)
	hostname, _ := os.Hostname()
	if hostname == "" {
		hostname = "unknown"
	}

	return &cloudv2.DetectedHardware{
		Cpu: &cloudv2.CpuInfo{
			Model:        cpuModel(),
			Cores:        int32(cpuCount),
			Threads:      int32(cpuCount),
			Speed:        cpuSpeedMhz(),
			Architecture: runtime.GOARCH,
		},
		Memory: &cloudv2.MemoryInfo{
			Total:     memTotal,
			Available: memAvailable,
		},
		Storage: &cloudv2.StorageInfo{
			Total:     diskTotal,
			Available: diskAvailable,
			Path:      config.C.Paths.Servers,
		},
		System: &cloudv2.SystemInfo{
			Os:       systemOSLabel(),
			Kernel:   systemKernelVersion(),
			Hostname: hostname,
			Uptime:   hostUptimeSec(),
		},
		DetectedAt: time.Now().UTC().Format(time.RFC3339Nano),
	}
}
