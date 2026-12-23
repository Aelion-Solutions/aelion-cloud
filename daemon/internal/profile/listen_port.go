package profile

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	cloudv2 "github.com/Aelion-Solutions/aelion-cloud/daemon/gen/go/aelion/cloud/v2/types"
)

var (
	// Accept double- or single-quoted values - go-toml marshals with single quotes.
	velocityBindRe       = regexp.MustCompile(`(?m)^bind\s*=\s*(?:"[^"]*"|'[^']*')`)
	bungeeListenerHostRe = regexp.MustCompile(`(?m)^([ \t]*-?[ \t]*host:\s*)0\.0\.0\.0:\d+`)
)

// EnsureProxyListenPort rewrites Velocity bind / Bungee listener host to match the panel port.
func (p *Profile) EnsureProxyListenPort(serverPath string, port int) error {
	if p.Kind != KindProxy {
		return fmt.Errorf("listen port sync is only supported for proxy profiles")
	}
	if port <= 0 || port > 65535 {
		return fmt.Errorf("invalid proxy listen port: %d", port)
	}
	existing, err := readServerFileOptional(serverPath, p.PrimaryConfig)
	if err != nil {
		return err
	}
	next := string(existing)
	switch p.Software {
	case cloudv2.ServerSoftware_SERVER_SOFTWARE_VELOCITY:
		next = ensureVelocityBind(next, port)
	case cloudv2.ServerSoftware_SERVER_SOFTWARE_BUNGEECORD:
		next = ensureBungeeListenerHost(next, port)
	default:
		return fmt.Errorf("unsupported proxy software: %s", p.Software.String())
	}
	if next == string(existing) {
		return nil
	}
	return writeServerFile(serverPath, p.PrimaryConfig, []byte(next))
}

func ensureVelocityBind(config string, port int) string {
	line := fmt.Sprintf(`bind = "0.0.0.0:%d"`, port)
	normalized := strings.ReplaceAll(config, "\r\n", "\n")
	if velocityBindRe.MatchString(normalized) {
		return velocityBindRe.ReplaceAllString(normalized, line)
	}
	if strings.TrimSpace(normalized) == "" {
		return line + "\n"
	}
	if !strings.HasSuffix(normalized, "\n") {
		normalized += "\n"
	}
	return line + "\n" + normalized
}

func ensureBungeeListenerHost(config string, port int) string {
	normalized := strings.ReplaceAll(config, "\r\n", "\n")
	hostLine := "0.0.0.0:" + strconv.Itoa(port)
	if bungeeListenerHostRe.MatchString(normalized) {
		return bungeeListenerHostRe.ReplaceAllString(normalized, "${1}"+hostLine)
	}
	// No listener host yet - leave file alone; provision stub should have created it.
	return normalized
}
