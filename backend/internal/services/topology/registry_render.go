// registry_render.go builds Velocity/Bungee proxy server-registry fragments
// for on-disk config files. Pure merge helpers - no daemon I/O.
package topology

import (
	"fmt"
	"regexp"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"
)

// RegistryEntry is one proxy routing target (name → host:port + role).
type RegistryEntry struct {
	Name    string
	Address string
	Role    string // wire: backend | lobby | try
}

func registryEntriesFromRelations(children []Relation) []RegistryEntry {
	out := make([]RegistryEntry, 0, len(children))
	for _, c := range children {
		name := c.RegistryName
		if name == "" {
			name = SanitizeBackendName(c.ChildName)
		}
		out = append(out, RegistryEntry{
			Name:    name,
			Address: c.Address,
			Role:    c.Role,
		})
	}
	return out
}

var (
	topLevelTomlTableHeaderRe = regexp.MustCompile(`^\s*\[[A-Za-z0-9_-]+\]\s*(?:#.*)?$`)
)

func isTopLevelTomlTableHeader(line string) bool {
	return topLevelTomlTableHeaderRe.MatchString(line)
}

func isTomlTableHeaderNamed(line, tableName string) bool {
	trimmed := strings.TrimSpace(line)
	header := "[" + tableName + "]"
	if trimmed == header {
		return true
	}
	if !strings.HasPrefix(trimmed, header) {
		return false
	}
	rest := strings.TrimSpace(trimmed[len(header):])
	return rest == "" || strings.HasPrefix(rest, "#")
}

func normalizeTomlLines(config string) []string {
	normalized := strings.ReplaceAll(config, "\r\n", "\n")
	lines := strings.Split(normalized, "\n")
	if strings.HasSuffix(normalized, "\n") && len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	return lines
}

func joinTomlLines(lines []string) string {
	if len(lines) == 0 {
		return ""
	}
	return strings.Join(lines, "\n") + "\n"
}

func findTomlTableEnd(lines []string, start int) int {
	for i := start + 1; i < len(lines); i++ {
		if isTopLevelTomlTableHeader(lines[i]) {
			return i
		}
	}
	return len(lines)
}

func appendTomlTable(config, repl string) string {
	var b strings.Builder
	b.WriteString(config)
	if config != "" && !strings.HasSuffix(config, "\n") {
		b.WriteByte('\n')
	}
	if config != "" {
		b.WriteByte('\n')
	}
	b.WriteString(repl)
	b.WriteByte('\n')
	return b.String()
}

func buildTomlWithReplacement(lines []string, start, end int, repl string) string {
	var b strings.Builder
	for i := 0; i < start; i++ {
		b.WriteString(lines[i])
		b.WriteByte('\n')
	}
	b.WriteString(repl)
	b.WriteByte('\n')
	for i := end; i < len(lines); i++ {
		b.WriteString(lines[i])
		b.WriteByte('\n')
	}
	return b.String()
}

func topLevelTomlInlineKeyValue(line, key string) (value string, ok bool) {
	trimmed := strings.TrimSpace(line)
	if !strings.HasPrefix(trimmed, key) {
		return "", false
	}
	rest := strings.TrimSpace(trimmed[len(key):])
	if !strings.HasPrefix(rest, "=") {
		return "", false
	}
	return strings.TrimSpace(rest[1:]), true
}

func stripTopLevelTomlInlineKey(config, key string) string {
	lines := normalizeTomlLines(config)
	var kept []string
	for i := 0; i < len(lines); {
		line := lines[i]
		if isTopLevelTomlTableHeader(line) {
			kept = append(kept, lines[i:]...)
			break
		}
		rest, matched := topLevelTomlInlineKeyValue(line, key)
		if !matched {
			kept = append(kept, line)
			i++
			continue
		}
		if !strings.HasPrefix(rest, "{") {
			i++
			continue
		}
		depth := 0
		j := i
		for ; j < len(lines); j++ {
			depth += strings.Count(lines[j], "{") - strings.Count(lines[j], "}")
			if depth <= 0 {
				j++
				break
			}
		}
		i = j
	}
	return joinTomlLines(kept)
}

func replaceTomlTable(config, tableName, replacement string) string {
	repl := strings.TrimRight(replacement, "\n")
	config = stripTopLevelTomlInlineKey(config, tableName)
	lines := normalizeTomlLines(config)

	insertAt := -1
	kept := make([]string, 0, len(lines))
	for i := 0; i < len(lines); {
		if isTomlTableHeaderNamed(lines[i], tableName) {
			if insertAt < 0 {
				insertAt = len(kept)
			}
			i = findTomlTableEnd(lines, i)
			continue
		}
		kept = append(kept, lines[i])
		i++
	}

	if insertAt < 0 {
		return appendTomlTable(joinTomlLines(kept), repl)
	}
	return buildTomlWithReplacement(kept, insertAt, insertAt, repl)
}

