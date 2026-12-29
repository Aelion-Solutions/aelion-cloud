package plugins

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/jobs"
	applog "github.com/Aelion-Solutions/aelion-cloud/backend/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/netutil"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/controls"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/common"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/nodes"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/plugins/compat"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/settings"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
	types "github.com/Aelion-Solutions/aelion-cloud/gen/go/aelion/cloud/v2/types"
)

const (
	pluginAvailabilityAvailable = "available"
	maxPluginJarBytes           = 100 << 20 // 100 MiB
	maxCompatMatrixBytes        = 1 << 20   // 1 MiB
	maxReleaseJSONBytes         = 4 << 20   // 4 MiB
)

var versionSegmentRE = regexp.MustCompile(`^[0-9A-Za-z._+-]{1,128}$`)

var allowedGithubHosts = map[string]struct{}{
	"api.github.com": {}, "github.com": {}, "objects.githubusercontent.com": {}, "release-assets.githubusercontent.com": {},
}

// authGithubHosts restricts Authorization bearer headers to GitHub API/web hosts so PATs are never
// forwarded to redirected pre-signed CDN/S3 download URLs.
var authGithubHosts = map[string]struct{}{
	"api.github.com": {}, "github.com": {},
}

// Service ports backend/services/plugins/*.
type Service struct {
	q                     *db.Queries
	nodes                 *nodes.Manager
	settings              *settings.Service
	token                 string
	dataDir               string
	allowPrivateEndpoints bool
	onTemplateChanged     func(templateID string)
	log                   *slog.Logger
	client                *http.Client
	customClient          *http.Client

	nowFn             func() time.Time
	metaMu            sync.RWMutex
	releaseCache      map[string]releaseCacheEntry
	mavenVersionCache map[string]mavenVersionCacheEntry
	artifactLockMu    sync.Mutex
	artifactLocks     map[string]*artifactLockEntry

	jarInfoMu       sync.Mutex
	jarInfos        map[string]jarInfoEntry
	moduleVersionMu sync.Mutex
	moduleJobs      moduleJobs

	updateMu        sync.RWMutex
	updateChecks    map[string]PluginUpdateRecord
	lastFullCheckAt time.Time
}

// NewService constructs the plugins service.
func NewService(q *db.Queries, nodeManager *nodes.Manager, settingsSvc *settings.Service, githubToken, dataDir string) *Service {
	if dataDir == "" {
		dataDir = "data"
	}
	svc := &Service{
		q: q, nodes: nodeManager, settings: settingsSvc, token: strings.TrimSpace(githubToken),
		dataDir: dataDir, log: applog.With("plugins"),
		client:            newSafeHTTPClient(false),
		releaseCache:      make(map[string]releaseCacheEntry),
		mavenVersionCache: make(map[string]mavenVersionCacheEntry),
		artifactLocks:     make(map[string]*artifactLockEntry),
		updateChecks:      make(map[string]PluginUpdateRecord),
	}
	svc.customClient = newSafeHTTPClient(false)
	return svc
}

