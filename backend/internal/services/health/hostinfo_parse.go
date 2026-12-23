package health

import (
	"bufio"
	"strconv"
	"strings"
)

// parseOSReleasePrettyName extracts PRETTY_NAME from /etc/os-release contents.
func parseOSReleasePrettyName(content string) string {
	sc := bufio.NewScanner(strings.NewReader(content))
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if !strings.HasPrefix(line, "PRETTY_NAME=") {
			continue
		}
		val := strings.TrimPrefix(line, "PRETTY_NAME=")
		return strings.Trim(val, `"'`)
	}
	return ""
}

// parseCPUInfoModelName extracts the first "model name" from /proc/cpuinfo.
func parseCPUInfoModelName(content string) string {
	sc := bufio.NewScanner(strings.NewReader(content))
	for sc.Scan() {
		line := sc.Text()
		if !strings.HasPrefix(line, "model name") {
			// ARM boards often use "Hardware" or "Processor"
			if strings.HasPrefix(line, "Hardware") || strings.HasPrefix(line, "Processor") {
				parts := strings.SplitN(line, ":", 2)
				if len(parts) == 2 {
					if name := strings.TrimSpace(parts[1]); name != "" {
						return name
					}
				}
			}
			continue
		}
		parts := strings.SplitN(line, ":", 2)
		if len(parts) == 2 {
			if name := strings.TrimSpace(parts[1]); name != "" {
				return name
			}
		}
	}
	return ""
}

// systemMemory holds host RAM counters in bytes.
type systemMemory struct {
	Used       uint64
	Total      uint64
	Percentage float64
}

// parseMemInfo builds system memory from /proc/meminfo contents.
// Used ≈ MemTotal − MemAvailable (falls back to MemFree + Buffers + Cached).
func parseMemInfo(content string) systemMemory {
	vals := map[string]uint64{}
	sc := bufio.NewScanner(strings.NewReader(content))
	for sc.Scan() {
		line := sc.Text()
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		key := strings.TrimSuffix(fields[0], ":")
		n, err := strconv.ParseUint(fields[1], 10, 64)
		if err != nil {
			continue
		}
		// Values are in kB.
		vals[key] = n * 1024
	}

	total := vals["MemTotal"]
	if total == 0 {
		return systemMemory{}
	}

	available := vals["MemAvailable"]
	if available == 0 {
		available = vals["MemFree"] + vals["Buffers"] + vals["Cached"]
	}
	used := uint64(0)
	if total > available {
		used = total - available
	}
	return systemMemory{
		Used:       used,
		Total:      total,
		Percentage: memPercentage(used, total),
	}
}

func memPercentage(used, total uint64) float64 {
	if total == 0 {
		return 0
	}
	return float64(used) / float64(total) * 100
}
