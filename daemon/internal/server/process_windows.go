//go:build windows

package server

import (
	"fmt"
	"os/exec"
	"path/filepath"
	"syscall"

	"golang.org/x/sys/windows"
)

const windowsStillActive = 259

func configureHiddenCommand(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
}

func processAlive(pid int) bool {
	if pid <= 0 {
		return false
	}
	handle, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(pid))
	if err != nil {
		// Access denied: process likely exists but we cannot query it - treat as alive
		// so graceful stop does not skip straight to taskkill /F.
		if errno, ok := err.(windows.Errno); ok && errno == windows.ERROR_ACCESS_DENIED {
			return true
		}
		return false
	}
	defer func() { _ = windows.CloseHandle(handle) }()

	var code uint32
	if err := windows.GetExitCodeProcess(handle, &code); err != nil {
		return true
	}
	return code == windowsStillActive
}

func inspectProcess(pid int) (processIdentity, bool) {
	if pid <= 0 {
		return processIdentity{}, false
	}
	handle, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(pid))
	if err != nil {
		return processIdentity{}, false
	}
	defer func() { _ = windows.CloseHandle(handle) }()

	var creation, exit, kernel, user windows.Filetime
	if err := windows.GetProcessTimes(handle, &creation, &exit, &kernel, &user); err != nil {
		return processIdentity{}, false
	}

	buf := make([]uint16, windows.MAX_LONG_PATH)
	size := uint32(len(buf))
	if err := windows.QueryFullProcessImageName(handle, 0, &buf[0], &size); err != nil {
		return processIdentity{}, false
	}
	exePath := windows.UTF16ToString(buf[:size])
	return processIdentity{
		ExePath:         exePath,
		ExeName:         filepath.Base(exePath),
		StartTimeUnixNS: creation.Nanoseconds(),
	}, true
}

func terminateProcess(pid int) error {
	if pid <= 0 {
		return nil
	}
	cmd := exec.Command("taskkill", "/PID", fmt.Sprintf("%d", pid), "/T", "/F")
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	if err := cmd.Run(); err != nil {
		proc, findErr := exec.Command("tasklist", "/FI", fmt.Sprintf("PID eq %d", pid)).Output()
		if findErr != nil || len(proc) == 0 {
			return nil
		}
		return err
	}
	return nil
}

// signalStopProcess asks the process tree to exit without /F (best-effort on Windows).
func signalStopProcess(pid int) error {
	if pid <= 0 {
		return nil
	}
	cmd := exec.Command("taskkill", "/PID", fmt.Sprintf("%d", pid), "/T")
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	_ = cmd.Run()
	return nil
}