func newSafeHTTPClient(allowPrivate bool) *http.Client {
	return &http.Client{
		Timeout: 60 * time.Second,
		Transport: netutil.SafeHTTPTransport(netutil.SafeDialOptions{
			AllowPrivate: allowPrivate,
			Timeout:      15 * time.Second,
			KeepAlive:    30 * time.Second,
		}),
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
}

// SetTemplateChangeListener registers the function that runs after the modules of a
// template changed.
func (s *Service) SetTemplateChangeListener(listener func(templateID string)) {
	s.onTemplateChanged = listener
}

// SetAllowPrivateEndpoints toggles RFC1918/loopback access for custom
// Forgejo/Maven plugin providers (cloud metadata endpoints remain blocked).
func (s *Service) SetAllowPrivateEndpoints(allow bool) {
	s.allowPrivateEndpoints = allow
	s.customClient = newSafeHTTPClient(allow)
}

func (s *Service) cacheRoot() string { return filepath.Join(s.dataDir, "aero-plugins") }

// PrefetchPlugin implements jobs.PluginDomain.
func (s *Service) PrefetchPlugin(ctx context.Context, args jobs.PluginPrefetchArgs) error {
	_, err := s.PrefetchPackage(ctx, args.PackageID, nil)
	return common.AsError(err)
}

// PrefetchResultRow mirrors PluginPrefetchResultRow.
type PrefetchResultRow struct {
	Software  string `json:"software"`
	McVersion string `json:"mcVersion,omitempty"`
	Success   bool   `json:"success"`
	Error     string `json:"error,omitempty"`
	Code      string `json:"code,omitempty"`
	Version   string `json:"version,omitempty"`
	Filename  string `json:"filename,omitempty"`
	Size      int64  `json:"size,omitempty"`
}

func probesForPackage(id PackageID) []struct{ software, version string } {
	switch id {
	case PackageAero:
		return []struct{ software, version string }{
			{"SPIGOT", "1.8.8"}, {"PAPER", "1.16.5"}, {"PAPER", "1.20.4"}, {"PAPER", "1.21.4"},
			{"PAPER", "26.4.1"}, {"VELOCITY", "4.4.1"}, {"BUNGEECORD", "1.21"},
		}
	case PackageSigns:
		return []struct{ software, version string }{
			{"SPIGOT", "1.8.8"}, {"PAPER", "1.16.5"}, {"PAPER", "1.20.4"}, {"PAPER", "1.21.4"}, {"PAPER", "26.4.1"},
		}
	case PackageLuckPerms:
		return []struct{ software, version string }{
			{"PAPER", "1.21.4"}, {"SPIGOT", "1.8.8"}, {"VELOCITY", "4.4.1"}, {"BUNGEECORD", "1.21"},
		}
	case PackageParty:
		return []struct{ software, version string }{{"VELOCITY", "4.4.1"}}
	case PackageProxy:
		return []struct{ software, version string }{{"VELOCITY", "4.4.1"}, {"BUNGEECORD", "1.21"}}
	default:
		return nil
	}
}

// PrefetchPackage ports prefetchPluginPackage.
func (s *Service) PrefetchPackage(ctx context.Context, packageID string, onProgress func(progress int, message string)) ([]PrefetchResultRow, *common.ServiceError) {
	pkg := GetPackage(packageID)
	if pkg == nil || pkg.Availability != pluginAvailabilityAvailable {
		return nil, common.Err("Unknown or unavailable plugin package", "PLUGIN_UNKNOWN")
	}
	var results []PrefetchResultRow
	report := func(p int, msg string) {
		if onProgress != nil {
			onProgress(p, msg)
		}
	}
	report(5, fmt.Sprintf("Prefetching %s…", pkg.DisplayName))
	if repo, err := s.resolveRepo(ctx, *pkg); err == nil && repo != "" {
		s.invalidateReleaseCachePrefix("gh:" + normalizeGithubRepo(repo) + ":")
	}
	if probes := probesForPackage(pkg.ID); len(probes) > 0 {
		seen := map[string]struct{}{}
		for i, probe := range probes {
			artifact, svcErr := s.ResolveCachedArtifact(ctx, string(pkg.ID), probe.software, probe.version)
			key := probe.software + ":" + probe.version
			if svcErr == nil && artifact != nil {
				key = artifact.Filename
			}
			if _, ok := seen[key]; !ok {
				seen[key] = struct{}{}
				row := PrefetchResultRow{Software: probe.software, McVersion: probe.version, Success: svcErr == nil}
				if svcErr != nil {
					row.Error, row.Code = svcErr.Message, svcErr.Code
				} else if artifact != nil {
					row.Version, row.Filename, row.Size = artifact.Version, artifact.Filename, artifact.Size
				}
				results = append(results, row)
			}
			p := 5
			if len(probes) > 0 {
				p = min(95, (i+1)*90/len(probes)+5)
			}
			label := key
			if artifact != nil {
				label = artifact.Filename
			}
			if svcErr != nil {
				report(p, fmt.Sprintf("Failed %s %s", probe.software, probe.version))
			} else {
				report(p, "Cached "+label)
			}
		}
	}
	report(100, fmt.Sprintf("Prefetch finished for %s", pkg.DisplayName))
	return results, nil
}

// CachedArtifact ports CachedPluginArtifact.
type CachedArtifact struct {
	PackageID             PackageID
	Version               string
	Kind                  ArtifactKind
	Filename              string
	AbsolutePath          string
	Size                  int64
	DegradedCacheFallback bool
}

// ResolveCachedArtifact ports resolveCachedPluginArtifact.
func (s *Service) ResolveCachedArtifact(ctx context.Context, packageID, software, version string) (*CachedArtifact, *common.ServiceError) {
	enabled := s.settings.GetBool(ctx, "aero.plugins.enabled", true)
	if !enabled {
		return nil, nil
	}
	pkg := GetPackage(packageID)
	if pkg == nil {
		return nil, common.Err("Unknown plugin package: "+packageID, "PLUGIN_UNKNOWN")
	}
	if pkg.Availability != pluginAvailabilityAvailable {
		return nil, nil
	}
	kind, ok := pkg.SoftwareArtifacts[software]
	if !ok {
		return nil, nil
	}
	repo, err := s.resolveRepo(ctx, *pkg)
	if err != nil {
		return nil, common.Err(err.Error(), "PLUGIN_RESOLVE_ERROR")
	}
	pin, _ := s.resolvePinnedVersion(ctx, *pkg)
	release, svcErr := s.fetchRelease(ctx, repo, pin)
	if svcErr != nil {
		if shouldUseOfflineFallback(svcErr) {
			if offline := s.resolveOfflineBuiltinArtifact(pkg, pin, software, version, kind); offline != nil {
				s.log.Warn("Upstream plugin release lookup failed; serving cached JAR from disk",
					"source", "plugins", "packageId", pkg.ID, "version", offline.Version,
					"filename", offline.Filename, "upstreamError", svcErr.Message, "degradedCacheFallback", true)
				return offline, nil
			}
		}
		return nil, svcErr
	}
	return s.builtinArtifactFromRelease(ctx, pkg, release, repo, software, version, kind)
}

func (s *Service) fetchBuiltinArtifact(ctx context.Context, pkg *Package, pin, software, mcVersion string, kind ArtifactKind) (*CachedArtifact, *common.ServiceError) {
	repo, err := s.resolveRepo(ctx, *pkg)
	if err != nil {
		return nil, common.Err(err.Error(), "PLUGIN_RESOLVE_ERROR")
	}
	release, svcErr := s.fetchRelease(ctx, repo, pin)
	if svcErr != nil {
		return nil, svcErr
	}
	return s.builtinArtifactFromRelease(ctx, pkg, release, repo, software, mcVersion, kind)
}

func (s *Service) builtinArtifactFromRelease(ctx context.Context, pkg *Package, release ghRelease, repo, software, mcVersion string, kind ArtifactKind) (*CachedArtifact, *common.ServiceError) {
	assetPrefix := pkg.AssetPrefixes[kind]
	if pkg.Compat != nil {
		matrix, svcErr := s.ensureCachedCompat(ctx, pkg, release, repo)
		if svcErr != nil {
			return nil, svcErr
		}
		if assetPrefix, svcErr = compatAssetPrefix(pkg, kind, software, mcVersion, matrix); svcErr != nil {
			return nil, svcErr
		}
	}
	if assetPrefix == "" {
		return nil, nil
	}
	return s.ensureCachedArtifact(ctx, pkg, release, kind, assetPrefix)
}

type ghRelease struct {
	TagName string    `json:"tag_name"`
	Assets  []ghAsset `json:"assets"`
}

type ghAsset struct {
	Name               string `json:"name"`
	Size               int64  `json:"size"`
	BrowserDownloadURL string `json:"browser_download_url"`
	URL                string `json:"url"`
}

func (s *Service) fetchRelease(ctx context.Context, repo, pin string) (ghRelease, *common.ServiceError) {
	return s.fetchReleaseWithToken(ctx, repo, pin, s.token)
}

func validateGithubRepo(repo string) error {
	if !githubRepoRE.MatchString(repo) || strings.Contains(repo, "..") {
		return fmt.Errorf("invalid GitHub repository %q (expected owner/repo)", repo)
	}
	return nil
}

func validateVersionSegment(ver string) error {
	if !versionSegmentRE.MatchString(ver) || strings.Contains(ver, "..") {
		return fmt.Errorf("invalid version %q", ver)
	}
	return nil
}

func readLimitedBody(r io.Reader, limit int64) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(r, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, fmt.Errorf("response body exceeds maximum allowed size (%d bytes)", limit)
	}
	return data, nil
}

