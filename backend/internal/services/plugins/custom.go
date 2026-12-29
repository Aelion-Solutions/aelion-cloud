package plugins

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"regexp"
	"strings"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/common"
)

const (
	ProviderGitHub  = "github"
	ProviderForgejo = "forgejo"
	ProviderMaven   = "maven"
)

var (
	customIDRE        = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,63}$`)
	githubRepoRE      = regexp.MustCompile(`^[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+$`)
	allowedEnvRE      = regexp.MustCompile(`^(?:AELION_PLUGIN_SOURCE_|AELION_MAVEN_)[A-Z0-9_]+$`)
	allowedUserEnvRE  = regexp.MustCompile(`^(?:AELION_PLUGIN_SOURCE_|AELION_MAVEN_)[A-Z0-9_]+$`)
	mavenGroupIDRE    = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,128}$`)
	mavenArtifactIDRE = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,128}$`)
	mavenClassifierRE = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,64}$`)
)

// CustomSource describes an operator-configured public or private plugin source
// (stored in system setting "plugins.customSources"). Supported providers:
// "github" (default when omitted), "forgejo" (Forgejo / Gitea), and "maven"
// (Maven / Reposilite). Zero private plugin names are hardcoded in Aelion Cloud.
type CustomSource struct {
	ID            string            `json:"id"`
	DisplayName   string            `json:"displayName"`
	Provider      string            `json:"provider,omitempty"`
	GithubRepo    string            `json:"githubRepo,omitempty"`
	BaseURL       string            `json:"baseUrl,omitempty"`
	Repo          string            `json:"repo,omitempty"`
	MavenRepoURL  string            `json:"mavenRepoUrl,omitempty"`
	GroupID       string            `json:"groupId,omitempty"`
	Artifacts     map[string]string `json:"artifacts,omitempty"`
	Classifier    string            `json:"classifier,omitempty"`
	PinnedVersion string            `json:"pinnedVersion,omitempty"`
	TokenEnv      string            `json:"tokenEnv,omitempty"`
	Token         string            `json:"token,omitempty"`
	UsernameEnv   string            `json:"usernameEnv,omitempty"`
	Username      string            `json:"username,omitempty"`
	Softwares     []string          `json:"softwares"`
	AssetPrefixes map[string]string `json:"assetPrefixes,omitempty"`
	CleanupPrefix map[string]string `json:"cleanupPrefix,omitempty"`
	Enabled       bool              `json:"enabled"`
	AutoInstall   bool              `json:"autoInstall,omitempty"`
	Scope         *PluginScope      `json:"scope,omitempty"`
}

// CustomSourceView is the API-safe representation of a CustomSource with secrets redacted.
type CustomSourceView struct {
	ID                  string            `json:"id"`
	DisplayName         string            `json:"displayName"`
	Provider            string            `json:"provider"`
	GithubRepo          string            `json:"githubRepo,omitempty"`
	BaseURL             string            `json:"baseUrl,omitempty"`
	Repo                string            `json:"repo,omitempty"`
	MavenRepoURL        string            `json:"mavenRepoUrl,omitempty"`
	GroupID             string            `json:"groupId,omitempty"`
	Artifacts           map[string]string `json:"artifacts,omitempty"`
	Classifier          string            `json:"classifier,omitempty"`
	PinnedVersion       string            `json:"pinnedVersion,omitempty"`
	TokenEnv            string            `json:"tokenEnv,omitempty"`
	TokenConfigured     bool              `json:"tokenConfigured"`
	UsernameEnv         string            `json:"usernameEnv,omitempty"`
	UsernameConfigured  bool              `json:"usernameConfigured"`
	Softwares           []string          `json:"softwares"`
	AssetPrefixes       map[string]string `json:"assetPrefixes,omitempty"`
	CleanupPrefix       map[string]string `json:"cleanupPrefix,omitempty"`
	Enabled             bool              `json:"enabled"`
	AutoInstall         bool              `json:"autoInstall"`
	Scope               PluginScope       `json:"scope"`
	LatestRemoteVersion *string           `json:"latestRemoteVersion,omitempty"`
	LastCheckedAt       *string           `json:"lastCheckedAt,omitempty"`
}

