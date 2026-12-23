//go:build linux

package monitor

import (
	"bufio"
	"fmt"
	"os"
	"strconv"
	"strings"
)

// Linux USER_HZ is almost always 100; Go's syscall package has no Sysconf on Linux.
const linuxUserHZ int64 = 100

// sampleProcess returns user/sys CPU time in microseconds and RSS in MiB.
func sampleProcess(pid int) (userMicro, sysMicro int64, rssMB uint64, ok bool) {
	if pid <= 0 {
		return 0, 0, 0, false
	}

	statPath := fmt.Sprintf("/proc/%d/stat", pid)
	data, err := os.ReadFile(statPath)
	if err != nil {
		return 0, 0, 0, false
	}
	// Format: pid (comm) state ... - comm may contain spaces/parens; split after last ')'.
	s := string(data)
	idx := strings.LastIndex(s, ")")
	if idx < 0 || idx+2 >= len(s) {
		return 0, 0, 0, false
	}
	fields := strings.Fields(s[idx+2:])
	// After ")": state is fields[0]; utime=fields[11], stime=fields[12] (0-based from state).
	if len(fields) < 13 {
		return 0, 0, 0, false
	}
	utimeTicks, err1 := strconv.ParseInt(fields[11], 10, 64)
	stimeTicks, err2 := strconv.ParseInt(fields[12], 10, 64)
	if err1 != nil || err2 != nil {
		return 0, 0, 0, false
	}
	clk := linuxUserHZ
	userMicro = utimeTicks * 1_000_000 / clk
	sysMicro = stimeTicks * 1_000_000 / clk

	statusPath := fmt.Sprintf("/proc/%d/status", pid)
	f, err := os.Open(statusPath)
	if err != nil {
		return userMicro, sysMicro, 0, true
	}
	defer func() { _ = f.Close() }()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := sc.Text()
		if !strings.HasPrefix(line, "VmRSS:") {
			continue
		}
		parts := strings.Fields(line)
		if len(parts) < 2 {
			break
		}
		kb, err := strconv.ParseUint(parts[1], 10, 64)
		if err != nil {
			break
		}
		rssMB = kb / 1024
		break
	}
	return userMicro, sysMicro, rssMB, true
}
