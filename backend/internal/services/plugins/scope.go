package plugins

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/common"
)

const (
	ScopeModeGlobal = "global"
	ScopeModeScoped = "scoped"
	ScopeModeManual = "manual"
)

// PluginScope declaratively controls which servers automatically receive a
// plugin JAR during provisioning / sync.
type PluginScope struct {
	Mode            string   `json:"mode"`
	GroupTypes      []string `json:"groupTypes,omitempty"`
	GroupIDs        []string `json:"groupIds,omitempty"`
	Tags            []string `json:"tags,omitempty"`
	ServerIDs       []string `json:"serverIds,omitempty"`
	ExcludeGroupIDs []string `json:"excludeGroupIds,omitempty"`
	ExcludeTags     []string `json:"excludeTags,omitempty"`
}

// ScopeTarget captures the attributes of a server evaluated against a PluginScope.
type ScopeTarget struct {
	ServerID  string
	GroupID   string
	GroupType string
	Tags      []string
}

// GroupPluginSyncRow summarizes syncing a custom plugin onto a single group member.
type GroupPluginSyncRow struct {
	ServerID string `json:"serverId"`
	Written  bool   `json:"written"`
	Skipped  bool   `json:"skipped,omitempty"`
	Filename string `json:"filename,omitempty"`
	Version  string `json:"version,omitempty"`
	Error    string `json:"error,omitempty"`
	Code     string `json:"code,omitempty"`
}

// GroupPluginSyncResult is returned by POST /api/plugins/custom/{sourceId}/sync-group/{groupId}.
type GroupPluginSyncResult struct {
	SourceID     string               `json:"sourceId"`
	GroupID      string               `json:"groupId"`
	TotalServers int                  `json:"totalServers"`
	Installed    int                  `json:"installed"`
	Skipped      int                  `json:"skipped"`
	Failed       int                  `json:"failed"`
	Results      []GroupPluginSyncRow `json:"results"`
}

// DefaultPackageScope returns the built-in default scope for a first-party package.
// Aero defaults to global; Signs defaults to scoped onto LOBBY groups.
func DefaultPackageScope(id PackageID) PluginScope {
	switch id {
	case PackageAero:
		return PluginScope{Mode: ScopeModeGlobal}
	case PackageSigns:
		return PluginScope{Mode: ScopeModeScoped, GroupTypes: []string{"LOBBY"}}
	case PackageNPCs:
		return PluginScope{Mode: ScopeModeScoped, GroupTypes: []string{"LOBBY"}}
	default:
		return PluginScope{Mode: ScopeModeManual}
	}
}

// NormalizePluginScope trims whitespace, normalizes mode, and removes blanks.
func NormalizePluginScope(scope PluginScope) PluginScope {
	mode := strings.ToLower(strings.TrimSpace(scope.Mode))
	if mode == "" {
		mode = ScopeModeManual
	}
	return PluginScope{
		Mode:            mode,
		GroupTypes:      cleanScopeSlice(scope.GroupTypes, true),
		GroupIDs:        cleanScopeSlice(scope.GroupIDs, false),
		Tags:            cleanScopeSlice(scope.Tags, false),
		ServerIDs:       cleanScopeSlice(scope.ServerIDs, false),
		ExcludeGroupIDs: cleanScopeSlice(scope.ExcludeGroupIDs, false),
		ExcludeTags:     cleanScopeSlice(scope.ExcludeTags, false),
	}
}

