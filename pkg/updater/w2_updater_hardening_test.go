package updater

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestW2HTTPSOnlyAndRedirectPolicy(t *testing.T) {
	orig := AllowInsecureLoopbackForTests
	AllowInsecureLoopbackForTests = false
	t.Cleanup(func() { AllowInsecureLoopbackForTests = orig })

	// Plain HTTP rejected for both public and loopback hosts when opt-in is false.
	for _, bad := range []string{
		"http://api.github.com/repos/Aelion-Solutions/aelion-cloud/releases",
		"http://127.0.0.1:8080/download/a.tar.gz",
		"http://localhost:8080/download/a.tar.gz",
		"ftp://example.com/a.tar.gz",
		"https:///missing-host",
	} {
		if err := validateHTTPURL(bad); err == nil {
			t.Errorf("expected validateHTTPURL(%q) to fail", bad)
		}
	}
	if err := validateHTTPURL("https://api.github.com/repos/Aelion-Solutions/aelion-cloud/releases"); err != nil {
		t.Fatalf("expected https URL allowed: %v", err)
	}

	// Explicit test opt-in allows loopback HTTP only (still rejects non-loopback HTTP!).
	if err := validateDownloadURL("http://127.0.0.1:8080/file", true); err != nil {
		t.Fatalf("expected loopback http allowed with opt-in: %v", err)
	}
	if err := validateDownloadURL("http://example.com/file", true); err == nil {
		t.Fatal("expected non-loopback http rejected even with loopback opt-in")
	}

	// Health URLs allow loopback HTTP and any HTTPS, reject non-loopback HTTP.
	if err := validateHealthURL("http://127.0.0.1:8080/api/health"); err != nil {
		t.Fatalf("expected loopback http health URL allowed: %v", err)
	}
	if err := validateHealthURL("https://panel.example.com/api/health"); err != nil {
		t.Fatalf("expected https health URL allowed: %v", err)
	}
	if err := validateHealthURL("http://panel.example.com/api/health"); err == nil {
		t.Fatal("expected non-loopback http health URL rejected")
	}

	// Redirect validation: scheme downgrade & untrusted cross-origin blocked; GitHub CDN allowed.
	mustReq := func(raw string) *http.Request {
		r, err := http.NewRequest(http.MethodGet, raw, nil)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}

	// 1. HTTPS -> HTTP downgrade blocked.
	if err := validateUpdaterRedirect(
		mustReq("http://github.com/a"),
		[]*http.Request{mustReq("https://github.com/a")},
		false,
	); err == nil {
		t.Fatal("expected HTTPS->HTTP redirect blocked")
	}

	// 2. Untrusted cross-origin redirect blocked.
	if err := validateUpdaterRedirect(
		mustReq("https://evil.example/payload.tar.gz"),
		[]*http.Request{mustReq("https://github.com/Aelion-Solutions/aelion-cloud/releases/download/v1/a.tar.gz")},
		false,
	); err == nil || !strings.Contains(err.Error(), "cross-origin") {
		t.Fatalf("expected cross-origin redirect error, got %v", err)
	}

	// 3. Trusted GitHub -> objects.githubusercontent.com HTTPS redirect allowed and strips auth headers.
	nextGH := mustReq("https://objects.githubusercontent.com/github-production-release-asset/a.tar.gz")
	nextGH.Header.Set("Authorization", "Bearer secret")
	nextGH.Header.Set("Cookie", "sid=1")
	if err := validateUpdaterRedirect(
		nextGH,
		[]*http.Request{mustReq("https://github.com/Aelion-Solutions/aelion-cloud/releases/download/v1/a.tar.gz")},
		false,
	); err != nil {
		t.Fatalf("expected GitHub release CDN redirect allowed: %v", err)
	}
	if nextGH.Header.Get("Authorization") != "" || nextGH.Header.Get("Cookie") != "" {
		t.Fatal("expected Authorization and Cookie headers stripped on cross-host GitHub redirect")
	}

	// 4. Same-origin HTTPS redirect allowed.
	if err := validateUpdaterRedirect(
		mustReq("https://mirror.example/v2/a.tar.gz"),
		[]*http.Request{mustReq("https://mirror.example/v1/a.tar.gz")},
		false,
	); err != nil {
		t.Fatalf("expected same-origin redirect allowed: %v", err)
	}
}

