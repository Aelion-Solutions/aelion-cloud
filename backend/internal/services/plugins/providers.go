package plugins

import (
	"bytes"
	"context"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/netutil"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/common"
)

const (
	maxMavenMetadataBytes = 1 << 20 // 1 MiB
	maxCustomRedirectHops = 5
)

type customAuthConfig struct {
	originHost string
	scheme     string // "token" (Forgejo), "bearer" (Maven token-only), "basic" (Maven user+token)
	username   string
	token      string
}

func (s *Service) validateCustomFetchURL(rawURL string) (*url.URL, error) {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil {
		return nil, fmt.Errorf("invalid custom provider URL: %w", err)
	}
	if !strings.EqualFold(u.Scheme, "https") {
		return nil, fmt.Errorf("custom provider URL must use https")
	}
	if u.User != nil {
		return nil, fmt.Errorf("custom provider URL must not contain credentials")
	}
	host := strings.ToLower(strings.TrimSuffix(strings.TrimSpace(u.Hostname()), "."))
	if host == "" {
		return nil, fmt.Errorf("custom provider URL missing host")
	}
	switch host {
	case "metadata.google.internal", "metadata.goog", "metadata.azure.com", "instance-data", "instance-data.ec2.internal":
		return nil, fmt.Errorf("host %q is a blocked cloud metadata endpoint", host)
	}
	if strings.HasSuffix(host, ".metadata.google.internal") {
		return nil, fmt.Errorf("host %q is a blocked cloud metadata endpoint", host)
	}
	if !s.allowPrivateEndpoints && (host == "localhost" || strings.HasSuffix(host, ".localhost")) {
		return nil, fmt.Errorf("host %q is not allowed unless PLUGINS_ALLOW_PRIVATE_ENDPOINTS=true", host)
	}
	if ip := net.ParseIP(host); ip != nil {
		if err := netutil.ValidateIP(ip, s.allowPrivateEndpoints); err != nil {
			return nil, fmt.Errorf("host %q: %w", host, err)
		}
	}
	return u, nil
}

func (s *Service) applyCustomAuthHeader(req *http.Request, target *url.URL, authCfg customAuthConfig) {
	if authCfg.token == "" || !strings.EqualFold(target.Host, authCfg.originHost) {
		return
	}
	switch authCfg.scheme {
	case "token":
		req.Header.Set("Authorization", "token "+authCfg.token)
	case "basic":
		req.SetBasicAuth(authCfg.username, authCfg.token)
	case "bearer":
		req.Header.Set("Authorization", "Bearer "+authCfg.token)
	}
}

func (s *Service) customHTTPFetch(ctx context.Context, targetURL, accept string, authCfg customAuthConfig) (*http.Response, error) {
	current := targetURL
	baseClient := s.customClient
	if baseClient == nil {
		baseClient = newSafeHTTPClient(s.allowPrivateEndpoints)
	}
	client := *baseClient
	client.CheckRedirect = func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}

	for hop := 0; hop < maxCustomRedirectHops; hop++ {
		parsed, err := s.validateCustomFetchURL(current)
		if err != nil {
			return nil, err
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, parsed.String(), nil)
		if err != nil {
			return nil, err
		}
		if accept != "" {
			req.Header.Set("Accept", accept)
		}
		req.Header.Set("User-Agent", "Aelion-Cloud-Panel")
		s.applyCustomAuthHeader(req, parsed, authCfg)

		resp, err := client.Do(req)
		if err != nil {
			return nil, err
		}
		if resp.StatusCode >= 300 && resp.StatusCode < 400 {
			loc := strings.TrimSpace(resp.Header.Get("Location"))
			_ = resp.Body.Close()
			if loc == "" {
				return nil, fmt.Errorf("redirect missing Location (%d)", resp.StatusCode)
			}
			nextURL, err := req.URL.Parse(loc)
			if err != nil {
				return nil, fmt.Errorf("invalid redirect Location: %w", err)
			}
			current = nextURL.String()
			continue
		}
		return resp, nil
	}
	return nil, fmt.Errorf("too many redirects")
}

