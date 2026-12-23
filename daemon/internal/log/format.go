package log

import (
	"fmt"
	"sort"
	"strings"
)

// FormatLine renders one log line. Parses slog text when possible.
func FormatLine(line string, color bool) string {
	entry, ok := ParseLine(line)
	if !ok {
		return line
	}
	return FormatEntry(entry, color)
}

// FormatEntry renders a parsed log entry.
func FormatEntry(entry Entry, color bool) string {
	ts := entry.Time
	if ts.IsZero() {
		return entry.Raw
	}
	tsLocal := ts.Local().Format("15:04:05.000")
	level := entry.Level
	if level == "" {
		level = "INFO"
	}
	levelPadded := fmt.Sprintf("%-5s", level)

	attrStr := formatAttrs(entry.Attrs)
	if !color {
		if attrStr == "" {
			return fmt.Sprintf("%s %s %s", tsLocal, levelPadded, entry.Message)
		}
		return fmt.Sprintf("%s %s %s %s", tsLocal, levelPadded, entry.Message, attrStr)
	}

	lc := levelColor(level)
	if attrStr == "" {
		return fmt.Sprintf("%s%s%s %s%s%s %s%s%s",
			ansiDim, tsLocal, ansiReset,
			lc, levelPadded, ansiReset,
			ansiBold, entry.Message, ansiReset)
	}
	return fmt.Sprintf("%s%s%s %s%s%s %s%s%s %s%s%s",
		ansiDim, tsLocal, ansiReset,
		lc, levelPadded, ansiReset,
		ansiBold, entry.Message, ansiReset,
		ansiDim, attrStr, ansiReset)
}

func formatAttrs(attrs map[string]string) string {
	if len(attrs) == 0 {
		return ""
	}
	keys := make([]string, 0, len(attrs))
	for k := range attrs {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		v := attrs[k]
		if strings.ContainsAny(v, " \t") {
			parts = append(parts, fmt.Sprintf("%s=%q", k, v))
		} else {
			parts = append(parts, fmt.Sprintf("%s=%s", k, v))
		}
	}
	return strings.Join(parts, " ")
}

// FormatLines formats multiple lines for display.
func FormatLines(text string, color bool) string {
	lines := strings.Split(text, "\n")
	out := make([]string, 0, len(lines))
	for _, line := range lines {
		if line == "" {
			out = append(out, "")
			continue
		}
		out = append(out, FormatLine(line, color))
	}
	return strings.Join(out, "\n")
}
