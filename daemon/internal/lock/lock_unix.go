//go:build !windows

package lock

func windowsProcessAlive(pid int) bool {
	return false
}
