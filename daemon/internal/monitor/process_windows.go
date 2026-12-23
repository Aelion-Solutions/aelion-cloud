//go:build windows

package monitor

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	modPsapi                 = windows.NewLazySystemDLL("psapi.dll")
	procGetProcessMemoryInfo = modPsapi.NewProc("GetProcessMemoryInfo")
)

type processMemoryCounters struct {
	cb                         uint32
	pageFaultCount             uint32
	peakWorkingSetSize         uintptr
	workingSetSize             uintptr
	quotaPeakPagedPoolUsage    uintptr
	quotaPagedPoolUsage        uintptr
	quotaPeakNonPagedPoolUsage uintptr
	quotaNonPagedPoolUsage     uintptr
	pagefileUsage              uintptr
	peakPagefileUsage          uintptr
}

func filetimeToMicro(ft windows.Filetime) int64 {
	// FILETIME is 100-ns intervals since 1601.
	ticks := int64(ft.HighDateTime)<<32 | int64(ft.LowDateTime)
	return ticks / 10
}

// sampleProcess returns user/sys CPU time in microseconds and working set in MiB.
func sampleProcess(pid int) (userMicro, sysMicro int64, rssMB uint64, ok bool) {
	if pid <= 0 {
		return 0, 0, 0, false
	}
	handle, err := windows.OpenProcess(
		windows.PROCESS_QUERY_LIMITED_INFORMATION|windows.PROCESS_VM_READ,
		false,
		uint32(pid),
	)
	if err != nil {
		// Fall back without VM_READ for some protected processes.
		handle, err = windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(pid))
		if err != nil {
			return 0, 0, 0, false
		}
	}
	defer func() { _ = windows.CloseHandle(handle) }()

	var creation, exit, kernel, user windows.Filetime
	if err := windows.GetProcessTimes(handle, &creation, &exit, &kernel, &user); err != nil {
		return 0, 0, 0, false
	}
	userMicro = filetimeToMicro(user)
	sysMicro = filetimeToMicro(kernel)

	var mem processMemoryCounters
	mem.cb = uint32(unsafe.Sizeof(mem))
	r1, _, _ := procGetProcessMemoryInfo.Call(
		uintptr(handle),
		uintptr(unsafe.Pointer(&mem)),
		uintptr(mem.cb),
	)
	if r1 != 0 {
		rssMB = uint64(mem.workingSetSize) / (1024 * 1024)
	}
	return userMicro, sysMicro, rssMB, true
}
