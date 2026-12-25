package monitor

import (
	"math"
	"strconv"
	"strings"
)

func addUint64Saturated(a, b uint64) uint64 {
	if math.MaxUint64-a < b {
		return math.MaxUint64
	}
	return a + b
}

// parseLinuxMemInfoMb parses Linux /proc/meminfo and returns host total and
// available memory in MiB. Prefers MemAvailable; falls back to
// MemFree + Buffers + Cached + SReclaimable when MemAvailable is absent.
func parseLinuxMemInfoMb(content string) (total, available int32, ok bool) {
	var (
		memTotal, memAvailable              uint64
		memFree, buffers, cached, reclaim   uint64
		hasTotal, hasAvailable, hasFallback bool
	)

	for _, line := range strings.Split(content, "\n") {
		key, rest, found := strings.Cut(line, ":")
		if !found {
			continue
		}
		fields := strings.Fields(rest)
		if len(fields) == 0 {
			continue
		}
		if len(fields) >= 2 && !strings.EqualFold(fields[1], "kB") {
			continue
		}
		val, err := strconv.ParseUint(fields[0], 10, 64)
		if err != nil {
			continue
		}

		switch strings.TrimSpace(key) {
		case "MemTotal":
			memTotal = val
			hasTotal = true
		case "MemAvailable":
			memAvailable = val
			hasAvailable = true
		case "MemFree":
			memFree = val
			hasFallback = true
		case "Buffers":
			buffers = val
			hasFallback = true
		case "Cached":
			cached = val
			hasFallback = true
		case "SReclaimable":
			reclaim = val
			hasFallback = true
		}
	}

	if !hasTotal || memTotal == 0 {
		return 0, 0, false
	}

	var availKB uint64
	switch {
	case hasAvailable:
		availKB = memAvailable
	case hasFallback:
		availKB = addUint64Saturated(
			addUint64Saturated(memFree, buffers),
			addUint64Saturated(cached, reclaim),
		)
	default:
		return 0, 0, false
	}

	if availKB > memTotal {
		availKB = memTotal
	}

	totalMb := memTotal / 1024
	if totalMb == 0 {
		return 0, 0, false
	}
	availMb := availKB / 1024
	if totalMb > math.MaxInt32 {
		totalMb = math.MaxInt32
	}
	if availMb > totalMb {
		availMb = totalMb
	}
	return int32(totalMb), int32(availMb), true
}