func (s *Service) fetchReleaseWithToken(ctx context.Context, repo, pin, token string) (ghRelease, *common.ServiceError) {
	repo = normalizeGithubRepo(repo)
	if err := validateGithubRepo(repo); err != nil {
		return ghRelease{}, common.Err(err.Error(), "AERO_GITHUB_VALIDATION")
	}
	reqURL := fmt.Sprintf("https://api.github.com/repos/%s/releases/latest", repo)
	cleanPin := ""
	if pin != "" {
		cleanPin = strings.TrimPrefix(strings.TrimSpace(pin), "v")
		if err := validateVersionSegment(cleanPin); err != nil {
			return ghRelease{}, common.Err(err.Error(), "AERO_GITHUB_VALIDATION")
		}
		reqURL = fmt.Sprintf("https://api.github.com/repos/%s/releases/tags/v%s", repo, cleanPin)
	}
	cacheKey := "gh:" + repo + ":" + cleanPin
	if cached, ok := s.getCachedRelease(cacheKey); ok {
		return cached, nil
	}
	resp, err := s.githubFetchWithToken(ctx, reqURL, "application/vnd.github+json", token)
	if err != nil {
		return ghRelease{}, common.Err(err.Error(), "AERO_GITHUB_VALIDATION")
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode == 401 || resp.StatusCode == 403 {
		if strings.TrimSpace(token) != "" {
			return ghRelease{}, common.Err("GitHub rejected the configured GitHub token", "AERO_GITHUB_AUTH")
		}
		return ghRelease{}, common.Err("GitHub rate-limited or forbade this request", "AERO_GITHUB_HTTP")
	}
	if resp.StatusCode == 404 {
		return ghRelease{}, common.Err("Plugin release not found", "AERO_RELEASE_NOT_FOUND")
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return ghRelease{}, common.Err(fmt.Sprintf("GitHub Releases HTTP %d", resp.StatusCode), "AERO_GITHUB_HTTP")
	}
	raw, err := readLimitedBody(resp.Body, maxReleaseJSONBytes)
	if err != nil {
		return ghRelease{}, common.Err("Failed to read GitHub release", "AERO_GITHUB_HTTP")
	}
	var body ghRelease
	if err := json.Unmarshal(raw, &body); err != nil {
		return ghRelease{}, common.Err("Failed to parse GitHub release", "AERO_GITHUB_HTTP")
	}
	if len(body.Assets) > 0 {
		s.setCachedRelease(cacheKey, body)
	}
	return body, nil
}

func (s *Service) githubFetch(ctx context.Context, targetURL, accept string) (*http.Response, error) {
	return s.githubFetchWithToken(ctx, targetURL, accept, s.token)
}

func (s *Service) githubFetchWithToken(ctx context.Context, targetURL, accept, token string) (*http.Response, error) {
	current := targetURL
	tok := strings.TrimSpace(token)
	// Always disable automatic redirect following so every hop is validated
	// against assertGithubURL and never leaks Bearer credentials to CDN hosts.
	client := *s.client
	client.CheckRedirect = func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}
	for hop := 0; hop < 5; hop++ {
		if err := assertGithubURL(current); err != nil {
			return nil, err
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, current, nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("Accept", accept)
		req.Header.Set("User-Agent", "Aelion-Cloud-Panel")
		req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
		if tok != "" && isGithubAuthHost(current) {
			req.Header.Set("Authorization", "Bearer "+tok)
		}
		resp, err := client.Do(req)
		if err != nil {
			return nil, err
		}
		if resp.StatusCode >= 300 && resp.StatusCode < 400 {
			loc := strings.TrimSpace(resp.Header.Get("Location"))
			_ = resp.Body.Close()
			if loc == "" {
				return nil, fmt.Errorf("GitHub redirect missing Location (%d)", resp.StatusCode)
			}
			nextURL, err := req.URL.Parse(loc)
			if err != nil {
				return nil, fmt.Errorf("invalid GitHub redirect Location: %w", err)
			}
			current = nextURL.String()
			continue
		}
		return resp, nil
	}
	return nil, fmt.Errorf("too many GitHub redirects")
}

func parseGithubURLHost(urlString string) (string, error) {
	u, err := url.Parse(strings.TrimSpace(urlString))
	if err != nil {
		return "", fmt.Errorf("invalid GitHub URL: %w", err)
	}
	if u.Scheme != "https" {
		return "", fmt.Errorf("GitHub URL must use https")
	}
	if u.User != nil {
		return "", fmt.Errorf("GitHub URL must not contain credentials")
	}
	if u.Port() != "" {
		return "", fmt.Errorf("GitHub URL must use default HTTPS port")
	}
	host := strings.ToLower(strings.TrimPrefix(u.Hostname(), "www."))
	if host == "" {
		return "", fmt.Errorf("GitHub URL missing host")
	}
	return host, nil
}

func isGithubAuthHost(urlString string) bool {
	host, err := parseGithubURLHost(urlString)
	if err != nil {
		return false
	}
	_, ok := authGithubHosts[host]
	return ok
}

func assertGithubURL(urlString string) error {
	host, err := parseGithubURLHost(urlString)
	if err != nil {
		return err
	}
	if _, ok := allowedGithubHosts[host]; !ok {
		return fmt.Errorf("refusing non-GitHub host: %s", host)
	}
	return nil
}

func (s *Service) ensureCachedArtifact(ctx context.Context, pkg *Package, release ghRelease, kind ArtifactKind, assetPrefix string) (*CachedArtifact, *common.ServiceError) {
	return s.ensureCachedArtifactWithToken(ctx, pkg.ID, release, kind, assetPrefix, s.token)
}

func (s *Service) ensureCachedArtifactWithToken(ctx context.Context, packageID PackageID, release ghRelease, kind ArtifactKind, assetPrefix, token string) (*CachedArtifact, *common.ServiceError) {
	asset := pickAssetByPrefix(release, assetPrefix)
	if asset == nil {
		return nil, common.Err(fmt.Sprintf("Release %s missing %s*.jar asset", release.TagName, assetPrefix), "AERO_ASSET_MISSING")
	}
	version, err := safeSegment(strings.TrimPrefix(release.TagName, "v"), "release version")
	if err != nil {
		return nil, common.Err(err.Error(), "PLUGIN_RESOLVE_ERROR")
	}
	filename, err := safeSegment(asset.Name, "asset filename")
	if err != nil {
		return nil, common.Err(err.Error(), "PLUGIN_RESOLVE_ERROR")
	}
	dir, err := containedUnder(s.cacheRoot(), string(packageID), version)
	if err != nil {
		return nil, common.Err(err.Error(), "PLUGIN_RESOLVE_ERROR")
	}
	abs, err := containedUnder(dir, filename)
	if err != nil {
		return nil, common.Err(err.Error(), "PLUGIN_RESOLVE_ERROR")
	}
	var (
		artifact *CachedArtifact
		svcErr   *common.ServiceError
	)
	s.withArtifactLock(abs, func() {
		if st, err := os.Stat(abs); err == nil && st.Size() == asset.Size && st.Size() > 0 {
			artifact = &CachedArtifact{PackageID: packageID, Version: version, Kind: kind, Filename: filename, AbsolutePath: abs, Size: st.Size()}
			return
		}
		downloadURL := asset.URL
		if downloadURL == "" {
			downloadURL = asset.BrowserDownloadURL
		}
		resp, err := s.githubFetchWithToken(ctx, downloadURL, "application/octet-stream", token)
		if err != nil {
			svcErr = common.Err(err.Error(), "AERO_DOWNLOAD_FAILED")
			return
		}
		defer func() { _ = resp.Body.Close() }()
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			svcErr = common.Err(fmt.Sprintf("Failed to download %s: HTTP %d", filename, resp.StatusCode), "AERO_DOWNLOAD_FAILED")
			return
		}
		data, err := readLimitedBody(resp.Body, maxPluginJarBytes)
		if err != nil {
			svcErr = common.Err("Failed to read download", "AERO_DOWNLOAD_FAILED")
			return
		}
		if asset.Size > 0 && int64(len(data)) != asset.Size {
			svcErr = common.Err("Downloaded size mismatch", "AERO_DOWNLOAD_SIZE")
			return
		}
		if err := writeFileAtomic(dir, abs, data); err != nil {
			svcErr = common.Err("Failed to write cache file", "PLUGIN_RESOLVE_ERROR")
			return
		}
		artifact = &CachedArtifact{PackageID: packageID, Version: version, Kind: kind, Filename: filename, AbsolutePath: abs, Size: int64(len(data))}
	})
	return artifact, svcErr
}

