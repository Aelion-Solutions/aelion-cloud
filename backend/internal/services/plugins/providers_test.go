package plugins

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	applog "github.com/Aelion-Solutions/aelion-cloud/backend/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/sessionregistry"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/nodes"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/settings"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
	services "github.com/Aelion-Solutions/aelion-cloud/gen/go/aelion/cloud/v2/services"
)

func TestValidateCustomSourceProvidersAndEnvRules(t *testing.T) {
	// Valid GitHub (omitted provider defaults to github).
	if err := ValidateCustomSource(CustomSource{
		ID:            "gh-plug",
		GithubRepo:    "org/repo",
		AssetPrefixes: map[string]string{"PAPER": "gh-"},
	}); err != nil {
		t.Fatalf("github valid failed: %v", err)
	}

	// Valid Forgejo.
	if err := ValidateCustomSource(CustomSource{
		ID:            "fj-plug",
		Provider:      ProviderForgejo,
		BaseURL:       "https://git.example.com",
		Repo:          "team/plug",
		TokenEnv:      "AELION_PLUGIN_SOURCE_FORGEJO_PAT",
		AssetPrefixes: map[string]string{"PAPER": "fj-"},
	}); err != nil {
		t.Fatalf("forgejo valid failed: %v", err)
	}

	// Valid Maven.
	if err := ValidateCustomSource(CustomSource{
		ID:           "mvn-plug",
		Provider:     ProviderMaven,
		MavenRepoURL: "https://maven.example.com/private",
		GroupID:      "com.example.plugins",
		Artifacts:    map[string]string{"PAPER": "my-plugin", "VELOCITY": "my-proxy"},
		Classifier:   "shaded",
		UsernameEnv:  "AELION_MAVEN_USERNAME",
		TokenEnv:     "AELION_MAVEN_TOKEN",
	}); err != nil {
		t.Fatalf("maven valid failed: %v", err)
	}

	// Invalid cases across providers.
	badCases := []CustomSource{
		{ID: "x", Provider: "unknown", GithubRepo: "a/b", AssetPrefixes: map[string]string{"PAPER": "p-"}},
		{ID: "x", Provider: ProviderForgejo, BaseURL: "http://git.example.com", Repo: "a/b", AssetPrefixes: map[string]string{"PAPER": "p-"}},
		{ID: "x", Provider: ProviderForgejo, BaseURL: "https://user:pass@git.example.com", Repo: "a/b", AssetPrefixes: map[string]string{"PAPER": "p-"}},
		{ID: "x", Provider: ProviderForgejo, BaseURL: "https://git.example.com?q=1", Repo: "a/b", AssetPrefixes: map[string]string{"PAPER": "p-"}},
		{ID: "x", Provider: ProviderForgejo, BaseURL: "https://git.example.com", Repo: "../bad", AssetPrefixes: map[string]string{"PAPER": "p-"}},
		{ID: "x", Provider: ProviderMaven, MavenRepoURL: "http://maven.example.com", GroupID: "com.ex", Artifacts: map[string]string{"PAPER": "a"}},
		{ID: "x", Provider: ProviderMaven, MavenRepoURL: "https://maven.example.com", GroupID: "..bad", Artifacts: map[string]string{"PAPER": "a"}},
		{ID: "x", Provider: ProviderMaven, MavenRepoURL: "https://maven.example.com", GroupID: "com.ex"},
		{ID: "x", Provider: ProviderMaven, MavenRepoURL: "https://maven.example.com", GroupID: "com.ex", Artifacts: map[string]string{"PAPER": "../bad"}},
		{ID: "x", Provider: ProviderMaven, MavenRepoURL: "https://maven.example.com", GroupID: "com.ex", Artifacts: map[string]string{"PAPER": "a"}, Classifier: "bad/cls"},
		{ID: "x", Provider: ProviderMaven, MavenRepoURL: "https://maven.example.com", GroupID: "com.ex", Artifacts: map[string]string{"PAPER": "a"}, UsernameEnv: "DATABASE_URL"},
	}
	for i, tc := range badCases {
		if err := ValidateCustomSource(tc); err == nil {
			t.Fatalf("case %d: expected validation error for %+v", i, tc)
		}
	}

	// Username resolution from env and inline.
	u := ResolveCustomUsername(CustomSource{UsernameEnv: "AELION_MAVEN_USER"}, func(k string) string {
		if k == "AELION_MAVEN_USER" {
			return "ci-bot"
		}
		return ""
	})
	if u != "ci-bot" {
		t.Fatalf("ResolveCustomUsername env = %q", u)
	}
	if u2 := ResolveCustomUsername(CustomSource{Username: "inline-u"}, nil); u2 != "inline-u" {
		t.Fatalf("ResolveCustomUsername inline = %q", u2)
	}
}

