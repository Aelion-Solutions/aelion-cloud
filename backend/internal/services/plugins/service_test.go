package plugins

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	applog "github.com/Aelion-Solutions/aelion-cloud/backend/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/sessionregistry"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/nodes"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/plugins/compat"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/settings"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
	services "github.com/Aelion-Solutions/aelion-cloud/gen/go/aelion/cloud/v2/services"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

type pluginStubRow struct {
	scan func(dest ...any) error
}

func (r pluginStubRow) Scan(dest ...any) error { return r.scan(dest...) }

type pluginStubDB struct {
	settings map[string]db.SystemSetting
	servers  map[string]db.Server
}

func (s *pluginStubDB) Exec(_ context.Context, _ string, _ ...any) (pgconn.CommandTag, error) {
	return pgconn.NewCommandTag("OK 1"), nil
}

func (s *pluginStubDB) Query(_ context.Context, _ string, _ ...any) (pgx.Rows, error) {
	return nil, pgx.ErrNoRows
}

func (s *pluginStubDB) QueryRow(_ context.Context, sql string, args ...any) pgx.Row {
	if strings.Contains(sql, "FROM system_settings") {
		key := args[0].(string)
		row, ok := s.settings[key]
		if !ok {
			return pluginStubRow{scan: func(_ ...any) error { return pgx.ErrNoRows }}
		}
		return pluginStubRow{scan: func(dest ...any) error {
			*(dest[0].(*string)) = row.ID
			*(dest[1].(*string)) = row.Key
			*(dest[2].(*string)) = row.Value
			*(dest[3].(*string)) = row.Type
			*(dest[4].(*string)) = row.Category
			return nil
		}}
	}
	if strings.Contains(sql, "FROM servers") && !strings.Contains(sql, "GetServerModuleSources") {
		id := args[0].(string)
		srv, ok := s.servers[id]
		if !ok {
			return pluginStubRow{scan: func(_ ...any) error { return pgx.ErrNoRows }}
		}
		return pluginStubRow{scan: func(dest ...any) error {
			*(dest[0].(*string)) = srv.ID
			*(dest[1].(*string)) = srv.Name
			*(dest[3].(*string)) = srv.NodeID
			*(dest[4].(*db.ServerSoftware)) = srv.Software
			*(dest[5].(*string)) = srv.Version
			return nil
		}}
	}
	return pluginStubRow{scan: func(_ ...any) error { return pgx.ErrNoRows }}
}

func newHTTPResp(status int, body string, headers map[string]string) *http.Response {
	h := make(http.Header)
	for k, v := range headers {
		h.Set(k, v)
	}
	return &http.Response{
		StatusCode: status,
		Header:     h,
		Body:       io.NopCloser(strings.NewReader(body)),
	}
}

func TestPickAssetByPrefixPrefersExactAndSemverNewest(t *testing.T) {
	rel := ghRelease{
		TagName: "v0.6.53",
		Assets: []ghAsset{
			{Name: "aero-paper-26-0.6.9.jar"},
			{Name: "aero-paper-26-0.6.100-sources.jar"},
			{Name: "aero-paper-26-0.6.100-javadoc.jar"},
			{Name: "aero-paper-26-0.6.53.jar"},
		},
	}
	got := pickAssetByPrefix(rel, "aero-paper-26-")
	if got == nil || got.Name != "aero-paper-26-0.6.53.jar" {
		t.Fatalf("expected exact tag jar aero-paper-26-0.6.53.jar, got %+v", got)
	}

	relNoExact := ghRelease{
		TagName: "v0.6.54",
		Assets: []ghAsset{
			{Name: "aero-paper-26-0.6.9.jar"},
			{Name: "aero-paper-26-0.6.10.jar"},
			{Name: "aero-paper-26-0.6.10-sources.jar"},
			{Name: "aero-paper-26-0.6.10-javadoc.jar"},
		},
	}
	got2 := pickAssetByPrefix(relNoExact, "aero-paper-26-")
	if got2 == nil || got2.Name != "aero-paper-26-0.6.10.jar" {
		t.Fatalf("expected semver newest aero-paper-26-0.6.10.jar, got %+v", got2)
	}
	if pickAssetByPrefix(ghRelease{TagName: "v1.0.0"}, "missing-") != nil {
		t.Fatal("expected nil when no assets match")
	}
}