func sanitizeProxyName(name string) string {
	name = strings.TrimSpace(name)
	if name == "" {
		return ""
	}
	var b strings.Builder
	for _, r := range name {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '_', r == '-':
			b.WriteRune(r)
		default:
			b.WriteByte('_')
		}
	}
	out := strings.Trim(b.String(), "_")
	if out == "" {
		return "server"
	}
	return out
}

func isTryRole(role string) bool {
	switch role {
	case "lobby", "try":
		return true
	default:
		return false
	}
}

func velocityServersTable(entries []RegistryEntry) map[string]any {
	table := make(map[string]any)
	tryNames := make([]string, 0)
	for _, e := range entries {
		name := sanitizeProxyName(e.Name)
		if name == "" || e.Address == "" {
			continue
		}
		table[name] = e.Address
		if isTryRole(e.Role) {
			tryNames = append(tryNames, name)
		}
	}
	if len(tryNames) == 0 && len(entries) > 0 {
		first := sanitizeProxyName(entries[0].Name)
		if first != "" {
			tryNames = []string{first}
		}
	}
	table["try"] = tryNames
	return table
}

func bungeeServersTable(entries []RegistryEntry) (map[string]any, []string) {
	servers := make(map[string]any)
	priorities := make([]string, 0)
	for _, e := range entries {
		name := sanitizeProxyName(e.Name)
		if name == "" || e.Address == "" {
			continue
		}
		servers[name] = map[string]any{
			"motd":       "&1" + name,
			"address":    e.Address,
			"restricted": false,
		}
		if isTryRole(e.Role) {
			priorities = append(priorities, name)
		}
	}
	if len(priorities) == 0 && len(entries) > 0 {
		first := sanitizeProxyName(entries[0].Name)
		if first != "" {
			priorities = []string{first}
		}
	}
	return servers, priorities
}

func setBungeeListenerPriorities(doc map[string]any, priorities []string) {
	listeners, ok := doc["listeners"].([]any)
	if !ok || len(listeners) == 0 {
		return
	}
	first, ok := listeners[0].(map[string]any)
	if !ok {
		return
	}
	list := make([]any, len(priorities))
	for i, p := range priorities {
		list[i] = p
	}
	first["priorities"] = list
	listeners[0] = first
	doc["listeners"] = listeners
}

// RenderVelocityServersFragment builds a [servers] TOML table for the given backends.
// String values use double quotes to match Velocity/E2E expectations.
func RenderVelocityServersFragment(entries []RegistryEntry) (string, error) {
	table := velocityServersTable(entries)
	tryNames, _ := table["try"].([]string)

	names := make([]string, 0, len(table)-1)
	for name := range table {
		if name == "try" {
			continue
		}
		names = append(names, name)
	}
	sort.Strings(names)

	var b strings.Builder
	b.WriteString("[servers]\n")
	for _, name := range names {
		addr, _ := table[name].(string)
		fmt.Fprintf(&b, "%s = \"%s\"\n", name, addr)
	}
	b.WriteString(formatVelocityTryList(tryNames))
	return strings.TrimSpace(b.String()), nil
}

func formatVelocityTryList(names []string) string {
	if len(names) == 0 {
		return "try = []"
	}
	quoted := make([]string, len(names))
	for i, n := range names {
		quoted[i] = fmt.Sprintf("\"%s\"", n)
	}
	return "try = [" + strings.Join(quoted, ", ") + "]"
}

func ensureVelocityForcedHostsTable(config string) string {
	if strings.Contains(config, "[forced-hosts]") {
		return config
	}
	config = stripTopLevelTomlInlineKey(config, "forced-hosts")
	return appendTomlTable(config, "[forced-hosts]")
}

// MergeVelocityRegistry replaces the [servers] table in velocity.toml while
// preserving unrelated keys/tables (bind, forced-hosts, forwarding, etc.).
func MergeVelocityRegistry(existing string, entries []RegistryEntry) (string, error) {
	if strings.TrimSpace(existing) == "" {
		return "", fmt.Errorf("velocity.toml is missing or empty")
	}
	fragment, err := RenderVelocityServersFragment(entries)
	if err != nil {
		return "", err
	}
	merged := replaceTomlTable(existing, "servers", fragment)
	return ensureVelocityForcedHostsTable(merged), nil
}

// MergeBungeeRegistry merges the servers map and listener priorities in config.yml.
func MergeBungeeRegistry(existing string, entries []RegistryEntry) (string, error) {
	doc := map[string]any{}
	if strings.TrimSpace(existing) != "" {
		if err := yaml.Unmarshal([]byte(existing), &doc); err != nil {
			return "", fmt.Errorf("parse config.yml: %w", err)
		}
		if doc == nil {
			doc = map[string]any{}
		}
	}
	servers, priorities := bungeeServersTable(entries)
	doc["servers"] = servers
	setBungeeListenerPriorities(doc, priorities)
	out, err := yaml.Marshal(doc)
	if err != nil {
		return "", fmt.Errorf("encode config.yml: %w", err)
	}
	return string(out), nil
}
