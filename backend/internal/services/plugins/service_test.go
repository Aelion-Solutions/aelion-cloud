package plugins

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/plugins/compat"
)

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
}

func TestGithubAuthHostRestriction(t *testing.T) {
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
}

func TestListStaleJarNamesForPrefix(t *testing.T) {
	entries := []struct{ Name, Type string }{
		{Name: "aero-paper-26-0.6.3.jar", Type: "file"},
		{Name: "aero-paper-26-0.6.53.jar", Type: "file"},
		{Name: "aero-paper-26-0.6.53", Type: "directory"},
		{Name: "other-plugin-1.0.0.jar", Type: "file"},
		{Name: "my-custom-1.0.1.jar", Type: "file"},
		{Name: "my-custom-1.0.9.jar", Type: "file"},
	}
	staleAero := ListStaleJarNames(entries, PackageAero, "aero-paper-26-0.6.53.jar")
	if len(staleAero) != 1 || staleAero[0] != "aero-paper-26-0.6.3.jar" {
		t.Fatalf("unexpected stale aero list: %v", staleAero)
	}
	staleCustom := ListStaleJarNamesForPrefix(entries, "my-custom-", "my-custom-1.0.9.jar")
	if len(staleCustom) != 1 || staleCustom[0] != "my-custom-1.0.1.jar" {
		t.Fatalf("unexpected stale custom list: %v", staleCustom)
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

func TestCustomSourceValidationAndTokenEnvSafety(t *testing.T) {
	valid := CustomSource{
		ID:            "private-guard",
		DisplayName:   "Private Guard",
		GithubRepo:    "example-org/private-guard",
		TokenEnv:      "PRIVATE_GUARD_GITHUB_TOKEN",
		Softwares:     []string{"PAPER", "VELOCITY"},
		AssetPrefixes: map[string]string{"PAPER": "guard-paper-", "VELOCITY": "guard-proxy-"},
		Enabled:       true,
	}
	if err := ValidateCustomSource(valid); err != nil {
		t.Fatalf("expected valid custom source, got %v", err)
	}
	tok := ResolveCustomToken(valid, "global-tok", func(k string) string {
		if k == "PRIVATE_GUARD_GITHUB_TOKEN" {
			return "scoped-pat"
		}
		return ""
	})
	if tok != "scoped-pat" {
		t.Fatalf("expected scoped-pat, got %q", tok)
	}

	// Reject arbitrary env vars like DATABASE_URL.
	badEnv := valid
	badEnv.TokenEnv = "DATABASE_URL"
	if err := ValidateCustomSource(badEnv); err == nil {
		t.Fatal("expected DATABASE_URL tokenEnv to be rejected")
	}

	// Reject built-in ID collisions and SSRF/path traversal repos.
	collision := valid
	collision.ID = "aero"
	if err := ValidateCustomSource(collision); err == nil {
		t.Fatal("expected built-in ID collision to be rejected")
	}
	badRepo := valid
	badRepo.GithubRepo = "org/repo/../../evil"
	if err := ValidateCustomSource(badRepo); err == nil {
		t.Fatal("expected traversal repo to be rejected")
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
