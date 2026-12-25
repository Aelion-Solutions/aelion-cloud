package provision

import (
	"context"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/fsperm"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/version"

	cloudv2 "github.com/Aelion-Solutions/aelion-cloud/daemon/gen/go/aelion/cloud/v2/types"
)

const (
	downloadRetries      = 3
	downloadRetryWait    = 2 * time.Second
	maxDownloadSize      = 2 * 1024 * 1024 * 1024 // 2 GB
	maxMetadataBytes     = 16 * 1024 * 1024       // 16 MiB for version JSON/XML metadata
	maxDownloadRedirects = 10

	defaultFillBase       = "https://fill.papermc.io/v3"
	defaultMojangManifest = "https://launchermeta.mojang.com/mc/game/version_manifest_v2.json"
	defaultFabricMeta     = "https://meta.fabricmc.net/v2"
	defaultForgeMaven     = "https://maven.minecraftforge.net/net/minecraftforge/forge"
)

var safeVersionRE = regexp.MustCompile(`^[0-9A-Za-z._+-]{1,128}$`)

// Overridable for tests.
var (
	fillAPIBase         = defaultFillBase
	mojangManifestURL   = defaultMojangManifest
	fabricMetaBase      = defaultFabricMeta
	forgeMavenBase      = defaultForgeMaven
	bungeeCIBase        = "https://ci.md-5.net/job/BungeeCord"
	httpClient          = newDownloadHTTPClient()
	javaExecutable      = "java"
	forgeInstallTimeout = 10 * time.Minute
	maxDownloadBytes    = int64(maxDownloadSize)
)

// newDownloadHTTPClient returns an HTTP client that uses DNS-rebinding-safe
// dialing and re-validates every redirect hop (blocking scheme downgrades and
// non-public hosts).
func newDownloadHTTPClient() *http.Client {
	return &http.Client{
		Timeout:   120 * time.Second,
		Transport: newSafeDownloadTransport(),
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= maxDownloadRedirects {
				return fmt.Errorf("too many redirects")
			}
			if req.URL == nil {
				return fmt.Errorf("redirect missing URL")
			}
			if len(via) > 0 && via[len(via)-1].URL != nil &&
				via[len(via)-1].URL.Scheme == "https" && req.URL.Scheme != "https" {
				return fmt.Errorf("redirect blocked: scheme downgrade from https to %s", req.URL.Scheme)
			}
			if err := validateDownloadURL(req.URL.String()); err != nil {
				return fmt.Errorf("redirect blocked: %w", err)
			}
			return nil
		},
	}
}

func validateDownloadVersion(raw string) (string, error) {
	v := strings.TrimSpace(raw)
	if v == "" || strings.HasPrefix(v, ".") || strings.Contains(v, "..") || !safeVersionRE.MatchString(v) {
		return "", fmt.Errorf("invalid server version %q", raw)
	}
	return v, nil
}

func downloadUserAgent() string {
	return fmt.Sprintf("aelion-cloud/%s (+https://github.com/Aelion-Solutions/aelion-cloud) daemon/%s",
		version.Version, version.ProductNameShort)
}

func (m *Manager) downloadServerJar(req SetupRequest, serverPath string) (string, error) {
	jarPath := filepath.Join(serverPath, defaultServerJar)
	var err error
	switch req.Software {
	case cloudv2.ServerSoftware_SERVER_SOFTWARE_CUSTOM:
		if req.CustomJarURL == "" {
			return "", fmt.Errorf("custom jar URL required")
		}
		err = m.downloadWithRetries(req.CustomJarURL, jarPath)
	case cloudv2.ServerSoftware_SERVER_SOFTWARE_PAPER:
		err = m.downloadFillProject("paper", req.Version, jarPath)
	case cloudv2.ServerSoftware_SERVER_SOFTWARE_VELOCITY:
		err = m.downloadFillProject("velocity", req.Version, jarPath)
	case cloudv2.ServerSoftware_SERVER_SOFTWARE_BUNGEECORD:
		err = m.downloadBungeeCord(req.Version, jarPath)
	case cloudv2.ServerSoftware_SERVER_SOFTWARE_VANILLA:
		err = m.downloadVanilla(req.Version, jarPath)
	case cloudv2.ServerSoftware_SERVER_SOFTWARE_FABRIC:
		err = m.downloadFabric(req.Version, jarPath)
	case cloudv2.ServerSoftware_SERVER_SOFTWARE_FORGE:
		return m.downloadForge(req.Version, serverPath)
	default:
		return "", fmt.Errorf("unsupported software: %s", req.Software.String())
	}
	if err != nil {
		return "", err
	}
	return defaultServerJar, nil
}

