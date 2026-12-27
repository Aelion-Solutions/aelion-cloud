package plugins

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	applog "github.com/Aelion-Solutions/aelion-cloud/backend/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/settings"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

func TestGithubFetchBlocksEvilAndMetadataRedirects(t *testing.T) {
	applog.InitTest()
	svc := NewService(nil, nil, nil, "secret-pat", t.TempDir())

	// Even when a caller overrides svc.client without setting CheckRedirect,
	// githubFetchWithToken enforces manual hop validation and blocks redirects
	// to non-GitHub / cloud metadata / unsafe scheme targets.
	evilHit := false
	evilSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		evilHit = true
		w.WriteHeader(http.StatusOK)
	}))
	defer evilSrv.Close()

	badTargets := []string{
		evilSrv.URL + "/pwned",
		"http://169.254.169.254/latest/meta-data/",
		"https://evil.example.com/plugin.jar",
		"https://api.github.com@evil.example.com/plugin.jar",
		"https://api.github.com:8443/plugin.jar",
		"file:///etc/passwd",
	}

	for _, loc := range badTargets {
		svc.client = &http.Client{
			Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
				if req.URL.Hostname() != "api.github.com" {
					t.Fatalf("unexpected outbound request to non-GitHub host %q", req.URL.String())
				}
				return newHTTPResp(http.StatusFound, "", map[string]string{"Location": loc}), nil
			}),
		}
		if _, err := svc.githubFetchWithToken(context.Background(), "https://api.github.com/repos/org/repo/releases/latest", "application/json", "tok"); err == nil {
			t.Fatalf("expected redirect to %q to be blocked", loc)
		}
	}
	if evilHit {
		t.Fatal("attacker server should never have been contacted")
	}

	// Direct URL validation rejects userinfo, non-default ports, and invalid URLs.
	for _, badURL := range []string{
		"https://api.github.com@evil.com/x",
		"https://api.github.com:8443/x",
		"https:///only-path",
		"://bad-url",
	} {
		if err := assertGithubURL(badURL); err == nil {
			t.Fatalf("assertGithubURL(%q) expected error", badURL)
		}
		if isGithubAuthHost(badURL) {
			t.Fatalf("isGithubAuthHost(%q) expected false", badURL)
		}
	}
}

func TestPluginRepoPinBodyLimitsAndNonPanickingPaths(t *testing.T) {
	applog.InitTest()
	ctx := context.Background()

	// Invalid aero.githubRepo setting is rejected by resolveRepo.
	fakeDB := &pluginStubDB{
		settings: map[string]db.SystemSetting{
			"aero.plugins.enabled": {ID: "s1", Key: "aero.plugins.enabled", Value: "true", Type: "boolean", Category: "aero"},
			"aero.githubRepo":      {ID: "s2", Key: "aero.githubRepo", Value: "org/repo/../../evil", Type: "string", Category: "aero"},
		},
	}
	st := &store.Store{Queries: db.New(fakeDB)}
	svc := NewService(st.Queries, nil, settings.NewService(st, nil), "", t.TempDir())
	if _, err := svc.ResolveCachedArtifact(ctx, string(PackageAero), "PAPER", "1.21.4"); err == nil || err.Code != "PLUGIN_RESOLVE_ERROR" {
		t.Fatalf("expected PLUGIN_RESOLVE_ERROR for invalid aero.githubRepo, got %+v", err)
	}

	// Invalid pinnedVersion rejected in both fetchReleaseWithToken and ValidateCustomSource.
	if _, err := svc.fetchReleaseWithToken(ctx, "org/repo", "1.0.0/../../evil", ""); err == nil || err.Code != "AERO_GITHUB_VALIDATION" {
		t.Fatalf("expected AERO_GITHUB_VALIDATION for traversal pin, got %+v", err)
	}
	if err := ValidateCustomSource(CustomSource{
		ID:            "my-plugin",
		GithubRepo:    "org/repo",
		PinnedVersion: "1.0.0?foo=bar",
		AssetPrefixes: map[string]string{"PAPER": "p-"},
	}); err == nil {
		t.Fatal("expected ValidateCustomSource to reject invalid pinnedVersion")
	}

	// Malicious remote release tag/asset filename returns ServiceError (no panic!).
	if _, err := svc.ensureCachedArtifactWithToken(ctx, PackageAero, ghRelease{
		TagName: "v../escape",
		Assets:  []ghAsset{{Name: "p-1.0.jar", Size: 5, URL: "https://api.github.com/a"}},
	}, ArtifactPaper, "p-", ""); err == nil || err.Code != "PLUGIN_RESOLVE_ERROR" {
		t.Fatalf("expected PLUGIN_RESOLVE_ERROR for traversal tag, got %+v", err)
	}
	if _, err := svc.ensureCachedArtifactWithToken(ctx, PackageAero, ghRelease{
		TagName: "v1.0.0",
		Assets:  []ghAsset{{Name: "p-../../evil.jar", Size: 5, URL: "https://api.github.com/a"}},
	}, ArtifactPaper, "p-", ""); err == nil || err.Code != "PLUGIN_RESOLVE_ERROR" {
		t.Fatalf("expected PLUGIN_RESOLVE_ERROR for traversal asset name, got %+v", err)
	}
	if _, err := svc.ensureCachedCompat(ctx, GetPackage("aero"), ghRelease{TagName: "v../escape"}, "org/repo"); err == nil || err.Code != "COMPAT_MATRIX_UNAVAILABLE" {
		t.Fatalf("expected COMPAT_MATRIX_UNAVAILABLE for traversal tag, got %+v", err)
	}

	// readLimitedBody caps oversized downloads.
	if _, err := readLimitedBody(strings.NewReader("123456"), 5); err == nil {
		t.Fatal("expected readLimitedBody to fail when body exceeds limit")
	}
	got, err := readLimitedBody(strings.NewReader("12345"), 5)
	if err != nil || string(got) != "12345" {
		t.Fatalf("readLimitedBody exact limit: %q err=%v", string(got), err)
	}
}