func normalizeProvider(raw string) string {
	p := strings.ToLower(strings.TrimSpace(raw))
	if p == "" {
		return ProviderGitHub
	}
	return p
}

func normalizeRepoSlug(raw string) string {
	repo := strings.TrimSpace(raw)
	repo = strings.TrimPrefix(repo, "/")
	repo = strings.TrimSuffix(strings.TrimSuffix(repo, "/"), ".git")
	return repo
}

// NormalizeCustomSource trims whitespace and applies defaults (provider -> "github").
func NormalizeCustomSource(src CustomSource) CustomSource {
	src.ID = strings.TrimSpace(src.ID)
	src.DisplayName = strings.TrimSpace(src.DisplayName)
	if src.DisplayName == "" {
		src.DisplayName = src.ID
	}
	src.Provider = normalizeProvider(src.Provider)
	src.PinnedVersion = strings.TrimPrefix(strings.TrimSpace(src.PinnedVersion), "v")
	src.TokenEnv = strings.TrimSpace(src.TokenEnv)
	src.Token = strings.TrimSpace(src.Token)
	src.UsernameEnv = strings.TrimSpace(src.UsernameEnv)
	src.Username = strings.TrimSpace(src.Username)
	src.BaseURL = strings.TrimRight(strings.TrimSpace(src.BaseURL), "/")
	src.MavenRepoURL = strings.TrimRight(strings.TrimSpace(src.MavenRepoURL), "/")
	src.GroupID = strings.TrimSpace(src.GroupID)
	src.Classifier = strings.TrimSpace(src.Classifier)

	switch src.Provider {
	case ProviderGitHub:
		if strings.TrimSpace(src.GithubRepo) != "" {
			src.GithubRepo = normalizeGithubRepo(src.GithubRepo)
		} else if strings.TrimSpace(src.Repo) != "" {
			src.GithubRepo = normalizeGithubRepo(src.Repo)
		}
	case ProviderForgejo:
		if strings.TrimSpace(src.Repo) != "" {
			src.Repo = normalizeRepoSlug(src.Repo)
		} else if strings.TrimSpace(src.GithubRepo) != "" {
			src.Repo = normalizeRepoSlug(src.GithubRepo)
		}
	}
	if src.Scope != nil {
		norm := NormalizePluginScope(*src.Scope)
		src.Scope = &norm
	}
	return src
}

func validateHTTPSBaseURL(raw, fieldName string) error {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return fmt.Errorf("%s is required", fieldName)
	}
	u, err := url.Parse(trimmed)
	if err != nil {
		return fmt.Errorf("invalid %s: %w", fieldName, err)
	}
	if !strings.EqualFold(u.Scheme, "https") {
		return fmt.Errorf("%s must use https scheme", fieldName)
	}
	if u.Hostname() == "" {
		return fmt.Errorf("%s missing host", fieldName)
	}
	if u.User != nil {
		return fmt.Errorf("%s must not contain embedded credentials", fieldName)
	}
	if u.RawQuery != "" || u.Fragment != "" {
		return fmt.Errorf("%s must not contain query or fragment", fieldName)
	}
	return nil
}

func validateAssetPrefixes(id string, prefixes map[string]string) error {
	if len(prefixes) == 0 {
		return fmt.Errorf("custom plugin %q requires at least one assetPrefixes entry", id)
	}
	for sw, prefix := range prefixes {
		if strings.TrimSpace(sw) == "" || strings.TrimSpace(prefix) == "" {
			return fmt.Errorf("custom plugin %q has blank software or asset prefix", id)
		}
	}
	return nil
}

