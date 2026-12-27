package profile

import (
	"context"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	cloudv2 "github.com/Aelion-Solutions/aelion-cloud/gen/go/aelion/cloud/v2/types"
)

// Kind groups server stacks for shared behavior.
type Kind int

const (
	KindJavaDedicated Kind = iota
	KindProxy
)

// PlayerCountMethod describes how online players are observed.
type PlayerCountMethod int

const (
	PlayerCountSLP PlayerCountMethod = iota
)

// LaunchInput is JVM launch configuration without server identity fields.
type LaunchInput struct {
	Memory     int
	JvmArgs    []string
	ServerArgs []string
}

// RuntimeContext is passed to observability hooks (player count, etc.).
type RuntimeContext struct {
	ServerID string
	Port     int
	Host     string
}

// ConfigRequest is provisioning input for initial config files.
type ConfigRequest struct {
	ServerID   string
	Name       string
	Software   cloudv2.ServerSoftware
	Port       int
	MaxPlayers int
	ProxyMode  bool
}

// Profile describes per-software daemon behavior.
type Profile struct {
	Software      cloudv2.ServerSoftware
	Kind          Kind
	PrimaryConfig string
	RequiresEula  bool
	AppendNogui   bool
	ReadyPatterns []*regexp.Regexp
	StopCommand   string
	PlayerCount   PlayerCountMethod
}

func (p *Profile) IsReadyLine(line string) bool {
	plain := stripAnsi(line)
	for _, re := range p.ReadyPatterns {
		if re.MatchString(plain) {
			return true
		}
	}
	return false
}

// ParseReadyBootMs extracts Paper/Velocity "Done (12.345s)!" duration when present.
func ParseReadyBootMs(line string) (int64, bool) {
	m := readyDoneDuration.FindStringSubmatch(stripAnsi(line))
	if len(m) < 2 {
		return 0, false
	}
	secs, err := strconv.ParseFloat(m[1], 64)
	if err != nil || secs < 0 {
		return 0, false
	}
	return int64(secs * 1000), true
}

var (
	ansiEscape        = regexp.MustCompile(`\x1b\[[0-9;]*[A-Za-z]`)
	readyDoneDuration = regexp.MustCompile(`(?i)Done \(([\d.]+)s\)!`)
)

func stripAnsi(s string) string {
	return ansiEscape.ReplaceAllString(s, "")
}

func (p *Profile) BuildLaunchArgs(jar string, input LaunchInput) []string {
	serverArgs := make([]string, 0, len(input.ServerArgs))
	for _, a := range input.ServerArgs {
		if err := ValidateServerArg(a); err == nil {
			serverArgs = append(serverArgs, a)
		}
	}
	if p.AppendNogui {
		serverArgs = ensureNogui(serverArgs)
	}
	xms := input.Memory
	if xms > 512 {
		xms = 512
	}
	args := []string{
		fmt.Sprintf("-Xmx%dM", input.Memory),
		fmt.Sprintf("-Xms%dM", xms),
	}
	for _, flag := range input.JvmArgs {
		if err := ValidateJvmArg(flag); err == nil {
			args = append(args, flag)
		}
	}
	args = append(args, "-jar", jar)
	args = append(args, serverArgs...)
	return args
}

func (p *Profile) QueryPlayerCount(ctx context.Context, rc RuntimeContext) (online, max int, err error) {
	if p.PlayerCount != PlayerCountSLP {
		return 0, 0, fmt.Errorf("unsupported player count method")
	}
	host := rc.Host
	if host == "" {
		host = "127.0.0.1"
	}
	if rc.Port <= 0 {
		return 0, 0, fmt.Errorf("invalid port")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	queryCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	return queryStatusPing(queryCtx, host, rc.Port)
}

func isNoguiArg(arg string) bool {
	trimmed := strings.TrimSpace(arg)
	return strings.EqualFold(trimmed, "nogui") || strings.EqualFold(trimmed, "--nogui")
}

func ensureNogui(args []string) []string {
	out := make([]string, 0, len(args)+1)
	seen := false
	for _, a := range args {
		if isNoguiArg(a) {
			if seen {
				continue
			}
			seen = true
		}
		out = append(out, a)
	}
	if !seen {
		out = append(out, "nogui")
	}
	return out
}

func compilePatterns(patterns ...string) []*regexp.Regexp {
	out := make([]*regexp.Regexp, 0, len(patterns))
	for _, p := range patterns {
		out = append(out, regexp.MustCompile(p))
	}
	return out
}