func (s *Service) fetchForgejoRelease(ctx context.Context, src CustomSource, token string) (ghRelease, *common.ServiceError) {
	baseParsed, err := s.validateCustomFetchURL(src.BaseURL)
	if err != nil {
		return ghRelease{}, common.Err(err.Error(), "PLUGIN_VALIDATION")
	}
	authCfg := customAuthConfig{
		originHost: baseParsed.Host,
		scheme:     "token",
		token:      token,
	}

	candidateURLs := []string{
		fmt.Sprintf("%s/api/v1/repos/%s/releases/latest", src.BaseURL, src.Repo),
	}
	cleanPin := ""
	if src.PinnedVersion != "" {
		cleanPin = strings.TrimPrefix(strings.TrimSpace(src.PinnedVersion), "v")
		if err := validateVersionSegment(cleanPin); err != nil {
			return ghRelease{}, common.Err(err.Error(), "PLUGIN_VALIDATION")
		}
		candidateURLs = []string{
			fmt.Sprintf("%s/api/v1/repos/%s/releases/tags/v%s", src.BaseURL, src.Repo, cleanPin),
			fmt.Sprintf("%s/api/v1/repos/%s/releases/tags/%s", src.BaseURL, src.Repo, cleanPin),
		}
	}
	cacheKey := "fj:" + src.BaseURL + ":" + src.Repo + ":" + cleanPin
	if cached, ok := s.getCachedRelease(cacheKey); ok {
		return cached, nil
	}

	var lastStatus int
	for idx, reqURL := range candidateURLs {
		resp, err := s.customHTTPFetch(ctx, reqURL, "application/json", authCfg)
		if err != nil {
			return ghRelease{}, common.Err(err.Error(), "FORGEJO_HTTP")
		}
		raw, readErr := readLimitedBody(resp.Body, maxReleaseJSONBytes)
		_ = resp.Body.Close()
		lastStatus = resp.StatusCode
		if resp.StatusCode == http.StatusNotFound && idx+1 < len(candidateURLs) {
			continue
		}
		if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
			return ghRelease{}, common.Err("Forgejo rejected authentication credentials", "FORGEJO_AUTH")
		}
		if resp.StatusCode == http.StatusNotFound {
			return ghRelease{}, common.Err("Forgejo release not found", "PLUGIN_RELEASE_NOT_FOUND")
		}
		if resp.StatusCode < 200 || resp.StatusCode >= 300 || readErr != nil {
			return ghRelease{}, common.Err(fmt.Sprintf("Forgejo Releases HTTP %d", resp.StatusCode), "FORGEJO_HTTP")
		}
		var body ghRelease
		if err := json.Unmarshal(raw, &body); err != nil {
			return ghRelease{}, common.Err("Failed to parse Forgejo release", "FORGEJO_HTTP")
		}
		if len(body.Assets) > 0 {
			s.setCachedRelease(cacheKey, body)
		}
		return body, nil
	}
	return ghRelease{}, common.Err(fmt.Sprintf("Forgejo Releases HTTP %d", lastStatus), "FORGEJO_HTTP")
}

