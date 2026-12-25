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
	"testing"
	"time"

	pkgupdater "github.com/Aelion-Solutions/aelion-cloud/pkg/updater"
)

func buildDaemonArchive(t *testing.T, goos string, daemonBody, ctlBody []byte) []byte {
	t.Helper()
	dName := DaemonBinaryName(goos)
	cName := CtlBinaryName(goos)
	var buf bytes.Buffer
	if goos == "windows" {
		zw := zip.NewWriter(&buf)
		for name, body := range map[string][]byte{dName: daemonBody, cName: ctlBody} {
			hdr := &zip.FileHeader{Name: name, Method: zip.Deflate}
			hdr.SetMode(0o755)
			w, err := zw.CreateHeader(hdr)
			if err != nil {
				t.Fatal(err)
			}
			_, _ = w.Write(body)
		}
		_ = zw.Close()
		return buf.Bytes()
	}
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	for name, body := range map[string][]byte{dName: daemonBody, cName: ctlBody} {
		_ = tw.WriteHeader(&tar.Header{Name: name, Mode: 0o755, Size: int64(len(body)), Typeflag: tar.TypeReg})
		_, _ = tw.Write(body)
	}
	_ = tw.Close()
	_ = gz.Close()
	return buf.Bytes()
}

func newMockDaemonServer(t *testing.T, tag, goos, goarch string, newDaemon, newCtl []byte) (*httptest.Server, string) {
	t.Helper()
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	pubB64 := base64.StdEncoding.EncodeToString(pub)
	archiveName := DaemonArchiveName(tag, goos, goarch)
	archiveBytes := buildDaemonArchive(t, goos, newDaemon, newCtl)
	sum := sha256.Sum256(archiveBytes)
	sums := []byte(fmt.Sprintf("%s  %s\n", hex.EncodeToString(sum[:]), archiveName))
	sig := []byte(base64.StdEncoding.EncodeToString(ed25519.Sign(priv, sums)) + "\n")

	var srv *httptest.Server
	mux := http.NewServeMux()
	relFn := func() pkgupdater.Release {
		return pkgupdater.Release{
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
		_ = json.NewEncoder(w).Encode([]pkgupdater.Release{relFn()})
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

func TestDaemonWrapperUpgradeAndRollback(t *testing.T) {
	ctx := context.Background()
	goos, goarch := "linux", "amd64"
	if runtime.GOOS == "windows" {
		goos = "windows"
	}
	if !IsValidServiceName("aelion-daemon") || IsValidServiceName("bad service") {
		t.Fatal("IsValidServiceName mismatch")
	}

	dir := t.TempDir()
	daemonPath := filepath.Join(dir, DaemonBinaryName(goos))
	ctlPath := filepath.Join(dir, CtlBinaryName(goos))
	_ = os.WriteFile(daemonPath, []byte("old-daemon"), 0o755)
	_ = os.WriteFile(ctlPath, []byte("old-ctl"), 0o755)

	srv, pubB64 := newMockDaemonServer(t, "v0.9.0", goos, goarch, []byte("new-daemon"), []byte("new-ctl"))
	res, err := Run(ctx, Options{
		APIBaseURL:      srv.URL,
		CurrentVersion:  "0.5.0",
		Channel:         pkgupdater.ChannelStable,
		GOOS:            goos,
		GOARCH:          goarch,
		PublicKeyBase64: pubB64,
		HealthTimeout:   time.Second,
		HealthInterval:  15 * time.Millisecond,
		HTTPClient:      srv.Client(),
		Restorecon:      func(_ string) error { return nil },
		RestartService:  func(_ context.Context, _ string) error { return nil },
		CheckHealth:     func(_ context.Context, _ string) error { return nil },
	}, daemonPath, ctlPath)
	if err != nil || !res.Applied || res.RolledBack {
		t.Fatalf("Run failed: res=%+v err=%v", res, err)
	}
	gotD, _ := os.ReadFile(daemonPath)
	gotC, _ := os.ReadFile(ctlPath)
	if string(gotD) != "new-daemon" || string(gotC) != "new-ctl" {
		t.Fatalf("upgraded contents = (%q, %q)", string(gotD), string(gotC))
	}

	// Health check failure rolls back both binaries.
	srv2, pubB642 := newMockDaemonServer(t, "v0.9.1", goos, goarch, []byte("bad-daemon"), []byte("bad-ctl"))
	res2, err := Run(ctx, Options{
		APIBaseURL:      srv2.URL,
		CurrentVersion:  "0.9.0",
		Channel:         pkgupdater.ChannelStable,
		GOOS:            goos,
		GOARCH:          goarch,
		PublicKeyBase64: pubB642,
		HealthTimeout:   60 * time.Millisecond,
		HealthInterval:  15 * time.Millisecond,
		HTTPClient:      srv2.Client(),
		Restorecon:      func(_ string) error { return nil },
		RestartService:  func(_ context.Context, _ string) error { return nil },
		CheckHealth:     func(_ context.Context, _ string) error { return errors.New("unhealthy") },
	}, daemonPath, ctlPath)
	if !errors.Is(err, pkgupdater.ErrHealthCheckFailed) || res2 == nil || !res2.RolledBack {
		t.Fatalf("expected rollback on failed health check, got res=%+v err=%v", res2, err)
	}
	gotD, _ = os.ReadFile(daemonPath)
	gotC, _ = os.ReadFile(ctlPath)
	if string(gotD) != "new-daemon" || string(gotC) != "new-ctl" {
		t.Fatalf("expected BOTH binaries rolled back, got (%q, %q)", string(gotD), string(gotC))
	}
}

func TestDaemonCLI(t *testing.T) {
	srv, pubB64 := newMockDaemonServer(t, "v0.9.5", runtime.GOOS, runtime.GOARCH, []byte("d"), []byte("c"))
	t.Setenv("AELION_UPDATE_API_BASE", srv.URL)

	dir := t.TempDir()
	daemonPath := filepath.Join(dir, DaemonBinaryName(runtime.GOOS))
	ctlPath := filepath.Join(dir, CtlBinaryName(runtime.GOOS))
	_ = os.WriteFile(daemonPath, []byte("d0"), 0o755)
	_ = os.WriteFile(ctlPath, []byte("c0"), 0o755)

	var stdout, stderr bytes.Buffer
	if err := RunCLI([]string{"--help"}, CLIConfig{CurrentVersion: "0.5.0", Stdout: &stdout, Stderr: &stderr}); err != nil {
		t.Fatalf("--help failed: %v", err)
	}
	if err := RunCLI([]string{"--check"}, CLIConfig{CurrentVersion: "0.5.0", Stdout: &stdout, Stderr: &stderr}); err != nil {
		t.Fatalf("--check failed: %v", err)
	}
	if !strings.Contains(stdout.String(), "Update available") {
		t.Fatalf("expected Update available, got %q", stdout.String())
	}

	stdout.Reset()
	err := RunCLI([]string{"--public-key", pubB64}, CLIConfig{
		CurrentVersion:   "0.5.0",
		DaemonBinaryPath: daemonPath,
		CtlBinaryPath:    ctlPath,
		RestartService:   func(_ context.Context, _ string) error { return nil },
		CheckHealth:      func(_ context.Context, _ string) error { return nil },
		Stdout:           &stdout,
		Stderr:           &stderr,
	})
	if err != nil || !strings.Contains(stdout.String(), "Successfully upgraded") {
		t.Fatalf("RunCLI upgrade failed: stdout=%q err=%v", stdout.String(), err)
	}

	stdout.Reset()
	if err := RunCLI([]string{"--dry-run", "--public-key", pubB64}, CLIConfig{
		CurrentVersion: "0.5.0",
		Stdout:         &stdout,
		Stderr:         &stderr,
	}); err != nil || !strings.Contains(stdout.String(), "Dry run succeeded") {
		t.Fatalf("RunCLI --dry-run failed: stdout=%q err=%v", stdout.String(), err)
	}

	if err := RunCLI([]string{"--channel", "invalid"}, CLIConfig{
		CurrentVersion: "0.5.0",
		Stdout:         &stdout,
		Stderr:         &stderr,
	}); err == nil {
		t.Fatal("expected invalid channel error")
	}
}