func TestGithubAuthHostRestrictionAndNormalization(t *testing.T) {
	if !isGithubAuthHost("https://api.github.com/repos/org/repo/releases/latest") {
		t.Fatal("api.github.com must allow auth header")
	}
	if !isGithubAuthHost("https://github.com/org/repo/releases/download/v1.0.0/app.jar") {
		t.Fatal("github.com must allow auth header")
	}
	if isGithubAuthHost("https://objects.githubusercontent.com/some-presigned-url") {
		t.Fatal("objects.githubusercontent.com must NOT receive bearer token")
	}
	if isGithubAuthHost("https://release-assets.githubusercontent.com/some-asset") {
		t.Fatal("release-assets.githubusercontent.com must NOT receive bearer token")
	}
	if isGithubAuthHost("http://api.github.com/repos/org/repo") {
		t.Fatal("plain http must NOT receive bearer token")
	}
	if err := assertGithubURL("http://github.com/org/repo"); err == nil {
		t.Fatal("expected https error")
	}
	if err := assertGithubURL("https://evil.example.com/file.jar"); err == nil {
		t.Fatal("expected non-github host error")
	}
	if got := normalizeGithubRepo("https://github.com/Org/Repo.git/"); got != "Org/Repo" {
		t.Fatalf("normalizeGithubRepo = %q", got)
	}
}

func TestListStaleJarNamesForPrefixAndDecodeFileEntries(t *testing.T) {
	entries := []struct{ Name, Type string }{
		{Name: "aero-paper-26-0.6.3.jar", Type: "file"},
		{Name: "aero-paper-26-0.6.53.jar", Type: "file"},
		{Name: "aero-paper-26-0.6.53", Type: "directory"},
		{Name: "other-plugin-1.0.0.jar", Type: "file"},
		{Name: "my-custom-1.0.1.jar", Type: "file"},
		{Name: "my-custom-1.0.9.jar", Type: "file"},
	}
	staleAero := ListStaleJarNamesForPrefix(entries, JarCleanupPrefix(PackageAero), "aero-paper-26-0.6.53.jar")
	if len(staleAero) != 1 || staleAero[0] != "aero-paper-26-0.6.3.jar" {
		t.Fatalf("unexpected stale aero list: %v", staleAero)
	}
	staleCustom := ListStaleJarNamesForPrefix(entries, "my-custom-", "my-custom-1.0.9.jar")
	if len(staleCustom) != 1 || staleCustom[0] != "my-custom-1.0.1.jar" {
		t.Fatalf("unexpected stale custom list: %v", staleCustom)
	}
	if ListStaleJarNamesForPrefix(entries, "", "keep.jar") != nil {
		t.Fatal("empty prefix should return nil")
	}

	if decodeFileEntries(nil) != nil || decodeFileEntries(json.RawMessage(`{invalid`)) != nil {
		t.Fatal("expected nil for empty/invalid json")
	}
	if got := decodeFileEntries(json.RawMessage(`[{"name":"a.jar","type":"file"}]`)); len(got) != 1 || got[0].Name != "a.jar" {
		t.Fatalf("direct array decode failed: %+v", got)
	}
	if got := decodeFileEntries(json.RawMessage(`{"entries":[{"name":"b.jar","type":"file"}]}`)); len(got) != 1 || got[0].Name != "b.jar" {
		t.Fatalf("entries wrapper decode failed: %+v", got)
	}
	if got := decodeFileEntries(json.RawMessage(`{"files":[{"name":"c.jar","type":"file"}]}`)); len(got) != 1 || got[0].Name != "c.jar" {
		t.Fatalf("files wrapper decode failed: %+v", got)
	}
}

func TestListCachedVersionsSemverOrder(t *testing.T) {
	tmp := t.TempDir()
	svc := NewService(nil, nil, nil, "", tmp)
	for _, ver := range []string{"0.6.9", "0.6.53", "0.6.100"} {
		dir := filepath.Join(svc.cacheRoot(), string(PackageAero), ver)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "aero-paper-26-"+ver+".jar"), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	versions, _, _ := svc.listCachedVersions(PackageAero)
	if len(versions) != 3 || versions[0] != "0.6.100" || versions[1] != "0.6.53" || versions[2] != "0.6.9" {
		t.Fatalf("expected semver descending [0.6.100 0.6.53 0.6.9], got %v", versions)
	}
}

