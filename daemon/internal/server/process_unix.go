//go:build !windows

package server

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"
)

const linuxClockTicksPerSec int64 = 100

func configureHiddenCommand(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
}

func processAlive(pid int) bool {
	if pid <= 0 {
		return false
	}
	proc, err := os.FindProcess(pid)
	if err != nil {
		return false
	}
	return proc.Signal(syscall.Signal(0)) == nil
}

func terminateProcess(pid int) error {
	if pid <= 1 {
		return nil
	}
	// Kill process group first (when spawned with Setpgid=true), then fall back
	// to direct PID kill for processes that are not group leaders.
	if err := syscall.Kill(-pid, syscall.SIGKILL); err == nil {
		return nil
	}
	proc, err := os.FindProcess(pid)
	if err != nil {
		return err
	}
	if err := proc.Kill(); err != nil && !errors.Is(err, os.ErrProcessDone) && !errors.Is(err, syscall.ESRCH) {
		return err
	}
	return nil
}

func signalStopProcess(pid int) error {
	if pid <= 1 {
		return nil
	}
	proc, err := os.FindProcess(pid)
	if err != nil {
		return err
	}
	return proc.Signal(os.Interrupt)
}

func inspectProcess(pid int) (processIdentity, bool) {
	if pid <= 0 {
		return processIdentity{}, false
	}
	if runtime.GOOS == "linux" {
		return inspectLinuxProcess(pid)
	}
	return inspectBSDProcess(pid)
}

func inspectLinuxProcess(pid int) (processIdentity, bool) {
	exePath, err := os.Readlink(fmt.Sprintf("/proc/%d/exe", pid))
	if err != nil {
		return processIdentity{}, false
	}
	exePath = strings.TrimSuffix(exePath, " (deleted)")

	statData, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
	if err != nil {
		return processIdentity{}, false
	}
	s := string(statData)
	idx := strings.LastIndex(s, ")")
	if idx < 0 || idx+2 >= len(s) {
		return processIdentity{}, false
	}
	fields := strings.Fields(s[idx+2:])
	// After ")": field 3 (state) is fields[0]; field 22 (starttime in ticks) is fields[19].
	if len(fields) < 20 {
		return processIdentity{}, false
	}
	startTicks, err := strconv.ParseInt(fields[19], 10, 64)
	if err != nil || startTicks < 0 {
		return processIdentity{}, false
	}

	btimeSec, ok := readLinuxBootTime()
	if !ok {
		return processIdentity{}, false
	}
	startNS := btimeSec*int64(time.Second) + (startTicks*int64(time.Second))/linuxClockTicksPerSec

	return processIdentity{
		ExePath:         exePath,
		ExeName:         filepath.Base(exePath),
		StartTimeUnixNS: startNS,
	}, true
}

func readLinuxBootTime() (int64, bool) {
	data, err := os.ReadFile("/proc/stat")
	if err != nil {
		return 0, false
	}
	for _, line := range strings.Split(string(data), "\n") {
		if strings.HasPrefix(line, "btime ") {
			parts := strings.Fields(line)
			if len(parts) >= 2 {
				if sec, err := strconv.ParseInt(parts[1], 10, 64); err == nil && sec > 0 {
					return sec, true
				}
			}
		}
	}
	return 0, false
}

func inspectBSDProcess(pid int) (processIdentity, bool) {
	out, err := exec.Command("ps", "-o", "lstart=,comm=", "-p", strconv.Itoa(pid)).Output()
	if err != nil {
		return processIdentity{}, false
	}
	line := strings.TrimSpace(string(out))
	fields := strings.Fields(line)
	// lstart is 5 space-separated tokens ("Mon Jan 2 15:04:05 2006"), followed by comm.
	if len(fields) < 6 {
		return processIdentity{}, false
	}
	startStr := strings.Join(fields[:5], " ")
	t, err := time.ParseInLocation("Mon Jan 2 15:04:05 2006", startStr, time.Local)
	if err != nil {
		return processIdentity{}, false
	}
	comm := strings.Join(fields[5:], " ")
	return processIdentity{
		ExePath:         comm,
		ExeName:         filepath.Base(comm),
		StartTimeUnixNS: t.UTC().UnixNano(),
	}, true
}
