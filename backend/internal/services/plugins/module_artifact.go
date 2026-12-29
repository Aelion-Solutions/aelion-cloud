package plugins

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/common"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/plugins/compat"
)

const (
	moduleDescriptorName     = "aero-module.json"
	maxModuleDescriptorBytes = 256 << 10
	supportedModuleAPI       = 1

	settingModulesEnabled = "aero.modules.enabled"
	settingModuleVersions = "aero.modules.versions"
)

var (
	moduleIDRE  = regexp.MustCompile(`^[a-z][a-z0-9-]{0,31}$`)
	moduleVerRE = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._+-]{0,63}$`)
	moduleJarRE = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._+-]{0,127}\.jar$`)
)

// moduleDescriptor is aero-module.json inside a JAR.
type moduleDescriptor struct {
	ID        string            `json:"id"`
	Version   string            `json:"version"`
	ModuleAPI int               `json:"moduleApi"`
	MinAero   string            `json:"minAero"`
	Main      map[string]string `json:"main"`
}

type jarInfo struct {
	sha256     string
	descriptor *moduleDescriptor
	// plugins holds the plugin descriptors found in the JAR, such as plugin.yml.
	plugins map[string]bool
}

type jarInfoEntry struct {
	size    int64
	modTime time.Time
	info    jarInfo
}

// inspectJar hashes a cached JAR and reads its descriptors. The result is kept
// until the file changes.
func (s *Service) inspectJar(path string) (jarInfo, error) {
	st, err := os.Stat(path)
	if err != nil {
		return jarInfo{}, err
	}
	s.jarInfoMu.Lock()
	entry, ok := s.jarInfos[path]
	s.jarInfoMu.Unlock()
	if ok && entry.size == st.Size() && entry.modTime.Equal(st.ModTime()) {
		return entry.info, nil
	}

	info, err := readJarInfo(path, st.Size())
	if err != nil {
		return jarInfo{}, err
	}
	s.jarInfoMu.Lock()
	if s.jarInfos == nil {
		s.jarInfos = make(map[string]jarInfoEntry)
	}
	s.jarInfos[path] = jarInfoEntry{size: st.Size(), modTime: st.ModTime(), info: info}
	s.jarInfoMu.Unlock()
	return info, nil
}

func readJarInfo(path string, size int64) (jarInfo, error) {
	f, err := os.Open(path)
	if err != nil {
		return jarInfo{}, err
	}
	defer func() { _ = f.Close() }()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return jarInfo{}, err
	}
	info := jarInfo{sha256: hex.EncodeToString(h.Sum(nil)), plugins: map[string]bool{}}

	archive, err := zip.NewReader(f, size)
	if err != nil {
		return jarInfo{}, fmt.Errorf("not a JAR: %w", err)
	}
	for _, entry := range archive.File {
		switch entry.Name {
		case "plugin.yml", "paper-plugin.yml", "bungee.yml", "velocity-plugin.json":
			info.plugins[entry.Name] = true
		case moduleDescriptorName:
			if info.descriptor, err = readModuleDescriptor(entry); err != nil {
				return jarInfo{}, err
			}
		}
	}
	return info, nil
}

func readModuleDescriptor(entry *zip.File) (*moduleDescriptor, error) {
	r, err := entry.Open()
	if err != nil {
		return nil, err
	}
	defer func() { _ = r.Close() }()
	raw, err := readLimitedBody(r, maxModuleDescriptorBytes)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", moduleDescriptorName, err)
	}
	var d moduleDescriptor
	if err := json.Unmarshal(raw, &d); err != nil {
		return nil, fmt.Errorf("%s: %w", moduleDescriptorName, err)
	}
	return &d, nil
}

// modulePlatform is the key in "main" for a server software.
func modulePlatform(software string) string {
	switch software {
	case "VELOCITY":
		return "velocity"
	case "BUNGEECORD":
		return "bungee"
	default:
		return "bukkit"
	}
}

