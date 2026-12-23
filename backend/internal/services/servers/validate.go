package servers

import (
	"context"
	"errors"
	"fmt"
	"math"

	"github.com/jackc/pgx/v5"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/common"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

// AvailableResources ports ResourceValidationResult.availableResources.
type AvailableResources struct {
	Memory int32   `json:"memory"`
	Disk   int64   `json:"disk"`
	Cores  float64 `json:"cores"`
	Ports  []int32 `json:"ports"`
}

// ValidationResult ports ResourceValidationResult.
type ValidationResult struct {
	Valid              bool                `json:"valid"`
	Errors             []string            `json:"errors"`
	Warnings           []string            `json:"warnings"`
	AvailableResources *AvailableResources `json:"availableResources,omitempty"`
}

// resourceValidationParams bundles the already-fetched inputs consumed by
// computeResourceValidation (split out from ValidateResourceAllocation so the
// arithmetic/error-code logic is unit-testable without a database).
type resourceValidationParams struct {
	resources       db.NodeResource
	memory          int32
	disk            *int64
	cores           *float64
	port            *int32
	currentMemory   int32
	currentDisk     int64
	currentCores    float64
	usedPortsOnNode []int32
}

// computeResourceValidation ports the arithmetic/error-code body of
// validateResourceAllocation (everything after the Prisma fetches).
func computeResourceValidation(p resourceValidationParams) ValidationResult {
	var errs, warnings []string
	resources := p.resources

	effectiveMaxRam := resources.TotalMemoryMb - resources.ReservedMemoryMb
	if resources.MaxAllocatableMemoryMb != nil {
		effectiveMaxRam = *resources.MaxAllocatableMemoryMb
	}
	effectiveMaxDisk := resources.TotalDiskMb - resources.ReservedDiskMb
	if resources.MaxAllocatableDiskMb != nil {
		effectiveMaxDisk = *resources.MaxAllocatableDiskMb
	}
	effectiveMaxCores := resources.TotalCpuCores - resources.ReservedCpuCores
	if resources.MaxAllocatableCpuCores != nil {
		effectiveMaxCores = *resources.MaxAllocatableCpuCores
	}

	availableMemory := effectiveMaxRam - resources.AllocatedMemoryMb + p.currentMemory
	availableDisk := effectiveMaxDisk - resources.AllocatedDiskMb + p.currentDisk
	availableCores := effectiveMaxCores - resources.AllocatedCpuCores + p.currentCores
	allowCPU := resources.AllowCpuOverallocation
	allowMemory := resources.AllowMemoryOverallocation

	if p.memory > availableMemory {
		if allowMemory {
			warnings = append(warnings, fmt.Sprintf("Memory allocation exceeds available capacity: requested %d MB, available %d MB (overallocation allowed)", p.memory, availableMemory))
		} else {
			errs = append(errs, fmt.Sprintf("Insufficient memory: requested %d MB, available %d MB", p.memory, availableMemory))
		}
	}

	if p.disk != nil && *p.disk > availableDisk {
		errs = append(errs, fmt.Sprintf("Insufficient disk space: requested %d MB, available %d MB", *p.disk, availableDisk))
	}

	if p.cores != nil && *p.cores > availableCores {
		if allowCPU {
			warnings = append(warnings, fmt.Sprintf("CPU allocation exceeds available capacity: requested %.1f, available %.1f (overallocation allowed)", *p.cores, availableCores))
		} else {
			errs = append(errs, fmt.Sprintf("Insufficient CPU cores: requested %.1f, available %.1f", *p.cores, availableCores))
		}
	}

	reserved := common.Int32sFromJSON(resources.ReservedPorts)
	if p.port != nil {
		if *p.port < resources.PortRangeStart || *p.port > resources.PortRangeEnd {
			errs = append(errs, fmt.Sprintf("Port %d is outside allowed range (%d-%d)", *p.port, resources.PortRangeStart, resources.PortRangeEnd))
		}
		for _, rp := range reserved {
			if rp == *p.port {
				errs = append(errs, fmt.Sprintf("Port %d is reserved on this node", *p.port))
				break
			}
		}
	}

	if float64(p.memory) > float64(availableMemory)*0.9 {
		warnings = append(warnings, "Memory allocation will exceed 90% of available capacity")
	}
	if p.disk != nil && *p.disk > 0 && float64(*p.disk) > float64(availableDisk)*0.9 {
		warnings = append(warnings, "Disk allocation will exceed 90% of available capacity")
	}

	usedSet := map[int32]struct{}{}
	for _, port := range p.usedPortsOnNode {
		usedSet[port] = struct{}{}
	}
	reservedSet := map[int32]struct{}{}
	for _, rp := range reserved {
		reservedSet[rp] = struct{}{}
	}
	availablePorts := []int32{}
	for port := resources.PortRangeStart; port <= resources.PortRangeEnd && len(availablePorts) < 10; port++ {
		if _, used := usedSet[port]; used {
			continue
		}
		if _, res := reservedSet[port]; res {
			continue
		}
		availablePorts = append(availablePorts, port)
	}

	if errs == nil {
		errs = []string{}
	}
	if warnings == nil {
		warnings = []string{}
	}

	return ValidationResult{
		Valid:    len(errs) == 0,
		Errors:   errs,
		Warnings: warnings,
		AvailableResources: &AvailableResources{
			Memory: int32(math.Max(0, float64(availableMemory))),
			Disk:   int64(math.Max(0, float64(availableDisk))),
			Cores:  math.Max(0, availableCores),
			Ports:  availablePorts,
		},
	}
}

// ValidateResourceAllocation ports validateResourceAllocation from
// backend/services/servers/validation.ts.
func ValidateResourceAllocation(
	ctx context.Context,
	q *db.Queries,
	nodeID string,
	memory int32,
	disk *int64,
	cores *float64,
	port *int32,
	excludeServerID string,
) (ValidationResult, error) {
	resources, err := q.GetNodeResourcesByNodeID(ctx, nodeID)
	if errors.Is(err, pgx.ErrNoRows) {
		return ValidationResult{Valid: false, Errors: []string{"Node not found"}, Warnings: []string{}}, nil
	}
	if err != nil {
		return ValidationResult{}, err
	}

	var currentMemory int32
	var currentDisk int64
	var currentCores float64
	if excludeServerID != "" {
		existing, err := q.GetServerByID(ctx, excludeServerID)
		if err == nil {
			currentMemory = existing.Memory
			if existing.Disk != nil {
				currentDisk = *existing.Disk
			}
			if existing.Cores != nil {
				currentCores = *existing.Cores
			}
		} else if !errors.Is(err, pgx.ErrNoRows) {
			return ValidationResult{}, err
		}
	}

	usedPorts, err := q.ListServerPortsExcluding(ctx, db.ListServerPortsExcludingParams{NodeID: nodeID, ExcludeServerID: excludeServerID})
	if err != nil {
		return ValidationResult{}, err
	}

	return computeResourceValidation(resourceValidationParams{
		resources:       resources,
		memory:          memory,
		disk:            disk,
		cores:           cores,
		port:            port,
		currentMemory:   currentMemory,
		currentDisk:     currentDisk,
		currentCores:    currentCores,
		usedPortsOnNode: usedPorts,
	}), nil
}