func TestCustomURLSSRFAndMetadataBlocking(t *testing.T) {
	svc := NewService(nil, nil, nil, "", t.TempDir())

	// Default (allowPrivateEndpoints=false): blocks private IPs, localhost, and cloud metadata.
	for _, blocked := range []string{
		"http://git.example.com/repo",
		"https://169.254.169.254/latest/meta-data/",
		"https://100.100.100.200/latest/",
		"https://metadata.google.internal/computeMetadata/",
		"https://localhost/repo",
		"https://10.0.0.5/maven",
	} {
		if _, err := svc.validateCustomFetchURL(blocked); err == nil {
			t.Fatalf("default mode should block %q", blocked)
		}
	}

	// With SetAllowPrivateEndpoints(true): allows RFC1918 LAN repos, STILL blocks cloud metadata!
	svc.SetAllowPrivateEndpoints(true)
	if _, err := svc.validateCustomFetchURL("https://10.0.0.5/maven"); err != nil {
		t.Fatalf("allowPrivate=true should allow LAN IP, got %v", err)
	}
	for _, alwaysBlocked := range []string{
		"https://169.254.169.254/latest/meta-data/",
		"https://100.100.100.200/latest/",
		"https://metadata.google.internal/computeMetadata/",
		"https://user:pass@10.0.0.5/maven",
	} {
		if _, err := svc.validateCustomFetchURL(alwaysBlocked); err == nil {
			t.Fatalf("allowPrivate=true MUST still block %q", alwaysBlocked)
		}
	}
}

func TestForgejoProviderFetchCacheRedirectAndInstall(t *testing.T) {
	applog.InitTest()
	ctx := context.Background()
	jarBytes := []byte("PK-forgejo-jar")

	src := CustomSource{
		ID:            "fj-plugin",
		DisplayName:   "Forgejo Plugin",
		Provider:      ProviderForgejo,
		BaseURL:       "https://git.example.com",
		Repo:          "team/my-plugin",
		PinnedVersion: "1.2.0",
		Token:         "fj_pat_secret",
		Softwares:     []string{"PAPER"},
		AssetPrefixes: map[string]string{"PAPER": "my-plugin-"},
		Enabled:       true,
	}
	rawSources, _ := json.Marshal([]CustomSource{src})
	fakeDB := &pluginStubDB{
		settings: map[string]db.SystemSetting{
			"plugins.customSources": {ID: "s1", Key: "plugins.customSources", Value: string(rawSources), Type: "json", Category: "aero"},
		},
		servers: map[string]db.Server{
			"srv-1": {ID: "srv-1", Name: "Survival", NodeID: "node-1", Software: db.ServerSoftwarePAPER, Version: "1.21.4"},
		},
	}
	st := &store.Store{Queries: db.New(fakeDB)}
	reg := sessionregistry.New()
	reg.Register("node-1", func(ev *services.ControlEvent) error {
		resp := sessionregistry.NewControlResponse(ev.GetCorrelationId(), true, "", nil)
		go reg.HandleDaemonEvent("node-1", &services.DaemonEvent{
			Event: &services.DaemonEvent_ControlResponse{ControlResponse: resp},
		})
		return nil
	}, func() {})
	svc := NewService(st.Queries, nodes.NewManager(reg, st.Queries, nil, 2*time.Second), settings.NewService(st, nil), "gh-global-tok", t.TempDir())

	var leakedAuthOnCDN bool
	var sawForgejoAuth bool
	svc.customClient = &http.Client{
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			switch req.URL.String() {
			case "https://git.example.com/api/v1/repos/team/my-plugin/releases/tags/v1.2.0":
				// Simulate repo tagging "1.2.0" without leading "v" to exercise fallback.
				return newHTTPResp(404, "not found", nil), nil
			case "https://git.example.com/api/v1/repos/team/my-plugin/releases/tags/1.2.0":
				if req.Header.Get("Authorization") == "token fj_pat_secret" {
					sawForgejoAuth = true
				}
				body, _ := json.Marshal(ghRelease{
					TagName: "1.2.0",
					Assets: []ghAsset{{
						Name:               "my-plugin-1.2.0.jar",
						Size:               int64(len(jarBytes)),
						BrowserDownloadURL: "https://git.example.com/attachments/my-plugin-1.2.0.jar",
					}},
				})
				return newHTTPResp(200, string(body), nil), nil
			case "https://git.example.com/attachments/my-plugin-1.2.0.jar":
				return newHTTPResp(302, "", map[string]string{
					"Location": "https://cdn.example.net/downloads/my-plugin-1.2.0.jar",
				}), nil
			case "https://cdn.example.net/downloads/my-plugin-1.2.0.jar":
				if req.Header.Get("Authorization") != "" {
					leakedAuthOnCDN = true
				}
				return newHTTPResp(200, string(jarBytes), nil), nil
			default:
				return newHTTPResp(404, "not found", nil), nil
			}
		}),
	}

	rows, svcErr := svc.PrefetchCustomSource(ctx, "fj-plugin")
	if svcErr != nil || len(rows) != 1 || !rows[0].Success || rows[0].Filename != "my-plugin-1.2.0.jar" {
		t.Fatalf("PrefetchCustomSource(forgejo) = (%+v, %+v)", rows, svcErr)
	}
	if !sawForgejoAuth {
		t.Fatal("expected Authorization: token <tok> header on Forgejo API")
	}
	if leakedAuthOnCDN {
		t.Fatal("Forgejo token leaked across redirect host boundary")
	}

	// Second call hits disk cache & installs to daemon.
	written, filename, ver, svcErr := svc.InstallCustomJarOnDaemon(ctx, "srv-1", "fj-plugin")
	if svcErr != nil || !written || filename != "my-plugin-1.2.0.jar" || ver != "1.2.0" {
		t.Fatalf("InstallCustomJarOnDaemon(forgejo) = (%v, %q, %q, %+v)", written, filename, ver, svcErr)
	}

	// Verify Forgejo error branches (401 auth error, bad JSON, missing asset) after invalidating metadata cache.
	svc.invalidateCustomSourceMetadata(&src)
	svc.customClient = &http.Client{
		Transport: roundTripFunc(func(_ *http.Request) (*http.Response, error) {
			return newHTTPResp(401, "nope", nil), nil
		}),
	}
	if _, _, err := svc.ResolveCustomArtifact(ctx, src, "PAPER"); err == nil || err.Code != "FORGEJO_AUTH" {
		t.Fatalf("expected FORGEJO_AUTH, got %+v", err)
	}
}