func validateMavenConfig(src CustomSource) error {
	if err := validateHTTPSBaseURL(src.MavenRepoURL, "mavenRepoUrl"); err != nil {
		return err
	}
	gid := strings.TrimSpace(src.GroupID)
	if !mavenGroupIDRE.MatchString(gid) || strings.Contains(gid, "..") || strings.HasPrefix(gid, ".") || strings.HasSuffix(gid, ".") {
		return fmt.Errorf("invalid groupId %q", src.GroupID)
	}
	if len(src.Artifacts) == 0 {
		return fmt.Errorf("custom plugin %q requires at least one artifacts entry", src.ID)
	}
	for sw, artifactID := range src.Artifacts {
		aid := strings.TrimSpace(artifactID)
		if strings.TrimSpace(sw) == "" || !mavenArtifactIDRE.MatchString(aid) || strings.Contains(aid, "..") {
			return fmt.Errorf("custom plugin %q has invalid artifact mapping %q -> %q", src.ID, sw, artifactID)
		}
	}
	if cls := strings.TrimSpace(src.Classifier); cls != "" {
		if !mavenClassifierRE.MatchString(cls) || strings.Contains(cls, "..") {
			return fmt.Errorf("invalid classifier %q", src.Classifier)
		}
	}
	return nil
}

// ValidateCustomSource enforces safe IDs, provider-specific coordinates, HTTPS-only URLs,
// and restricted credential env var names.
func ValidateCustomSource(src CustomSource) error {
	id := strings.TrimSpace(src.ID)
	if !customIDRE.MatchString(id) {
		return fmt.Errorf("invalid custom plugin id %q (expected lowercase alphanumeric and hyphens)", id)
	}
	if GetPackage(id) != nil {
		return fmt.Errorf("custom plugin id %q conflicts with built-in package", id)
	}
	if pin := strings.TrimPrefix(strings.TrimSpace(src.PinnedVersion), "v"); pin != "" {
		if err := validateVersionSegment(pin); err != nil {
			return fmt.Errorf("invalid pinnedVersion %q: %w", src.PinnedVersion, err)
		}
	}
	if envName := strings.TrimSpace(src.TokenEnv); envName != "" && !allowedEnvRE.MatchString(envName) {
		return fmt.Errorf("tokenEnv %q must start with AELION_PLUGIN_SOURCE_ or AELION_MAVEN_", envName)
	}
	if envName := strings.TrimSpace(src.UsernameEnv); envName != "" && !allowedUserEnvRE.MatchString(envName) {
		return fmt.Errorf("usernameEnv %q must start with AELION_PLUGIN_SOURCE_ or AELION_MAVEN_", envName)
	}
	if src.Scope != nil {
		if err := ValidatePluginScope(*src.Scope); err != nil {
			return err
		}
	}

	provider := normalizeProvider(src.Provider)
	switch provider {
	case ProviderGitHub:
		repo := normalizeGithubRepo(src.GithubRepo)
		if repo == "" && strings.TrimSpace(src.Repo) != "" {
			repo = normalizeGithubRepo(src.Repo)
		}
		if !githubRepoRE.MatchString(repo) || strings.Contains(repo, "..") {
			return fmt.Errorf("invalid githubRepo %q (expected owner/repo)", src.GithubRepo)
		}
		return validateAssetPrefixes(id, src.AssetPrefixes)

	case ProviderForgejo:
		if err := validateHTTPSBaseURL(src.BaseURL, "baseUrl"); err != nil {
			return err
		}
		repo := normalizeRepoSlug(src.Repo)
		if repo == "" {
			repo = normalizeRepoSlug(src.GithubRepo)
		}
		if !githubRepoRE.MatchString(repo) || strings.Contains(repo, "..") {
			return fmt.Errorf("invalid repo %q (expected owner/repo)", repo)
		}
		return validateAssetPrefixes(id, src.AssetPrefixes)

	case ProviderMaven:
		return validateMavenConfig(src)

	default:
		return fmt.Errorf("unsupported custom plugin provider %q (expected github, forgejo, or maven)", src.Provider)
	}
}

