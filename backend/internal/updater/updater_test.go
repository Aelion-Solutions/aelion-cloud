package updater

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	pkgupdater "github.com/Aelion-Solutions/aelion-cloud/pkg/updater"
)

func buildPanelArchive(t *testing.T, goos string, body []byte) []byte {
	t.Helper()
	binName := PanelBinaryName(goos)
	var buf bytes.Buffer
	if goos == "windows" {
		zw := zip.NewWriter(&buf)
		hdr := &zip.FileHeader{Name: binName, Method: zip.Deflate}
		hdr.SetMode(0o755)
		w, err := zw.CreateHeader(hdr)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = w.Write(body)
		_ = zw.Close()
		return buf.Bytes()
	}
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	_ = tw.WriteHeader(&tar.Header{Name: binName, Mode: 0o755, Size: int64(len(body)), Typeflag: tar.TypeReg})
	_, _ = tw.Write(body)
	_ = tw.Close()
	_ = gz.Close()
	return buf.Bytes()
}

func newMockPanelServer(t *testing.T, tag, goos, goarch string, newBinary []byte) (*httptest.Server, string) {
	t.Helper()
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	pubB64 := base64.StdEncoding.EncodeToString(pub)
	archiveName := PanelArchiveName(tag, goos, goarch)
	archiveBytes := buildPanelArchive(t, goos, newBinary)
	sum := sha256.Sum256(archiveBytes)
	sums := []byte(fmt.Sprintf("%s  %s\n", hex.EncodeToString(sum[:]), archiveName))
	sig := []byte(base64.StdEncoding.EncodeToString(ed25519.Sign(priv, sums)) + "\n")

	var srv *httptest.Server
	mux := http.NewServeMux()
	relFn := func() Release {
		return Release{
			TagName: tag,
			HTMLURL: "https://github.com/Aelion-Solutions/aelion-cloud/releases/tag/" + tag,
			Assets: []pkgupdater.Asset{
				{Name: archiveName, BrowserDownloadURL: srv.URL + "/download/" + archiveName},
				{Name: "SHA256SUMS", BrowserDownloadURL: srv.URL + "/download/SHA256SUMS"},
				{Name: "SHA256SUMS.sig", BrowserDownloadURL: srv.URL + "/download/SHA256SUMS.sig"},
			},
		}
	}
	mux.HandleFunc("/repos/Aelion-Solutions/aelion-cloud/releases", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode([]Release{relFn()})
	})
	mux.HandleFunc("/repos/Aelion-Solutions/aelion-cloud/releases/tags/"+tag, func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(relFn())
	})
	mux.HandleFunc("/download/"+archiveName, func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write(archiveBytes) })
	mux.HandleFunc("/download/SHA256SUMS", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write(sums) })
	mux.HandleFunc("/download/SHA256SUMS.sig", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write(sig) })
	srv = httptest.NewServer(mux)
	origLoopback := pkgupdater.AllowInsecureLoopbackForTests
	pkgupdater.AllowInsecureLoopbackForTests = true
	t.Cleanup(func() {
		pkgupdater.AllowInsecureLoopbackForTests = origLoopback
		srv.Close()
	})
	return srv, pubB64
}