func (s *Service) resolveForgejoArtifact(ctx context.Context, src CustomSource, software string) (*CachedArtifact, string, *common.ServiceError) {
	prefix, cleanupPrefix := s.customAssetPrefix(src, software)
	if prefix == "" {
		return nil, "", nil
	}
	token := ResolveCustomToken(src, "", os.Getenv)
	packageID := PackageID("custom-" + src.ID)
	release, svcErr := s.fetchForgejoRelease(ctx, src, token)
	if svcErr != nil {
		if shouldUseOfflineFallback(svcErr) {
			if offline := s.resolveOfflineCustomArtifact(packageID, src.PinnedVersion, software, prefix); offline != nil {
				s.log.Warn("Upstream Forgejo release lookup failed; serving cached JAR from disk",
					"source", "plugins", "sourceId", src.ID, "version", offline.Version,
					"filename", offline.Filename, "upstreamError", svcErr.Message, "degradedCacheFallback", true)
				return offline, cleanupPrefix, nil
			}
		}
		return nil, "", svcErr
	}
	asset := pickAssetByPrefix(release, prefix)
	if asset == nil {
		return nil, "", common.Err(fmt.Sprintf("Release %s missing %s*.jar asset", release.TagName, prefix), "PLUGIN_ASSET_MISSING")
	}
	version, err := safeSegment(strings.TrimPrefix(release.TagName, "v"), "release version")
	if err != nil {
		return nil, "", common.Err(err.Error(), "PLUGIN_RESOLVE_ERROR")
	}
	filename, err := safeSegment(asset.Name, "asset filename")
	if err != nil {
		return nil, "", common.Err(err.Error(), "PLUGIN_RESOLVE_ERROR")
	}
	kind := ArtifactKind(strings.ToLower(software))
	dir, abs, err := s.cacheArtifactPaths(packageID, version, filename)
	if err != nil {
		return nil, "", common.Err(err.Error(), "PLUGIN_RESOLVE_ERROR")
	}
	var (
		artifact *CachedArtifact
		dlErr    *common.ServiceError
	)
	s.withArtifactLock(abs, func() {
		if st, err := os.Stat(abs); err == nil && st.Size() > 0 && (asset.Size <= 0 || st.Size() == asset.Size) {
			artifact = &CachedArtifact{
				PackageID: packageID, Version: version, Kind: kind,
				Filename: filename, AbsolutePath: abs, Size: st.Size(),
			}
			return
		}

		downloadURL := strings.TrimSpace(asset.BrowserDownloadURL)
		if downloadURL == "" {
			downloadURL = strings.TrimSpace(asset.URL)
		}
		baseParsed, err := s.validateCustomFetchURL(src.BaseURL)
		if err != nil {
			dlErr = common.Err(err.Error(), "PLUGIN_VALIDATION")
			return
		}
		resp, err := s.customHTTPFetch(ctx, downloadURL, "application/octet-stream", customAuthConfig{
			originHost: baseParsed.Host,
			scheme:     "token",
			token:      token,
		})
		if err != nil {
			dlErr = common.Err(err.Error(), "PLUGIN_DOWNLOAD_FAILED")
			return
		}
		defer func() { _ = resp.Body.Close() }()
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			dlErr = common.Err(fmt.Sprintf("Failed to download %s: HTTP %d", filename, resp.StatusCode), "PLUGIN_DOWNLOAD_FAILED")
			return
		}
		data, err := readLimitedBody(resp.Body, maxPluginJarBytes)
		if err != nil {
			dlErr = common.Err("Failed to read download", "PLUGIN_DOWNLOAD_FAILED")
			return
		}
		if asset.Size > 0 && int64(len(data)) != asset.Size {
			dlErr = common.Err("Downloaded size mismatch", "PLUGIN_DOWNLOAD_SIZE")
			return
		}
		if err := writeCachedBytes(dir, abs, data); err != nil {
			dlErr = common.Err("Failed to write cache file", "PLUGIN_RESOLVE_ERROR")
			return
		}
		artifact = &CachedArtifact{
			PackageID: packageID, Version: version, Kind: kind,
			Filename: filename, AbsolutePath: abs, Size: int64(len(data)),
		}
	})
	if dlErr != nil {
		return nil, "", dlErr
	}
	return artifact, cleanupPrefix, nil
}

type mavenMetadataXML struct {
	Versioning struct {
		Release string `xml:"release"`
		Latest  string `xml:"latest"`
	} `xml:"versioning"`
}