// ResolveCustomToken resolves the token for a custom source without exposing arbitrary env vars.
func ResolveCustomToken(src CustomSource, globalFallback string, getenv func(string) string) string {
	if envName := strings.TrimSpace(src.TokenEnv); envName != "" && allowedEnvRE.MatchString(envName) && getenv != nil {
		if val := strings.TrimSpace(getenv(envName)); val != "" {
			return val
		}
	}
	if val := strings.TrimSpace(src.Token); val != "" {
		return val
	}
	return strings.TrimSpace(globalFallback)
}

// ResolveCustomUsername resolves the Basic Auth username for a Maven custom source
// without exposing arbitrary env vars.
func ResolveCustomUsername(src CustomSource, getenv func(string) string) string {
	if envName := strings.TrimSpace(src.UsernameEnv); envName != "" && allowedUserEnvRE.MatchString(envName) && getenv != nil {
		if val := strings.TrimSpace(getenv(envName)); val != "" {
			return val
		}
	}
	return strings.TrimSpace(src.Username)
}

// ParseCustomSources decodes the JSON setting value for "plugins.customSources".
func ParseCustomSources(raw any) []CustomSource {
	if raw == nil {
		return nil
	}
	encoded, err := json.Marshal(raw)
	if err != nil {
		return nil
	}
	var parsed []CustomSource
	if err := json.Unmarshal(encoded, &parsed); err != nil {
		return nil
	}
	out := make([]CustomSource, 0, len(parsed))
	for _, s := range parsed {
		s = NormalizeCustomSource(s)
		if ValidateCustomSource(s) == nil {
			out = append(out, s)
		}
	}
	return out
}

func (s *Service) customSoftwareAllowed(src CustomSource, upper string) bool {
	if len(src.Softwares) == 0 {
		return true
	}
	for _, sw := range src.Softwares {
		if strings.EqualFold(strings.TrimSpace(sw), upper) {
			return true
		}
	}
	return false
}

func (s *Service) customCleanupPrefix(src CustomSource, upper, fallback string) string {
	for sw, cp := range src.CleanupPrefix {
		if strings.EqualFold(strings.TrimSpace(sw), upper) && strings.TrimSpace(cp) != "" {
			return strings.TrimSpace(cp)
		}
	}
	return fallback
}

func (s *Service) customAssetPrefix(src CustomSource, software string) (string, string) {
	upper := strings.ToUpper(strings.TrimSpace(software))
	if !s.customSoftwareAllowed(src, upper) {
		return "", ""
	}
	var prefix string
	for sw, p := range src.AssetPrefixes {
		if strings.EqualFold(strings.TrimSpace(sw), upper) {
			prefix = strings.TrimSpace(p)
			break
		}
	}
	if prefix == "" {
		return "", ""
	}
	return prefix, s.customCleanupPrefix(src, upper, prefix)
}

func (s *Service) customMavenArtifact(src CustomSource, software string) (string, string) {
	upper := strings.ToUpper(strings.TrimSpace(software))
	if !s.customSoftwareAllowed(src, upper) {
		return "", ""
	}
	var artifactID string
	for sw, aid := range src.Artifacts {
		if strings.EqualFold(strings.TrimSpace(sw), upper) {
			artifactID = strings.TrimSpace(aid)
			break
		}
	}
	if artifactID == "" {
		return "", ""
	}
	return artifactID, s.customCleanupPrefix(src, upper, artifactID+"-")
}

// ListCustomSources returns validated operator-configured custom plugin sources.
func (s *Service) ListCustomSources(ctx context.Context) []CustomSource {
	return ParseCustomSources(s.settings.Get(ctx, "plugins.customSources"))
}

