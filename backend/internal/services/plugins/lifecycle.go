package plugins

import (
	"context"
	"encoding/json"
	"os"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/controls"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/common"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/plugins/compat"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

const (
	pluginInventoryScanTimeout = 15 * time.Second
	pluginInventoryConcurrency = 8
)

// PluginUpdateRecord stores the latest check result for a built-in package or custom source.
type PluginUpdateRecord struct {
	ID                  string `json:"id"`
	Kind                string `json:"kind"` // "builtin" | "custom"
	CurrentVersion      string `json:"currentVersion,omitempty"`
	PinnedVersion       string `json:"pinnedVersion,omitempty"`
	LatestRemoteVersion string `json:"latestRemoteVersion,omitempty"`
	UpdateAvailable     bool   `json:"updateAvailable"`
	Prefetched          bool   `json:"prefetched,omitempty"`
	LastCheckedAt       string `json:"lastCheckedAt"`
	Error               string `json:"error,omitempty"`
}

// UpdateCheckSummary is returned by POST /api/plugins/check-updates and the 6h loop.
type UpdateCheckSummary struct {
	CheckedAt        string               `json:"checkedAt"`
	UpdatesAvailable int                  `json:"updatesAvailable"`
	Packages         []PluginUpdateRecord `json:"packages"`
	CustomSources    []PluginUpdateRecord `json:"customSources"`
}

// PackagePinResult is returned by PUT /api/plugins/aelion/{packageId}/pin.
type PackagePinResult struct {
	PackageID     PackageID `json:"packageId"`
	PinnedVersion string    `json:"pinnedVersion"`
	Tracking      string    `json:"tracking"`
}

// PackageScopeResult is returned by PUT /api/plugins/aelion/{packageId}/scope.
type PackageScopeResult struct {
	PackageID PackageID   `json:"packageId"`
	Scope     PluginScope `json:"scope"`
}

// RollbackInput configures POST /api/plugins/{id}/rollback.
type RollbackInput struct {
	TargetVersion         string `json:"targetVersion,omitempty"`
	RolloutAffectedGroups bool   `json:"rolloutAffectedGroups,omitempty"`
}

// RollbackGroupAction summarizes the action taken on one affected group during rollback.
type RollbackGroupAction struct {
	GroupID   string `json:"groupId"`
	GroupName string `json:"groupName,omitempty"`
	Action    string `json:"action"` // "gradual_rollout" | "synced" | "skipped" | "failed"
	Error     string `json:"error,omitempty"`
}

// RollbackResult is returned by POST /api/plugins/{id}/rollback.
type RollbackResult struct {
	ID              string                `json:"id"`
	Kind            string                `json:"kind"` // "builtin" | "custom"
	PreviousVersion string                `json:"previousVersion,omitempty"`
	TargetVersion   string                `json:"targetVersion"`
	PinnedVersion   string                `json:"pinnedVersion"`
	AffectedGroups  []RollbackGroupAction `json:"affectedGroups"`
}

// RolloutGroupFunc is an optional callback injected by routes to trigger a
// gradual rollout on an affected group after rolling back a plugin pin.
type RolloutGroupFunc func(ctx context.Context, groupID string) (triggered bool, err error)

// InventoryPluginEntry matches the locked GET /api/plugins/inventory item contract.
type InventoryPluginEntry struct {
	Filename        string `json:"filename"`
	Name            string `json:"name,omitempty"`
	Version         string `json:"version,omitempty"`
	SHA256          string `json:"sha256"`
	SizeBytes       int64  `json:"sizeBytes"`
	ExpectedVersion string `json:"expectedVersion,omitempty"`
	Drifted         bool   `json:"drifted"`
}

// ServerPluginInventory matches one server entry in GET /api/plugins/inventory.
type ServerPluginInventory struct {
	ServerID   string                 `json:"serverId"`
	ServerName string                 `json:"serverName"`
	NodeID     string                 `json:"nodeId"`
	Plugins    []InventoryPluginEntry `json:"plugins"`
}

// FleetPluginInventory is the exact payload under data for GET /api/plugins/inventory.
type FleetPluginInventory struct {
	Servers []ServerPluginInventory `json:"servers"`
}

// InventoryFilter narrows GET /api/plugins/inventory by nodeId and/or serverId.
type InventoryFilter struct {
	NodeID   string
	ServerID string
}

var pluginLogSanitizer = strings.NewReplacer("\r", "", "\n", "")

func sanitizePluginLog(s string) string {
	return pluginLogSanitizer.Replace(strings.TrimSpace(s))
}

// LastUpdateCheckAt returns the timestamp of the last full plugin update check.
func (s *Service) LastUpdateCheckAt() time.Time {
	s.updateMu.RLock()
	defer s.updateMu.RUnlock()
	return s.lastFullCheckAt
}

// GetUpdateCheckRecord returns the most recently recorded update check entry for key.
func (s *Service) GetUpdateCheckRecord(key string) (PluginUpdateRecord, bool) {
	s.updateMu.RLock()
	defer s.updateMu.RUnlock()
	if s.updateChecks == nil {
		return PluginUpdateRecord{}, false
	}
	rec, ok := s.updateChecks[key]
	return rec, ok
}

func (s *Service) storeUpdateCheckRecord(key string, rec PluginUpdateRecord) {
	s.updateMu.Lock()
	if s.updateChecks == nil {
		s.updateChecks = make(map[string]PluginUpdateRecord)
	}
	s.updateChecks[key] = rec
	s.updateMu.Unlock()
}

// SetPackagePin pins a built-in Aelion plugin package to an explicit version,
// or unpins it to track latest when version is empty.
func (s *Service) SetPackagePin(ctx context.Context, packageID PackageID, version, actorID string) (PackagePinResult, *common.ServiceError) {
	pkg := GetPackage(string(packageID))
	if pkg == nil {
		return PackagePinResult{}, common.Err("Unknown plugin package", "PLUGIN_UNKNOWN")
	}
	clean := strings.TrimPrefix(strings.TrimSpace(version), "v")
	if clean != "" {
		if err := validateVersionSegment(clean); err != nil {
			return PackagePinResult{}, common.Err(err.Error(), "VALIDATION_ERROR")
		}
	}

	key := "plugins." + string(pkg.ID) + ".pluginVersion"
	if pkg.ID == PackageAero {
		key = "aero.pluginVersion"
	}
	if err := s.settings.Set(ctx, key, clean, actorID); err != nil {
		return PackagePinResult{}, common.Err("Failed to update plugin pin", "UPDATE_ERROR")
	}
	if repo, err := s.resolveRepo(ctx, *pkg); err == nil && repo != "" {
		s.invalidateReleaseCachePrefix("gh:" + normalizeGithubRepo(repo) + ":")
	}

	tracking := "latest"
	if clean != "" {
		tracking = "pinned"
	}
	return PackagePinResult{
		PackageID:     pkg.ID,
		PinnedVersion: clean,
		Tracking:      tracking,
	}, nil
}

// SetPackageScope updates the declarative PluginScope for a built-in package.
func (s *Service) SetPackageScope(ctx context.Context, packageID PackageID, scope PluginScope, actorID string) (PackageScopeResult, *common.ServiceError) {
	pkg := GetPackage(string(packageID))
	if pkg == nil {
		return PackageScopeResult{}, common.Err("Unknown plugin package", "PLUGIN_UNKNOWN")
	}
	if pkg.ModuleOnly {
		return PackageScopeResult{}, errModuleOnly
	}
	if strings.TrimSpace(scope.Mode) == "" {
		return PackageScopeResult{}, common.Err("Plugin scope mode is required (global, scoped, or manual)", "VALIDATION_ERROR")
	}
	if err := ValidatePluginScope(scope); err != nil {
		return PackageScopeResult{}, common.Err(err.Error(), "VALIDATION_ERROR")
	}
	norm := NormalizePluginScope(scope)
	key := "plugins." + string(pkg.ID) + ".scope"
	if err := s.settings.Set(ctx, key, norm, actorID); err != nil {
		return PackageScopeResult{}, common.Err("Failed to update plugin scope", "UPDATE_ERROR")
	}
	return PackageScopeResult{
		PackageID: pkg.ID,
		Scope:     norm,
	}, nil
}

// RollbackPlugin re-pins a built-in package or custom source to a previous
// cached version on disk (or explicit targetVersion) and optionally triggers
// gradual rollout / group sync across affected groups.
func (s *Service) RollbackPlugin(
	ctx context.Context,
	id string,
	input RollbackInput,
	actorID string,
	rolloutFn RolloutGroupFunc,
) (RollbackResult, *common.ServiceError) {
	trimmedID := strings.TrimSpace(id)
	pkg := GetPackage(trimmedID)
	var custom *CustomSource
	if pkg == nil {
		custom = s.GetCustomSource(ctx, trimmedID)
	}
	if pkg == nil && custom == nil {
		return RollbackResult{}, common.Err("Unknown plugin package or custom source", "PLUGIN_UNKNOWN")
	}

	kind := "builtin"
	var cacheID PackageID
	currentPin := ""
	var scope PluginScope
	if pkg != nil {
		cacheID = pkg.ID
		currentPin, _ = s.resolvePinnedVersion(ctx, *pkg)
		scope = s.GetPackageScope(ctx, pkg.ID)
	} else {
		kind = "custom"
		cacheID = PackageID("custom-" + custom.ID)
		currentPin = custom.PinnedVersion
		scope = EffectiveCustomScope(*custom)
	}

	cachedVersions, _, _ := s.listCachedVersions(cacheID)
	currentSelected := currentPin
	if currentSelected == "" && len(cachedVersions) > 0 {
		currentSelected = cachedVersions[0]
	}

	target := strings.TrimPrefix(strings.TrimSpace(input.TargetVersion), "v")
	if target != "" {
		if err := validateVersionSegment(target); err != nil {
			return RollbackResult{}, common.Err(err.Error(), "VALIDATION_ERROR")
		}
		if !containsExact(cachedVersions, target) {
			return RollbackResult{}, common.Err("Target version is not cached on disk", "PLUGIN_CACHE_NOT_FOUND")
		}
	} else {
		for _, ver := range cachedVersions {
			if ver != currentSelected {
				target = ver
				break
			}
		}
		if target == "" {
			return RollbackResult{}, common.Err("No previous cached version available for rollback", "NO_PREVIOUS_VERSION")
		}
	}

	if pkg != nil {
		if _, svcErr := s.SetPackagePin(ctx, pkg.ID, target, actorID); svcErr != nil {
			return RollbackResult{}, svcErr
		}
	} else {
		updated := *custom
		updated.PinnedVersion = target
		if _, svcErr := s.UpdateCustomSource(ctx, custom.ID, updated, false, false, actorID); svcErr != nil {
			return RollbackResult{}, svcErr
		}
	}

	affected := make([]RollbackGroupAction, 0)
	if input.RolloutAffectedGroups && s.q != nil {
		affected = s.rolloutAffectedGroupsAfterRollback(ctx, pkg, custom, scope, rolloutFn)
	}

	return RollbackResult{
		ID:              trimmedID,
		Kind:            kind,
		PreviousVersion: currentSelected,
		TargetVersion:   target,
		PinnedVersion:   target,
		AffectedGroups:  affected,
	}, nil
}

func (s *Service) rolloutAffectedGroupsAfterRollback(
	ctx context.Context,
	pkg *Package,
	custom *CustomSource,
	scope PluginScope,
	rolloutFn RolloutGroupFunc,
) []RollbackGroupAction {
	groups, err := s.q.ListServerGroups(ctx, nil)
	if err != nil {
		return []RollbackGroupAction{}
	}
	actions := make([]RollbackGroupAction, 0)
	for _, grp := range groups {
		tags := make([]string, 0)
		if grpTags, tErr := s.q.ListTagsForGroup(ctx, grp.ID); tErr == nil {
			for _, t := range grpTags {
				tags = append(tags, t.ID, t.Name)
			}
		}
		target := ScopeTarget{
			GroupID:   grp.ID,
			GroupType: string(grp.Type),
			Tags:      cleanScopeSlice(tags, false),
		}
		if !MatchesScope(scope, target) {
			continue
		}

		action := RollbackGroupAction{GroupID: grp.ID, GroupName: grp.Name}
		if rolloutFn != nil {
			triggered, rErr := rolloutFn(ctx, grp.ID)
			if rErr == nil && triggered {
				action.Action = "gradual_rollout"
				actions = append(actions, action)
				continue
			}
		}

		if custom != nil {
			if syncRes, syncErr := s.SyncCustomSourceToGroup(ctx, custom.ID, grp.ID); syncErr != nil {
				action.Action = "failed"
				action.Error = syncErr.Message
			} else if syncRes.Failed > 0 && syncRes.Installed == 0 {
				action.Action = "failed"
				action.Error = "Failed to sync rolled-back plugin to group servers"
			} else {
				action.Action = "synced"
			}
		} else if pkg != nil {
			if errMsg := s.syncBuiltinPackageToGroup(ctx, pkg.ID, grp.ID); errMsg != "" {
				action.Action = "failed"
				action.Error = errMsg
			} else {
				action.Action = "synced"
			}
		} else {
			action.Action = "skipped"
		}
		actions = append(actions, action)
	}
	return actions
}

func (s *Service) syncBuiltinPackageToGroup(ctx context.Context, pkgID PackageID, groupID string) string {
	gid := groupID
	serverIDs, err := s.q.ListServerIDsInGroup(ctx, &gid)
	if err != nil {
		return "Failed to list group servers"
	}
	var lastErr string
	for _, srvID := range serverIDs {
		if _, _, _, svcErr := s.InstallJarOnDaemon(ctx, srvID, pkgID); svcErr != nil && svcErr != errManagedByList && svcErr != errModuleOnly {
			lastErr = svcErr.Message
		}
	}
	return lastErr
}

// CheckForUpdates queries configured built-in packages and enabled custom
// sources for their latest remote versions, records latestRemoteVersion +
// lastCheckedAt, and optionally prefetches when autoPrefetch is enabled.
func (s *Service) CheckForUpdates(ctx context.Context, autoPrefetch bool) UpdateCheckSummary {
	now := s.now().UTC()
	checkedAt := now.Format(time.RFC3339)

	if !autoPrefetch && s.settings != nil {
		autoPrefetch = s.settings.GetBool(ctx, "plugins.autoPrefetchUpdates", false)
	}

	pkgs := ListInstallablePackages()
	sort.Slice(pkgs, func(i, j int) bool { return pkgs[i].ID < pkgs[j].ID })

	pkgRecords := make([]PluginUpdateRecord, 0, len(pkgs))
	updatesAvailable := 0
	for _, pkg := range pkgs {
		rec := s.checkBuiltinPackageUpdate(ctx, pkg, checkedAt, autoPrefetch)
		s.storeUpdateCheckRecord(string(pkg.ID), rec)
		if rec.UpdateAvailable {
			updatesAvailable++
		}
		pkgRecords = append(pkgRecords, rec)
	}

	sources := s.ListCustomSources(ctx)
	customRecords := make([]PluginUpdateRecord, 0, len(sources))
	for _, src := range sources {
		if !src.Enabled {
			continue
		}
		rec := s.checkCustomSourceUpdate(ctx, src, checkedAt, autoPrefetch)
		s.storeUpdateCheckRecord("custom:"+src.ID, rec)
		if rec.UpdateAvailable {
			updatesAvailable++
		}
		customRecords = append(customRecords, rec)
	}

	s.updateMu.Lock()
	s.lastFullCheckAt = now
	s.updateMu.Unlock()

	return UpdateCheckSummary{
		CheckedAt:        checkedAt,
		UpdatesAvailable: updatesAvailable,
		Packages:         pkgRecords,
		CustomSources:    customRecords,
	}
}

func (s *Service) checkBuiltinPackageUpdate(ctx context.Context, pkg Package, checkedAt string, autoPrefetch bool) PluginUpdateRecord {
	pin, _ := s.resolvePinnedVersion(ctx, pkg)
	cached, _, _ := s.listCachedVersions(pkg.ID)
	current := pin
	if current == "" && len(cached) > 0 {
		current = cached[0]
	}

	rec := PluginUpdateRecord{
		ID:             string(pkg.ID),
		Kind:           "builtin",
		CurrentVersion: current,
		PinnedVersion:  pin,
		LastCheckedAt:  checkedAt,
	}

	repo, err := s.resolveRepo(ctx, pkg)
	if err != nil || repo == "" {
		if err != nil {
			rec.Error = err.Error()
		}
		return rec
	}

	s.invalidateReleaseCachePrefix("gh:" + normalizeGithubRepo(repo) + ":")
	checkCtx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	rel, svcErr := s.fetchRelease(checkCtx, repo, "")
	if svcErr != nil {
		rec.Error = svcErr.Message
		return rec
	}

	latest := strings.TrimPrefix(strings.TrimPrefix(strings.TrimSpace(rel.TagName), "v"), "V")
	rec.LatestRemoteVersion = latest
	rec.UpdateAvailable = isRemoteVersionNewer(current, latest)
	if pkg.ModuleOnly && current == "" {
		// No server uses it, so there is nothing to update.
		rec.UpdateAvailable = false
	}
	if autoPrefetch && rec.UpdateAvailable && pin == "" {
		if _, pErr := s.PrefetchPackage(ctx, string(pkg.ID), nil); pErr == nil {
			rec.Prefetched = true
		}
	}
	return rec
}

func (s *Service) checkCustomSourceUpdate(ctx context.Context, src CustomSource, checkedAt string, autoPrefetch bool) PluginUpdateRecord {
	src = NormalizeCustomSource(src)
	cacheID := PackageID("custom-" + src.ID)
	cached, _, _ := s.listCachedVersions(cacheID)
	current := src.PinnedVersion
	if current == "" && len(cached) > 0 {
		current = cached[0]
	}

	rec := PluginUpdateRecord{
		ID:             src.ID,
		Kind:           "custom",
		CurrentVersion: current,
		PinnedVersion:  src.PinnedVersion,
		LastCheckedAt:  checkedAt,
	}

	s.invalidateCustomSourceMetadata(&src)
	checkCtx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()

	latest, svcErr := s.latestCustomSourceVersion(checkCtx, src)
	if svcErr != nil {
		rec.Error = svcErr.Message
		return rec
	}

	rec.LatestRemoteVersion = latest
	rec.UpdateAvailable = isRemoteVersionNewer(current, latest)
	if autoPrefetch && rec.UpdateAvailable && src.PinnedVersion == "" {
		if _, pErr := s.PrefetchCustomSource(ctx, src.ID); pErr == nil {
			rec.Prefetched = true
		}
	}
	return rec
}

// latestCustomSourceVersion asks the source for its newest release, whatever is pinned.
func (s *Service) latestCustomSourceVersion(ctx context.Context, src CustomSource) (string, *common.ServiceError) {
	src = NormalizeCustomSource(src)
	src.PinnedVersion = ""
	var (
		rel    ghRelease
		svcErr *common.ServiceError
	)
	switch src.Provider {
	case ProviderForgejo:
		rel, svcErr = s.fetchForgejoRelease(ctx, src, ResolveCustomToken(src, "", os.Getenv))
	case ProviderMaven:
		return s.fetchLatestMavenVersionForCheck(ctx, src)
	default:
		rel, svcErr = s.fetchReleaseWithToken(ctx, src.GithubRepo, "", ResolveCustomToken(src, s.token, os.Getenv))
	}
	if svcErr != nil {
		return "", svcErr
	}
	return strings.TrimPrefix(strings.TrimPrefix(strings.TrimSpace(rel.TagName), "v"), "V"), nil
}

func (s *Service) fetchLatestMavenVersionForCheck(ctx context.Context, src CustomSource) (string, *common.ServiceError) {
	baseParsed, err := s.validateCustomFetchURL(src.MavenRepoURL)
	if err != nil {
		return "", common.Err(err.Error(), "PLUGIN_VALIDATION")
	}
	authCfg := mavenAuthConfig(baseParsed.Host, src)
	groupPath := strings.ReplaceAll(src.GroupID, ".", "/")
	var artifactID string
	for _, aid := range src.Artifacts {
		if trimmed := strings.TrimSpace(aid); trimmed != "" {
			artifactID = trimmed
			break
		}
	}
	if artifactID == "" {
		return "", common.Err("No Maven artifact configured", "PLUGIN_VALIDATION")
	}
	return s.resolveMavenVersion(ctx, src, groupPath, artifactID, authCfg)
}

func isRemoteVersionNewer(current, latest string) bool {
	c := strings.TrimPrefix(strings.TrimSpace(current), "v")
	l := strings.TrimPrefix(strings.TrimSpace(latest), "v")
	if l == "" {
		return false
	}
	if c == "" {
		return true
	}
	return compat.CompareVersions(l, c) > 0
}

type expectedPluginMatcher struct {
	prefixes        []string
	names           []string
	expectedVersion string
}

func (s *Service) buildExpectedPluginMatchers(ctx context.Context) []expectedPluginMatcher {
	matchers := make([]expectedPluginMatcher, 0)

	for _, pkg := range ListInstallablePackages() {
		expected, _ := s.resolvePinnedVersion(ctx, pkg)
		if expected == "" {
			if rec, ok := s.GetUpdateCheckRecord(string(pkg.ID)); ok && rec.LatestRemoteVersion != "" {
				expected = rec.LatestRemoteVersion
			} else if cached, _, _ := s.listCachedVersions(pkg.ID); len(cached) > 0 {
				expected = cached[0]
			}
		}
		prefixes := make([]string, 0, len(pkg.AssetPrefixes)+1)
		if cp := JarCleanupPrefix(pkg.ID); cp != "" {
			prefixes = append(prefixes, strings.ToLower(cp))
		}
		for _, p := range pkg.AssetPrefixes {
			if p != "" {
				prefixes = append(prefixes, strings.ToLower(p))
			}
		}
		var names []string
		switch pkg.ID {
		case PackageAero:
			names = []string{"aelionaero", "aelion-aero", "aero"}
		case PackageSigns:
			names = []string{"aelionsigns", "aelion-signs"}
		case PackageNPCs:
			names = []string{"aelionnpcs", "aelion-npcs"}
		case PackageLuckPerms:
			names = []string{"aelion-luckperms"}
		case PackageParty:
			names = []string{"aelion-party"}
		case PackageProxy:
			names = []string{"aelion-proxy"}
		}
		matchers = append(matchers, expectedPluginMatcher{
			prefixes:        prefixes,
			names:           names,
			expectedVersion: strings.TrimPrefix(strings.TrimSpace(expected), "v"),
		})
	}

	for _, src := range s.ListCustomSources(ctx) {
		if !src.Enabled {
			continue
		}
		expected := src.PinnedVersion
		if expected == "" {
			if rec, ok := s.GetUpdateCheckRecord("custom:" + src.ID); ok && rec.LatestRemoteVersion != "" {
				expected = rec.LatestRemoteVersion
			} else if cached, _, _ := s.listCachedVersions(PackageID("custom-" + src.ID)); len(cached) > 0 {
				expected = cached[0]
			}
		}
		prefixes := make([]string, 0)
		for _, p := range src.AssetPrefixes {
			if trimmed := strings.TrimSpace(p); trimmed != "" {
				prefixes = append(prefixes, strings.ToLower(trimmed))
			}
		}
		for _, p := range src.CleanupPrefix {
			if trimmed := strings.TrimSpace(p); trimmed != "" {
				prefixes = append(prefixes, strings.ToLower(trimmed))
			}
		}
		for _, aid := range src.Artifacts {
			if trimmed := strings.TrimSpace(aid); trimmed != "" {
				prefixes = append(prefixes, strings.ToLower(trimmed)+"-")
			}
		}
		names := []string{strings.ToLower(src.ID)}
		if src.DisplayName != "" {
			names = append(names, strings.ToLower(strings.ReplaceAll(src.DisplayName, " ", "")))
		}
		matchers = append(matchers, expectedPluginMatcher{
			prefixes:        prefixes,
			names:           names,
			expectedVersion: strings.TrimPrefix(strings.TrimSpace(expected), "v"),
		})
	}

	return matchers
}

func matchExpectedPluginVersion(entry InventoryPluginEntry, matchers []expectedPluginMatcher) (expected string, drifted bool) {
	lowerFile := strings.ToLower(strings.TrimSpace(entry.Filename))
	lowerName := strings.ToLower(strings.ReplaceAll(strings.TrimSpace(entry.Name), " ", ""))

	for _, m := range matchers {
		if m.expectedVersion == "" {
			continue
		}
		matched := false
		for _, p := range m.prefixes {
			if p != "" && strings.HasPrefix(lowerFile, p) {
				matched = true
				break
			}
		}
		if !matched && lowerName != "" {
			for _, n := range m.names {
				if n != "" && lowerName == n {
					matched = true
					break
				}
			}
		}
		if !matched {
			continue
		}
		installed := strings.TrimPrefix(strings.TrimSpace(entry.Version), "v")
		if installed == "" {
			return m.expectedVersion, true
		}
		return m.expectedVersion, !strings.EqualFold(installed, m.expectedVersion)
	}
	return "", false
}

// GetFleetPluginInventory queries connected daemons for live installed JARs
// across matching servers and flags version drift against expected Panel pins.
func (s *Service) GetFleetPluginInventory(ctx context.Context, filter InventoryFilter) (FleetPluginInventory, *common.ServiceError) {
	if s.q == nil {
		return FleetPluginInventory{Servers: []ServerPluginInventory{}}, nil
	}
	var params db.ListServersParams
	if nid := strings.TrimSpace(filter.NodeID); nid != "" {
		params.NodeID = &nid
	}
	srvs, err := s.q.ListServers(ctx, params)
	if err != nil {
		return FleetPluginInventory{}, common.Err("Failed to list servers", "FETCH_ERROR")
	}

	wantServerID := strings.TrimSpace(filter.ServerID)
	filtered := make([]db.Server, 0, len(srvs))
	for _, srv := range srvs {
		if wantServerID != "" && srv.ID != wantServerID {
			continue
		}
		filtered = append(filtered, srv)
	}

	matchers := s.buildExpectedPluginMatchers(ctx)
	results := make([]ServerPluginInventory, len(filtered))

	sem := make(chan struct{}, pluginInventoryConcurrency)
	var wg sync.WaitGroup
	for i, srv := range filtered {
		results[i] = ServerPluginInventory{
			ServerID:   srv.ID,
			ServerName: srv.Name,
			NodeID:     srv.NodeID,
			Plugins:    []InventoryPluginEntry{},
		}
		if s.nodes == nil || srv.NodeID == "" || !s.nodes.IsNodeConnected(srv.NodeID) {
			continue
		}

		wg.Add(1)
		sem <- struct{}{}
		go func(idx int, server db.Server) {
			defer wg.Done()
			defer func() { <-sem }()

			scanCtx, cancel := context.WithTimeout(ctx, pluginInventoryScanTimeout)
			defer cancel()
			res := s.nodes.RequestNodeControl(scanCtx, server.NodeID, controls.ScanServerPlugins(server.ID), pluginInventoryScanTimeout, true)
			if res == nil || !res.Success || len(res.Data) == 0 {
				return
			}
			var decoded struct {
				Plugins []InventoryPluginEntry `json:"plugins"`
			}
			if uErr := json.Unmarshal(res.Data, &decoded); uErr != nil {
				s.log.Warn("Failed to decode daemon plugin inventory payload",
					"serverId", sanitizePluginLog(server.ID), "error", sanitizePluginLog(uErr.Error()))
				return
			}
			for j := range decoded.Plugins {
				expected, drifted := matchExpectedPluginVersion(decoded.Plugins[j], matchers)
				decoded.Plugins[j].ExpectedVersion = expected
				decoded.Plugins[j].Drifted = drifted
			}
			if decoded.Plugins == nil {
				decoded.Plugins = []InventoryPluginEntry{}
			}
			results[idx].Plugins = decoded.Plugins
		}(i, srv)
	}
	wg.Wait()

	return FleetPluginInventory{Servers: results}, nil
}
