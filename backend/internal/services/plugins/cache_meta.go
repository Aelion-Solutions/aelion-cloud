package plugins

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/common"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/plugins/compat"
)

func shouldUseOfflineFallback(svcErr *common.ServiceError) bool {
	if svcErr == nil {
		return false
	}
	switch svcErr.Code {
	case "AERO_GITHUB_AUTH", "FORGEJO_AUTH", "MAVEN_AUTH",
		"AERO_RELEASE_NOT_FOUND", "PLUGIN_RELEASE_NOT_FOUND",
		"PLUGIN_VALIDATION":
		return false
	default:
		return true
	}
}

const releaseMetadataTTL = 15 * time.Minute

type releaseCacheEntry struct {
	release   ghRelease
	fetchedAt time.Time
}

type mavenVersionCacheEntry struct {
	version   string
	fetchedAt time.Time
}

type artifactLockEntry struct {
	mu   sync.Mutex
	refs int
}

func (s *Service) now() time.Time {
	if s.nowFn != nil {
		return s.nowFn()
	}
	return time.Now()
}

func (s *Service) getCachedRelease(key string) (ghRelease, bool) {
	s.metaMu.RLock()
	entry, ok := s.releaseCache[key]
	s.metaMu.RUnlock()
	if !ok {
		return ghRelease{}, false
	}
	if s.now().Sub(entry.fetchedAt) >= releaseMetadataTTL {
		return ghRelease{}, false
	}
	return entry.release, true
}

func (s *Service) setCachedRelease(key string, rel ghRelease) {
	s.metaMu.Lock()
	if s.releaseCache == nil {
		s.releaseCache = make(map[string]releaseCacheEntry)
	}
	s.releaseCache[key] = releaseCacheEntry{release: rel, fetchedAt: s.now()}
	s.metaMu.Unlock()
}

func (s *Service) invalidateReleaseCachePrefix(prefix string) {
	s.metaMu.Lock()
	for k := range s.releaseCache {
		if prefix == "" || strings.HasPrefix(k, prefix) {
			delete(s.releaseCache, k)
		}
	}
	s.metaMu.Unlock()
}

func (s *Service) getCachedMavenVersion(key string) (string, bool) {
	s.metaMu.RLock()
	entry, ok := s.mavenVersionCache[key]
	s.metaMu.RUnlock()
	if !ok {
		return "", false
	}
	if s.now().Sub(entry.fetchedAt) >= releaseMetadataTTL {
		return "", false
	}
	return entry.version, true
}

func (s *Service) setCachedMavenVersion(key, version string) {
	s.metaMu.Lock()
	if s.mavenVersionCache == nil {
		s.mavenVersionCache = make(map[string]mavenVersionCacheEntry)
	}
	s.mavenVersionCache[key] = mavenVersionCacheEntry{version: version, fetchedAt: s.now()}
	s.metaMu.Unlock()
}

func (s *Service) invalidateMavenCachePrefix(prefix string) {
	s.metaMu.Lock()
	for k := range s.mavenVersionCache {
		if prefix == "" || strings.HasPrefix(k, prefix) {
			delete(s.mavenVersionCache, k)
		}
	}
	s.metaMu.Unlock()
}

// InvalidateMetadataCache clears in-memory release metadata caches for a custom
// source (or all sources when src == nil).
func (s *Service) invalidateCustomSourceMetadata(src *CustomSource) {
	if src == nil {
		s.invalidateReleaseCachePrefix("")
		s.invalidateMavenCachePrefix("")
		return
	}
	norm := NormalizeCustomSource(*src)
	switch norm.Provider {
	case ProviderForgejo:
		s.invalidateReleaseCachePrefix("fj:" + norm.BaseURL + ":" + norm.Repo + ":")
	case ProviderMaven:
		groupPath := strings.ReplaceAll(norm.GroupID, ".", "/")
		s.invalidateMavenCachePrefix("mv:" + norm.MavenRepoURL + ":" + groupPath + ":")
	default:
		s.invalidateReleaseCachePrefix("gh:" + norm.GithubRepo + ":")
	}
}

func (s *Service) withArtifactLock(key string, fn func()) {
	s.artifactLockMu.Lock()
	if s.artifactLocks == nil {
		s.artifactLocks = make(map[string]*artifactLockEntry)
	}
	entry := s.artifactLocks[key]
	if entry == nil {
		entry = &artifactLockEntry{}
		s.artifactLocks[key] = entry
	}
	entry.refs++
	s.artifactLockMu.Unlock()

	entry.mu.Lock()
	defer func() {
		entry.mu.Unlock()
		s.artifactLockMu.Lock()
		entry.refs--
		if entry.refs == 0 && s.artifactLocks[key] == entry {
			delete(s.artifactLocks, key)
		}
		s.artifactLockMu.Unlock()
	}()
	fn()
}

// writeFileAtomic writes data to a temporary file inside dir and atomically
// renames it into abs so concurrent readers never observe partial JARs.
func writeFileAtomic(dir, abs string, data []byte) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".tmp-plugin-*")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Chmod(0o644); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpPath, abs); err != nil {
		return err
	}
	cleanup = false
	return nil
}