func (s *Service) customSourceToView(src CustomSource) CustomSourceView {
	globalFallback := ""
	if normalizeProvider(src.Provider) == ProviderGitHub {
		globalFallback = s.token
	}
	tok := ResolveCustomToken(src, globalFallback, os.Getenv)
	user := ResolveCustomUsername(src, os.Getenv)
	view := CustomSourceView{
		ID:                 src.ID,
		DisplayName:        src.DisplayName,
		Provider:           normalizeProvider(src.Provider),
		GithubRepo:         src.GithubRepo,
		BaseURL:            src.BaseURL,
		Repo:               src.Repo,
		MavenRepoURL:       src.MavenRepoURL,
		GroupID:            src.GroupID,
		Artifacts:          src.Artifacts,
		Classifier:         src.Classifier,
		PinnedVersion:      src.PinnedVersion,
		TokenEnv:           src.TokenEnv,
		TokenConfigured:    tok != "",
		UsernameEnv:        src.UsernameEnv,
		UsernameConfigured: user != "",
		Softwares:          src.Softwares,
		AssetPrefixes:      src.AssetPrefixes,
		CleanupPrefix:      src.CleanupPrefix,
		Enabled:            src.Enabled,
		AutoInstall:        src.AutoInstall,
		Scope:              EffectiveCustomScope(src),
	}
	if rec, ok := s.GetUpdateCheckRecord("custom:" + src.ID); ok {
		if rec.LatestRemoteVersion != "" {
			v := rec.LatestRemoteVersion
			view.LatestRemoteVersion = &v
		}
		if rec.LastCheckedAt != "" {
			ts := rec.LastCheckedAt
			view.LastCheckedAt = &ts
		}
	}
	return view
}

// ListCustomSourceViews returns secret-redacted views for API responses.
func (s *Service) ListCustomSourceViews(ctx context.Context) []CustomSourceView {
	sources := s.ListCustomSources(ctx)
	out := make([]CustomSourceView, 0, len(sources))
	for _, src := range sources {
		out = append(out, s.customSourceToView(src))
	}
	return out
}

// GetCustomSource finds a single custom source by ID.
func (s *Service) GetCustomSource(ctx context.Context, id string) *CustomSource {
	needle := strings.TrimSpace(id)
	for _, src := range s.ListCustomSources(ctx) {
		if src.ID == needle {
			cp := src
			return &cp
		}
	}
	return nil
}

// CreateCustomSource validates and appends a new custom plugin source.
func (s *Service) CreateCustomSource(ctx context.Context, input CustomSource, actorID string) (CustomSourceView, *common.ServiceError) {
	src := NormalizeCustomSource(input)
	if err := ValidateCustomSource(src); err != nil {
		return CustomSourceView{}, common.Err(err.Error(), "VALIDATION_ERROR")
	}
	existing := s.ListCustomSources(ctx)
	for _, cur := range existing {
		if cur.ID == src.ID {
			return CustomSourceView{}, common.Err("Custom plugin source ID already exists", "CONFLICT")
		}
	}
	updated := append(existing, src)
	if err := s.settings.Set(ctx, "plugins.customSources", updated, actorID); err != nil {
		return CustomSourceView{}, common.Err("Failed to save custom plugin source", "UPDATE_ERROR")
	}
	return s.customSourceToView(src), nil
}