func (i jarInfo) isPluginFor(software string) bool {
	switch software {
	case "VELOCITY":
		return i.plugins["velocity-plugin.json"]
	case "BUNGEECORD":
		return i.plugins["bungee.yml"] || i.plugins["plugin.yml"]
	default:
		return i.plugins["plugin.yml"] || i.plugins["paper-plugin.yml"]
	}
}

func compatAssetPrefix(pkg *Package, kind ArtifactKind, software, mcVersion string, matrix compat.CompatMatrix) (string, *common.ServiceError) {
	switch pkg.ID {
	case PackageAero:
		res, fail := compat.ResolveAeroArtifact(software, mcVersion, matrix)
		if fail != nil {
			return "", common.Err(fail.Message, fail.Code)
		}
		return res.AssetPrefix, nil
	case PackageSigns:
		res, fail := compat.ResolveSignsArtifact(software, mcVersion, matrix)
		if fail != nil {
			return "", common.Err(fail.Message, fail.Code)
		}
		return res.AssetPrefix, nil
	}
	return pkg.AssetPrefixes[kind], nil
}

// cachedBuiltinArtifact finds an exact version on disk without asking GitHub.
// It returns nothing if the JAR or its compat file is not there yet.
func (s *Service) cachedBuiltinArtifact(pkg *Package, version, software, mcVersion string, kind ArtifactKind) (*CachedArtifact, *common.ServiceError) {
	dir, err := containedUnder(s.cacheRoot(), string(pkg.ID), version)
	if err != nil {
		return nil, common.Err(err.Error(), "PLUGIN_RESOLVE_ERROR")
	}
	prefix := pkg.AssetPrefixes[kind]
	if pkg.Compat != nil {
		path, err := containedUnder(dir, pkg.Compat.AssetName)
		if err != nil {
			return nil, common.Err(err.Error(), "PLUGIN_RESOLVE_ERROR")
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return nil, nil
		}
		matrix, err := compat.ParseCompatMatrix(string(raw), pkg.Compat.Product)
		if err != nil {
			return nil, nil
		}
		var svcErr *common.ServiceError
		if prefix, svcErr = compatAssetPrefix(pkg, kind, software, mcVersion, matrix); svcErr != nil {
			return nil, svcErr
		}
	}
	if prefix == "" {
		return nil, nil
	}
	filename, abs, size, ok := findCachedJarByPrefix(dir, prefix)
	if !ok {
		return nil, nil
	}
	return &CachedArtifact{PackageID: pkg.ID, Version: version, Kind: kind, Filename: filename, AbsolutePath: abs, Size: size}, nil
}

// resolveModuleArtifact gets one exact version, from disk if possible. A nil
// artifact without an error means it doesn't run on this software.
func (s *Service) resolveModuleArtifact(ctx context.Context, id, version, software, mcVersion string) (artifact *CachedArtifact, cleanupPrefix string, svcErr *common.ServiceError) {
	if err := validateVersionSegment(version); err != nil {
		return nil, "", common.Err(err.Error(), "VALIDATION_ERROR")
	}
	if pkg := GetPackage(id); pkg != nil {
		kind, ok := pkg.SoftwareArtifacts[software]
		if !ok || pkg.Availability != pluginAvailabilityAvailable {
			return nil, "", nil
		}
		artifact, svcErr = s.cachedBuiltinArtifact(pkg, version, software, mcVersion, kind)
		if artifact == nil && svcErr == nil {
			artifact, svcErr = s.fetchBuiltinArtifact(ctx, pkg, version, software, mcVersion, kind)
		}
		return artifact, JarCleanupPrefix(pkg.ID), svcErr
	}

	src := s.GetCustomSource(ctx, id)
	if src == nil {
		return nil, "", common.Err("Unknown plugin source", "PLUGIN_UNKNOWN")
	}
	if !src.Enabled {
		return nil, "", common.Err("Plugin source is disabled", "PLUGIN_DISABLED")
	}
	src.PinnedVersion = version
	packageID := PackageID("custom-" + src.ID)
	if src.Provider == ProviderMaven {
		artifactID, prefix := s.customMavenArtifact(*src, software)
		if artifactID == "" {
			return nil, "", nil
		}
		if cached := s.resolveOfflineMavenArtifact(packageID, version, software, artifactID, src.Classifier); cached != nil {
			return cached, prefix, nil
		}
	} else {
		assetPrefix, prefix := s.customAssetPrefix(*src, software)
		if assetPrefix == "" {
			return nil, "", nil
		}
		if cached := s.resolveOfflineCustomArtifact(packageID, version, software, assetPrefix); cached != nil {
			return cached, prefix, nil
		}
	}
	return s.ResolveCustomArtifact(ctx, *src, software)
}

