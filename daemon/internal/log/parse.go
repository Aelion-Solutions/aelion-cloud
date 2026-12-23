package log

import (
	"strings"
	"time"
)

// Entry is a parsed slog text log line.
type Entry struct {
	Time    time.Time
	Level   string
	Message string
	Attrs   map[string]string
	Raw     string
}

// ParseLine parses a single slog text handler line.
// Non-slog lines are returned with Raw set and ok=false.
func ParseLine(line string) (Entry, bool) {
	line = strings.TrimSpace(line)
	if line == "" {
		return Entry{Raw: line}, false
	}
	if !strings.HasPrefix(line, "time=") {
		return Entry{Raw: line}, false
	}

	rest := line[len("time="):]
	timeStr, rest, ok := nextToken(rest)
	if !ok || !strings.HasPrefix(rest, "level=") {
		return Entry{Raw: line}, false
	}
	rest = rest[len("level="):]
	level, rest, ok := nextToken(rest)
	if !ok || !strings.HasPrefix(rest, "msg=") {
		return Entry{Raw: line}, false
	}
	rest = rest[len("msg="):]
	msg, rest, ok := parseMsgValue(rest)
	if !ok {
		return Entry{Raw: line}, false
	}

	ts, err := time.Parse(time.RFC3339Nano, timeStr)
	if err != nil {
		if ts2, err2 := time.Parse(time.RFC3339, timeStr); err2 == nil {
			ts = ts2
		}
	}

	return Entry{
		Time:    ts,
		Level:   strings.ToUpper(level),
		Message: msg,
		Attrs:   parseAttrs(rest),
		Raw:     line,
	}, true
}

func nextToken(s string) (string, string, bool) {
	s = strings.TrimLeft(s, " ")
	if s == "" {
		return "", "", false
	}
	if s[0] == '"' {
		end := 1
		for end < len(s) {
			if s[end] == '\\' && end+1 < len(s) {
				end += 2
				continue
			}
			if s[end] == '"' {
				val, err := unquote(s[:end+1])
				if err != nil {
					return "", "", false
				}
				return val, strings.TrimLeft(s[end+1:], " "), true
			}
			end++
		}
		return "", "", false
	}
	i := strings.IndexByte(s, ' ')
	if i < 0 {
		return s, "", true
	}
	return s[:i], s[i+1:], true
}

func parseMsgValue(s string) (string, string, bool) {
	s = strings.TrimLeft(s, " ")
	if s == "" {
		return "", "", false
	}
	if s[0] == '"' {
		end := 1
		for end < len(s) {
			if s[end] == '\\' && end+1 < len(s) {
				end += 2
				continue
			}
			if s[end] == '"' {
				val, err := unquote(s[:end+1])
				if err != nil {
					return "", "", false
				}
				return val, strings.TrimLeft(s[end+1:], " "), true
			}
			end++
		}
		return "", "", false
	}
	i := strings.IndexByte(s, ' ')
	if i < 0 {
		return s, "", true
	}
	return s[:i], s[i+1:], true
}

func parseAttrs(s string) map[string]string {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil
	}
	attrs := make(map[string]string)
	for len(s) > 0 {
		eq := strings.IndexByte(s, '=')
		if eq <= 0 {
			break
		}
		key := s[:eq]
		s = strings.TrimLeft(s[eq+1:], " ")
		if s == "" {
			attrs[key] = ""
			break
		}
		var val string
		if s[0] == '"' {
			end := 1
			for end < len(s) {
				if s[end] == '\\' && end+1 < len(s) {
					end += 2
					continue
				}
				if s[end] == '"' {
					v, err := unquote(s[:end+1])
					if err != nil {
						return attrs
					}
					val = v
					s = strings.TrimLeft(s[end+1:], " ")
					break
				}
				end++
			}
			if val == "" && s[0] == '"' {
				break
			}
		} else {
			i := strings.IndexByte(s, ' ')
			if i < 0 {
				val = s
				s = ""
			} else {
				val = s[:i]
				s = strings.TrimLeft(s[i+1:], " ")
			}
		}
		attrs[key] = val
	}
	return attrs
}

func unquote(s string) (string, error) {
	if len(s) < 2 || s[0] != '"' || s[len(s)-1] != '"' {
		return s, nil
	}
	return strings.NewReplacer(`\"`, `"`, `\n`, "\n", `\t`, "\t", `\\`, `\`).Replace(s[1 : len(s)-1]), nil
}