func TestMavenProviderMetadataBasicAuthBearerAndCache(t *testing.T) {
	applog.InitTest()
	ctx := context.Background()
	jarBytes := []byte("PK-maven-shaded-jar")

	srcBasic := CustomSource{
		ID:           "mvn-basic",
		DisplayName:  "Maven Private",
		Provider:     ProviderMaven,
		MavenRepoURL: "https://maven.example.com/private",
		GroupID:      "com.example.cloud",
		Artifacts:    map[string]string{"PAPER": "cloud-plugin"},
		Classifier:   "shaded",
		Username:     "deployer",
		Token:        "mvn_secret_pass",
		Softwares:    []string{"PAPER"},
		Enabled:      true,
	}
	rawSources, _ := json.Marshal([]CustomSource{srcBasic})
	fakeDB := &pluginStubDB{
		settings: map[string]db.SystemSetting{
			"plugins.customSources": {ID: "s1", Key: "plugins.customSources", Value: string(rawSources), Type: "json", Category: "aero"},
		},
	}
	st := &store.Store{Queries: db.New(fakeDB)}
	svc := NewService(st.Queries, nil, settings.NewService(st, nil), "gh-token-must-not-leak", t.TempDir())

	expectedBasic := "Basic " + base64.StdEncoding.EncodeToString([]byte("deployer:mvn_secret_pass"))
	var sawBasicAuth bool
	svc.customClient = &http.Client{
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			if req.Header.Get("Authorization") == expectedBasic {
				sawBasicAuth = true
			}
			switch req.URL.String() {
			case "https://maven.example.com/private/com/example/cloud/cloud-plugin/maven-metadata.xml":
				return newHTTPResp(200, `<metadata><versioning><release>2.3.4</release><latest>2.3.5-SNAPSHOT</latest></versioning></metadata>`, nil), nil
			case "https://maven.example.com/private/com/example/cloud/cloud-plugin/2.3.4/cloud-plugin-2.3.4-shaded.jar":
				return newHTTPResp(200, string(jarBytes), nil), nil
			default:
				return newHTTPResp(404, "not found", nil), nil
			}
		}),
	}

	views := svc.ListCustomSourceViews(ctx)
	if len(views) != 1 || views[0].Provider != ProviderMaven || !views[0].TokenConfigured || !views[0].UsernameConfigured {
		t.Fatalf("unexpected maven view: %+v", views)
	}

	rows, svcErr := svc.PrefetchCustomSource(ctx, "mvn-basic")
	if svcErr != nil || len(rows) != 1 || !rows[0].Success || rows[0].Version != "2.3.4" || rows[0].Filename != "cloud-plugin-2.3.4-shaded.jar" {
		t.Fatalf("PrefetchCustomSource(maven) = (%+v, %+v)", rows, svcErr)
	}
	if !sawBasicAuth {
		t.Fatal("expected HTTP Basic auth on Maven repository")
	}

	// Second resolve returns cached artifact without network call.
	svc.customClient = &http.Client{
		Transport: roundTripFunc(func(_ *http.Request) (*http.Response, error) {
			return newHTTPResp(200, `<metadata><versioning><release>2.3.4</release></versioning></metadata>`, nil), nil
		}),
	}
	cached, cleanup, svcErr := svc.ResolveCustomArtifact(ctx, srcBasic, "PAPER")
	if svcErr != nil || cached == nil || cleanup != "cloud-plugin-" {
		t.Fatalf("cached maven resolve = (%+v, %q, %+v)", cached, cleanup, svcErr)
	}

	// Token-only Maven uses Bearer auth and <latest> fallback when <release> is absent.
	srcBearer := CustomSource{
		ID:           "mvn-bearer",
		Provider:     ProviderMaven,
		MavenRepoURL: "https://maven.example.com/releases",
		GroupID:      "org.demo",
		Artifacts:    map[string]string{"VELOCITY": "demo-proxy"},
		Token:        "mvn_bearer_tok",
		Enabled:      true,
	}
	var sawBearer bool
	svc.customClient = &http.Client{
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			if req.Header.Get("Authorization") == "Bearer mvn_bearer_tok" {
				sawBearer = true
			}
			switch req.URL.String() {
			case "https://maven.example.com/releases/org/demo/demo-proxy/maven-metadata.xml":
				return newHTTPResp(200, `<metadata><versioning><latest>1.0.0</latest></versioning></metadata>`, nil), nil
			case "https://maven.example.com/releases/org/demo/demo-proxy/1.0.0/demo-proxy-1.0.0.jar":
				return newHTTPResp(200, string(jarBytes), nil), nil
			default:
				return newHTTPResp(404, "not found", nil), nil
			}
		}),
	}
	art, _, svcErr := svc.ResolveCustomArtifact(ctx, srcBearer, "VELOCITY")
	if svcErr != nil || art == nil || art.Filename != "demo-proxy-1.0.0.jar" || !sawBearer {
		t.Fatalf("bearer maven resolve = (%+v, %+v, sawBearer=%v)", art, svcErr, sawBearer)
	}

	// Invalid XML & 401/404/500 error handling (invalidate metadata cache & use uncached source for 500).
	if _, err := parseMavenMetadataVersion([]byte(`<not-xml`)); err == nil {
		t.Fatal("expected parse error for invalid XML")
	}
	if _, err := parseMavenMetadataVersion([]byte(`<metadata><versioning></versioning></metadata>`)); err == nil {
		t.Fatal("expected error for missing release/latest")
	}
	svc.invalidateCustomSourceMetadata(&srcBearer)
	svc.customClient = &http.Client{
		Transport: roundTripFunc(func(_ *http.Request) (*http.Response, error) {
			return newHTTPResp(401, "denied", nil), nil
		}),
	}
	if _, _, err := svc.ResolveCustomArtifact(ctx, srcBearer, "VELOCITY"); err == nil || err.Code != "MAVEN_AUTH" {
		t.Fatalf("expected MAVEN_AUTH, got %+v", err)
	}

	// Maven 404 metadata, 500 metadata (uncached), pinned version + 404/500 jar, unmatched software.
	svc.customClient = &http.Client{
		Transport: roundTripFunc(func(_ *http.Request) (*http.Response, error) {
			return newHTTPResp(404, "missing", nil), nil
		}),
	}
	if _, _, err := svc.ResolveCustomArtifact(ctx, srcBearer, "VELOCITY"); err == nil || err.Code != "PLUGIN_RELEASE_NOT_FOUND" {
		t.Fatalf("expected PLUGIN_RELEASE_NOT_FOUND, got %+v", err)
	}
	svc.customClient = &http.Client{
		Transport: roundTripFunc(func(_ *http.Request) (*http.Response, error) {
			return newHTTPResp(500, "err", nil), nil
		}),
	}
	// Cached JAR on disk falls back cleanly on 500; an uncached source surfaces MAVEN_HTTP.
	if art, _, err := svc.ResolveCustomArtifact(ctx, srcBearer, "VELOCITY"); err != nil || art == nil || !art.DegradedCacheFallback {
		t.Fatalf("expected offline fallback on 500 when cached on disk, got art=%+v err=%+v", art, err)
	}
	srcUncached := srcBearer
	srcUncached.ID = "mvn-uncached"
	if _, _, err := svc.ResolveCustomArtifact(ctx, srcUncached, "VELOCITY"); err == nil || err.Code != "MAVEN_HTTP" {
		t.Fatalf("expected MAVEN_HTTP for uncached source on 500, got %+v", err)
	}

	srcPinned := srcBearer
	srcPinned.PinnedVersion = "3.0.0"
	svc.customClient = &http.Client{
		Transport: roundTripFunc(func(_ *http.Request) (*http.Response, error) {
			return newHTTPResp(404, "missing jar", nil), nil
		}),
	}
	if _, _, err := svc.ResolveCustomArtifact(ctx, srcPinned, "VELOCITY"); err == nil || err.Code != "PLUGIN_ASSET_MISSING" {
		t.Fatalf("expected PLUGIN_ASSET_MISSING, got %+v", err)
	}
	svc.customClient = &http.Client{
		Transport: roundTripFunc(func(_ *http.Request) (*http.Response, error) {
			return newHTTPResp(500, "err jar", nil), nil
		}),
	}
	if _, _, err := svc.ResolveCustomArtifact(ctx, srcPinned, "VELOCITY"); err == nil || err.Code != "PLUGIN_DOWNLOAD_FAILED" {
		t.Fatalf("expected PLUGIN_DOWNLOAD_FAILED, got %+v", err)
	}
	if a, _, err := svc.ResolveCustomArtifact(ctx, srcPinned, "FORGE"); a != nil || err != nil {
		t.Fatalf("expected nil for unmatched software, got (%+v, %+v)", a, err)
	}

	// Redirect loop and missing Location errors in customHTTPFetch.
	svc.customClient = &http.Client{
		Transport: roundTripFunc(func(_ *http.Request) (*http.Response, error) {
			return newHTTPResp(302, "", nil), nil
		}),
	}
	if _, err := svc.customHTTPFetch(ctx, "https://maven.example.com/a", "", customAuthConfig{}); err == nil {
		t.Fatal("expected missing Location error")
	}
	svc.customClient = &http.Client{
		Transport: roundTripFunc(func(_ *http.Request) (*http.Response, error) {
			return newHTTPResp(302, "", map[string]string{"Location": "https://maven.example.com/loop"}), nil
		}),
	}
	if _, err := svc.customHTTPFetch(ctx, "https://maven.example.com/a", "", customAuthConfig{}); err == nil {
		t.Fatal("expected too many redirects error")
	}

	// Forgejo 404, 500, bad JSON, missing asset, size mismatch.
	fjSrc := CustomSource{
		ID:            "fj-err",
		Provider:      ProviderForgejo,
		BaseURL:       "https://git.example.com",
		Repo:          "org/repo",
		AssetPrefixes: map[string]string{"PAPER": "p-"},
		Enabled:       true,
	}
	for _, tc := range []struct {
		status int
		body   string
		want   string
	}{
		{404, "", "PLUGIN_RELEASE_NOT_FOUND"},
		{500, "", "FORGEJO_HTTP"},
		{200, "{bad", "FORGEJO_HTTP"},
		{200, `{"tag_name":"v1.0.0","assets":[]}`, "PLUGIN_ASSET_MISSING"},
	} {
		svc.customClient = &http.Client{
			Transport: roundTripFunc(func(_ *http.Request) (*http.Response, error) {
				return newHTTPResp(tc.status, tc.body, nil), nil
			}),
		}
		if _, _, err := svc.ResolveCustomArtifact(ctx, fjSrc, "PAPER"); err == nil || err.Code != tc.want {
			t.Fatalf("forgejo status=%d got %+v, want %s", tc.status, err, tc.want)
		}
	}
	svc.customClient = &http.Client{
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			if req.URL.Path == "/api/v1/repos/org/repo/releases/latest" {
				return newHTTPResp(200, `{"tag_name":"v1.0.0","assets":[{"name":"p-1.0.0.jar","size":100,"browser_download_url":"https://git.example.com/dl/p.jar"}]}`, nil), nil
			}
			return newHTTPResp(200, "short", nil), nil
		}),
	}
	if _, _, err := svc.ResolveCustomArtifact(ctx, fjSrc, "PAPER"); err == nil || err.Code != "PLUGIN_DOWNLOAD_SIZE" {
		t.Fatalf("expected PLUGIN_DOWNLOAD_SIZE, got %+v", err)
	}
}