// UpdateCustomSource updates an existing custom plugin source while preserving
// stored inline token/username secrets when omitted (unless clear* is true).
func (s *Service) UpdateCustomSource(ctx context.Context, id string, input CustomSource, clearToken, clearUsername bool, actorID string) (CustomSourceView, *common.ServiceError) {
	needle := strings.TrimSpace(id)
	existing := s.ListCustomSources(ctx)
	idx := -1
	for i, cur := range existing {
		if cur.ID == needle {
			idx = i
			break
		}
	}
	if idx < 0 {
		return CustomSourceView{}, common.Err("Unknown custom plugin source", "PLUGIN_UNKNOWN")
	}
	prev := existing[idx]
	input.ID = needle
	src := NormalizeCustomSource(input)
	sameOrigin := sameCustomSourceOrigin(prev, src)
	if src.Token == "" && !clearToken && sameOrigin {
		src.Token = prev.Token
	}
	if src.Username == "" && !clearUsername && sameOrigin {
		src.Username = prev.Username
	}
	if err := ValidateCustomSource(src); err != nil {
		return CustomSourceView{}, common.Err(err.Error(), "VALIDATION_ERROR")
	}
	existing[idx] = src
	if err := s.settings.Set(ctx, "plugins.customSources", existing, actorID); err != nil {
		return CustomSourceView{}, common.Err("Failed to update custom plugin source", "UPDATE_ERROR")
	}
	s.invalidateCustomSourceMetadata(&prev)
	s.invalidateCustomSourceMetadata(&src)
	return s.customSourceToView(src), nil
}

func sameCustomSourceOrigin(prev, next CustomSource) bool {
	if !strings.EqualFold(strings.TrimSpace(prev.Provider), strings.TrimSpace(next.Provider)) {
		return false
	}
	switch strings.ToLower(strings.TrimSpace(prev.Provider)) {
	case ProviderGitHub:
		return strings.EqualFold(strings.TrimSpace(prev.Repo), strings.TrimSpace(next.Repo))
	case ProviderForgejo:
		return sameURLOrigin(prev.BaseURL, next.BaseURL) &&
			strings.EqualFold(strings.TrimSpace(prev.Repo), strings.TrimSpace(next.Repo))
	case ProviderMaven:
		return sameURLOrigin(prev.MavenRepoURL, next.MavenRepoURL)
	default:
		return sameURLOrigin(prev.BaseURL, next.BaseURL) &&
			sameURLOrigin(prev.MavenRepoURL, next.MavenRepoURL) &&
			strings.EqualFold(strings.TrimSpace(prev.Repo), strings.TrimSpace(next.Repo))
	}
}

func sameURLOrigin(rawA, rawB string) bool {
	a := strings.TrimSpace(rawA)
	b := strings.TrimSpace(rawB)
	if a == "" && b == "" {
		return true
	}
	uA, errA := url.Parse(a)
	uB, errB := url.Parse(b)
	if errA != nil || errB != nil || uA.Host == "" || uB.Host == "" {
		return false
	}
	return strings.EqualFold(uA.Scheme, uB.Scheme) && strings.EqualFold(uA.Host, uB.Host)
}

// DeleteCustomSource removes a custom plugin source by ID.
func (s *Service) DeleteCustomSource(ctx context.Context, id, actorID string) *common.ServiceError {
	needle := strings.TrimSpace(id)
	existing := s.ListCustomSources(ctx)
	filtered := make([]CustomSource, 0, len(existing))
	var removed *CustomSource
	found := false
	for _, cur := range existing {
		if cur.ID == needle {
			found = true
			cp := cur
			removed = &cp
			continue
		}
		filtered = append(filtered, cur)
	}
	if !found {
		return common.Err("Unknown custom plugin source", "PLUGIN_UNKNOWN")
	}
	if err := s.settings.Set(ctx, "plugins.customSources", filtered, actorID); err != nil {
		return common.Err("Failed to delete custom plugin source", "UPDATE_ERROR")
	}
	s.invalidateCustomSourceMetadata(removed)
	return nil
}

