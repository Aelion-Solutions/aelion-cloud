package sftp

import (
	"strings"
	"unicode"
)

func shortID(id string) string {
	id = strings.ReplaceAll(id, "-", "")
	if len(id) > 12 {
		return id[:12]
	}
	return id
}

func sanitizeUsername(raw string) string {
	raw = strings.ToLower(strings.TrimSpace(raw))
	var b strings.Builder
	lastDash := false
	for _, r := range raw {
		ok := unicode.IsLetter(r) || unicode.IsDigit(r) || r == '.' || r == '_' || r == '-'
		if !ok {
			if lastDash || b.Len() == 0 {
				continue
			}
			b.WriteByte('-')
			lastDash = true
			continue
		}
		b.WriteRune(r)
		lastDash = r == '-'
	}
	out := strings.Trim(b.String(), ".-_")
	if out == "" {
		return "user"
	}
	if len(out) > 24 {
		out = out[:24]
	}
	return out
}

func sftpUsername(panelUsername, nodeID, accountID string) string {
	return sanitizeUsername(panelUsername) + "-" + shortID(nodeID) + "-" + shortID(accountID)
}

func sanitizeFolder(name string) string {
	name = strings.TrimSpace(name)
	var b strings.Builder
	lastSep := false
	for _, r := range name {
		if r < 32 || strings.ContainsRune(`\/:*?"<>|`, r) {
			if lastSep || b.Len() == 0 {
				continue
			}
			b.WriteByte('-')
			lastSep = true
			continue
		}
		b.WriteRune(r)
		lastSep = false
	}
	out := strings.Trim(b.String(), " .")
	if out == "" || out == "." || out == ".." {
		return "server"
	}
	if len(out) > 64 {
		out = strings.TrimRight(out[:64], " .")
		if out == "" {
			return "server"
		}
	}
	return out
}

type namedServer struct {
	ID       string
	Name     string
	Writable bool
}

func assignFolders(servers []namedServer) []JailInfo {
	counts := make(map[string]int, len(servers))
	for _, srv := range servers {
		counts[sanitizeFolder(srv.Name)]++
	}
	used := make(map[string]bool, len(servers))
	out := make([]JailInfo, 0, len(servers))
	for _, srv := range servers {
		base := sanitizeFolder(srv.Name)
		folder := base
		if counts[base] > 1 || used[folder] {
			folder = base + "-" + shortID(srv.ID)
		}
		for used[folder] {
			folder = folder + "-x"
		}
		used[folder] = true
		out = append(out, JailInfo{
			ID:       srv.ID,
			Name:     srv.Name,
			Folder:   folder,
			Writable: srv.Writable,
		})
	}
	return out
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}