func TestCustomSourceValidationParsingAndTokenResolution(t *testing.T) {
	valid := CustomSource{
		ID:            "private-guard",
		DisplayName:   "Private Guard",
		GithubRepo:    "example-org/private-guard",
		TokenEnv:      "AELION_PLUGIN_SOURCE_GUARD_TOKEN",
		Softwares:     []string{"PAPER", "VELOCITY"},
		AssetPrefixes: map[string]string{"PAPER": "guard-paper-", "VELOCITY": "guard-proxy-"},
		Enabled:       true,
	}
	if err := ValidateCustomSource(valid); err != nil {
		t.Fatalf("expected valid custom source, got %v", err)
	}
	tok := ResolveCustomToken(valid, "global-tok", func(k string) string {
		if k == "AELION_PLUGIN_SOURCE_GUARD_TOKEN" {
			return "scoped-pat"
		}
		return ""
	})
	if tok != "scoped-pat" {
		t.Fatalf("expected scoped-pat, got %q", tok)
	}
	withInline := valid
	withInline.TokenEnv = ""
	withInline.Token = "inline-tok"
	if got := ResolveCustomToken(withInline, "global-tok", nil); got != "inline-tok" {
		t.Fatalf("expected inline-tok, got %q", got)
	}
	noTok := valid
	noTok.TokenEnv = ""
	if got := ResolveCustomToken(noTok, "global-tok", nil); got != "global-tok" {
		t.Fatalf("expected global-tok, got %q", got)
	}

	for _, bad := range []CustomSource{
		{ID: "BAD ID", GithubRepo: "a/b", AssetPrefixes: map[string]string{"PAPER": "x-"}},
		{ID: "aero", GithubRepo: "a/b", AssetPrefixes: map[string]string{"PAPER": "x-"}},
		{ID: "ok-id", GithubRepo: "org/repo/../../evil", AssetPrefixes: map[string]string{"PAPER": "x-"}},
		{ID: "ok-id", GithubRepo: "a/b", TokenEnv: "DATABASE_URL", AssetPrefixes: map[string]string{"PAPER": "x-"}},
		{ID: "ok-id", GithubRepo: "a/b"},
		{ID: "ok-id", GithubRepo: "a/b", AssetPrefixes: map[string]string{"PAPER": "  "}},
	} {
		if err := ValidateCustomSource(bad); err == nil {
			t.Fatalf("expected ValidateCustomSource error for %+v", bad)
		}
	}

	if ParseCustomSources(nil) != nil || ParseCustomSources("not-array") != nil {
		t.Fatal("expected nil for invalid ParseCustomSources input")
	}
	parsed := ParseCustomSources([]map[string]any{
		{
			"id":            "custom-one",
			"githubRepo":    "https://github.com/org/repo.git",
			"pinnedVersion": "v1.2.3",
			"assetPrefixes": map[string]string{"PAPER": "one-"},
			"enabled":       true,
		},
		{
			"id":         "INVALID!",
			"githubRepo": "org/repo",
		},
	})
	if len(parsed) != 1 || parsed[0].DisplayName != "custom-one" || parsed[0].PinnedVersion != "1.2.3" || parsed[0].GithubRepo != "org/repo" {
		t.Fatalf("unexpected ParseCustomSources output: %+v", parsed)
	}
}

