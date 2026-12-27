package plugins

import (
	"context"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/common"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/plugins/compat"
)

// CacheStatus mirrors PluginPackageStatus from TS fetch.ts.
type CacheStatus struct {
	Enabled                bool             `json:"enabled"`
	PinnedVersion          string           `json:"pinnedVersion"`
	Tracking               string           `json:"tracking"`
	SelectedVersion        string           `json:"selectedVersion"`
	LatestRemoteVersion    *string          `json:"latestRemoteVersion"`
	LastCheckedAt          *string          `json:"lastCheckedAt,omitempty"`
	GithubRepo             string           `json:"githubRepo"`
	TokenConfigured        bool             `json:"tokenConfigured"`
	CachePath              string           `json:"cachePath"`
	CachedVersions         []string         `json:"cachedVersions"`
	CachedVersionSummaries []map[string]any `json:"cachedVersionSummaries"`
	CachedFiles            []map[string]any `json:"cachedFiles"`
	RemoteAssets           []map[string]any `json:"remoteAssets"`
	RemoteError            *string          `json:"remoteError"`
}

func (s *Service) pluginsEnabled(ctx context.Context) bool {
	return s.settings.GetBool(ctx, "aero.plugins.enabled", true)
}

func (s *Service) listCachedVersions(packageID PackageID) ([]string, []map[string]any, []map[string]any) {
	seg, err := safeSegment(string(packageID), "package id")
	if err != nil {
		return nil, nil, nil
	}
	root, err := containedUnder(s.cacheRoot(), seg)
	if err != nil {
		return nil, nil, nil
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		return nil, nil, nil
	}
	versions := make([]string, 0)
	summaries := make([]map[string]any, 0)
	files := make([]map[string]any, 0)
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		ver := e.Name()
		versions = append(versions, ver)
		verDir := filepath.Join(root, ver)
		var jarCount int
		_ = filepath.WalkDir(verDir, func(path string, d os.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return nil
			}
			if strings.HasSuffix(strings.ToLower(d.Name()), ".jar") {
				jarCount++
				info, _ := d.Info()
				size := int64(0)
				if info != nil {
					size = info.Size()
				}
				files = append(files, map[string]any{
					"version": ver, "name": d.Name(), "size": size,
				})
			}
			return nil
		})
		summaries = append(summaries, map[string]any{"version": ver, "jarCount": jarCount})
	}
	sort.Slice(versions, func(i, j int) bool {
		if cmp := compat.CompareVersions(versions[i], versions[j]); cmp != 0 {
			return cmp > 0
		}
		return versions[i] > versions[j]
	})
	return versions, summaries, files
}

// GetCacheStatus ports getPluginCacheStatus.
func (s *Service) GetCacheStatus(ctx context.Context, packageID PackageID) (CacheStatus, *common.ServiceError) {
	pkg := GetPackage(string(packageID))
	if pkg == nil {
		return CacheStatus{}, common.Err("Unknown plugin package", "PLUGIN_UNKNOWN")
	}
	enabled := s.pluginsEnabled(ctx)
	pin, _ := s.resolvePinnedVersion(ctx, *pkg)
	repo, _ := s.resolveRepo(ctx, *pkg)
	versions, summaries, files := s.listCachedVersions(packageID)
	selected := pin
	if selected == "" && len(versions) > 0 {
		selected = versions[0]
	}
	tracking := "latest"
	if pin != "" {
		tracking = "pinned"
	}
	status := CacheStatus{
		Enabled: enabled, PinnedVersion: pin, Tracking: tracking, SelectedVersion: selected,
		GithubRepo: repo, TokenConfigured: s.token != "",
		CachePath:      filepath.Join(s.cacheRoot(), string(packageID)),
		CachedVersions: emptyStringSlice(versions), CachedVersionSummaries: emptyMapSlice(summaries),
		CachedFiles: emptyMapSlice(files), RemoteAssets: []map[string]any{},
	}
	if pkg.Availability == "available" && repo != "" {
		ghCtx, cancel := context.WithTimeout(ctx, 8*time.Second)
		defer cancel()
		release, svcErr := s.fetchRelease(ghCtx, repo, pin)
		if svcErr != nil {
			msg := svcErr.Message
			status.RemoteError = &msg
		} else {
			ver := strings.TrimPrefix(strings.TrimPrefix(release.TagName, "v"), "V")
			status.LatestRemoteVersion = &ver
			if pin == "" {
				status.SelectedVersion = ver
			}
		}
	}
	if rec, ok := s.GetUpdateCheckRecord(string(packageID)); ok {
		ts := rec.LastCheckedAt
		status.LastCheckedAt = &ts
		if status.LatestRemoteVersion == nil && rec.LatestRemoteVersion != "" {
			v := rec.LatestRemoteVersion
			status.LatestRemoteVersion = &v
		}
	}
	return status, nil
}