type fillDownload struct {
	Name string `json:"name"`
	URL  string `json:"url"`
}

type fillBuild struct {
	ID        int                     `json:"id"`
	Channel   string                  `json:"channel"`
	Downloads map[string]fillDownload `json:"downloads"`
}

func (m *Manager) downloadFillProject(project, version, dest string) error {
	cleanVer, err := validateDownloadVersion(version)
	if err != nil {
		return err
	}
	api := fmt.Sprintf("%s/projects/%s/versions/%s/builds", fillAPIBase, url.PathEscape(project), url.PathEscape(cleanVer))
	var builds []fillBuild
	if err := fetchJSON(api, &builds); err != nil {
		return err
	}
	if len(builds) == 0 {
		return fmt.Errorf("no %s builds for version %s", project, version)
	}

	var chosen *fillBuild
	for i := range builds {
		if strings.EqualFold(builds[i].Channel, "STABLE") {
			chosen = &builds[i]
			break
		}
	}
	if chosen == nil {
		chosen = &builds[0]
	}

	dl, ok := chosen.Downloads["server:default"]
	if !ok || dl.URL == "" {
		return fmt.Errorf("no server:default download for %s %s build %d", project, version, chosen.ID)
	}
	return m.downloadWithRetries(dl.URL, dest)
}

func (m *Manager) downloadBungeeCord(version, dest string) error {
	dlURL := bungeeCIBase + "/lastSuccessfulBuild/artifact/bootstrap/target/BungeeCord.jar"
	if version != "" && version != "latest" {
		cleanVer, err := validateDownloadVersion(version)
		if err != nil {
			return err
		}
		dlURL = fmt.Sprintf("%s/%s/artifact/bootstrap/target/BungeeCord.jar", bungeeCIBase, url.PathEscape(cleanVer))
	}
	return m.downloadWithRetries(dlURL, dest)
}

type mojangManifest struct {
	Versions []struct {
		ID  string `json:"id"`
		URL string `json:"url"`
	} `json:"versions"`
}

type mojangVersionJSON struct {
	Downloads struct {
		Server struct {
			URL string `json:"url"`
		} `json:"server"`
	} `json:"downloads"`
}

func (m *Manager) downloadVanilla(version, dest string) error {
	cleanVer, err := validateDownloadVersion(version)
	if err != nil {
		return err
	}
	var manifest mojangManifest
	if err := fetchJSON(mojangManifestURL, &manifest); err != nil {
		return err
	}
	var versionURL string
	for _, v := range manifest.Versions {
		if v.ID == cleanVer {
			versionURL = v.URL
			break
		}
	}
	if versionURL == "" {
		return fmt.Errorf("vanilla version %s not found", version)
	}
	var detail mojangVersionJSON
	if err := fetchJSON(versionURL, &detail); err != nil {
		return err
	}
	if detail.Downloads.Server.URL == "" {
		return fmt.Errorf("vanilla version %s has no server download", version)
	}
	return m.downloadWithRetries(detail.Downloads.Server.URL, dest)
}

type fabricVersionEntry struct {
	Version string `json:"version"`
	Stable  bool   `json:"stable"`
}

type fabricLoaderEntry struct {
	Loader struct {
		Version string `json:"version"`
		Stable  bool   `json:"stable"`
	} `json:"loader"`
}

func (m *Manager) downloadFabric(gameVersion, dest string) error {
	cleanGame, err := validateDownloadVersion(gameVersion)
	if err != nil {
		return err
	}
	var loaders []fabricLoaderEntry
	if err := fetchJSON(fmt.Sprintf("%s/versions/loader/%s", fabricMetaBase, url.PathEscape(cleanGame)), &loaders); err != nil {
		return err
	}
	if len(loaders) == 0 {
		return fmt.Errorf("no fabric loader for game version %s", cleanGame)
	}
	loaderVersion := loaders[0].Loader.Version
	for _, entry := range loaders {
		if entry.Loader.Stable {
			loaderVersion = entry.Loader.Version
			break
		}
	}
	cleanLoader, err := validateDownloadVersion(loaderVersion)
	if err != nil {
		return err
	}

	var installers []fabricVersionEntry
	if err := fetchJSON(fmt.Sprintf("%s/versions/installer", fabricMetaBase), &installers); err != nil {
		return err
	}
	if len(installers) == 0 {
		return fmt.Errorf("no fabric installer versions available")
	}
	installerVersion := installers[0].Version
	for _, entry := range installers {
		if entry.Stable {
			installerVersion = entry.Version
			break
		}
	}
	cleanInstaller, err := validateDownloadVersion(installerVersion)
	if err != nil {
		return err
	}

	dlURL := fmt.Sprintf("%s/versions/loader/%s/%s/%s/server/jar",
		fabricMetaBase, url.PathEscape(cleanGame), url.PathEscape(cleanLoader), url.PathEscape(cleanInstaller))
	return m.downloadWithRetries(dlURL, dest)
}