func parseMavenMetadataVersion(raw []byte) (string, error) {
	dec := xml.NewDecoder(bytes.NewReader(raw))
	dec.Strict = true
	var meta mavenMetadataXML
	if err := dec.Decode(&meta); err != nil {
		return "", fmt.Errorf("failed to parse maven-metadata.xml: %w", err)
	}
	ver := strings.TrimSpace(meta.Versioning.Release)
	if ver == "" {
		ver = strings.TrimSpace(meta.Versioning.Latest)
	}
	if ver == "" {
		return "", fmt.Errorf("maven-metadata.xml missing <release> and <latest>")
	}
	if err := validateVersionSegment(ver); err != nil {
		return "", err
	}
	return ver, nil
}

func mavenAuthConfig(originHost string, src CustomSource) customAuthConfig {
	token := ResolveCustomToken(src, "", os.Getenv)
	user := ResolveCustomUsername(src, os.Getenv)
	if user != "" && token != "" {
		return customAuthConfig{originHost: originHost, scheme: "basic", username: user, token: token}
	}
	if token != "" {
		return customAuthConfig{originHost: originHost, scheme: "bearer", token: token}
	}
	return customAuthConfig{originHost: originHost}
}

func (s *Service) resolveMavenVersion(ctx context.Context, src CustomSource, groupPath, artifactID string, authCfg customAuthConfig) (string, *common.ServiceError) {
	if src.PinnedVersion != "" {
		if err := validateVersionSegment(src.PinnedVersion); err != nil {
			return "", common.Err(err.Error(), "PLUGIN_VALIDATION")
		}
		return src.PinnedVersion, nil
	}
	cacheKey := "mv:" + src.MavenRepoURL + ":" + groupPath + ":" + artifactID
	if cached, ok := s.getCachedMavenVersion(cacheKey); ok {
		return cached, nil
	}
	metaURL := fmt.Sprintf("%s/%s/%s/maven-metadata.xml", src.MavenRepoURL, groupPath, artifactID)
	resp, err := s.customHTTPFetch(ctx, metaURL, "application/xml, text/xml", authCfg)
	if err != nil {
		return "", common.Err(err.Error(), "MAVEN_HTTP")
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		return "", common.Err("Maven repository rejected authentication credentials", "MAVEN_AUTH")
	}
	if resp.StatusCode == http.StatusNotFound {
		return "", common.Err("Maven metadata not found", "PLUGIN_RELEASE_NOT_FOUND")
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", common.Err(fmt.Sprintf("Maven metadata HTTP %d", resp.StatusCode), "MAVEN_HTTP")
	}
	raw, err := readLimitedBody(resp.Body, maxMavenMetadataBytes)
	if err != nil {
		return "", common.Err("Failed to read maven-metadata.xml", "MAVEN_HTTP")
	}
	ver, err := parseMavenMetadataVersion(raw)
	if err != nil {
		return "", common.Err(err.Error(), "MAVEN_METADATA_INVALID")
	}
	s.setCachedMavenVersion(cacheKey, ver)
	return ver, nil
}