func emptyStringSlice(v []string) []string {
	if v == nil {
		return []string{}
	}
	return v
}

func emptyMapSlice(v []map[string]any) []map[string]any {
	if v == nil {
		return []map[string]any{}
	}
	return v
}

// DeleteCachedVersion ports deleteCachedPluginVersion.
func (s *Service) DeleteCachedVersion(packageID PackageID, version string) (map[string]any, *common.ServiceError) {
	if GetPackage(string(packageID)) == nil {
		return nil, common.Err("Unknown plugin package", "PLUGIN_UNKNOWN")
	}
	version = strings.TrimSpace(version)
	if version == "" || version == "." || version == ".." || strings.Contains(version, "..") || strings.ContainsAny(version, `/\`+"\x00") {
		return nil, common.Err("Invalid version", "PLUGIN_CACHE_VERSION_INVALID")
	}
	pkgRoot := filepath.Clean(filepath.Join(s.cacheRoot(), string(packageID)))
	dir := filepath.Clean(filepath.Join(pkgRoot, version))
	if dir == pkgRoot || !strings.HasPrefix(dir, pkgRoot+string(filepath.Separator)) {
		return nil, common.Err("Invalid version", "PLUGIN_CACHE_VERSION_INVALID")
	}
	if _, err := os.Stat(dir); os.IsNotExist(err) {
		return nil, common.Err("Cached version not found", "PLUGIN_CACHE_NOT_FOUND")
	}
	if err := os.RemoveAll(dir); err != nil {
		return nil, common.Err("Failed to delete cached version", "PLUGIN_CACHE_DELETE_ERROR")
	}
	return map[string]any{"packageId": packageID, "version": version}, nil
}

// ClearCache ports clearPluginCache.
func (s *Service) ClearCache(ctx context.Context, packageID PackageID, mode string) (map[string]any, *common.ServiceError) {
	pkg := GetPackage(string(packageID))
	if pkg == nil {
		return nil, common.Err("Unknown plugin package", "PLUGIN_UNKNOWN")
	}
	mode = strings.ToLower(strings.TrimSpace(mode))
	if mode != "unused" && mode != "all" {
		return nil, common.Err("Query mode must be unused or all", "PLUGIN_CACHE_MODE_INVALID")
	}
	pin, _ := s.resolvePinnedVersion(ctx, *pkg)
	versions, _, _ := s.listCachedVersions(packageID)
	kept := pin
	if kept == "" && len(versions) > 0 {
		kept = versions[0]
	}
	deleted := []string{}
	for _, ver := range versions {
		if mode == "unused" && ver == kept {
			continue
		}
		dir := filepath.Join(s.cacheRoot(), string(packageID), ver)
		if err := os.RemoveAll(dir); err != nil {
			return nil, common.Err("Failed to clear plugin cache", "PLUGIN_CACHE_CLEAR_ERROR")
		}
		deleted = append(deleted, ver)
	}
	if mode == "all" {
		kept = ""
	}
	return map[string]any{
		"packageId": packageID, "mode": mode, "keptVersion": kept, "deletedVersions": deleted,
	}, nil
}