func TestW2RollbackUsesFreshContextWhenParentCanceled(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "aelion-panel")
	if err := os.WriteFile(target, []byte("old-bin"), 0o755); err != nil {
		t.Fatal(err)
	}
	newBin := filepath.Join(dir, "new-bin")
	if err := os.WriteFile(newBin, []byte("new-bin"), 0o755); err != nil {
		t.Fatal(err)
	}

	swapped, err := swapAllTargets(
		[]BinarySpec{{ArchiveName: "aelion-panel", TargetPath: target}},
		map[string]string{"aelion-panel": newBin},
		func(string) error { return nil },
	)
	if err != nil {
		t.Fatalf("swapAllTargets: %v", err)
	}

	parentCtx, cancel := context.WithCancel(context.Background())
	var restartCalls int
	var rollbackCtxErr error
	var rollbackHasDeadline bool

	opts := &Options{
		ServiceName:    "aelion-panel",
		HealthTimeout:  time.Second,
		HealthInterval: 10 * time.Millisecond,
		Restorecon:     func(string) error { return nil },
		RestartService: func(ctx context.Context, _ string) error {
			restartCalls++
			if restartCalls == 2 {
				rollbackCtxErr = ctx.Err()
				_, rollbackHasDeadline = ctx.Deadline()
			}
			return nil
		},
		CheckHealth: func(_ context.Context, _ string) error {
			// Cancel parent context mid-health check (simulating Ctrl+C / SIGTERM).
			cancel()
			return errors.New("canceled")
		},
	}

	res := &Result{Applied: true}
	err = restartAndCheckHealth(parentCtx, opts, swapped, res)
	if !errors.Is(err, ErrHealthCheckFailed) || !res.RolledBack || res.Applied {
		t.Fatalf("expected rolled-back ErrHealthCheckFailed, got res=%+v err=%v", res, err)
	}
	if restartCalls != 2 {
		t.Fatalf("restartCalls = %d, want 2", restartCalls)
	}
	if rollbackCtxErr != nil {
		t.Fatalf("rollback restart received canceled context: %v", rollbackCtxErr)
	}
	if !rollbackHasDeadline {
		t.Fatal("expected rollback restart context to have a bounded deadline")
	}
	got, _ := os.ReadFile(target)
	if string(got) != "old-bin" {
		t.Fatalf("target = %q, want old-bin after rollback", string(got))
	}
}

func TestW2FreshInstallMultiBinaryRollbackRemovesNewBinary(t *testing.T) {
	dir := t.TempDir()
	// Target 1 does NOT exist beforehand (fresh install); target 2 fails swap (missing parent dir).
	target1 := filepath.Join(dir, "aelion-daemon")
	target2 := filepath.Join(dir, "missing-dir", "daemonctl")

	src1 := filepath.Join(dir, "src-daemon")
	src2 := filepath.Join(dir, "src-ctl")
	_ = os.WriteFile(src1, []byte("new-daemon"), 0o755)
	_ = os.WriteFile(src2, []byte("new-ctl"), 0o755)

	_, err := swapAllTargets(
		[]BinarySpec{
			{ArchiveName: "aelion-daemon", TargetPath: target1},
			{ArchiveName: "daemonctl", TargetPath: target2},
		},
		map[string]string{"aelion-daemon": src1, "daemonctl": src2},
		func(string) error { return nil },
	)
	if err == nil {
		t.Fatal("expected swapAllTargets failure on second target")
	}
	// Newly created target1 must have been removed cleanly during rollback.
	if _, statErr := os.Stat(target1); !os.IsNotExist(statErr) {
		t.Fatalf("expected freshly installed %s removed on rollback, err=%v", target1, statErr)
	}
}

func TestW2PrintCLIResultRestartSkipped(t *testing.T) {
	var out bytes.Buffer
	PrintCLIResult(&out, "aelion-panel", &Result{TargetVersion: "v1.0.0", RestartSkipped: true}, &CLIFlags{}, "backup: /tmp/a.bak", "Restart manually.")
	if !strings.Contains(out.String(), "Restart manually.") {
		t.Fatalf("expected restart hint when RestartSkipped=true, got %q", out.String())
	}
}

type staticRoundTripper func(*http.Request) (*http.Response, error)

