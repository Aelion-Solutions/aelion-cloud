package provision

import (
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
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
	maxDownloadRedirects = 10

	defaultFillBase       = "https://fill.papermc.io/v3"
	defaultMojangManifest = "https://launchermeta.mojang.com/mc/game/version_manifest_v2.json"
	defaultFabricMeta     = "https://meta.fabricmc.net/v2"
	defaultForgeMaven     = "https://maven.minecraftforge.net/net/minecraftforge/forge"
)

// Overridable for tests.
var (
	fillAPIBase       = defaultFillBase
	mojangManifestURL = defaultMojangManifest
	fabricMetaBase    = defaultFabricMeta
	forgeMavenBase    = defaultForgeMaven
	bungeeCIBase      = "https://ci.md-5.net/job/BungeeCord"
	httpClient        = newDownloadHTTPClient()
	javaExecutable    = "java"
)

// newDownloadHTTPClient returns an HTTP client that re-validates every redirect
// hop against the same public-host rules as the initial URL.
func newDownloadHTTPClient() *http.Client {
	return &http.Client{
		Timeout: 120 * time.Second,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= maxDownloadRedirects {
				return fmt.Errorf("too many redirects")
			}
			if req.URL == nil {
				return fmt.Errorf("redirect missing URL")
			}
			if err := validateDownloadURL(req.URL.String()); err != nil {
				return fmt.Errorf("redirect blocked: %w", err)
			}
			return nil
		},
	}
}

func downloadUserAgent() string {
	return fmt.Sprintf("aelion-cloud/%s (+https://github.com/Aelion-Solutions/aelion-cloud) daemon/%s",
		version.Version, version.ProductNameShort)
}

func (m *Manager) downloadServerJar(req SetupRequest, serverPath string) (string, error) {
	jarPath := filepath.Join(serverPath, "server.jar")
	switch req.Software {
	case cloudv2.ServerSoftware_SERVER_SOFTWARE_CUSTOM:
		if req.CustomJarURL == "" {
			return "", fmt.Errorf("custom jar URL required")
		}
		if err := m.downloadWithRetries(req.CustomJarURL, jarPath); err != nil {
			return "", err
		}
		return "server.jar", nil
	case cloudv2.ServerSoftware_SERVER_SOFTWARE_PAPER:
		if err := m.downloadFillProject("paper", req.Version, jarPath); err != nil {
			return "", err
		}
		return "server.jar", nil
	case cloudv2.ServerSoftware_SERVER_SOFTWARE_VELOCITY:
		if err := m.downloadFillProject("velocity", req.Version, jarPath); err != nil {
			return "", err
		}
		return "server.jar", nil
	case cloudv2.ServerSoftware_SERVER_SOFTWARE_BUNGEECORD:
		if err := m.downloadBungeeCord(req.Version, jarPath); err != nil {
			return "", err
		}
		return "server.jar", nil
	case cloudv2.ServerSoftware_SERVER_SOFTWARE_VANILLA:
		if err := m.downloadVanilla(req.Version, jarPath); err != nil {
			return "", err
		}
		return "server.jar", nil
	case cloudv2.ServerSoftware_SERVER_SOFTWARE_FABRIC:
		if err := m.downloadFabric(req.Version, jarPath); err != nil {
			return "", err
		}
		return "server.jar", nil
	case cloudv2.ServerSoftware_SERVER_SOFTWARE_FORGE:
		return m.downloadForge(req.Version, serverPath)
	default:
		return "", fmt.Errorf("unsupported software: %s", req.Software.String())
	}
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
	api := fmt.Sprintf("%s/projects/%s/versions/%s/builds", fillAPIBase, project, version)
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
		dlURL = fmt.Sprintf("%s/%s/artifact/bootstrap/target/BungeeCord.jar", bungeeCIBase, version)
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
	var manifest mojangManifest
	if err := fetchJSON(mojangManifestURL, &manifest); err != nil {
		return err
	}
	var versionURL string
	for _, v := range manifest.Versions {
		if v.ID == version {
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
	var loaders []fabricLoaderEntry
	if err := fetchJSON(fmt.Sprintf("%s/versions/loader/%s", fabricMetaBase, gameVersion), &loaders); err != nil {
		return err
	}
	if len(loaders) == 0 {
		return fmt.Errorf("no fabric loader for game version %s", gameVersion)
	}
	loaderVersion := loaders[0].Loader.Version
	for _, entry := range loaders {
		if entry.Loader.Stable {
			loaderVersion = entry.Loader.Version
			break
		}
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

	dlURL := fmt.Sprintf("%s/versions/loader/%s/%s/%s/server/jar",
		fabricMetaBase, gameVersion, loaderVersion, installerVersion)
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
	installerURL := fmt.Sprintf("%s/%s/forge-%s-installer.jar", forgeMavenBase, fullVersion, fullVersion)
	installerPath := filepath.Join(serverPath, "forge-installer.jar")
	if err := m.downloadWithRetries(installerURL, installerPath); err != nil {
		return "", err
	}
	defer func() { _ = os.Remove(installerPath) }()

	cmd := exec.Command(javaExecutable, "-jar", installerPath, "--installServer")
	cmd.Dir = serverPath
	out, err := cmd.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("forge installer failed: %w: %s", err, truncateOutput(string(out), 500))
	}

	jar, err := findForgeStartupJar(serverPath, fullVersion)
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
	// Already a full forge id.
	if strings.Count(requested, "-") >= 1 && !isLikelyMinecraftOnly(requested) {
		return requested, nil
	}

	var meta mavenMetadata
	if err := fetchXML(forgeMavenBase+"/maven-metadata.xml", &meta); err != nil {
		return "", err
	}
	candidates := make([]string, 0)
	prefix := requested + "-"
	for _, v := range meta.Versioning.Versions.Version {
		if strings.HasPrefix(v, prefix) {
			candidates = append(candidates, v)
		}
	}
	if len(candidates) == 0 {
		return "", fmt.Errorf("no forge builds for minecraft %s", requested)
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
	if _, err := os.Stat(filepath.Join(serverPath, "server.jar")); err == nil {
		return "server.jar", nil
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
	if err := fsperm.MkdirAll(filepath.Dir(dest)); err != nil {
		return err
	}
	f, err := fsperm.CreateFile(dest)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	_, err = io.Copy(f, io.LimitReader(resp.Body, maxDownloadSize))
	return err
}

func fetchJSON(rawURL string, v any) error {
	req, err := http.NewRequest(http.MethodGet, rawURL, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", downloadUserAgent())
	req.Header.Set("Accept", "application/json")
	resp, err := httpClient.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode >= 400 {
		return fmt.Errorf("fetch %s failed: %s", rawURL, resp.Status)
	}
	return json.NewDecoder(resp.Body).Decode(v)
}

func fetchXML(rawURL string, v any) error {
	req, err := http.NewRequest(http.MethodGet, rawURL, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", downloadUserAgent())
	req.Header.Set("Accept", "application/xml, text/xml, */*")
	resp, err := httpClient.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode >= 400 {
		return fmt.Errorf("fetch %s failed: %s", rawURL, resp.Status)
	}
	return xml.NewDecoder(resp.Body).Decode(v)
}
