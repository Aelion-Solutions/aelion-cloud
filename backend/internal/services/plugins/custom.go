package plugins

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"regexp"
	"strings"
	"time"

	types "github.com/Aelion-Solutions/aelion-cloud/backend/gen/go/aelion/cloud/v2/types"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/controls"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/common"
)

var (
	customIDRE   = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,63}$`)
	githubRepoRE = regexp.MustCompile(`^[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+$`)
	allowedEnvRE = regexp.MustCompile(`^[A-Z][A-Z0-9_]*(?:_TOKEN|_PAT)$`)
)

// CustomSource describes an operator-configured public or private GitHub Release plugin source
// (stored in system setting "plugins.customSources"). Zero private plugin names are hardcoded in
// Aelion Cloud; operators supply their own repo, asset prefixes, and optional PAT / tokenEnv.
type CustomSource struct {
	ID            string            `json:"id"`
	DisplayName   string            `json:"displayName"`
	GithubRepo    string            `json:"githubRepo"`
	PinnedVersion string            `json:"pinnedVersion,omitempty"`
	TokenEnv      string            `json:"tokenEnv,omitempty"`
	Token         string            `json:"token,omitempty"`
	Softwares     []string          `json:"softwares"`
	AssetPrefixes map[string]string `json:"assetPrefixes"`
	CleanupPrefix map[string]string `json:"cleanupPrefix,omitempty"`
	Enabled       bool              `json:"enabled"`
	AutoInstall   bool              `json:"autoInstall,omitempty"`
}

// CustomSourceView is the API-safe representation of a CustomSource with secrets redacted.
type CustomSourceView struct {
	ID              string            `json:"id"`
	DisplayName     string            `json:"displayName"`
	GithubRepo      string            `json:"githubRepo"`
	PinnedVersion   string            `json:"pinnedVersion,omitempty"`
	TokenEnv        string            `json:"tokenEnv,omitempty"`
	TokenConfigured bool              `json:"tokenConfigured"`
	Softwares       []string          `json:"softwares"`
	AssetPrefixes   map[string]string `json:"assetPrefixes"`
	CleanupPrefix   map[string]string `json:"cleanupPrefix,omitempty"`
	Enabled         bool              `json:"enabled"`
	AutoInstall     bool              `json:"autoInstall"`
}

// ValidateCustomSource enforces safe IDs, GitHub owner/repo syntax, and restricted token env names.
func ValidateCustomSource(src CustomSource) error {
	id := strings.TrimSpace(src.ID)
	if !customIDRE.MatchString(id) {
		return fmt.Errorf("invalid custom plugin id %q (expected lowercase alphanumeric and hyphens)", id)
	}
	if GetPackage(id) != nil {
		return fmt.Errorf("custom plugin id %q conflicts with built-in package", id)
	}
	repo := normalizeGithubRepo(src.GithubRepo)
	if !githubRepoRE.MatchString(repo) || strings.Contains(repo, "..") {
		return fmt.Errorf("invalid githubRepo %q (expected owner/repo)", src.GithubRepo)
	}
	if envName := strings.TrimSpace(src.TokenEnv); envName != "" && !allowedEnvRE.MatchString(envName) {
		return fmt.Errorf("tokenEnv %q must match *_TOKEN or *_PAT", envName)
	}
	if len(src.AssetPrefixes) == 0 {
		return fmt.Errorf("custom plugin %q requires at least one assetPrefixes entry", id)
	}
	for sw, prefix := range src.AssetPrefixes {
		if strings.TrimSpace(sw) == "" || strings.TrimSpace(prefix) == "" {
			return fmt.Errorf("custom plugin %q has blank software or asset prefix", id)
		}
	}
	return nil
}

// ResolveCustomToken resolves the GitHub bearer token for a custom source without exposing arbitrary env vars.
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
		s.ID = strings.TrimSpace(s.ID)
		s.GithubRepo = normalizeGithubRepo(s.GithubRepo)
		s.PinnedVersion = strings.TrimPrefix(strings.TrimSpace(s.PinnedVersion), "v")
		if s.DisplayName == "" {
			s.DisplayName = s.ID
		}
		if ValidateCustomSource(s) == nil {
			out = append(out, s)
		}
	}
	return out
}

func (s *Service) customAssetPrefix(src CustomSource, software string) (string, string) {
	upper := strings.ToUpper(strings.TrimSpace(software))
	if len(src.Softwares) > 0 {
		matched := false
		for _, sw := range src.Softwares {
			if strings.EqualFold(strings.TrimSpace(sw), upper) {
				matched = true
				break
			}
		}
		if !matched {
			return "", ""
		}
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
	cleanup := prefix
	for sw, cp := range src.CleanupPrefix {
		if strings.EqualFold(strings.TrimSpace(sw), upper) && strings.TrimSpace(cp) != "" {
			cleanup = strings.TrimSpace(cp)
			break
		}
	}
	return prefix, cleanup
}

// ListCustomSources returns validated operator-configured custom plugin sources.
func (s *Service) ListCustomSources(ctx context.Context) []CustomSource {
	return ParseCustomSources(s.settings.Get(ctx, "plugins.customSources"))
}

// ListCustomSourceViews returns secret-redacted views for API responses.
func (s *Service) ListCustomSourceViews(ctx context.Context) []CustomSourceView {
	sources := s.ListCustomSources(ctx)
	out := make([]CustomSourceView, 0, len(sources))
	for _, src := range sources {
		tok := ResolveCustomToken(src, s.token, os.Getenv)
		out = append(out, CustomSourceView{
			ID: src.ID, DisplayName: src.DisplayName, GithubRepo: src.GithubRepo,
			PinnedVersion: src.PinnedVersion, TokenEnv: src.TokenEnv,
			TokenConfigured: tok != "", Softwares: src.Softwares,
			AssetPrefixes: src.AssetPrefixes, CleanupPrefix: src.CleanupPrefix,
			Enabled: src.Enabled, AutoInstall: src.AutoInstall,
		})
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

// ResolveCustomArtifact downloads/caches the matching JAR from a custom (public or private) GitHub Release.
func (s *Service) ResolveCustomArtifact(ctx context.Context, src CustomSource, software string) (*CachedArtifact, string, *common.ServiceError) {
	if !src.Enabled {
		return nil, "", nil
	}
	prefix, cleanupPrefix := s.customAssetPrefix(src, software)
	if prefix == "" {
		return nil, "", nil
	}
	token := ResolveCustomToken(src, s.token, os.Getenv)
	release, svcErr := s.fetchReleaseWithToken(ctx, src.GithubRepo, src.PinnedVersion, token)
	if svcErr != nil {
		return nil, "", svcErr
	}
	artifact, svcErr := s.ensureCachedArtifactWithToken(ctx, PackageID("custom-"+src.ID), release, ArtifactKind(strings.ToLower(software)), prefix, token)
	if svcErr != nil {
		return nil, "", svcErr
	}
	return artifact, cleanupPrefix, nil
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
	results := make([]PrefetchResultRow, 0, len(src.AssetPrefixes))
	for sw := range src.AssetPrefixes {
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
	artifact, cleanupPrefix, svcErr := s.ResolveCustomArtifact(ctx, *src, string(server.Software))
	if svcErr != nil {
		return false, "", "", svcErr
	}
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
	result := s.nodes.RequestNodeControl(ctx, server.NodeID, controls.WriteFile(&types.WriteFileRequest{
		ServerId: server.ID, Path: rel, Content: content, Encoding: &encoding,
	}), 60*time.Second, true)
	if result == nil || !result.Success {
		msg := "Daemon rejected plugin JAR write"
		if result != nil && result.Error != "" {
			msg = result.Error
		}
		return false, "", "", common.Err(msg, "PLUGIN_WRITE_FAILED")
	}
	s.cleanupStaleJars(ctx, server.NodeID, server.ID, cleanupPrefix, artifact.Filename)
	return true, artifact.Filename, artifact.Version, nil
}
