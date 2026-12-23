// proxymode.go ports the small, side-effect-free helpers from
// backend/services/servers/proxy-mode.ts that the file-manager routes
// depend on: the online-mode=true guard used by the write-file endpoint.
//
// Scope note (phase 3c): enableProxyModeOnServer / disableProxyModeOnServer
// (server.properties rewriting + stop/start + Velocity forwarding secret
// exchange) are out of scope here - see the topology package's
// ProxyModeConfigurer seam (phase-3d).
package servers

import (
	"context"
	"regexp"
	"strings"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

var (
	onlineModeLineRe  = regexp.MustCompile(`(?im)^online-mode\s*=\s*(true|false)\s*$`)
	leadingDotSlashRe = regexp.MustCompile(`^\.?/`)
)

// PropertiesRequestsOnlineModeTrue is true when content sets
// online-mode=true (Minecraft server.properties).
func PropertiesRequestsOnlineModeTrue(content string) bool {
	normalized := strings.ReplaceAll(content, "\r\n", "\n")
	m := onlineModeLineRe.FindStringSubmatch(normalized)
	if m == nil {
		return false
	}
	return strings.ToLower(m[1]) == "true"
}

// IsServerPropertiesPath ports isServerPropertiesPath.
func IsServerPropertiesPath(relativePath string) bool {
	normalized := strings.ReplaceAll(relativePath, "\\", "/")
	normalized = leadingDotSlashRe.ReplaceAllString(normalized, "")
	return strings.ToLower(normalized) == "server.properties"
}

// ServerHasProxyInFront ports serverHasProxyInFront. proxyModeFallback is
// the server row's ProxyMode column (the caller already has it loaded, so
// this avoids a second server lookup for the DB-null case TS handles via
// `server?.proxyMode === true`).
func ServerHasProxyInFront(ctx context.Context, q *db.Queries, serverID string, proxyModeFallback bool) (bool, error) {
	count, err := q.CountServerRelationsForChild(ctx, serverID)
	if err != nil {
		return false, err
	}
	if count > 0 {
		return true, nil
	}
	return proxyModeFallback, nil
}

// ShouldRejectOnlineModeBehindProxy ports rejectOnlineModeBehindProxy's
// decision; the caller (route) emits the ONLINE_MODE_BLOCKED response.
func ShouldRejectOnlineModeBehindProxy(
	ctx context.Context,
	q *db.Queries,
	serverID string,
	proxyModeFallback bool,
	relativePath, content, encoding string,
) (bool, error) {
	if encoding != "utf-8" || !IsServerPropertiesPath(relativePath) {
		return false, nil
	}
	if !PropertiesRequestsOnlineModeTrue(content) {
		return false, nil
	}
	return ServerHasProxyInFront(ctx, q, serverID, proxyModeFallback)
}
