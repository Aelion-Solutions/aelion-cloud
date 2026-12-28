package softwareversions

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/aero"
)

const (
	fillV3Base     = "https://fill.papermc.io/v3"
	mojangManifest = "https://launchermeta.mojang.com/mc/game/version_manifest_v2.json"
	fabricMetaBase = "https://meta.fabricmc.net/v2"
	forgeMavenMeta = "https://maven.minecraftforge.net/net/minecraftforge/forge/maven-metadata.xml"
)

var userAgent = "aelion-cloud/" + aero.PanelVersion

// VersionEntry mirrors TS VersionEntry.
type VersionEntry struct {
	Version string `json:"version"`
	Label   string `json:"label"`
}

// List returns catalog versions for a software type (nil = unsupported).
func List(software string) ([]VersionEntry, error) {
	switch strings.ToLower(strings.TrimSpace(software)) {
	case "paper":
		return fillProject("paper", 15, "Minecraft")
	case "velocity":
		return fillProject("velocity", 10, "Velocity")
	case "bungeecord":
		return bungeeCord()
	case "vanilla":
		return vanilla()
	case "fabric":
		return fabric()
	case "forge":
		return forge()
	case "custom":
		return []VersionEntry{}, nil
	default:
		return nil, nil
	}
}

func client() *http.Client { return &http.Client{Timeout: 20 * time.Second} }

func getJSON(url string, accept string, out any) error {
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", userAgent)
	if accept != "" {
		req.Header.Set("Accept", accept)
	}
	resp, err := client().Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("upstream HTTP %d", resp.StatusCode)
	}
	return json.NewDecoder(resp.Body).Decode(out)
}

func fillProject(project string, limit int, labelPrefix string) ([]VersionEntry, error) {
	var payload struct {
		Versions json.RawMessage `json:"versions"`
	}
	if err := getJSON(fillV3Base+"/projects/"+project, "application/json", &payload); err != nil {
		return nil, err
	}
	flat := flattenFillVersions(payload.Versions)
	sort.Slice(flat, func(i, j int) bool { return CompareMinecraftVersions(flat[i], flat[j]) < 0 })
	if len(flat) > limit {
		flat = flat[:limit]
	}
	out := make([]VersionEntry, 0, len(flat))
	for _, v := range flat {
		out = append(out, VersionEntry{Version: v, Label: labelPrefix + " " + v})
	}
	return out, nil
}

func flattenFillVersions(raw json.RawMessage) []string {
	var arr []string
	if json.Unmarshal(raw, &arr) == nil {
		return arr
	}
	var grouped map[string][]string
	if json.Unmarshal(raw, &grouped) != nil {
		return nil
	}
	flat := make([]string, 0)
	for _, vs := range grouped {
		flat = append(flat, vs...)
	}
	return flat
}

// CompareMinecraftVersions sorts descending (newer first when used with sort.Slice).
func CompareMinecraftVersions(a, b string) int {
	pa := parseParts(a)
	pb := parseParts(b)
	n := len(pa)
	if len(pb) > n {
		n = len(pb)
	}
	for i := 0; i < n; i++ {
		ai, bi := 0, 0
		if i < len(pa) {
			ai = pa[i]
		}
		if i < len(pb) {
			bi = pb[i]
		}
		if diff := bi - ai; diff != 0 {
			return diff
		}
	}
	return 0
}

func parseParts(v string) []int {
	parts := regexp.MustCompile(`[.+-]`).Split(v, -1)
	out := make([]int, 0, len(parts))
	for _, p := range parts {
		n := 0
		_, _ = fmt.Sscanf(p, "%d", &n)
		out = append(out, n)
	}
	return out
}

func bungeeCord() ([]VersionEntry, error) {
	var payload struct {
		LastSuccessfulBuild struct {
			Number int `json:"number"`
		} `json:"lastSuccessfulBuild"`
		Builds []struct {
			Number int `json:"number"`
		} `json:"builds"`
	}
	if err := getJSON("https://ci.md-5.net/job/BungeeCord/api/json?tree=lastSuccessfulBuild[number],builds[number]{0,10}", "application/json", &payload); err != nil {
		return nil, err
	}
	out := make([]VersionEntry, 0)
	if payload.LastSuccessfulBuild.Number > 0 {
		n := payload.LastSuccessfulBuild.Number
		out = append(out, VersionEntry{Version: "latest", Label: fmt.Sprintf("Latest (Build #%d)", n)})
	} else {
		out = append(out, VersionEntry{Version: "latest", Label: "Latest"})
	}
	for _, b := range payload.Builds {
		out = append(out, VersionEntry{Version: fmt.Sprint(b.Number), Label: fmt.Sprintf("Build #%d", b.Number)})
	}
	return out, nil
}

func vanilla() ([]VersionEntry, error) {
	var payload struct {
		Versions []struct {
			ID   string `json:"id"`
			Type string `json:"type"`
		} `json:"versions"`
	}
	if err := getJSON(mojangManifest, "application/json", &payload); err != nil {
		return nil, err
	}
	out := make([]VersionEntry, 0)
	for _, v := range payload.Versions {
		if v.Type != "release" {
			continue
		}
		out = append(out, VersionEntry{Version: v.ID, Label: "Minecraft " + v.ID})
		if len(out) >= 20 {
			break
		}
	}
	return out, nil
}

func fabric() ([]VersionEntry, error) {
	var games []struct {
		Version string `json:"version"`
		Stable  *bool  `json:"stable"`
	}
	if err := getJSON(fabricMetaBase+"/versions/game", "application/json", &games); err != nil {
		return nil, err
	}
	out := make([]VersionEntry, 0)
	for _, g := range games {
		if g.Stable != nil && !*g.Stable {
			continue
		}
		out = append(out, VersionEntry{Version: g.Version, Label: "Minecraft " + g.Version})
		if len(out) >= 20 {
			break
		}
	}
	return out, nil
}

func forge() ([]VersionEntry, error) {
	req, _ := http.NewRequest(http.MethodGet, forgeMavenMeta, nil)
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Accept", "application/xml, text/xml, */*")
	resp, err := client().Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		return nil, fmt.Errorf("forge metadata returned HTTP %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, err
	}
	re := regexp.MustCompile(`<version>([^<]+)</version>`)
	matches := re.FindAllStringSubmatch(string(body), -1)
	byMC := map[string]string{}
	for i := len(matches) - 1; i >= 0; i-- {
		full := matches[i][1]
		dash := strings.Index(full, "-")
		if dash <= 0 {
			continue
		}
		mc := full[:dash]
		if _, ok := byMC[mc]; !ok {
			byMC[mc] = full
		}
	}
	type pair struct{ mc, full string }
	pairs := make([]pair, 0, len(byMC))
	for mc, full := range byMC {
		pairs = append(pairs, pair{mc, full})
	}
	sort.Slice(pairs, func(i, j int) bool { return CompareMinecraftVersions(pairs[i].mc, pairs[j].mc) < 0 })
	if len(pairs) > 20 {
		pairs = pairs[:20]
	}
	out := make([]VersionEntry, 0, len(pairs))
	for _, p := range pairs {
		out = append(out, VersionEntry{Version: p.full, Label: fmt.Sprintf("Forge %s (MC %s)", p.full, p.mc)})
	}
	return out, nil
}