func TestPanelWrapperRunAndRollback(t *testing.T) {
	ctx := context.Background()
	goos, goarch := "linux", "amd64"
	if runtime.GOOS == "windows" {
		goos = "windows"
	}

	if ch, err := ParseChannel("rc"); err != nil || ch != ChannelRC {
		t.Fatalf("ParseChannel(rc) = (%v, %v)", ch, err)
	}

	dir := t.TempDir()
	target := filepath.Join(dir, PanelBinaryName(goos))
	if err := os.WriteFile(target, []byte("old-panel-v1"), 0o755); err != nil {
		t.Fatal(err)
	}

	srv, pubB64 := newMockPanelServer(t, "v1.3.0", goos, goarch, []byte("new-panel-v1.3.0"))

	var healthCalls atomic.Int32
	healthSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if healthCalls.Add(1) < 2 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer healthSrv.Close()

	res, err := Run(ctx, Options{
		APIBaseURL:      srv.URL,
		CurrentVersion:  "1.0.0",
		Channel:         ChannelStable,
		GOOS:            goos,
		GOARCH:          goarch,
		PublicKeyBase64: pubB64,
		HealthURL:       healthSrv.URL + "/api/health",
		HealthTimeout:   time.Second,
		HealthInterval:  15 * time.Millisecond,
		HTTPClient:      srv.Client(),
		Restorecon:      func(_ string) error { return nil },
		RestartService:  func(_ context.Context, _ string) error { return nil },
	}, target)
	if err != nil || !res.Applied || !res.VerifiedSignature || !res.VerifiedChecksum {
		t.Fatalf("Run failed: res=%+v err=%v", res, err)
	}
	got, _ := os.ReadFile(target)
	if string(got) != "new-panel-v1.3.0" {
		t.Fatalf("target = %q, want new-panel-v1.3.0", string(got))
	}

	// Failing health check rolls back panel binary.
	badHealth := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer badHealth.Close()

	srv2, pubB642 := newMockPanelServer(t, "v1.4.0", goos, goarch, []byte("broken-panel"))
	res2, err := Run(ctx, Options{
		APIBaseURL:      srv2.URL,
		CurrentVersion:  "1.3.0",
		Channel:         ChannelStable,
		GOOS:            goos,
		GOARCH:          goarch,
		PublicKeyBase64: pubB642,
		HealthURL:       badHealth.URL + "/api/health",
		HealthTimeout:   80 * time.Millisecond,
		HealthInterval:  15 * time.Millisecond,
		HTTPClient:      srv2.Client(),
		Restorecon:      func(_ string) error { return nil },
		RestartService:  func(_ context.Context, _ string) error { return nil },
	}, target)
	if !errors.Is(err, pkgupdater.ErrHealthCheckFailed) || res2 == nil || !res2.RolledBack {
		t.Fatalf("expected rollback on failed health check, got res=%+v err=%v", res2, err)
	}
	restored, _ := os.ReadFile(target)
	if string(restored) != "new-panel-v1.3.0" {
		t.Fatalf("expected rollback to new-panel-v1.3.0, got %q", string(restored))
	}
}