// ResolveCustomArtifact downloads/caches the matching JAR from a configured custom
// provider ("github", "forgejo", or "maven").
func (s *Service) ResolveCustomArtifact(ctx context.Context, src CustomSource, software string) (*CachedArtifact, string, *common.ServiceError) {
	if !src.Enabled {
		return nil, "", nil
	}
	src = NormalizeCustomSource(src)
	switch src.Provider {
	case ProviderForgejo:
		return s.resolveForgejoArtifact(ctx, src, software)
	case ProviderMaven:
		return s.resolveMavenArtifact(ctx, src, software)
	default:
		prefix, cleanupPrefix := s.customAssetPrefix(src, software)
		if prefix == "" {
			return nil, "", nil
		}
		token := ResolveCustomToken(src, s.token, os.Getenv)
		packageID := PackageID("custom-" + src.ID)
		release, svcErr := s.fetchReleaseWithToken(ctx, src.GithubRepo, src.PinnedVersion, token)
		if svcErr != nil {
			if shouldUseOfflineFallback(svcErr) {
				if offline := s.resolveOfflineCustomArtifact(packageID, src.PinnedVersion, software, prefix); offline != nil {
					s.log.Warn("Upstream custom GitHub release lookup failed; serving cached JAR from disk",
						"source", "plugins", "sourceId", src.ID, "version", offline.Version,
						"filename", offline.Filename, "upstreamError", svcErr.Message, "degradedCacheFallback", true)
					return offline, cleanupPrefix, nil
				}
			}
			return nil, "", svcErr
		}
		artifact, svcErr := s.ensureCachedArtifactWithToken(ctx, packageID, release, ArtifactKind(strings.ToLower(software)), prefix, token)
		if svcErr != nil {
			return nil, "", svcErr
		}
		return artifact, cleanupPrefix, nil
	}
}

// PrefetchCustomSource caches all configured software artifacts for a custom plugin source.
func (s *Service) PrefetchCustomSource(ctx context.Context, sourceID string) ([]PrefetchResultRow, *common.ServiceError) {
	src := s.GetCustomSource(ctx, sourceID)
	if src == nil {
		return nil, common.Err("Unknown custom plugin source", "PLUGIN_UNKNOWN")
	}
	if !src.Enabled {
		return nil, common.Err("Custom plugin source is disabled", "PLUGIN_DISABLED")
	}
	s.invalidateCustomSourceMetadata(src)
	softwares := make([]string, 0)
	if normalizeProvider(src.Provider) == ProviderMaven {
		for sw := range src.Artifacts {
			softwares = append(softwares, sw)
		}
	} else {
		for sw := range src.AssetPrefixes {
			softwares = append(softwares, sw)
		}
	}
	results := make([]PrefetchResultRow, 0, len(softwares))
	for _, sw := range softwares {
		artifact, _, svcErr := s.ResolveCustomArtifact(ctx, *src, sw)
		row := PrefetchResultRow{Software: strings.ToUpper(sw), Success: svcErr == nil}
		if svcErr != nil {
			row.Error, row.Code = svcErr.Message, svcErr.Code
		} else if artifact != nil {
			row.Version, row.Filename, row.Size = artifact.Version, artifact.Filename, artifact.Size
		}
		results = append(results, row)
	}
	return results, nil
}

// InstallCustomJarOnDaemon writes a custom plugin JAR onto a server and removes stale matching versions.
func (s *Service) InstallCustomJarOnDaemon(ctx context.Context, serverID, sourceID string) (bool, string, string, *common.ServiceError) {
	src := s.GetCustomSource(ctx, sourceID)
	if src == nil {
		return false, "", "", common.Err("Unknown custom plugin source", "PLUGIN_UNKNOWN")
	}
	server, err := s.q.GetServerByID(ctx, serverID)
	if err != nil {
		return false, "", "", common.Err("Server not found", "NOT_FOUND")
	}
	if s.managedByModuleList(ctx, serverID, src.ID) {
		return false, "", "", errManagedByList
	}
	artifact, cleanupPrefix, svcErr := s.ResolveCustomArtifact(ctx, *src, string(server.Software))
	if svcErr != nil {
		return false, "", "", svcErr
	}
	return s.writePluginArtifactToDaemon(ctx, server.NodeID, server.ID, artifact, cleanupPrefix)
}
