package profile

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
)

const emptyVelocityForcedHosts = "[forced-hosts]\n"

var (
	// topLevelTomlTableHeader matches bare top-level tables like [servers],
	// optionally with a trailing comment. Rejects quoted orphans like ["name"].
	topLevelTomlTableHeaderRe          = regexp.MustCompile(`^\s*\[[A-Za-z0-9_-]+\]\s*(?:#.*)?$`)
	velocityForwardingSecretLineRe     = regexp.MustCompile(`(?m)^[ \t]*forwarding-secret[ \t]*=[ \t]*.+\r?\n?`)
	velocityForwardingSecretFileLineRe = regexp.MustCompile(`(?m)^[ \t]*forwarding-secret-file[ \t]*=[ \t]*(?:"[^"]*"|'[^']*')`)
	velocityConfigVersionLineRe        = regexp.MustCompile(`(?m)^[ \t]*config-version[ \t]*=[ \t]*(?:"[^"]*"|'[^']*'|[0-9.]+)`)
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

// stripTopLevelTomlInlineKey removes root-level `key = ...` before any [table].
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

// replaceTomlTable replaces every top-level declaration of tableName with one
// replacement (table form and root-level inline assignments).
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

func forcedHostsNonEmpty(doc map[string]any) bool {
	raw, ok := doc["forced-hosts"]
	if !ok || raw == nil {
		return false
	}
	m, ok := raw.(map[string]any)
	if !ok {
		return true
	}
	return len(m) > 0
}

func clearVelocityForcedHosts(config string) string {
	return replaceTomlTable(config, "forced-hosts", emptyVelocityForcedHosts)
}

func stripLegacyVelocityForwardingSecret(config string) string {
	return velocityForwardingSecretLineRe.ReplaceAllString(config, "")
}

func ensureVelocityForwardingSecretFileLine(config string) string {
	if velocityForwardingSecretFileLineRe.MatchString(config) {
		return velocityForwardingSecretFileLineRe.ReplaceAllString(
			config,
			`forwarding-secret-file = "`+velocityForwardingSecretFileName+`"`,
		)
	}
	return upsertVelocityRootLine(config, `forwarding-secret-file = "`+velocityForwardingSecretFileName+`"`)
}

func ensureVelocityConfigVersionLine(config string, current any) string {
	if velocityConfigVersionAtLeast(current, velocityMinConfigVersion) {
		return config
	}
	line := `config-version = "2.0"`
	if velocityConfigVersionLineRe.MatchString(config) {
		return velocityConfigVersionLineRe.ReplaceAllString(config, line)
	}
	return upsertVelocityRootLine(config, line)
}

// upsertVelocityRootLine inserts a root assignment before the first [table] header.
func upsertVelocityRootLine(config, line string) string {
	normalized := strings.ReplaceAll(config, "\r\n", "\n")
	lines := normalizeTomlLines(normalized)
	insertAt := len(lines)
	for i, l := range lines {
		if isTopLevelTomlTableHeader(l) {
			insertAt = i
			break
		}
	}
	var b strings.Builder
	for i := 0; i < insertAt; i++ {
		b.WriteString(lines[i])
		b.WriteByte('\n')
	}
	b.WriteString(line)
	b.WriteByte('\n')
	for i := insertAt; i < len(lines); i++ {
		b.WriteString(lines[i])
		b.WriteByte('\n')
	}
	return b.String()
}

// ensureVelocityConfig keeps a valid velocity.toml boot-safe without writing
// backend addresses. [servers] is forced to empty try = []; Aero owns the live
// registry. Comments and unrelated tables are preserved.
func ensureVelocityConfig(existing string) (string, error) {
	return rewriteVelocityConfigWithServers(existing, emptyVelocityServersFragment)
}

// syncVelocityConfig performs the same surgical hygiene as ensureVelocityConfig
// while atomically writing the full backend registry into [servers] in a single
// pass, eliminating any empty-registry window between RPCs.
func syncVelocityConfig(existing string, entries []BackendEntry) (string, error) {
	return rewriteVelocityConfigWithServers(existing, renderVelocityServersFragment(entries))
}

func renderVelocityServersFragment(entries []BackendEntry) string {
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
		fmt.Fprintf(&b, "%s = %q\n", name, addr)
	}
	if len(tryNames) == 0 {
		b.WriteString("try = []\n")
	} else {
		quoted := make([]string, len(tryNames))
		for i, n := range tryNames {
			quoted[i] = fmt.Sprintf("%q", n)
		}
		b.WriteString("try = [" + strings.Join(quoted, ", ") + "]\n")
	}
	return b.String()
}

func rewriteVelocityConfigWithServers(existing, serversFragment string) (string, error) {
	if strings.TrimSpace(existing) == "" {
		return "", fmt.Errorf("velocity.toml is missing or empty")
	}
	doc, err := parseVelocityDoc(existing)
	if err != nil {
		return "", err
	}
	next := replaceTomlTable(existing, "servers", serversFragment)
	// Always keep forced-hosts empty so Velocity example hosts cannot linger.
	// Preserve an already-empty inline `forced-hosts = {}` form.
	if _, ok := doc["forced-hosts"]; !ok || forcedHostsNonEmpty(doc) {
		next = clearVelocityForcedHosts(next)
	}
	next = stripLegacyVelocityForwardingSecret(next)
	next = ensureVelocityForwardingSecretFileLine(next)
	next = ensureVelocityConfigVersionLine(next, doc["config-version"])
	return next, nil
}