func (s *Service) ensureCachedCompat(ctx context.Context, pkg *Package, release ghRelease, repo string) (compat.CompatMatrix, *common.ServiceError) {
	if pkg.Compat == nil {
		return compat.CompatMatrix{}, common.Err("no compat metadata", "COMPAT_MATRIX_UNAVAILABLE")
	}
	version, err := safeSegment(strings.TrimPrefix(release.TagName, "v"), "release version")
	if err != nil {
		return compat.CompatMatrix{}, common.Err(err.Error(), "COMPAT_MATRIX_UNAVAILABLE")
	}
	filename, err := safeSegment(pkg.Compat.AssetName, "compat asset filename")
	if err != nil {
		return compat.CompatMatrix{}, common.Err(err.Error(), "COMPAT_MATRIX_UNAVAILABLE")
	}
	dir, err := containedUnder(s.cacheRoot(), string(pkg.ID), version)
	if err != nil {
		return compat.CompatMatrix{}, common.Err(err.Error(), "COMPAT_MATRIX_UNAVAILABLE")
	}
	abs, err := containedUnder(dir, filename)
	if err != nil {
		return compat.CompatMatrix{}, common.Err(err.Error(), "COMPAT_MATRIX_UNAVAILABLE")
	}
	if raw, err := os.ReadFile(abs); err == nil && len(strings.TrimSpace(string(raw))) > 0 {
		if matrix, err := compat.ParseCompatMatrix(string(raw), pkg.Compat.Product); err == nil {
			return matrix, nil
		}
		_ = os.Remove(abs)
	}
	var raw string
	if asset := pickAssetByName(release, pkg.Compat.AssetName); asset != nil {
		assetURL := asset.URL
		if assetURL == "" {
			assetURL = asset.BrowserDownloadURL
		}
		resp, err := s.githubFetch(ctx, assetURL, "application/octet-stream")
		if err != nil {
			return compat.CompatMatrix{}, common.Err(err.Error(), "COMPAT_MATRIX_UNAVAILABLE")
		}
		b, readErr := readLimitedBody(resp.Body, maxCompatMatrixBytes)
		_ = resp.Body.Close()
		if resp.StatusCode < 200 || resp.StatusCode >= 300 || readErr != nil {
			return compat.CompatMatrix{}, common.Err("Failed to download compat matrix", "COMPAT_MATRIX_UNAVAILABLE")
		}
		raw = string(b)
	} else {
		return compat.CompatMatrix{}, common.Err("Compat matrix not found on release", "COMPAT_MATRIX_UNAVAILABLE")
	}
	matrix, err := compat.ParseCompatMatrix(raw, pkg.Compat.Product)
	if err != nil {
		return compat.CompatMatrix{}, common.Err(err.Error(), "COMPAT_MATRIX_INVALID")
	}
	_ = writeFileAtomic(dir, abs, []byte(raw))
	return matrix, nil
}

