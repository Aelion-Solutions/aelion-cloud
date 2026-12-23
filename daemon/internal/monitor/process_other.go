//go:build unix && !linux

package monitor

// sampleProcess is unavailable on non-Linux Unix (no /proc tick sampling here).
func sampleProcess(pid int) (userMicro, sysMicro int64, rssMB uint64, ok bool) {
	return 0, 0, 0, false
}