func (s *Service) candidateOfflineVersions(packageID PackageID, pin string) []string {
	cleanPin := strings.TrimPrefix(strings.TrimSpace(pin), "v")
	if cleanPin != "" {
		return []string{cleanPin}
	}
	versions, _, _ := s.listCachedVersions(packageID)
	return versions
}

func findCachedJarByPrefix(dir, prefix string) (filename, abs string, size int64, ok bool) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return "", "", 0, false
	}
	type candidate struct {
		name string
		size int64
	}
	var matches []candidate
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		name := e.Name()
		lower := strings.ToLower(name)
		if !strings.HasPrefix(name, prefix) || !strings.HasSuffix(lower, ".jar") {
			continue
		}
		if strings.Contains(lower, "-sources") || strings.Contains(lower, "-javadoc") {
			continue
		}
		info, err := e.Info()
		if err != nil || info.Size() <= 0 {
			continue
		}
		matches = append(matches, candidate{name: name, size: info.Size()})
	}
	if len(matches) == 0 {
		return "", "", 0, false
	}
	sort.Slice(matches, func(i, j int) bool {
		vi := strings.TrimSuffix(strings.TrimPrefix(matches[i].name, prefix), ".jar")
		vj := strings.TrimSuffix(strings.TrimPrefix(matches[j].name, prefix), ".jar")
		if cmp := compat.CompareVersions(vi, vj); cmp != 0 {
			return cmp > 0
		}
		return matches[i].name > matches[j].name
	})
	best := matches[0]
	fullPath, err := containedUnder(dir, best.name)
	if err != nil {
		return "", "", 0, false
	}
	return best.name, fullPath, best.size, true
}

func (s *Service) resolveOfflineBuiltinArtifact(pkg *Package, pin, software, mcVersion string, kind ArtifactKind) *CachedArtifact {
	versions := s.candidateOfflineVersions(pkg.ID, pin)
	for _, ver := range versions {
		dir, err := containedUnder(s.cacheRoot(), string(pkg.ID), ver)
		if err != nil {
			continue
		}
		assetPrefix := pkg.AssetPrefixes[kind]
		if pkg.Compat != nil {
			compatPath, pathErr := containedUnder(dir, pkg.Compat.AssetName)
			if pathErr == nil {
				if raw, readErr := os.ReadFile(compatPath); readErr == nil && len(strings.TrimSpace(string(raw))) > 0 {
					if matrix, parseErr := compat.ParseCompatMatrix(string(raw), pkg.Compat.Product); parseErr == nil {
						switch pkg.ID {
						case PackageAero:
							if res, fail := compat.ResolveAeroArtifact(software, mcVersion, matrix); fail == nil && res.AssetPrefix != "" {
								assetPrefix = res.AssetPrefix
							}
						case PackageSigns:
							if res, fail := compat.ResolveSignsArtifact(software, mcVersion, matrix); fail == nil && res.AssetPrefix != "" {
								assetPrefix = res.AssetPrefix
							}
						}
					}
				}
			}
		}
		if assetPrefix == "" {
			continue
		}
		if filename, abs, size, ok := findCachedJarByPrefix(dir, assetPrefix); ok {
			return &CachedArtifact{
				PackageID:             pkg.ID,
				Version:               ver,
				Kind:                  kind,
				Filename:              filename,
				AbsolutePath:          abs,
				Size:                  size,
				DegradedCacheFallback: true,
			}
		}
	}
	return nil
}

func (s *Service) resolveOfflineCustomArtifact(packageID PackageID, pin, software, prefix string) *CachedArtifact {
	kind := ArtifactKind(strings.ToLower(software))
	versions := s.candidateOfflineVersions(packageID, pin)
	for _, ver := range versions {
		dir, err := containedUnder(s.cacheRoot(), string(packageID), ver)
		if err != nil {
			continue
		}
		if filename, abs, size, ok := findCachedJarByPrefix(dir, prefix); ok {
			return &CachedArtifact{
				PackageID:             packageID,
				Version:               ver,
				Kind:                  kind,
				Filename:              filename,
				AbsolutePath:          abs,
				Size:                  size,
				DegradedCacheFallback: true,
			}
		}
	}
	return nil
}

func (s *Service) resolveOfflineMavenArtifact(packageID PackageID, pin, software, artifactID, classifier string) *CachedArtifact {
	kind := ArtifactKind(strings.ToLower(software))
	versions := s.candidateOfflineVersions(packageID, pin)
	for _, ver := range versions {
		rawFilename := fmt.Sprintf("%s-%s.jar", artifactID, ver)
		if classifier != "" {
			rawFilename = fmt.Sprintf("%s-%s-%s.jar", artifactID, ver, classifier)
		}
		dir, abs, err := s.cacheArtifactPaths(packageID, ver, rawFilename)
		if err != nil {
			continue
		}
		_ = dir
		if st, statErr := os.Stat(abs); statErr == nil && st.Size() > 0 {
			return &CachedArtifact{
				PackageID:             packageID,
				Version:               ver,
				Kind:                  kind,
				Filename:              filepath.Base(abs),
				AbsolutePath:          abs,
				Size:                  st.Size(),
				DegradedCacheFallback: true,
			}
		}
	}
	return nil
}