func pickAssetByPrefix(release ghRelease, prefix string) *ghAsset {
	expectedTagVer := strings.TrimPrefix(strings.TrimPrefix(release.TagName, "v"), "V")
	exactName := ""
	if expectedTagVer != "" {
		exactName = prefix + expectedTagVer + ".jar"
	}
	var matches []ghAsset
	for _, a := range release.Assets {
		lower := strings.ToLower(a.Name)
		if !strings.HasPrefix(a.Name, prefix) || !strings.HasSuffix(lower, ".jar") {
			continue
		}
		if strings.Contains(lower, "-sources") || strings.Contains(lower, "-javadoc") {
			continue
		}
		if exactName != "" && a.Name == exactName {
			cp := a
			return &cp
		}
		matches = append(matches, a)
	}
	if len(matches) == 0 {
		return nil
	}
	sort.Slice(matches, func(i, j int) bool {
		vi := strings.TrimSuffix(strings.TrimPrefix(matches[i].Name, prefix), ".jar")
		vj := strings.TrimSuffix(strings.TrimPrefix(matches[j].Name, prefix), ".jar")
		if cmp := compat.CompareVersions(vi, vj); cmp != 0 {
			return cmp > 0
		}
		return matches[i].Name > matches[j].Name
	})
	return &matches[0]
}

