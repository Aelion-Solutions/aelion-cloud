//go:build windows

package sdnotify

// Notify is a clean no-op on Windows where systemd sd_notify sockets do not exist.
func Notify(_ string) (bool, error) {
	return false, nil
}