func cleanScopeSlice(in []string, upper bool) []string {
	if len(in) == 0 {
		return nil
	}
	seen := make(map[string]struct{}, len(in))
	out := make([]string, 0, len(in))
	for _, raw := range in {
		v := strings.TrimSpace(raw)
		if v == "" {
			continue
		}
		if upper {
			v = strings.ToUpper(v)
		}
		key := strings.ToLower(v)
		if _, dup := seen[key]; dup {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, v)
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// ValidatePluginScope validates the scope mode.
func ValidatePluginScope(scope PluginScope) error {
	mode := strings.ToLower(strings.TrimSpace(scope.Mode))
	switch mode {
	case "", ScopeModeGlobal, ScopeModeScoped, ScopeModeManual:
		return nil
	default:
		return fmt.Errorf("invalid plugin scope mode %q (expected global, scoped, or manual)", scope.Mode)
	}
}

// EffectiveCustomScope returns the declarative scope for a CustomSource,
// preserving backwards compatibility with legacy autoInstall boolean configs.
func EffectiveCustomScope(src CustomSource) PluginScope {
	if src.Scope != nil {
		return NormalizePluginScope(*src.Scope)
	}
	if src.AutoInstall {
		return PluginScope{Mode: ScopeModeGlobal}
	}
	return PluginScope{Mode: ScopeModeManual}
}

// MatchesScope evaluates whether target matches the declarative PluginScope.
func MatchesScope(scope PluginScope, target ScopeTarget) bool {
	norm := NormalizePluginScope(scope)
	if norm.Mode == ScopeModeManual {
		return false
	}
	if target.GroupID != "" && containsExact(norm.ExcludeGroupIDs, target.GroupID) {
		return false
	}
	if anyTagMatches(norm.ExcludeTags, target.Tags) {
		return false
	}
	if norm.Mode == ScopeModeGlobal {
		return true
	}
	if norm.Mode != ScopeModeScoped {
		return false
	}
	if target.ServerID != "" && containsExact(norm.ServerIDs, target.ServerID) {
		return true
	}
	if target.GroupID != "" && containsExact(norm.GroupIDs, target.GroupID) {
		return true
	}
	if target.GroupType != "" && containsFold(norm.GroupTypes, target.GroupType) {
		return true
	}
	if anyTagMatches(norm.Tags, target.Tags) {
		return true
	}
	return false
}

func containsExact(list []string, needle string) bool {
	for _, item := range list {
		if item == needle {
			return true
		}
	}
	return false
}

func containsFold(list []string, needle string) bool {
	for _, item := range list {
		if strings.EqualFold(item, needle) {
			return true
		}
	}
	return false
}

func anyTagMatches(candidates, targetTags []string) bool {
	if len(candidates) == 0 || len(targetTags) == 0 {
		return false
	}
	for _, want := range candidates {
		if containsFold(targetTags, want) {
			return true
		}
	}
	return false
}

// GetPackageScope resolves the effective scope for a built-in package, reading
// an optional override from system setting "plugins.<id>.scope".
func (s *Service) GetPackageScope(ctx context.Context, id PackageID) PluginScope {
	def := DefaultPackageScope(id)
	if s.settings == nil {
		return def
	}
	raw := s.settings.Get(ctx, "plugins."+string(id)+".scope")
	if raw == nil {
		return def
	}
	var encoded []byte
	switch v := raw.(type) {
	case string:
		encoded = []byte(strings.TrimSpace(v))
	case []byte:
		encoded = v
	default:
		var err error
		encoded, err = json.Marshal(raw)
		if err != nil {
			return def
		}
	}
	var parsed PluginScope
	if err := json.Unmarshal(encoded, &parsed); err != nil {
		return def
	}
	if err := ValidatePluginScope(parsed); err != nil || strings.TrimSpace(parsed.Mode) == "" {
		return def
	}
	return NormalizePluginScope(parsed)
}

func (s *Service) resolveScopeTarget(ctx context.Context, serverID string) (ScopeTarget, bool) {
	if s.q == nil {
		return ScopeTarget{ServerID: serverID}, false
	}
	server, err := s.q.GetServerByID(ctx, serverID)
	if err != nil {
		return ScopeTarget{ServerID: serverID}, false
	}
	target := ScopeTarget{ServerID: server.ID}
	tags := make([]string, 0)
	if srvTags, err := s.q.ListTagsForServer(ctx, server.ID); err == nil {
		for _, t := range srvTags {
			tags = append(tags, t.ID, t.Name)
		}
	}
	if server.GroupID != nil && strings.TrimSpace(*server.GroupID) != "" {
		gid := strings.TrimSpace(*server.GroupID)
		target.GroupID = gid
		if grp, err := s.q.GetServerGroupByID(ctx, gid); err == nil {
			target.GroupType = string(grp.Type)
		}
		if grpTags, err := s.q.ListTagsForGroup(ctx, gid); err == nil {
			for _, t := range grpTags {
				tags = append(tags, t.ID, t.Name)
			}
		}
	}
	target.Tags = cleanScopeSlice(tags, false)
	return target, true
}

// SyncCustomSourceToGroup installs a custom plugin source onto every compatible
// server in the specified group.
func (s *Service) SyncCustomSourceToGroup(ctx context.Context, sourceID, groupID string) (GroupPluginSyncResult, *common.ServiceError) {
	src := s.GetCustomSource(ctx, sourceID)
	if src == nil {
		return GroupPluginSyncResult{}, common.Err("Unknown custom plugin source", "PLUGIN_UNKNOWN")
	}
	if !src.Enabled {
		return GroupPluginSyncResult{}, common.Err("Custom plugin source is disabled", "PLUGIN_DISABLED")
	}
	if s.q == nil {
		return GroupPluginSyncResult{}, common.Err("Database unavailable", "FETCH_ERROR")
	}
	if _, err := s.q.GetServerGroupByID(ctx, groupID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return GroupPluginSyncResult{}, common.Err("Group not found", "NOT_FOUND")
		}
		return GroupPluginSyncResult{}, common.Err("Failed to load group", "FETCH_ERROR")
	}
	gid := groupID
	serverIDs, err := s.q.ListServerIDsInGroup(ctx, &gid)
	if err != nil {
		return GroupPluginSyncResult{}, common.Err("Failed to list group servers", "FETCH_ERROR")
	}
	res := GroupPluginSyncResult{
		SourceID:     src.ID,
		GroupID:      groupID,
		TotalServers: len(serverIDs),
		Results:      make([]GroupPluginSyncRow, 0, len(serverIDs)),
	}
	for _, srvID := range serverIDs {
		written, filename, version, svcErr := s.InstallCustomJarOnDaemon(ctx, srvID, src.ID)
		row := GroupPluginSyncRow{
			ServerID: srvID,
			Written:  written,
			Filename: filename,
			Version:  version,
		}
		switch {
		case svcErr != nil:
			row.Error = svcErr.Message
			row.Code = svcErr.Code
			res.Failed++
		case written:
			res.Installed++
		default:
			row.Skipped = true
			res.Skipped++
		}
		res.Results = append(res.Results, row)
	}
	return res, nil
}
