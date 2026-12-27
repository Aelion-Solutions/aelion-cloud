package store

import "strings"

// MaxLogSearchRunes caps log ILIKE search strings to prevent backtracking
// query amplification on large audit/system log tables.
const MaxLogSearchRunes = 128

// EscapeLikePattern truncates raw to at most maxRunes Unicode runes (when
// maxRunes > 0) and escapes SQL LIKE/ILIKE metacharacters ('\', '%', '_')
// for use with ESCAPE '\'.
func EscapeLikePattern(raw string, maxRunes int) string {
	if maxRunes > 0 {
		runes := []rune(raw)
		if len(runes) > maxRunes {
			raw = string(runes[:maxRunes])
		}
	}
	var b strings.Builder
	b.Grow(len(raw))
	for _, r := range raw {
		switch r {
		case '\\', '%', '_':
			b.WriteByte('\\')
		}
		b.WriteRune(r)
	}
	return b.String()
}