func pickAssetByName(release ghRelease, name string) *ghAsset {
	for i := range release.Assets {
		if release.Assets[i].Name == name {
			return &release.Assets[i]
		}
	}
	return nil
}

func safeSegment(value, label string) (string, error) {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" || strings.Contains(trimmed, "\x00") || strings.ContainsAny(trimmed, `/\`) {
		return "", fmt.Errorf("invalid %s", label)
	}
	base := filepath.Base(trimmed)
	if base == "" || base == "." || base == ".." || base != trimmed {
		return "", fmt.Errorf("invalid %s", label)
	}
	return base, nil
}

func containedUnder(root string, segments ...string) (string, error) {
	resolvedRoot := filepath.Clean(root)
	resolved := filepath.Clean(filepath.Join(append([]string{resolvedRoot}, segments...)...))
	if resolved != resolvedRoot && !strings.HasPrefix(resolved, resolvedRoot+string(os.PathSeparator)) {
		return "", fmt.Errorf("path escapes plugin cache root")
	}
	return resolved, nil
}

func normalizeGithubRepo(raw string) string {
	repo := strings.TrimSpace(raw)
	repo = strings.TrimPrefix(strings.TrimPrefix(repo, "https://github.com/"), "http://github.com/")
	return strings.TrimSuffix(strings.TrimSuffix(repo, "/"), ".git")
}

