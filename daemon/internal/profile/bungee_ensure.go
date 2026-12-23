package profile

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

var (
	bungeeOnlineModeRe = regexp.MustCompile(`(?m)^online_mode:\s*(true|false)\s*$`)
	bungeeIPForwardRe  = regexp.MustCompile(`(?m)^ip_forward:\s*(true|false)\s*$`)
	bungeeQueryPortRe  = regexp.MustCompile(`(?m)^([ \t]*-?[ \t]*query_port:\s*)\d+`)
	bungeeMaxPlayersRe = regexp.MustCompile(`(?m)^([ \t]*max_players:\s*)\d+`)
)

// EnsureBungeeProxySettings forces panel-owned BungeeCord keys after Bungee
// regenerates config.yml on first start (which resets ip_forward=false, default
// lobby, and often the wrong listener host).
func EnsureBungeeProxySettings(serverPath string, port, maxPlayers int) error {
	if port <= 0 || port > 65535 {
		return fmt.Errorf("invalid bungee listen port: %d", port)
	}
	existing, err := readServerFileOptional(serverPath, "config.yml")
	if err != nil {
		return err
	}
	next := ensureBungeeProxySettingsText(string(existing), port, maxPlayers)
	if next == string(existing) {
		return nil
	}
	return writeServerFile(serverPath, "config.yml", []byte(next))
}

func ensureBungeeProxySettingsText(config string, port, maxPlayers int) string {
	normalized := strings.ReplaceAll(config, "\r\n", "\n")
	if strings.TrimSpace(normalized) == "" {
		return fmt.Sprintf(
			"listeners:\n- query_port: %d\n  motd: '&1Aelion Cloud Proxy'\n  priorities: []\n  host: 0.0.0.0:%d\n  max_players: %d\n  force_default_server: false\n\nservers: {}\n\nonline_mode: true\nip_forward: true\n",
			port, port, maxPlayersOrDefault(maxPlayers),
		)
	}

	next := upsertYAMLBool(normalized, bungeeOnlineModeRe, "online_mode: true")
	next = upsertYAMLBool(next, bungeeIPForwardRe, "ip_forward: true")
	next = ensureBungeeListenerHost(next, port)
	if bungeeQueryPortRe.MatchString(next) {
		next = bungeeQueryPortRe.ReplaceAllString(next, "${1}"+strconv.Itoa(port))
	}
	if maxPlayers > 0 && bungeeMaxPlayersRe.MatchString(next) {
		// Only rewrite the first listener max_players (listener block comes before top-level keys usually).
		next = replaceFirstMatch(next, bungeeMaxPlayersRe, "${1}"+strconv.Itoa(maxPlayers))
	}
	return next
}

func maxPlayersOrDefault(n int) int {
	if n <= 0 {
		return 100
	}
	return n
}

func upsertYAMLBool(config string, re *regexp.Regexp, line string) string {
	if re.MatchString(config) {
		return re.ReplaceAllString(config, line)
	}
	if !strings.HasSuffix(config, "\n") && config != "" {
		config += "\n"
	}
	return config + line + "\n"
}

func replaceFirstMatch(s string, re *regexp.Regexp, repl string) string {
	loc := re.FindStringIndex(s)
	if loc == nil {
		return s
	}
	replaced := re.ReplaceAllString(s[loc[0]:loc[1]], repl)
	return s[:loc[0]] + replaced + s[loc[1]:]
}