// approvedModuleVersions is the version per module id that listed servers get.
func (s *Service) approvedModuleVersions(ctx context.Context) map[string]string {
	out := map[string]string{}
	stored, _ := s.settings.Get(ctx, settingModuleVersions).(map[string]any)
	for id, v := range stored {
		if version, ok := v.(string); ok && validateVersionSegment(version) == nil {
			out[id] = version
		}
	}
	for _, pkg := range ListInstallablePackages() {
		if pin, _ := s.resolvePinnedVersion(ctx, pkg); pin != "" {
			out[string(pkg.ID)] = pin
		}
	}
	for _, src := range s.ListCustomSources(ctx) {
		if src.PinnedVersion != "" {
			out[src.ID] = src.PinnedVersion
		}
	}
	return out
}

// moduleVersion returns the approved version. The first time a module is used,
// the newest release becomes the approved one, so servers don't drift apart.
func (s *Service) moduleVersion(ctx context.Context, id string) (string, *common.ServiceError) {
	if v := s.approvedModuleVersions(ctx)[id]; v != "" {
		return v, nil
	}
	latest, svcErr := s.latestModuleVersion(ctx, id)
	if svcErr != nil {
		return "", svcErr
	}
	s.moduleVersionMu.Lock()
	defer s.moduleVersionMu.Unlock()
	if v := s.approvedModuleVersions(ctx)[id]; v != "" {
		return v, nil
	}
	if err := s.storeModuleVersion(ctx, id, latest, ""); err != nil {
		return "", common.Err("Failed to store the approved version", "UPDATE_ERROR")
	}
	return latest, nil
}

func (s *Service) latestModuleVersion(ctx context.Context, id string) (string, *common.ServiceError) {
	var tag string
	if pkg := GetPackage(id); pkg != nil {
		if pkg.Availability != pluginAvailabilityAvailable {
			return "", common.Err("This module is not available yet", "PLUGIN_UNKNOWN")
		}
		repo, err := s.resolveRepo(ctx, *pkg)
		if err != nil {
			return "", common.Err(err.Error(), "PLUGIN_RESOLVE_ERROR")
		}
		rel, svcErr := s.fetchRelease(ctx, repo, "")
		if svcErr != nil {
			return "", svcErr
		}
		if svcErr := releaseHasPackage(rel, pkg); svcErr != nil {
			return "", svcErr
		}
		tag = rel.TagName
	} else {
		src := s.GetCustomSource(ctx, id)
		if src == nil {
			return "", common.Err("Unknown plugin source", "PLUGIN_UNKNOWN")
		}
		latest, svcErr := s.latestCustomSourceVersion(ctx, *src)
		if svcErr != nil {
			return "", svcErr
		}
		tag = latest
	}
	version := strings.TrimPrefix(strings.TrimPrefix(strings.TrimSpace(tag), "v"), "V")
	if err := validateVersionSegment(version); err != nil {
		return "", common.Err(err.Error(), "PLUGIN_RESOLVE_ERROR")
	}
	return version, nil
}

// releaseHasPackage checks for a JAR of the package. Several packages share one
// repository, and its older releases don't have all of them.
func releaseHasPackage(rel ghRelease, pkg *Package) *common.ServiceError {
	for _, prefix := range pkg.AssetPrefixes {
		if pickAssetByPrefix(rel, prefix) != nil {
			return nil
		}
	}
	return common.Err(fmt.Sprintf("Release %s has no JAR for %s", rel.TagName, pkg.DisplayName), "AERO_ASSET_MISSING")
}