func TestCustomSourceEnvVarPrefixRestriction(t *testing.T) {
	// Host secrets matching generic *_TOKEN / *_PAT / *_USER must be rejected.
	blockedTokenEnvs := []string{
		"GITHUB_TOKEN",
		"AERO_GITHUB_TOKEN",
		"SETUP_TOKEN",
		"METRICS_TOKEN",
		"FORGEJO_PAT",
		"MAVEN_TOKEN",
		"JWT_SECRET",
	}
	for _, envName := range blockedTokenEnvs {
		err := ValidateCustomSource(CustomSource{
			ID:            "custom-test",
			Provider:      ProviderForgejo,
			BaseURL:       "https://git.example.com",
			Repo:          "org/repo",
			TokenEnv:      envName,
			AssetPrefixes: map[string]string{"PAPER": "p-"},
		})
		if err == nil {
			t.Fatalf("ValidateCustomSource MUST reject host tokenEnv %q", envName)
		}
		if tok := ResolveCustomToken(CustomSource{TokenEnv: envName}, "", func(string) string { return "leaked-secret" }); tok != "" {
			t.Fatalf("ResolveCustomToken MUST NOT read blocked env %q, got %q", envName, tok)
		}
	}

	blockedUserEnvs := []string{
		"POSTGRES_USER",
		"SMTP_USER",
		"MAVEN_USER",
		"MAVEN_USERNAME",
		"REPO_USER",
	}
	for _, envName := range blockedUserEnvs {
		err := ValidateCustomSource(CustomSource{
			ID:           "maven-test",
			Provider:     ProviderMaven,
			MavenRepoURL: "https://maven.example.com/private",
			GroupID:      "com.example",
			Artifacts:    map[string]string{"PAPER": "plug"},
			UsernameEnv:  envName,
		})
		if err == nil {
			t.Fatalf("ValidateCustomSource MUST reject host usernameEnv %q", envName)
		}
		if user := ResolveCustomUsername(CustomSource{UsernameEnv: envName}, func(string) string { return "leaked-user" }); user != "" {
			t.Fatalf("ResolveCustomUsername MUST NOT read blocked env %q, got %q", envName, user)
		}
	}

	// Dedicated AELION_PLUGIN_SOURCE_* and AELION_MAVEN_* prefixes are accepted.
	for _, allowed := range []string{"AELION_PLUGIN_SOURCE_FORGEJO_PAT", "AELION_MAVEN_TOKEN"} {
		if err := ValidateCustomSource(CustomSource{
			ID:            "allowed-tok",
			Provider:      ProviderForgejo,
			BaseURL:       "https://git.example.com",
			Repo:          "org/repo",
			TokenEnv:      allowed,
			AssetPrefixes: map[string]string{"PAPER": "p-"},
		}); err != nil {
			t.Fatalf("ValidateCustomSource should accept tokenEnv %q: %v", allowed, err)
		}
		if tok := ResolveCustomToken(CustomSource{TokenEnv: allowed}, "", func(k string) string {
			if k == allowed {
				return "ok-secret"
			}
			return ""
		}); tok != "ok-secret" {
			t.Fatalf("ResolveCustomToken(%q) = %q, want ok-secret", allowed, tok)
		}
	}
	for _, allowed := range []string{"AELION_PLUGIN_SOURCE_USER", "AELION_MAVEN_USER"} {
		if err := ValidateCustomSource(CustomSource{
			ID:           "allowed-user",
			Provider:     ProviderMaven,
			MavenRepoURL: "https://maven.example.com/private",
			GroupID:      "com.example",
			Artifacts:    map[string]string{"PAPER": "plug"},
			UsernameEnv:  allowed,
		}); err != nil {
			t.Fatalf("ValidateCustomSource should accept usernameEnv %q: %v", allowed, err)
		}
		if user := ResolveCustomUsername(CustomSource{UsernameEnv: allowed}, func(k string) string {
			if k == allowed {
				return "ok-user"
			}
			return ""
		}); user != "ok-user" {
			t.Fatalf("ResolveCustomUsername(%q) = %q, want ok-user", allowed, user)
		}
	}
}
