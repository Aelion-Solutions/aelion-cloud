package provision

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	cloudv2 "github.com/Aelion-Solutions/aelion-cloud/daemon/gen/go/aelion/cloud/v2/types"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/fsperm"
)

type stubHostResolver struct {
	ips []net.IP
	err error
}

func (r stubHostResolver) LookupIPAddr(_ context.Context, _ string) ([]net.IPAddr, error) {
	if r.err != nil {
		return nil, r.err
	}
	out := make([]net.IPAddr, 0, len(r.ips))
	for _, ip := range r.ips {
		out = append(out, net.IPAddr{IP: ip})
	}
	return out, nil
}

func TestW2CacheConcurrentSaveAndRestoreNoCorruption(t *testing.T) {
	setupTestConfig(t)
	srcDir := t.TempDir()
	if err := fsperm.WriteFile(filepath.Join(srcDir, "server.jar"), []byte("golden-jar-payload")); err != nil {
		t.Fatal(err)
	}
	if err := fsperm.MkdirAll(filepath.Join(srcDir, "plugins")); err != nil {
		t.Fatal(err)
	}
	if err := fsperm.WriteFile(filepath.Join(srcDir, "plugins", "core.jar"), []byte("plugin-payload")); err != nil {
		t.Fatal(err)
	}

	req := SetupRequest{
		ServerID: "srv-concurrent",
		Software: cloudv2.ServerSoftware_SERVER_SOFTWARE_PAPER,
		Version:  "1.21.4",
	}
	key := "concurrent-key-1"
	if err := saveToCache(key, req, srcDir); err != nil {
		t.Fatalf("seed saveToCache: %v", err)
	}

	var wg sync.WaitGroup
	errCh := make(chan error, 16)
	for i := 0; i < 6; i++ {
		wg.Add(2)
		go func() {
			defer wg.Done()
			if err := saveToCache(key, req, srcDir); err != nil {
				errCh <- fmt.Errorf("saveToCache: %w", err)
			}
		}()
		go func(idx int) {
			defer wg.Done()
			dst := filepath.Join(t.TempDir(), fmt.Sprintf("restore-%d", idx))
			if err := restoreFromCache(key, dst); err != nil {
				errCh <- fmt.Errorf("restoreFromCache: %w", err)
				return
			}
			got, err := os.ReadFile(filepath.Join(dst, "server.jar"))
			if err != nil || string(got) != "golden-jar-payload" {
				errCh <- fmt.Errorf("corrupted restore %d: err=%v got=%q", idx, err, string(got))
			}
		}(i)
	}
	wg.Wait()
	close(errCh)
	for err := range errCh {
		t.Fatal(err)
	}
}

func TestW2DownloadFileAtomicPreservesExistingAndRejectsOverflow(t *testing.T) {
	origMax := maxDownloadBytes
	maxDownloadBytes = 16
	t.Cleanup(func() { maxDownloadBytes = origMax })

	dir := t.TempDir()
	dest := filepath.Join(dir, "server.jar")
	if err := os.WriteFile(dest, []byte("working-jar"), 0o640); err != nil {
		t.Fatal(err)
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/oversize":
			_, _ = w.Write([]byte("0123456789abcdef-overflow"))
		case "/fail":
			w.WriteHeader(http.StatusInternalServerError)
		case "/ok":
			_, _ = w.Write([]byte("new-valid-jar"))
		}
	}))
	defer srv.Close()

	// Oversized download rejected and existing server.jar remains intact.
	if err := downloadFile(srv.URL+"/oversize", dest); err == nil || !strings.Contains(err.Error(), "exceeds maximum") {
		t.Fatalf("expected oversize error, got %v", err)
	}
	got, _ := os.ReadFile(dest)
	if string(got) != "working-jar" {
		t.Fatalf("existing server.jar clobbered on oversize download: %q", string(got))
	}

	// HTTP 500 preserves existing server.jar.
	if err := downloadFile(srv.URL+"/fail", dest); err == nil {
		t.Fatal("expected HTTP 500 error")
	}
	got, _ = os.ReadFile(dest)
	if string(got) != "working-jar" {
		t.Fatalf("existing server.jar clobbered on 500: %q", string(got))
	}

	// Successful download atomically replaces server.jar and leaves no temp files.
	if err := downloadFile(srv.URL+"/ok", dest); err != nil {
		t.Fatalf("downloadFile ok: %v", err)
	}
	got, _ = os.ReadFile(dest)
	if string(got) != "new-valid-jar" {
		t.Fatalf("got %q, want new-valid-jar", string(got))
	}
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".dl-") {
			t.Fatalf("leaked temp download file: %s", e.Name())
		}
	}
}