func (s *Service) resolveRepo(ctx context.Context, pkg Package) (string, error) {
	key := "plugins." + string(pkg.ID) + ".githubRepo"
	if pkg.ID == PackageAero {
		key = "aero.githubRepo"
	}
	repo := normalizeGithubRepo(s.settings.GetString(ctx, key, ""))
	if repo != "" {
		if err := validateGithubRepo(repo); err != nil {
			return "", err
		}
		return repo, nil
	}
	return pkg.DefaultGithubRepo, nil
}

func (s *Service) resolvePinnedVersion(ctx context.Context, pkg Package) (string, error) {
	key := "plugins." + string(pkg.ID) + ".pluginVersion"
	if pkg.ID == PackageAero {
		key = "aero.pluginVersion"
	}
	return strings.TrimPrefix(strings.TrimSpace(s.settings.GetString(ctx, key, "")), "v"), nil
}

func decodeFileEntries(raw json.RawMessage) []struct{ Name, Type string } {
	if len(raw) == 0 {
		return nil
	}
	type rawEntry struct {
		Name string `json:"name"`
		Type string `json:"type"`
	}
	var direct []rawEntry
	if err := json.Unmarshal(raw, &direct); err == nil {
		out := make([]struct{ Name, Type string }, 0, len(direct))
		for _, e := range direct {
			out = append(out, struct{ Name, Type string }{Name: e.Name, Type: e.Type})
		}
		return out
	}
	var wrapper struct {
		Entries []rawEntry `json:"entries"`
		Files   []rawEntry `json:"files"`
	}
	if err := json.Unmarshal(raw, &wrapper); err == nil {
		src := wrapper.Entries
		if len(src) == 0 {
			src = wrapper.Files
		}
		out := make([]struct{ Name, Type string }, 0, len(src))
		for _, e := range src {
			out = append(out, struct{ Name, Type string }{Name: e.Name, Type: e.Type})
		}
		return out
	}
	return nil
}

