package daemonservice

import (
	"testing"

	types "github.com/Aelion-Solutions/aelion-cloud/gen/go/aelion/cloud/v2/types"
)

func TestBuildUpsertHardwareParamsIncludesArchitecture(t *testing.T) {
	t.Parallel()

	hw := &types.DetectedHardware{
		Cpu: &types.CpuInfo{
			Model:        "AMD EPYC 7763",
			Cores:        16,
			Threads:      32,
			Speed:        2450,
			Architecture: "amd64",
		},
		Memory:  &types.MemoryInfo{Total: 32768, Available: 12000},
		Storage: &types.StorageInfo{Total: 102400, Available: 51200},
		System:  &types.SystemInfo{Os: "linux amd64", Kernel: "6.8.0", Hostname: "staging-01"},
	}

	params := buildUpsertHardwareParams("node-1", "0.8.0-nightly.1-dev+4f48436", hw)
	if params.Architecture == nil || *params.Architecture != "amd64" {
		t.Fatalf("Architecture = %v, want amd64", params.Architecture)
	}
	if params.CpuModel == nil || *params.CpuModel != "AMD EPYC 7763" {
		t.Fatalf("CpuModel = %v", params.CpuModel)
	}
	if params.CpuFrequencyMhz == nil || *params.CpuFrequencyMhz != 2450 {
		t.Fatalf("CpuFrequencyMhz = %v", params.CpuFrequencyMhz)
	}
	if params.DaemonVersion == nil || *params.DaemonVersion != "0.8.0-nightly.1-dev+4f48436" {
		t.Fatalf("DaemonVersion = %v", params.DaemonVersion)
	}
}