type mavenMetadata struct {
	XMLName    xml.Name `xml:"metadata"`
	Versioning struct {
		Versions struct {
			Version []string `xml:"version"`
		} `xml:"versions"`
	} `xml:"versioning"`
}

func (m *Manager) downloadForge(version, serverPath string) (string, error) {
	fullVersion, err := resolveForgeVersion(version)
	if err != nil {
		return "", err
	}
	cleanFull, err := validateDownloadVersion(fullVersion)
	if err != nil {
		return "", err
	}
	installerURL := fmt.Sprintf("%s/%s/forge-%s-installer.jar", forgeMavenBase, url.PathEscape(cleanFull), url.PathEscape(cleanFull))
	installerPath := filepath.Join(serverPath, "forge-installer.jar")
	if err := m.downloadWithRetries(installerURL, installerPath); err != nil {
		return "", err
	}
	defer func() { _ = os.Remove(installerPath) }()

	ctx, cancel := context.WithTimeout(context.Background(), forgeInstallTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, javaExecutable, "-jar", installerPath, "--installServer")
	cmd.Dir = serverPath
	out, err := cmd.CombinedOutput()
	if err != nil {
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return "", fmt.Errorf("forge installer timed out after %s: %s", forgeInstallTimeout, truncateOutput(string(out), 500))
		}
		return "", fmt.Errorf("forge installer failed: %w: %s", err, truncateOutput(string(out), 500))
	}

	jar, err := findForgeStartupJar(serverPath, cleanFull)
	if err != nil {
		return "", err
	}
	return jar, nil
}

func resolveForgeVersion(requested string) (string, error) {
	requested = strings.TrimSpace(requested)
	if requested == "" || requested == "latest" {
		return "", fmt.Errorf("forge version required (use mc-forge id, e.g. 1.21.1-52.0.16)")
	}
	cleanReq, err := validateDownloadVersion(requested)
	if err != nil {
		return "", err
	}
	// Already a full forge id.
	if strings.Count(cleanReq, "-") >= 1 && !isLikelyMinecraftOnly(cleanReq) {
		return cleanReq, nil
	}

	var meta mavenMetadata
	if err := fetchXML(forgeMavenBase+"/maven-metadata.xml", &meta); err != nil {
		return "", err
	}
	candidates := make([]string, 0)
	prefix := cleanReq + "-"
	for _, v := range meta.Versioning.Versions.Version {
		if strings.HasPrefix(v, prefix) {
			if _, vErr := validateDownloadVersion(v); vErr == nil {
				candidates = append(candidates, v)
			}
		}
	}
	if len(candidates) == 0 {
		return "", fmt.Errorf("no forge builds for minecraft %s", cleanReq)
	}
	sort.Slice(candidates, func(i, j int) bool {
		return compareVersionParts(candidates[i], candidates[j]) > 0
	})
	return candidates[0], nil
}

func isLikelyMinecraftOnly(v string) bool {
	// "1.21.1" has dots and no forge build segment after last hyphen pattern like 1.21.1-52.0.16
	parts := strings.Split(v, "-")
	if len(parts) != 1 {
		return false
	}
	return strings.Contains(v, ".")
}