func TestPanelCLIAndHealthURLDefaults(t *testing.T) {
	origEnvFile := defaultPanelEnvFile
	defaultPanelEnvFile = filepath.Join(t.TempDir(), "missing-panel.env")
	t.Cleanup(func() { defaultPanelEnvFile = origEnvFile })

	t.Setenv("AELION_HEALTH_URL", "")
	t.Setenv("PORT", "")
	t.Setenv("TLS_CERT", "")
	t.Setenv("HTTPS_CERT", "")
	t.Setenv("HTTPS_PORT", "")
	if got := defaultPanelHealthURL(); got != "http://127.0.0.1/api/health" {
		t.Fatalf("default health URL = %q", got)
	}
	t.Setenv("PORT", "8080")
	if got := defaultPanelHealthURL(); got != "http://127.0.0.1:8080/api/health" {
		t.Fatalf("PORT health URL = %q", got)
	}
	t.Setenv("AELION_HEALTH_URL", "http://127.0.0.1:9000/live")
	if got := defaultPanelHealthURL(); got != "http://127.0.0.1:9000/live" {
		t.Fatalf("env health URL = %q", got)
	}

	// Parse /etc/aelion/panel.env fallback for PORT, HTTPS_PORT/TLS_CERT, and AELION_HEALTH_URL.
	t.Setenv("AELION_HEALTH_URL", "")
	t.Setenv("PORT", "")
	envFile := filepath.Join(t.TempDir(), "panel.env")
	if err := os.WriteFile(envFile, []byte("# comment\nexport PORT=\"8088\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := defaultPanelHealthURLFrom(envFile); got != "http://127.0.0.1:8088/api/health" {
		t.Fatalf("panel.env PORT health URL = %q", got)
	}
	if err := os.WriteFile(envFile, []byte("TLS_CERT=/etc/aelion/cert.pem\nHTTPS_PORT=8443\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := defaultPanelHealthURLFrom(envFile); got != "https://127.0.0.1:8443/api/health" {
		t.Fatalf("panel.env TLS health URL = %q", got)
	}
	if err := os.WriteFile(envFile, []byte("TLS_CERT=/etc/aelion/cert.pem\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := defaultPanelHealthURLFrom(envFile); got != "https://127.0.0.1/api/health" {
		t.Fatalf("panel.env TLS default 443 health URL = %q", got)
	}
	if err := os.WriteFile(envFile, []byte("AELION_HEALTH_URL='http://127.0.0.1:7777/ready'\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := defaultPanelHealthURLFrom(envFile); got != "http://127.0.0.1:7777/ready" {
		t.Fatalf("panel.env explicit health URL = %q", got)
	}

	srv, _ := newMockPanelServer(t, "v1.5.0", runtime.GOOS, runtime.GOARCH, []byte("panel"))
	t.Setenv("AELION_UPDATE_API_BASE", srv.URL)

	var stdout, stderr bytes.Buffer
	if err := RunCLI("aelion-panel", []string{"--check"}, "1.0.0", &stdout, &stderr); err != nil {
		t.Fatalf("RunCLI --check failed: %v", err)
	}
	if !strings.Contains(stdout.String(), "Update available") {
		t.Fatalf("unexpected stdout: %q", stdout.String())
	}

	if err := RunCLI("aelion-panel", []string{"--channel", "bogus"}, "1.0.0", &stdout, &stderr); err == nil {
		t.Fatal("expected error for invalid channel")
	}
}

func TestStatusCheckerCachingAndDegradation(t *testing.T) {
	origLoopback := pkgupdater.AllowInsecureLoopbackForTests
	pkgupdater.AllowInsecureLoopbackForTests = true
	t.Cleanup(func() { pkgupdater.AllowInsecureLoopbackForTests = origLoopback })

	var failUpstream atomic.Bool
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hits.Add(1)
		if failUpstream.Load() {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		_ = json.NewEncoder(w).Encode([]Release{
			{TagName: "v1.2.0", HTMLURL: "https://example.com/v1.2.0"},
		})
	}))
	defer srv.Close()

	now := time.Date(2026, 6, 1, 10, 0, 0, 0, time.UTC)
	checker := NewStatusChecker(StatusCheckerConfig{
		CurrentVersion: "1.0.0",
		APIBaseURL:     srv.URL,
		CacheTTL:       time.Hour,
		HTTPClient:     srv.Client(),
		Now:            func() time.Time { return now },
	})
	if checker.DefaultChannel() != ChannelStable {
		t.Fatalf("DefaultChannel = %q, want stable", checker.DefaultChannel())
	}

	st := checker.Check(context.Background(), "")
	if !st.UpdateAvailable || st.LatestVersion != "v1.2.0" {
		t.Fatalf("unexpected status: %+v", st)
	}
	// Cached hit.
	_ = checker.Check(context.Background(), ChannelStable)
	if hits.Load() != 1 {
		t.Fatalf("expected 1 upstream hit, got %d", hits.Load())
	}

	// Expire cache and simulate upstream outage -> returns previous cached status.
	now = now.Add(2 * time.Hour)
	failUpstream.Store(true)
	stDegraded := checker.Check(context.Background(), ChannelStable)
	if stDegraded.LatestVersion != "v1.2.0" {
		t.Fatalf("expected cached fallback v1.2.0, got %+v", stDegraded)
	}

	// Uncached channel with upstream outage -> empty graceful status.
	stEmpty := checker.Check(context.Background(), ChannelRC)
	if stEmpty.UpdateAvailable || stEmpty.LatestVersion != "" {
		t.Fatalf("expected empty degraded status, got %+v", stEmpty)
	}

	// Upstream returns releases without matching RC -> empty graceful status.
	failUpstream.Store(false)
	stNoMatch := checker.Check(context.Background(), ChannelRC)
	if stNoMatch.UpdateAvailable || stNoMatch.LatestVersion != "" {
		t.Fatalf("expected empty status when no release matches channel, got %+v", stNoMatch)
	}
}
