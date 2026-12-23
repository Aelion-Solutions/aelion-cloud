package admin

import (
	"fmt"
	"net"
	"os"
	"strings"

	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/config"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/paths"
)

// ResolveBind returns the admin listen bind string (unix:… or tcp:…).
func ResolveBind() string {
	if v := os.Getenv("AELION_ADMIN_BIND"); v != "" {
		return v
	}
	if config.C.AdminBind != "" {
		return config.C.AdminBind
	}
	return paths.DefaultAdminBind()
}

// ParsedBind holds a validated localhost-only listen target.
type ParsedBind struct {
	Network    string // "unix" or "tcp"
	Address    string // listen address passed to net.Listen
	SocketPath string // set when Network == "unix"
}

// ParseBind parses "unix:/path.sock" or "tcp:127.0.0.1:9100".
func ParseBind(bind string) (ParsedBind, error) {
	bind = strings.TrimSpace(bind)
	if bind == "" {
		return ParsedBind{}, fmt.Errorf("empty admin bind")
	}

	switch {
	case strings.HasPrefix(bind, "unix:"):
		addr := strings.TrimPrefix(bind, "unix:")
		if addr == "" {
			return ParsedBind{}, fmt.Errorf("unix bind requires a socket path")
		}
		return ParsedBind{Network: "unix", Address: addr, SocketPath: addr}, nil
	case strings.HasPrefix(bind, "tcp:"):
		addr := strings.TrimPrefix(bind, "tcp:")
		if addr == "" {
			return ParsedBind{}, fmt.Errorf("tcp bind requires host:port")
		}
		host, _, err := net.SplitHostPort(addr)
		if err != nil {
			return ParsedBind{}, fmt.Errorf("invalid tcp bind %q: %w", addr, err)
		}
		if !isLoopbackHost(host) {
			return ParsedBind{}, fmt.Errorf("admin bind must be localhost-only, got %q", host)
		}
		return ParsedBind{Network: "tcp", Address: addr}, nil
	default:
		return ParsedBind{}, fmt.Errorf("invalid admin bind %q: expected unix:… or tcp:…", bind)
	}
}

func isLoopbackHost(host string) bool {
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}