func TestW2ForgeInstallerTimeout(t *testing.T) {
	origTimeout := forgeInstallTimeout
	origJava := javaExecutable
	origMaven := forgeMavenBase
	forgeInstallTimeout = 150 * time.Millisecond
	t.Cleanup(func() {
		forgeInstallTimeout = origTimeout
		javaExecutable = origJava
		forgeMavenBase = origMaven
	})

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("installer-bytes"))
	}))
	defer srv.Close()
	forgeMavenBase = srv.URL

	fakeDir := t.TempDir()
	var slowJava string
	if runtime.GOOS == "windows" {
		slowJava = filepath.Join(fakeDir, "java.cmd")
		if err := os.WriteFile(slowJava, []byte("@echo off\r\nping -n 6 127.0.0.1 >nul\r\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	} else {
		slowJava = filepath.Join(fakeDir, "java")
		if err := os.WriteFile(slowJava, []byte("#!/bin/sh\nsleep 5\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	javaExecutable = slowJava

	mgr := &Manager{inProgress: make(map[string]struct{})}
	_, err := mgr.downloadForge("1.21.1-52.0.16", t.TempDir())
	if err == nil || !strings.Contains(err.Error(), "timed out") {
		t.Fatalf("expected forge timeout error, got %v", err)
	}
}

func TestW2VersionValidationAndSSRFRebindingProtection(t *testing.T) {
	for _, good := range []string{"1.21.4", "1.21.1-52.0.16", "3.3.0-SNAPSHOT", "1.21.4+build.1", "latest"} {
		if _, err := validateDownloadVersion(good); err != nil {
			t.Errorf("expected valid version %q, got %v", good, err)
		}
	}
	for _, bad := range []string{"", "   ", "../evil", "1.21/../../x", "1.21?foo=bar", ".hidden", "1.21#frag"} {
		if _, err := validateDownloadVersion(bad); err == nil {
			t.Errorf("expected invalid version %q rejected", bad)
		}
	}

	// Extended SSRF IP range rejections (0.0.0.0/8, 198.18.0.0/15, 240.0.0.0/4, cloud metadata, IPv6 NAT64/discard).
	blockedIPs := []string{
		"0.1.2.3",
		"100.100.100.200",
		"192.0.0.192",
		"198.18.0.1",
		"198.19.255.1",
		"240.0.0.1",
		"255.255.255.255",
		"fd00:ec2::254",
		"100::1",
		"64:ff9b::1.2.3.4",
		"64:ff9b:1::1",
	}
	for _, raw := range blockedIPs {
		ip := net.ParseIP(raw)
		if isPublicDownloadIP(ip) {
			t.Errorf("expected non-public IP %s blocked", raw)
		}
	}

	// DNS-rebinding-safe dialer blocks hostname resolving to private or metadata IP.
	if _, err := dialValidatedPublicHost(context.Background(), "tcp", "rebind.example", "443", stubHostResolver{
		ips: []net.IP{net.IPv4(169, 254, 169, 254)},
	}); err == nil {
		t.Fatal("expected dialValidatedPublicHost to block metadata IP resolution")
	}
	if _, err := dialValidatedPublicHost(context.Background(), "tcp", "rebind.example", "443", stubHostResolver{
		ips: []net.IP{net.IPv4(203, 0, 113, 10), net.IPv4(127, 0, 0, 1)},
	}); err == nil {
		t.Fatal("expected dialValidatedPublicHost to block mixed public+loopback resolution")
	}

	// HTTPS -> HTTP redirect downgrade is blocked by CheckRedirect.
	client := newDownloadHTTPClient()
	prevReq, _ := http.NewRequest(http.MethodGet, "https://fill.papermc.io/v3/file.jar", nil)
	nextReq, _ := http.NewRequest(http.MethodGet, "http://fill.papermc.io/v3/file.jar", nil)
	if err := client.CheckRedirect(nextReq, []*http.Request{prevReq}); err == nil || !strings.Contains(err.Error(), "scheme downgrade") {
		t.Fatalf("expected scheme downgrade error, got %v", err)
	}
}

func TestW2SetupServerFailsOnMissingTemplate(t *testing.T) {
	setupTestConfig(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("jar"))
	}))
	defer srv.Close()

	mgr := &Manager{inProgress: make(map[string]struct{})}
	res := mgr.SetupServer(SetupRequest{
		ServerID:     "srv-missing-tpl",
		Name:         "MissingTpl",
		Software:     cloudv2.ServerSoftware_SERVER_SOFTWARE_CUSTOM,
		Version:      "1.0",
		CustomJarURL: srv.URL + "/server.jar",
		TemplateID:   "does-not-exist-tpl",
	})
	if res.Success {
		t.Fatal("expected SetupServer to fail when requested template is missing")
	}
}
