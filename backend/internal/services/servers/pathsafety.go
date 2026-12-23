// pathsafety.go ports backend/services/servers/path-safety.ts exactly:
// soft path checks for the server file APIs (the daemon remains
// authoritative for real traversal/deny enforcement on disk).
package servers

import (
	"path"
	"strings"
)

// IsServerRelativePathSafe rejects traversal / absolute paths before RPC.
// Empty path is allowed (server root listing).
func IsServerRelativePathSafe(relativePath string) bool {
	normalized := strings.TrimSpace(strings.ReplaceAll(relativePath, "\\", "/"))
	if normalized == "" || normalized == "." {
		return true
	}
	if path.IsAbs(normalized) || isWindowsDriveAbsolute(normalized) {
		return false
	}
	if strings.Contains(normalized, "\x00") {
		return false
	}
	for _, part := range strings.Split(normalized, "/") {
		if part == ".." {
			return false
		}
	}
	// Resolve against a fake root and ensure we stay inside it. Safe to use
	// path.Join here (rather than a full resolve) since ".." segments were
	// already rejected above.
	const root = "/server-root"
	resolved := path.Join(root, normalized)
	return resolved == root || strings.HasPrefix(resolved, root+"/")
}

// isWindowsDriveAbsolute ports the `/^[a-zA-Z]:/` regex guard.
func isWindowsDriveAbsolute(p string) bool {
	if len(p) < 2 || p[1] != ':' {
		return false
	}
	c := p[0]
	return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
}
