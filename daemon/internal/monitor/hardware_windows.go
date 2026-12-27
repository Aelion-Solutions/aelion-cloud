//go:build windows

package monitor

import (
	"fmt"
	"runtime"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	modKernel32              = syscall.NewLazyDLL("kernel32.dll")
	procGlobalMemoryStatusEx = modKernel32.NewProc("GlobalMemoryStatusEx")
	procGetDiskFreeSpaceExW  = modKernel32.NewProc("GetDiskFreeSpaceExW")
	procGetTickCount64       = modKernel32.NewProc("GetTickCount64")
	procGetSystemTimes       = modKernel32.NewProc("GetSystemTimes")
)

type memoryStatusEx struct {
	length               uint32
	memoryLoad           uint32
	totalPhys            uint64
	availPhys            uint64
	totalPageFile        uint64
	availPageFile        uint64
	totalVirtual         uint64
	availVirtual         uint64
	availExtendedVirtual uint64
}

func hostMemoryMb() (total, available int32) {
	var status memoryStatusEx
	status.length = uint32(unsafe.Sizeof(status))
	ret, _, _ := procGlobalMemoryStatusEx.Call(uintptr(unsafe.Pointer(&status)))
	if ret == 0 {
		return 0, 0
	}
	return int32(status.totalPhys / (1024 * 1024)), int32(status.availPhys / (1024 * 1024))
}

func hostDiskMb(path string) (total, available int32) {
	pathPtr, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return 0, 0
	}

	var freeBytesAvailable, totalBytes, totalFreeBytes uint64
	ret, _, _ := procGetDiskFreeSpaceExW.Call(
		uintptr(unsafe.Pointer(pathPtr)),
		uintptr(unsafe.Pointer(&freeBytesAvailable)),
		uintptr(unsafe.Pointer(&totalBytes)),
		uintptr(unsafe.Pointer(&totalFreeBytes)),
	)
	if ret == 0 {
		return 0, 0
	}
	return int32(totalBytes / (1024 * 1024)), int32(freeBytesAvailable / (1024 * 1024))
}

func cpuModel() string {
	return runtime.GOARCH + " host"
}

func cpuSpeedMhz() int32 {
	return 0
}

func sampleHostCPUTimes() (idle, total uint64, ok bool) {
	var idleFT, kernelFT, userFT windows.Filetime
	ret, _, _ := procGetSystemTimes.Call(
		uintptr(unsafe.Pointer(&idleFT)),
		uintptr(unsafe.Pointer(&kernelFT)),
		uintptr(unsafe.Pointer(&userFT)),
	)
	if ret == 0 {
		return 0, 0, false
	}
	idleTicks := uint64(idleFT.HighDateTime)<<32 | uint64(idleFT.LowDateTime)
	kernelTicks := uint64(kernelFT.HighDateTime)<<32 | uint64(kernelFT.LowDateTime)
	userTicks := uint64(userFT.HighDateTime)<<32 | uint64(userFT.LowDateTime)
	// Windows kernel time includes idle time.
	totalTicks := kernelTicks + userTicks
	return idleTicks, totalTicks, totalTicks > 0
}

func systemOSLabel() string {
	return runtime.GOOS + " " + runtime.GOARCH
}

func systemKernelVersion() string {
	info := windows.RtlGetVersion()
	return fmt.Sprintf("%d.%d.%d", info.MajorVersion, info.MinorVersion, info.BuildNumber)
}

func hostUptimeSec() int32 {
	ret, _, _ := procGetTickCount64.Call()
	return int32(ret / 1000)
}
