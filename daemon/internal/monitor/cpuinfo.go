package monitor

import (
	"bufio"
	"math"
	"strconv"
	"strings"
)

// parseLinuxCPUInfo extracts the CPU model name and frequency (in MHz) from
// Linux /proc/cpuinfo content. Prefers "model name" (x86/amd64) and falls back
// to "Hardware" or "Processor" (ARM).
func parseLinuxCPUInfo(content string) (model string, mhz int32) {
	var fallbackModel string
	var maxMHz float64

	sc := bufio.NewScanner(strings.NewReader(content))
	for sc.Scan() {
		line := sc.Text()
		key, val, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		k := strings.TrimSpace(key)
		v := strings.TrimSpace(val)
		if v == "" {
			continue
		}
		switch {
		case strings.EqualFold(k, "model name"):
			if model == "" {
				model = v
			}
		case strings.EqualFold(k, "hardware") || strings.EqualFold(k, "processor"):
			// Skip numeric processor index lines like "processor : 0".
			if _, err := strconv.Atoi(v); err != nil && fallbackModel == "" {
				fallbackModel = v
			}
		case strings.EqualFold(k, "cpu mhz"):
			if f, err := strconv.ParseFloat(v, 64); err == nil && f > maxMHz && !math.IsNaN(f) && !math.IsInf(f, 0) {
				maxMHz = f
			}
		case strings.EqualFold(k, "clock"):
			trimmed := strings.TrimSuffix(strings.TrimSuffix(v, "MHz"), "mhz")
			if f, err := strconv.ParseFloat(strings.TrimSpace(trimmed), 64); err == nil && f > maxMHz && !math.IsNaN(f) && !math.IsInf(f, 0) {
				maxMHz = f
			}
		}
	}

	if model == "" {
		model = fallbackModel
	}
	if maxMHz > 0 {
		rounded := math.Round(maxMHz)
		if rounded > math.MaxInt32 {
			mhz = math.MaxInt32
		} else {
			mhz = int32(rounded)
		}
	}
	return model, mhz
}

// parseLinuxCPUFreqMaxKHz parses sysfs cpuinfo_max_freq (kHz) into MHz.
func parseLinuxCPUFreqMaxKHz(content string) int32 {
	khz, err := strconv.ParseUint(strings.TrimSpace(content), 10, 64)
	if err != nil || khz < 1000 {
		return 0
	}
	mhz := khz / 1000
	if mhz > math.MaxInt32 {
		return math.MaxInt32
	}
	return int32(mhz)
}

// parseLinuxProcStatCPU parses the aggregate "cpu " line from /proc/stat and
// returns (idle + iowait, total) CPU jiffies.
func parseLinuxProcStatCPU(content string) (idle, total uint64, ok bool) {
	sc := bufio.NewScanner(strings.NewReader(content))
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if !strings.HasPrefix(line, "cpu ") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 5 {
			return 0, 0, false
		}
		var vals []uint64
		for _, f := range fields[1:] {
			v, err := strconv.ParseUint(f, 10, 64)
			if err != nil {
				return 0, 0, false
			}
			vals = append(vals, v)
			total += v
		}
		idle = vals[3]
		if len(vals) >= 5 {
			idle += vals[4] // iowait
		}
		return idle, total, total > 0
	}
	return 0, 0, false
}

// computeHostCPUPercent computes host CPU utilization percentage [0, 100]
// rounded to 2 decimal places from two monotonic (idle, total) CPU counter samples.
func computeHostCPUPercent(prevIdle, prevTotal, currIdle, currTotal uint64) float64 {
	if currTotal <= prevTotal {
		return 0
	}
	deltaTotal := currTotal - prevTotal
	var deltaIdle uint64
	if currIdle > prevIdle {
		deltaIdle = currIdle - prevIdle
	}
	if deltaIdle >= deltaTotal {
		return 0
	}
	pct := float64(deltaTotal-deltaIdle) / float64(deltaTotal) * 100.0
	if pct > 100 {
		pct = 100
	}
	return math.Round(pct*100) / 100
}
