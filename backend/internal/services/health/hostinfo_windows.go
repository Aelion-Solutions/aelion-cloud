//go:build windows

package health

import (
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

func probeOSRelease() string {
	key, err := registry.OpenKey(
		registry.LOCAL_MACHINE,
		`SOFTWARE\Microsoft\Windows NT\CurrentVersion`,
		registry.QUERY_VALUE,
	)
	if err != nil {
		return ""
	}
	defer func() { _ = key.Close() }()

	product, _, err := key.GetStringValue("ProductName")
	if err != nil {
		product = "Windows"
	}
	display, _, err := key.GetStringValue("DisplayVersion")
	if err != nil || display == "" {
		build, _, buildErr := key.GetStringValue("CurrentBuild")
		if buildErr == nil && build != "" {
			return strings.TrimSpace(product + " (build " + build + ")")
		}
		return strings.TrimSpace(product)
	}
	return strings.TrimSpace(product + " " + display)
}

func probeCPUModel() string {
	key, err := registry.OpenKey(
		registry.LOCAL_MACHINE,
		`HARDWARE\DESCRIPTION\System\CentralProcessor\0`,
		registry.QUERY_VALUE,
	)
	if err != nil {
		return ""
	}
	defer func() { _ = key.Close() }()
	name, _, err := key.GetStringValue("ProcessorNameString")
	if err != nil {
		return ""
	}
	return strings.TrimSpace(name)
}

type memoryStatusEx struct {
	Length               uint32
	MemoryLoad           uint32
	TotalPhys            uint64
	AvailPhys            uint64
	TotalPageFile        uint64
	AvailPageFile        uint64
	TotalVirtual         uint64
	AvailVirtual         uint64
	AvailExtendedVirtual uint64
}

var modKernel32 = windows.NewLazySystemDLL("kernel32.dll")
var procGlobalMemoryStatusEx = modKernel32.NewProc("GlobalMemoryStatusEx")

func probeSystemMemory() systemMemory {
	var stat memoryStatusEx
	stat.Length = uint32(unsafe.Sizeof(stat))
	ret, _, _ := procGlobalMemoryStatusEx.Call(uintptr(unsafe.Pointer(&stat)))
	if ret == 0 || stat.TotalPhys == 0 {
		return systemMemory{}
	}
	used := stat.TotalPhys - stat.AvailPhys
	return systemMemory{
		Used:       used,
		Total:      stat.TotalPhys,
		Percentage: memPercentage(used, stat.TotalPhys),
	}
}