func TestCustomSourcesFetchPrefetchInstallAndCleanup(t *testing.T) {
	applog.InitTest()
	ctx := context.Background()
	jarBytes := []byte("PK-fake-jar-bytes")

	sourcesJSON, _ := json.Marshal([]CustomSource{
		{
			ID:            "priv-guard",
			DisplayName:   "Priv Guard",
			GithubRepo:    "acme/priv-guard",
			PinnedVersion: "1.0.0",
			Token:         "pat_secret_123",
			Softwares:     []string{"PAPER"},
			AssetPrefixes: map[string]string{"PAPER": "guard-paper-"},
			CleanupPrefix: map[string]string{"PAPER": "guard-"},
			Enabled:       true,
			AutoInstall:   true,
		},
		{
			ID:            "disabled-src",
			DisplayName:   "Disabled",
			GithubRepo:    "acme/disabled",
			AssetPrefixes: map[string]string{"PAPER": "dis-"},
			Enabled:       false,
		},
	})

	fakeDB := &pluginStubDB{
		settings: map[string]db.SystemSetting{
			"plugins.customSources": {
				ID: "s1", Key: "plugins.customSources", Value: string(sourcesJSON), Type: "json", Category: "aero",
			},
			"aero.plugins.enabled": {
				ID: "s2", Key: "aero.plugins.enabled", Value: "false", Type: "boolean", Category: "aero",
			},
		},
		servers: map[string]db.Server{
			"srv-1": {ID: "srv-1", Name: "Survival", NodeID: "node-1", Software: db.ServerSoftwarePAPER, Version: "1.21.4"},
			"srv-v": {ID: "srv-v", Name: "Proxy", NodeID: "node-1", Software: db.ServerSoftwareVELOCITY, Version: "4.4.1"},
		},
	}
	st := &store.Store{Queries: db.New(fakeDB)}
	settingsSvc := settings.NewService(st, nil)

	reg := sessionregistry.New()
	var deletedPaths []string
	writeFail := false
	reg.Register("node-1", func(ev *services.ControlEvent) error {
		cid := ev.GetCorrelationId()
		var resp *services.ControlResponse
		switch p := ev.GetEvent().(type) {
		case *services.ControlEvent_WriteFile:
			if writeFail {
				resp = sessionregistry.NewControlResponse(cid, false, "disk full", nil)
			} else {
				resp = sessionregistry.NewControlResponse(cid, true, "", nil)
			}
		case *services.ControlEvent_ListFiles:
			resp = sessionregistry.NewControlResponse(cid, true, "", map[string]any{
				"entries": []map[string]string{
					{"name": "guard-paper-0.9.0.jar", "type": "file"},
					{"name": "guard-paper-1.0.0.jar", "type": "file"},
				},
			})
		case *services.ControlEvent_DeleteFile:
			deletedPaths = append(deletedPaths, p.DeleteFile.GetPath())
			resp = sessionregistry.NewControlResponse(cid, true, "", nil)
		default:
			resp = sessionregistry.NewControlResponse(cid, true, "", nil)
		}
		go reg.HandleDaemonEvent("node-1", &services.DaemonEvent{
			Event: &services.DaemonEvent_ControlResponse{ControlResponse: resp},
		})
		return nil
	}, func() {})

	nodeMgr := nodes.NewManager(reg, st.Queries, nil, 5*time.Second)
	svc := NewService(st.Queries, nodeMgr, settingsSvc, "", t.TempDir())

	var sawCDNAuth bool
	svc.client = &http.Client{
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			switch req.URL.String() {
			case "https://api.github.com/repos/acme/priv-guard/releases/tags/v1.0.0":
				if req.Header.Get("Authorization") != "Bearer pat_secret_123" {
					return newHTTPResp(401, "unauthorized", nil), nil
				}
				body, _ := json.Marshal(ghRelease{
					TagName: "v1.0.0",
					Assets: []ghAsset{{
						Name:               "guard-paper-1.0.0.jar",
						Size:               int64(len(jarBytes)),
						BrowserDownloadURL: "https://github.com/acme/priv-guard/releases/download/v1.0.0/guard-paper-1.0.0.jar",
					}},
				})
				return newHTTPResp(200, string(body), nil), nil
			case "https://github.com/acme/priv-guard/releases/download/v1.0.0/guard-paper-1.0.0.jar":
				return newHTTPResp(302, "", map[string]string{
					"Location": "https://objects.githubusercontent.com/presigned/guard-paper-1.0.0.jar",
				}), nil
			case "https://objects.githubusercontent.com/presigned/guard-paper-1.0.0.jar":
				if req.Header.Get("Authorization") != "" {
					sawCDNAuth = true
				}
				return newHTTPResp(200, string(jarBytes), nil), nil
			default:
				return newHTTPResp(404, "not found", nil), nil
			}
		}),
	}

	views := svc.ListCustomSourceViews(ctx)
	if len(views) != 2 || !views[0].TokenConfigured || views[1].TokenConfigured {
		t.Fatalf("unexpected views: %+v", views)
	}
	if svc.GetCustomSource(ctx, "missing") != nil || svc.GetCustomSource(ctx, "priv-guard") == nil {
		t.Fatal("GetCustomSource mismatch")
	}

	// Prefetch error & success paths.
	if _, err := svc.PrefetchCustomSource(ctx, "unknown"); err == nil || err.Code != "PLUGIN_UNKNOWN" {
		t.Fatalf("expected PLUGIN_UNKNOWN, got %+v", err)
	}
	if _, err := svc.PrefetchCustomSource(ctx, "disabled-src"); err == nil || err.Code != "PLUGIN_DISABLED" {
		t.Fatalf("expected PLUGIN_DISABLED, got %+v", err)
	}
	rows, svcErr := svc.PrefetchCustomSource(ctx, "priv-guard")
	if svcErr != nil || len(rows) != 1 || !rows[0].Success || rows[0].Filename != "guard-paper-1.0.0.jar" {
		t.Fatalf("PrefetchCustomSource = (%+v, %+v)", rows, svcErr)
	}
	if sawCDNAuth {
		t.Fatal("Authorization header leaked to objects.githubusercontent.com")
	}

	// Second resolve hits disk cache directly.
	cached, cleanupPfx, svcErr := svc.ResolveCustomArtifact(ctx, *svc.GetCustomSource(ctx, "priv-guard"), "PAPER")
	if svcErr != nil || cached == nil || cleanupPfx != "guard-" {
		t.Fatalf("cached resolve = (%+v, %q, %+v)", cached, cleanupPfx, svcErr)
	}

	// Unmatched software returns nil artifact cleanly.
	written, _, _, svcErr := svc.InstallCustomJarOnDaemon(ctx, "srv-v", "priv-guard")
	if svcErr != nil || written {
		t.Fatalf("expected no-op for unmatched software, got written=%v err=%+v", written, svcErr)
	}
	if _, _, _, err := svc.InstallCustomJarOnDaemon(ctx, "srv-1", "unknown"); err == nil || err.Code != "PLUGIN_UNKNOWN" {
		t.Fatalf("expected PLUGIN_UNKNOWN, got %+v", err)
	}
	if _, _, _, err := svc.InstallCustomJarOnDaemon(ctx, "missing-srv", "priv-guard"); err == nil || err.Code != "NOT_FOUND" {
		t.Fatalf("expected NOT_FOUND, got %+v", err)
	}

	// Daemon write failure returns PLUGIN_WRITE_FAILED.
	writeFail = true
	if _, _, _, err := svc.InstallCustomJarOnDaemon(ctx, "srv-1", "priv-guard"); err == nil || err.Code != "PLUGIN_WRITE_FAILED" {
		t.Fatalf("expected PLUGIN_WRITE_FAILED, got %+v", err)
	}

	// Success writes JAR and deletes stale guard-paper-0.9.0.jar.
	writeFail = false
	written, filename, ver, svcErr := svc.InstallCustomJarOnDaemon(ctx, "srv-1", "priv-guard")
	if svcErr != nil || !written || filename != "guard-paper-1.0.0.jar" || ver != "1.0.0" {
		t.Fatalf("InstallCustomJarOnDaemon = (%v, %q, %q, %+v)", written, filename, ver, svcErr)
	}
	if len(deletedPaths) != 1 || deletedPaths[0] != "plugins/guard-paper-0.9.0.jar" {
		t.Fatalf("expected stale jar deleted, got %v", deletedPaths)
	}

	// InstallAllOnDaemon runs enabled autoInstall custom sources cleanly.
	if err := svc.InstallAllOnDaemon(ctx, "srv-1"); err != nil {
		t.Fatalf("InstallAllOnDaemon: %+v", err)
	}
}