// storeModuleVersion needs moduleVersionMu.
func (s *Service) storeModuleVersion(ctx context.Context, id, version, actorID string) error {
	// A failed read must not look like an empty map: that would drop the others.
	if err := s.checkSettingReadable(ctx, settingModuleVersions); err != nil {
		return err
	}
	stored := map[string]string{}
	if current, ok := s.settings.Get(ctx, settingModuleVersions).(map[string]any); ok {
		for k, v := range current {
			if str, ok := v.(string); ok {
				stored[k] = str
			}
		}
	}
	stored[id] = version
	return s.settings.Set(ctx, settingModuleVersions, stored, actorID)
}

func (s *Service) checkSettingReadable(ctx context.Context, key string) error {
	if _, err := s.q.GetSetting(ctx, key); err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return fmt.Errorf("read setting %s: %w", key, err)
	}
	return nil
}

// ApproveModuleVersion makes a version the one that listed servers get at their
// next start. It must be available, so a typo can't take modules off servers.
func (s *Service) ApproveModuleVersion(ctx context.Context, id, version, actorID string) (string, *common.ServiceError) {
	pkg := GetPackage(id)
	src := s.GetCustomSource(ctx, id)
	if id == string(PackageAero) || (src == nil && (pkg == nil || pkg.Availability != pluginAvailabilityAvailable)) {
		return "", common.Err("Unknown module", "PLUGIN_UNKNOWN")
	}
	version = strings.TrimPrefix(strings.TrimSpace(version), "v")
	if version == "" {
		latest, svcErr := s.latestModuleVersion(ctx, id)
		if svcErr != nil {
			return "", svcErr
		}
		version = latest
	}
	if err := validateVersionSegment(version); err != nil {
		return "", common.Err(err.Error(), "VALIDATION_ERROR")
	}
	if svcErr := s.moduleVersionExists(ctx, pkg, src, version); svcErr != nil {
		return "", svcErr
	}

	s.moduleVersionMu.Lock()
	defer s.moduleVersionMu.Unlock()
	if err := s.storeModuleVersion(ctx, id, version, actorID); err != nil {
		return "", common.Err("Failed to store the approved version", "UPDATE_ERROR")
	}
	// A pin wins over the approved version, so it has to move along.
	if pkg != nil {
		if pin, _ := s.resolvePinnedVersion(ctx, *pkg); pin != "" && pin != version {
			if _, svcErr := s.SetPackagePin(ctx, pkg.ID, version, actorID); svcErr != nil {
				return "", svcErr
			}
		}
	} else if src.PinnedVersion != "" && src.PinnedVersion != version {
		src.PinnedVersion = version
		if _, svcErr := s.UpdateCustomSource(ctx, src.ID, *src, false, false, actorID); svcErr != nil {
			return "", svcErr
		}
	}
	return version, nil
}

func (s *Service) moduleVersionExists(ctx context.Context, pkg *Package, src *CustomSource, version string) *common.ServiceError {
	if pkg != nil {
		if cached, _, _ := s.listCachedVersions(pkg.ID); containsExact(cached, version) {
			return nil
		}
		repo, err := s.resolveRepo(ctx, *pkg)
		if err != nil {
			return common.Err(err.Error(), "PLUGIN_RESOLVE_ERROR")
		}
		rel, svcErr := s.fetchRelease(ctx, repo, version)
		if svcErr != nil {
			return svcErr
		}
		return releaseHasPackage(rel, pkg)
	}
	if cached, _, _ := s.listCachedVersions(PackageID("custom-" + src.ID)); containsExact(cached, version) {
		return nil
	}
	pinned := *src
	pinned.PinnedVersion = version
	var found bool
	for _, software := range []string{"PAPER", "SPIGOT", "VELOCITY", "BUNGEECORD"} {
		artifact, _, svcErr := s.ResolveCustomArtifact(ctx, pinned, software)
		if svcErr != nil {
			return svcErr
		}
		found = found || artifact != nil
	}
	if !found {
		return common.Err("This version has no JAR for any server software", "PLUGIN_RELEASE_NOT_FOUND")
	}
	return nil
}
