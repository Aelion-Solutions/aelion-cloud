//go:build !windows

package monitor

import (
	"fmt"
	"os"
	"runtime"
	"syscall"

	"golang.org/x/sys/unix"
)

func hostMemoryMb() (total, available int32) {
	if runtime.GOOS == "linux" {
		if data, err := os.ReadFile("/proc/meminfo"); err == nil {
			if total, available, ok := parseLinuxMemInfoMb(string(data)); ok {
				return total, available
			}
		}
	}
	var info syscall.Sysinfo_t
	if err := syscall.Sysinfo(&info); err != nil {
		return 0, 0
	}
	unit := uint64(info.Unit)
	total = int32(info.Totalram * unit / (1024 * 1024))
	available = int32((info.Freeram + info.Bufferram) * unit / (1024 * 1024))
	if available > total {
		available = total
	}
	return total, available
}

func hostDiskMb(path string) (total, available int32) {
	var stat syscall.Statfs_t
	if err := syscall.Statfs(path, &stat); err != nil {
		return 0, 0
	}
	blockSize := uint64(stat.Bsize)
	totalBytes := stat.Blocks * blockSize
	availableBytes := stat.Bavail * blockSize
	return int32(totalBytes / (1024 * 1024)), int32(availableBytes / (1024 * 1024))
}

func cpuModel() string {
	if runtime.GOOS == "linux" {
		if data, err := os.ReadFile("/proc/cpuinfo"); err == nil {
			if model, _ := parseLinuxCPUInfo(string(data)); model != "" {
				return model
			}
		}
	}
	return runtime.GOARCH + " host"
}

func cpuSpeedMhz() int32 {
	if runtime.GOOS == "linux" {
		if data, err := os.ReadFile("/proc/cpuinfo"); err == nil {
			if _, mhz := parseLinuxCPUInfo(string(data)); mhz > 0 {
				return mhz
			}
		}
		if data, err := os.ReadFile("/sys/devices/system/cpu/cpu0/cpufreq/cpuinfo_max_freq"); err == nil {
			if mhz := parseLinuxCPUFreqMaxKHz(string(data)); mhz > 0 {
				return mhz
			}
		}
	}
	return 0
}

func sampleHostCPUTimes() (idle, total uint64, ok bool) {
	if runtime.GOOS != "linux" {
		return 0, 0, false
	}
	data, err := os.ReadFile("/proc/stat")
	if err != nil {
		return 0, 0, false
	}
	return parseLinuxProcStatCPU(string(data))
}

func systemOSLabel() string {
	return runtime.GOOS + " " + runtime.GOARCH
}

func systemKernelVersion() string {
	var uts unix.Utsname
	if err := unix.Uname(&uts); err != nil {
		return ""
	}
	return unix.ByteSliceToString(uts.Release[:])
}

func hostUptimeSec() int32 {
	data, err := os.ReadFile("/proc/uptime")
	if err != nil {
		return 0
	}
	var uptime float64
	if _, err := fmt.Sscanf(string(data), "%f", &uptime); err != nil {
		return 0
	}
	return int32(uptime)
}