func findForgeStartupJar(serverPath, fullVersion string) (string, error) {
	entries, err := os.ReadDir(serverPath)
	if err != nil {
		return "", err
	}
	var shim, forgeNamed, anyForge string
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		name := e.Name()
		lower := strings.ToLower(name)
		if !strings.HasSuffix(lower, ".jar") {
			continue
		}
		if strings.Contains(lower, "installer") {
			continue
		}
		if strings.HasSuffix(lower, "-shim.jar") {
			shim = name
			continue
		}
		if strings.Contains(lower, "forge-"+strings.ToLower(fullVersion)) ||
			strings.HasPrefix(lower, "forge-") {
			if strings.Contains(lower, "universal") || strings.Contains(lower, "server") {
				forgeNamed = name
			} else if anyForge == "" {
				anyForge = name
			}
		}
	}
	if shim != "" {
		return shim, nil
	}
	if forgeNamed != "" {
		return forgeNamed, nil
	}
	if anyForge != "" {
		return anyForge, nil
	}
	// Fall back to server.jar if installer wrote one.
	if _, err := os.Stat(filepath.Join(serverPath, defaultServerJar)); err == nil {
		return defaultServerJar, nil
	}
	return "", fmt.Errorf("forge install completed but no startup jar found for %s", fullVersion)
}

func truncateOutput(s string, n int) string {
	s = strings.TrimSpace(s)
	if len(s) <= n {
		return s
	}
	return s[:n] + "..."
}

func compareVersionParts(a, b string) int {
	pa := strings.FieldsFunc(a, func(r rune) bool {
		return r == '.' || r == '-' || r == '+'
	})
	pb := strings.FieldsFunc(b, func(r rune) bool {
		return r == '.' || r == '-' || r == '+'
	})
	n := len(pa)
	if len(pb) > n {
		n = len(pb)
	}
	for i := 0; i < n; i++ {
		var ai, bi int
		if i < len(pa) {
			ai, _ = strconv.Atoi(pa[i])
		}
		if i < len(pb) {
			bi, _ = strconv.Atoi(pb[i])
		}
		if ai != bi {
			return ai - bi
		}
	}
	return 0
}

func (m *Manager) downloadWithRetries(rawURL, dest string) error {
	var last error
	for attempt := 1; attempt <= downloadRetries; attempt++ {
		if err := downloadFile(rawURL, dest); err != nil {
			last = err
			if attempt < downloadRetries {
				time.Sleep(downloadRetryWait * time.Duration(attempt))
			}
			continue
		}
		return nil
	}
	return last
}

func downloadFile(rawURL, dest string) error {
	if err := validateDownloadURL(rawURL); err != nil {
		return err
	}
	if st, statErr := os.Stat(dest); statErr == nil && st.IsDir() {
		return fmt.Errorf("download destination %s is a directory", dest)
	}
	req, err := http.NewRequest(http.MethodGet, rawURL, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", downloadUserAgent())
	resp, err := httpClient.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode >= 400 {
		return fmt.Errorf("download failed: %s", resp.Status)
	}
	destDir := filepath.Dir(dest)
	if err := fsperm.MkdirAll(destDir); err != nil {
		return err
	}

	tmp, err := os.CreateTemp(destDir, ".dl-*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	cleanupTmp := true
	defer func() {
		if cleanupTmp {
			_ = os.Remove(tmpPath)
		}
	}()

	n, copyErr := io.Copy(tmp, io.LimitReader(resp.Body, maxDownloadBytes+1))
	if copyErr != nil {
		_ = tmp.Close()
		return copyErr
	}
	if n > maxDownloadBytes {
		_ = tmp.Close()
		return fmt.Errorf("download exceeds maximum allowed size (%d bytes)", maxDownloadBytes)
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	fsperm.ChmodFile(tmpPath)
	if err := os.Rename(tmpPath, dest); err != nil {
		return err
	}
	cleanupTmp = false
	return nil
}

func fetchDecode(rawURL, accept string, decode func(io.Reader) error) error {
	if err := validateDownloadURL(rawURL); err != nil {
		return err
	}
	req, err := http.NewRequest(http.MethodGet, rawURL, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", downloadUserAgent())
	req.Header.Set("Accept", accept)
	resp, err := httpClient.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode >= 400 {
		return fmt.Errorf("fetch %s failed: %s", rawURL, resp.Status)
	}
	return decode(io.LimitReader(resp.Body, maxMetadataBytes))
}

func fetchJSON(rawURL string, v any) error {
	return fetchDecode(rawURL, "application/json", func(r io.Reader) error {
		return json.NewDecoder(r).Decode(v)
	})
}

func fetchXML(rawURL string, v any) error {
	return fetchDecode(rawURL, "application/xml, text/xml, */*", func(r io.Reader) error {
		return xml.NewDecoder(r).Decode(v)
	})
}