func TestFetchReleaseWithTokenErrorCodes(t *testing.T) {
	applog.InitTest()
	ctx := context.Background()
	svc := NewService(nil, nil, nil, "", t.TempDir())

	cases := []struct {
		name     string
		status   int
		body     string
		token    string
		wantCode string
	}{
		{"401 with token", 401, "", "tok", "AERO_GITHUB_AUTH"},
		{"403 without token", 403, "", "", "AERO_GITHUB_HTTP"},
		{"404", 404, "", "", "AERO_RELEASE_NOT_FOUND"},
		{"500", 500, "", "", "AERO_GITHUB_HTTP"},
		{"bad json", 200, "{bad", "", "AERO_GITHUB_HTTP"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			svc.client = &http.Client{
				Transport: roundTripFunc(func(_ *http.Request) (*http.Response, error) {
					return newHTTPResp(tc.status, tc.body, nil), nil
				}),
			}
			_, err := svc.fetchReleaseWithToken(ctx, "org/repo", "", tc.token)
			if err == nil || err.Code != tc.wantCode {
				t.Fatalf("got %+v, want code %s", err, tc.wantCode)
			}
		})
	}

	// Redirect without Location and redirect loop.
	svc.client = &http.Client{
		Transport: roundTripFunc(func(_ *http.Request) (*http.Response, error) {
			return newHTTPResp(302, "", nil), nil
		}),
	}
	if _, err := svc.githubFetchWithToken(ctx, "https://api.github.com/x", "application/json", ""); err == nil {
		t.Fatal("expected missing Location error")
	}
	svc.client = &http.Client{
		Transport: roundTripFunc(func(_ *http.Request) (*http.Response, error) {
			return newHTTPResp(302, "", map[string]string{"Location": "https://api.github.com/loop"}), nil
		}),
	}
	if _, err := svc.githubFetchWithToken(ctx, "https://api.github.com/x", "application/json", ""); err == nil {
		t.Fatal("expected too many redirects error")
	}

	// ensureCachedArtifactWithToken error paths (missing asset, download 500, size mismatch).
	if _, err := svc.ensureCachedArtifactWithToken(ctx, PackageAero, ghRelease{TagName: "v1.0.0"}, ArtifactPaper, "missing-", ""); err == nil || err.Code != "AERO_ASSET_MISSING" {
		t.Fatalf("expected AERO_ASSET_MISSING, got %+v", err)
	}
	svc.client = &http.Client{
		Transport: roundTripFunc(func(_ *http.Request) (*http.Response, error) {
			return newHTTPResp(500, "err", nil), nil
		}),
	}
	rel := ghRelease{TagName: "v1.0.0", Assets: []ghAsset{{Name: "p-1.0.0.jar", Size: 10, URL: "https://api.github.com/a"}}}
	if _, err := svc.ensureCachedArtifactWithToken(ctx, PackageAero, rel, ArtifactPaper, "p-", ""); err == nil || err.Code != "AERO_DOWNLOAD_FAILED" {
		t.Fatalf("expected AERO_DOWNLOAD_FAILED, got %+v", err)
	}
	svc.client = &http.Client{
		Transport: roundTripFunc(func(_ *http.Request) (*http.Response, error) {
			return newHTTPResp(200, "short", nil), nil
		}),
	}
	if _, err := svc.ensureCachedArtifactWithToken(ctx, PackageAero, rel, ArtifactPaper, "p-", ""); err == nil || err.Code != "AERO_DOWNLOAD_SIZE" {
		t.Fatalf("expected AERO_DOWNLOAD_SIZE, got %+v", err)
	}
}