func (f staticRoundTripper) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestAntiDowngradePreSwapGateAndRepoValidation(t *testing.T) {
	// 1. Strict owner/repo validation.
	for _, badRepo := range []string{"", "noslash", "a/b/c", "owner/../evil", "../bad", "owner/repo?x=1"} {
		if err := ValidateRepo(badRepo); !errors.Is(err, ErrInvalidRepo) {
			t.Errorf("ValidateRepo(%q) = %v, want ErrInvalidRepo", badRepo, err)
		}
	}
	if err := ValidateRepo("Aelion-Solutions/aelion-cloud"); err != nil {
		t.Fatalf("expected valid repo accepted: %v", err)
	}

	// 2. Downgrade and already-up-to-date releases must NOT download or overwrite disk binaries.
	dir := t.TempDir()
	target := filepath.Join(dir, "aelion-panel")
	if err := os.WriteFile(target, []byte("current-v2-binary"), 0o755); err != nil {
		t.Fatal(err)
	}

	makeClient := func(rel Release) *http.Client {
		return &http.Client{
			Transport: staticRoundTripper(func(r *http.Request) (*http.Response, error) {
				var body []byte
				if strings.Contains(r.URL.Path, "/releases/tags/") {
					body, _ = json.Marshal(rel)
				} else if strings.HasSuffix(r.URL.Path, "/releases") {
					body, _ = json.Marshal([]Release{rel})
				} else {
					t.Fatalf("unexpected asset download request %s (should have gated before download)", r.URL.String())
				}
				return &http.Response{
					StatusCode: http.StatusOK,
					Header:     http.Header{"Content-Type": []string{"application/json"}},
					Body:       io.NopCloser(bytes.NewReader(body)),
				}, nil
			}),
		}
	}

	// 2a. Downgrade (v1.5.0 < 2.0.0) rejected before download/swap.
	oldRel := Release{TagName: "v1.5.0", Assets: []Asset{{Name: "aelion-panel-v1.5.0-linux-amd64.tar.gz", BrowserDownloadURL: "https://github.com/x"}}}
	_, err := Run(context.Background(), Options{
		CurrentVersion:  "2.0.0",
		Channel:         ChannelStable,
		GOOS:            "linux",
		GOARCH:          "amd64",
		NoRestart:       true,
		HTTPClient:      makeClient(oldRel),
		ArchiveNameFunc: func(tag, g, a string) string { return ArchiveName("aelion-panel", tag, g, a) },
		WantedBinaries:  []string{"aelion-panel"},
		ResolveTargets: func(string) ([]BinarySpec, error) {
			return []BinarySpec{{ArchiveName: "aelion-panel", TargetPath: target}}, nil
		},
	})
	if !errors.Is(err, ErrDowngradeNotAllowed) {
		t.Fatalf("expected ErrDowngradeNotAllowed, got %v", err)
	}

	// 2b. Up-to-date (v2.0.0 == 2.0.0, unpinned) returns early without download/swap.
	sameRel := Release{TagName: "v2.0.0", Assets: []Asset{{Name: "aelion-panel-v2.0.0-linux-amd64.tar.gz", BrowserDownloadURL: "https://github.com/x"}}}
	res, err := Run(context.Background(), Options{
		CurrentVersion:  "2.0.0",
		Channel:         ChannelStable,
		GOOS:            "linux",
		GOARCH:          "amd64",
		NoRestart:       true,
		HTTPClient:      makeClient(sameRel),
		ArchiveNameFunc: func(tag, g, a string) string { return ArchiveName("aelion-panel", tag, g, a) },
		WantedBinaries:  []string{"aelion-panel"},
		ResolveTargets: func(string) ([]BinarySpec, error) {
			return []BinarySpec{{ArchiveName: "aelion-panel", TargetPath: target}}, nil
		},
	})
	if err != nil || res.Applied || res.UpdateAvailable {
		t.Fatalf("expected up-to-date no-op, got res=%+v err=%v", res, err)
	}

	// 2c. Malformed tag_name with traversal rejected before download/swap.
	badTagRel := Release{TagName: "../evil"}
	if _, err := Run(context.Background(), Options{
		CurrentVersion:  "1.0.0",
		Channel:         ChannelStable,
		GOOS:            "linux",
		GOARCH:          "amd64",
		NoRestart:       true,
		HTTPClient:      makeClient(badTagRel),
		ArchiveNameFunc: func(tag, g, a string) string { return ArchiveName("aelion-panel", tag, g, a) },
	}); !errors.Is(err, ErrInvalidReleaseTag) {
		t.Fatalf("expected ErrInvalidReleaseTag, got %v", err)
	}

	got, _ := os.ReadFile(target)
	if string(got) != "current-v2-binary" {
		t.Fatalf("binary on disk was modified: %q", string(got))
	}
}