func (s *Service) cleanupStaleJars(ctx context.Context, nodeID, serverID, prefix, keepFilename string) {
	if prefix == "" {
		return
	}
	listRes := s.nodes.RequestNodeControl(ctx, nodeID, controls.ListFiles(&types.ListFilesRequest{
		ServerId: serverID, Path: "plugins",
	}), 20*time.Second, false)
	if listRes == nil || !listRes.Success {
		return
	}
	stale := ListStaleJarNamesForPrefix(decodeFileEntries(listRes.Data), prefix, keepFilename)
	for _, name := range stale {
		delRes := s.nodes.RequestNodeControl(ctx, nodeID, controls.DeleteFile(&types.DeleteFileRequest{
			ServerId: serverID, Path: "plugins/" + name,
		}), 20*time.Second, false)
		if delRes == nil || !delRes.Success {
			msg := "daemon rejected delete"
			if delRes != nil && delRes.Error != "" {
				msg = delRes.Error
			}
			s.log.Warn("Failed to remove stale plugin JAR", "serverId", serverID, "file", name, "error", msg)
		} else {
			s.log.Info("Removed stale plugin JAR", "serverId", serverID, "file", name)
		}
	}
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func (s *Service) writePluginArtifactToDaemon(ctx context.Context, nodeID, serverID string, artifact *CachedArtifact, cleanupPrefix string) (bool, string, string, *common.ServiceError) {
	if artifact == nil {
		return false, "", "", nil
	}
	data, err := os.ReadFile(artifact.AbsolutePath)
	if err != nil {
		return false, "", "", common.Err("Failed to read cached artifact", "PLUGIN_INJECT_ERROR")
	}
	rel := "plugins/" + artifact.Filename
	encoding := "base64"
	content := base64.StdEncoding.EncodeToString(data)
	result := s.nodes.RequestNodeControl(ctx, nodeID, controls.WriteFile(&types.WriteFileRequest{
		ServerId: serverID, Path: rel, Content: content, Encoding: &encoding,
	}), 60*time.Second, true)
	if result == nil || !result.Success {
		msg := "Daemon rejected plugin JAR write"
		if result != nil && result.Error != "" {
			msg = result.Error
		}
		return false, "", "", common.Err(msg, "PLUGIN_WRITE_FAILED")
	}
	s.cleanupStaleJars(ctx, nodeID, serverID, cleanupPrefix, artifact.Filename)
	return true, artifact.Filename, artifact.Version, nil
}

// InstallJarOnDaemon ports injectPluginJarOnDaemon.
func (s *Service) InstallJarOnDaemon(ctx context.Context, serverID string, packageID PackageID) (bool, string, string, *common.ServiceError) {
	server, err := s.q.GetServerByID(ctx, serverID)
	if err != nil {
		return false, "", "", common.Err("Server not found", "NOT_FOUND")
	}
	if s.managedByModuleList(ctx, serverID, string(packageID)) {
		return false, "", "", errManagedByList
	}
	if pkg := GetPackage(string(packageID)); pkg != nil && pkg.ModuleOnly {
		return false, "", "", errModuleOnly
	}
	artifact, svcErr := s.ResolveCachedArtifact(ctx, string(packageID), string(server.Software), server.Version)
	if svcErr != nil {
		return false, "", "", svcErr
	}
	return s.writePluginArtifactToDaemon(ctx, server.NodeID, server.ID, artifact, JarCleanupPrefix(packageID))
}

// InstallAllOnDaemon injects matching built-in packages (Aero first, then scoped
// optional packages like Signs) and matching enabled custom/private sources. On a
// server with a module list, the list replaces the scopes of the optional packages.
func (s *Service) InstallAllOnDaemon(ctx context.Context, serverID string) *common.ServiceError {
	target, hasTarget := s.resolveScopeTarget(ctx, serverID)
	listed := s.listedModules(ctx, serverID)
	pkgs := ListInstallablePackages()
	sort.Slice(pkgs, func(i, j int) bool {
		if pkgs[i].ID == PackageAero {
			return true
		}
		if pkgs[j].ID == PackageAero {
			return false
		}
		return pkgs[i].ID < pkgs[j].ID
	})
	for _, pkg := range pkgs {
		if pkg.ModuleOnly || (listed != nil && pkg.ID != PackageAero) {
			continue
		}
		if hasTarget && pkg.ID != PackageAero && pkg.Role != "required" {
			scope := s.GetPackageScope(ctx, pkg.ID)
			if !MatchesScope(scope, target) {
				continue
			}
		}
		written, _, _, svcErr := s.InstallJarOnDaemon(ctx, serverID, pkg.ID)
		if svcErr != nil {
			if pkg.ID == PackageAero || pkg.Role == "required" {
				return svcErr
			}
			s.log.Warn("Optional plugin install failed", "serverId", serverID, "packageId", pkg.ID, "error", svcErr.Message)
		} else if written {
			s.log.Info("Installed plugin JAR", "serverId", serverID, "packageId", pkg.ID)
		}
	}
	if listed != nil {
		if _, err := s.syncModules(ctx, serverID, moduleProvisionTimeout); errors.Is(err, errModulesUnsupported) {
			s.installListedAsPlugins(ctx, serverID)
		} else if err != nil {
			s.log.Warn("Module list sync failed", "serverId", serverID, "error", err)
		}
	}
	for _, src := range s.ListCustomSources(ctx) {
		if !src.Enabled || listed[src.ID] {
			continue
		}
		scope := EffectiveCustomScope(src)
		if hasTarget {
			if !MatchesScope(scope, target) {
				continue
			}
		} else if scope.Mode != ScopeModeGlobal {
			continue
		}
		written, filename, _, svcErr := s.InstallCustomJarOnDaemon(ctx, serverID, src.ID)
		if svcErr != nil {
			s.log.Warn("Optional custom plugin install failed", "serverId", serverID, "sourceId", src.ID, "error", svcErr.Message)
		} else if written {
			s.log.Info("Installed custom plugin JAR", "serverId", serverID, "sourceId", src.ID, "file", filename)
		}
	}
	return nil
}
