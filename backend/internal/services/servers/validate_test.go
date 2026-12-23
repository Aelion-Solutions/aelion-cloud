// Ports backend/services/servers/validation.ts's rule set: memory/disk/
// cores capacity checks, overallocation warnings, port range/reserved/
// conflict checks, and the availablePorts scan.
package servers

import (
	"testing"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

func baseNodeResources() db.NodeResource {
	return db.NodeResource{
		ID:                        "res-1",
		NodeID:                    "node-1",
		TotalCpuCores:             8,
		TotalMemoryMb:             16384,
		TotalDiskMb:               102400,
		AllocatedCpuCores:         2,
		AllocatedMemoryMb:         4096,
		AllocatedDiskMb:           20480,
		ReservedCpuCores:          1,
		ReservedMemoryMb:          1024,
		ReservedDiskMb:            10240,
		AllowCpuOverallocation:    true,
		AllowMemoryOverallocation: false,
		PortRangeStart:            25565,
		PortRangeEnd:              25575,
		ReservedPorts:             []byte(`[]`),
	}
}

func int64p(v int64) *int64       { return &v }
func float64p(v float64) *float64 { return &v }
func int32p(v int32) *int32       { return &v }

func TestComputeResourceValidation_SufficientMemory(t *testing.T) {
	// effectiveMaxRam = 16384-1024 = 15360; available = 15360-4096 = 11264.
	result := computeResourceValidation(resourceValidationParams{
		resources: baseNodeResources(),
		memory:    2048,
	})
	if !result.Valid {
		t.Fatalf("expected valid, got errors: %v", result.Errors)
	}
	if result.AvailableResources.Memory != 11264 {
		t.Errorf("AvailableResources.Memory = %d, want 11264", result.AvailableResources.Memory)
	}
}

func TestComputeResourceValidation_InsufficientMemoryErrors(t *testing.T) {
	result := computeResourceValidation(resourceValidationParams{
		resources: baseNodeResources(),
		memory:    20000, // > available 11264, overallocation disallowed by default
	})
	if result.Valid {
		t.Fatal("expected invalid due to insufficient memory")
	}
	if len(result.Errors) == 0 {
		t.Fatal("expected at least one error message")
	}
}

func TestComputeResourceValidation_MemoryOverallocationWarnsInsteadOfErrors(t *testing.T) {
	resources := baseNodeResources()
	resources.AllowMemoryOverallocation = true
	result := computeResourceValidation(resourceValidationParams{
		resources: resources,
		memory:    20000,
	})
	if !result.Valid {
		t.Fatalf("expected valid when overallocation is allowed, got errors: %v", result.Errors)
	}
	if len(result.Warnings) == 0 {
		t.Fatal("expected a warning when memory exceeds capacity but overallocation is allowed")
	}
}

func TestComputeResourceValidation_DiskAlwaysErrorsWhenInsufficient(t *testing.T) {
	// effectiveMaxDisk = 102400-10240 = 92160; available = 92160-20480 = 71680.
	result := computeResourceValidation(resourceValidationParams{
		resources: baseNodeResources(),
		memory:    1024,
		disk:      int64p(80000),
	})
	if result.Valid {
		t.Fatal("expected invalid due to insufficient disk (disk has no overallocation escape hatch)")
	}
}

func TestComputeResourceValidation_CoresOverallocationDefaultAllowsWarning(t *testing.T) {
	// effectiveMaxCores = 8-1 = 7; available = 7-2 = 5. Default AllowCpuOverallocation=true.
	result := computeResourceValidation(resourceValidationParams{
		resources: baseNodeResources(),
		memory:    1024,
		cores:     float64p(10),
	})
	if !result.Valid {
		t.Fatalf("expected valid (cpu overallocation allowed by default), got errors: %v", result.Errors)
	}
	if len(result.Warnings) == 0 {
		t.Fatal("expected a CPU overallocation warning")
	}
}

func TestComputeResourceValidation_CoresErrorsWhenOverallocationDisallowed(t *testing.T) {
	resources := baseNodeResources()
	resources.AllowCpuOverallocation = false
	result := computeResourceValidation(resourceValidationParams{
		resources: resources,
		memory:    1024,
		cores:     float64p(10),
	})
	if result.Valid {
		t.Fatal("expected invalid when cpu overallocation is disallowed")
	}
}

func TestComputeResourceValidation_PortOutsideRange(t *testing.T) {
	result := computeResourceValidation(resourceValidationParams{
		resources: baseNodeResources(),
		memory:    1024,
		port:      int32p(30000),
	})
	if result.Valid {
		t.Fatal("expected invalid: port outside allowed range")
	}
}

func TestComputeResourceValidation_ReservedPortErrors(t *testing.T) {
	resources := baseNodeResources()
	resources.ReservedPorts = []byte(`[25566]`)
	result := computeResourceValidation(resourceValidationParams{
		resources: resources,
		memory:    1024,
		port:      int32p(25566),
	})
	if result.Valid {
		t.Fatal("expected invalid: port is reserved")
	}
}

func TestComputeResourceValidation_AvailablePortsExcludesUsedAndReserved(t *testing.T) {
	resources := baseNodeResources()
	resources.PortRangeStart = 25565
	resources.PortRangeEnd = 25569
	resources.ReservedPorts = []byte(`[25567]`)
	result := computeResourceValidation(resourceValidationParams{
		resources:       resources,
		memory:          1024,
		usedPortsOnNode: []int32{25565, 25568},
	})
	want := []int32{25566, 25569}
	if len(result.AvailableResources.Ports) != len(want) {
		t.Fatalf("AvailableResources.Ports = %v, want %v", result.AvailableResources.Ports, want)
	}
	for i, p := range want {
		if result.AvailableResources.Ports[i] != p {
			t.Errorf("AvailableResources.Ports[%d] = %d, want %d", i, result.AvailableResources.Ports[i], p)
		}
	}
}

func TestComputeResourceValidation_CurrentAllocationAddedBackForUpdates(t *testing.T) {
	// Simulates excludeServerId path: the server being updated already
	// consumes 2048 MB, which must be added back before comparing.
	result := computeResourceValidation(resourceValidationParams{
		resources:     baseNodeResources(),
		memory:        13000, // > 11264 raw available, but + 2048 current = 13312 available
		currentMemory: 2048,
	})
	if !result.Valid {
		t.Fatalf("expected valid once current allocation is credited back, got errors: %v", result.Errors)
	}
}

func TestComputeResourceValidation_HighUtilizationWarning(t *testing.T) {
	// available = 11264; 90% = 10137.6; requesting 10500 should warn even though valid.
	result := computeResourceValidation(resourceValidationParams{
		resources: baseNodeResources(),
		memory:    10500,
	})
	if !result.Valid {
		t.Fatalf("expected valid, got errors: %v", result.Errors)
	}
	found := false
	for _, w := range result.Warnings {
		if w == "Memory allocation will exceed 90% of available capacity" {
			found = true
		}
	}
	if !found {
		t.Errorf("expected 90%% utilization warning, got warnings: %v", result.Warnings)
	}
}