func TestCompatMatricesSupportPaper2641AndVelocity441(t *testing.T) {
	aeroYAML := `
product: aelion-aero
schemaVersion: 1
backends:
  - artifact: aero-paper-26
    software: [paper, purpur]
    mcMin: "26.1"
    mcMax: "26.99"
proxies:
  - artifact: aero-velocity
    software: [velocity]
    apiMin: "3.4.0"
`
	aeroMatrix, err := compat.ParseCompatMatrix(aeroYAML, "aelion-aero")
	if err != nil {
		t.Fatal(err)
	}
	paperRes, fail := compat.ResolveAeroArtifact("PAPER", "26.4.1", aeroMatrix)
	if fail != nil || paperRes.AssetPrefix != "aero-paper-26-" {
		t.Fatalf("unexpected Paper 26.4.1 resolution: %+v fail=%+v", paperRes, fail)
	}
	velRes, fail := compat.ResolveAeroArtifact("VELOCITY", "4.4.1", aeroMatrix)
	if fail != nil || velRes.AssetPrefix != "aero-velocity-" {
		t.Fatalf("unexpected Velocity 4.4.1 resolution: %+v fail=%+v", velRes, fail)
	}

	signsYAML := `
product: aelion-signs
schemaVersion: 1
backends:
  - artifact: aelion-signs-paper-26
    software: [paper, purpur]
    mcMin: "26.1"
    mcMax: "26.99"
proxies: []
`
	signsMatrix, err := compat.ParseCompatMatrix(signsYAML, "aelion-signs")
	if err != nil {
		t.Fatal(err)
	}
	signsRes, fail := compat.ResolveSignsArtifact("PAPER", "26.4.1", signsMatrix)
	if fail != nil || signsRes.AssetPrefix != "aelion-signs-paper-26-" {
		t.Fatalf("unexpected Signs 26.4.1 resolution: %+v fail=%+v", signsRes, fail)
	}
}