func (s *Service) resolveMavenArtifact(ctx context.Context, src CustomSource, software string) (*CachedArtifact, string, *common.ServiceError) {
	artifactID, cleanupPrefix := s.customMavenArtifact(src, software)
	if artifactID == "" {
		return nil, "", nil
	}
	baseParsed, err := s.validateCustomFetchURL(src.MavenRepoURL)
	if err != nil {
		return nil, "", common.Err(err.Error(), "PLUGIN_VALIDATION")
	}
	authCfg := mavenAuthConfig(baseParsed.Host, src)
	groupPath := strings.ReplaceAll(src.GroupID, ".", "/")

	packageID := PackageID("custom-" + src.ID)
	rawVersion, svcErr := s.resolveMavenVersion(ctx, src, groupPath, artifactID, authCfg)
	if svcErr != nil {
		if shouldUseOfflineFallback(svcErr) {
			if offline := s.resolveOfflineMavenArtifact(packageID, src.PinnedVersion, software, artifactID, src.Classifier); offline != nil {
				s.log.Warn("Upstream Maven metadata lookup failed; serving cached JAR from disk",
					"source", "plugins", "sourceId", src.ID, "version", offline.Version,
					"filename", offline.Filename, "upstreamError", svcErr.Message, "degradedCacheFallback", true)
				return offline, cleanupPrefix, nil
			}
		}
		return nil, "", svcErr
	}
	version, err := safeSegment(rawVersion, "maven version")
	if err != nil {
		return nil, "", common.Err(err.Error(), "PLUGIN_RESOLVE_ERROR")
	}

	rawFilename := fmt.Sprintf("%s-%s.jar", artifactID, version)
	if src.Classifier != "" {
		rawFilename = fmt.Sprintf("%s-%s-%s.jar", artifactID, version, src.Classifier)
	}
	filename, err := safeSegment(rawFilename, "maven filename")
	if err != nil {
		return nil, "", common.Err(err.Error(), "PLUGIN_RESOLVE_ERROR")
	}

	kind := ArtifactKind(strings.ToLower(software))
	dir, abs, err := s.cacheArtifactPaths(packageID, version, filename)
	if err != nil {
		return nil, "", common.Err(err.Error(), "PLUGIN_RESOLVE_ERROR")
	}
	var (
		artifact *CachedArtifact
		dlErr    *common.ServiceError
	)
	s.withArtifactLock(abs, func() {
		if st, err := os.Stat(abs); err == nil && st.Size() > 0 {
			artifact = &CachedArtifact{
				PackageID: packageID, Version: version, Kind: kind,
				Filename: filename, AbsolutePath: abs, Size: st.Size(),
			}
			return
		}

		jarURL := fmt.Sprintf("%s/%s/%s/%s/%s", src.MavenRepoURL, groupPath, artifactID, version, filename)
		resp, err := s.customHTTPFetch(ctx, jarURL, "application/java-archive, application/octet-stream", authCfg)
		if err != nil {
			dlErr = common.Err(err.Error(), "PLUGIN_DOWNLOAD_FAILED")
			return
		}
		defer func() { _ = resp.Body.Close() }()
		if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
			dlErr = common.Err("Maven repository rejected authentication credentials", "MAVEN_AUTH")
			return
		}
		if resp.StatusCode == http.StatusNotFound {
			dlErr = common.Err(fmt.Sprintf("Maven artifact %s not found", filename), "PLUGIN_ASSET_MISSING")
			return
		}
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			dlErr = common.Err(fmt.Sprintf("Failed to download %s: HTTP %d", filename, resp.StatusCode), "PLUGIN_DOWNLOAD_FAILED")
			return
		}
		data, err := readLimitedBody(resp.Body, maxPluginJarBytes)
		if err != nil {
			dlErr = common.Err("Failed to read download", "PLUGIN_DOWNLOAD_FAILED")
			return
		}
		if err := writeCachedBytes(dir, abs, data); err != nil {
			dlErr = common.Err("Failed to write cache file", "PLUGIN_RESOLVE_ERROR")
			return
		}
		artifact = &CachedArtifact{
			PackageID: packageID, Version: version, Kind: kind,
			Filename: filename, AbsolutePath: abs, Size: int64(len(data)),
		}
	})
	if dlErr != nil {
		return nil, "", dlErr
	}
	return artifact, cleanupPrefix, nil
}

func (s *Service) cacheArtifactPaths(packageID PackageID, version, filename string) (dir, abs string, err error) {
	dir, err = containedUnder(s.cacheRoot(), string(packageID), version)
	if err != nil {
		return "", "", err
	}
	abs, err = containedUnder(dir, filename)
	if err != nil {
		return "", "", err
	}
	return dir, abs, nil
}

func writeCachedBytes(dir, abs string, data []byte) error {
	return writeFileAtomic(dir, abs, data)
}
