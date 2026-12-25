//go:build !windows

package sdnotify

import (
	"fmt"
	"net"
	"os"
	"strings"
	"time"
)

const (
	envNotifySocket    = "NOTIFY_SOCKET"
	unixgramNetwork    = "unixgram"
	notifyWriteTimeout = 1 * time.Second
)

// Notify sends a systemd sd_notify datagram to NOTIFY_SOCKET.
// When NOTIFY_SOCKET is unset (Docker, local dev, macOS) or state is empty, it
// returns (false, nil). Both filesystem paths (/run/systemd/notify) and Linux
// abstract namespace sockets (@...) are supported, with a bounded write
// deadline so Notify never blocks.
func Notify(state string) (bool, error) {
	if state == "" {
		return false, nil
	}
	raw := os.Getenv(envNotifySocket)
	if raw == "" {
		return false, nil
	}
	name, err := resolveSocketName(raw)
	if err != nil {
		return false, err
	}
	conn, err := net.DialUnix(unixgramNetwork, nil, &net.UnixAddr{
		Name: name,
		Net:  unixgramNetwork,
	})
	if err != nil {
		return false, err
	}
	defer func() { _ = conn.Close() }()

	if err := conn.SetWriteDeadline(time.Now().Add(notifyWriteTimeout)); err != nil {
		return false, err
	}
	if _, err := conn.Write([]byte(state)); err != nil {
		return false, err
	}
	return true, nil
}

func resolveSocketName(raw string) (string, error) {
	if strings.HasPrefix(raw, "@") {
		if len(raw) == 1 {
			return "", fmt.Errorf("sdnotify: empty abstract NOTIFY_SOCKET")
		}
		return "\x00" + raw[1:], nil
	}
	if strings.HasPrefix(raw, "/") {
		return raw, nil
	}
	return "", fmt.Errorf("sdnotify: invalid NOTIFY_SOCKET %q: must start with / or @", raw)
}
