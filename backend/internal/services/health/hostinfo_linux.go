//go:build linux

package health

import (
	"os"
	"strings"
)

func probeOSRelease() string {
	data, err := os.ReadFile("/etc/os-release")
	if err != nil {
		return ""
	}
	return parseOSReleasePrettyName(string(data))
}

func probeCPUModel() string {
	data, err := os.ReadFile("/proc/cpuinfo")
	if err != nil {
		return ""
	}
	return strings.TrimSpace(parseCPUInfoModelName(string(data)))
}

func probeSystemMemory() systemMemory {
	data, err := os.ReadFile("/proc/meminfo")
	if err != nil {
		return systemMemory{}
	}
	return parseMemInfo(string(data))
}
