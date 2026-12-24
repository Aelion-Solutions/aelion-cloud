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
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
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
)

func generateTestKeypair(t *testing.T) (pub ed25519.PublicKey, priv ed25519.PrivateKey, pubB64, pubPEM string) {
	t.Helper()
	var err error
	pub, priv, err = ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("generate ed25519 key: %v", err)
	}
	pubB64 = base64.StdEncoding.EncodeToString(pub)
	spki, err := x509.MarshalPKIXPublicKey(pub)
	if err != nil {
		t.Fatalf("marshal spki: %v", err)
	}
	pubPEM = string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: spki}))
	return pub, priv, pubB64, pubPEM
}

func buildTarGz(t *testing.T, entries []tarEntry) []byte {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	for _, e := range entries {
		hdr := &tar.Header{
			Name:     e.name,
			Mode:     e.mode,
			Size:     int64(len(e.body)),
			Typeflag: e.typeflag,
			Linkname: e.linkname,
		}
		if hdr.Mode == 0 {
			hdr.Mode = 0o755
		}
		if hdr.Typeflag == 0 {
			hdr.Typeflag = tar.TypeReg
		}
		if err := tw.WriteHeader(hdr); err != nil {
			t.Fatalf("write tar header %s: %v", e.name, err)
		}
		if hdr.Typeflag == tar.TypeReg {
			if _, err := tw.Write(e.body); err != nil {
				t.Fatalf("write tar body %s: %v", e.name, err)
			}
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatalf("close tar: %v", err)
	}
	if err := gz.Close(); err != nil {
		t.Fatalf("close gzip: %v", err)
	}
	return buf.Bytes()
}

type tarEntry struct {
	name     string
	body     []byte
	mode     int64
	typeflag byte
	linkname string
}

func buildZip(t *testing.T, entries []zipEntry) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, e := range entries {
		hdr := &zip.FileHeader{
			Name:   e.name,
			Method: zip.Deflate,
		}
		mode := e.mode
		if mode == 0 {
			mode = 0o755
		}
		hdr.SetMode(mode)
		w, err := zw.CreateHeader(hdr)
		if err != nil {
			t.Fatalf("create zip entry %s: %v", e.name, err)
		}
		if _, err := w.Write(e.body); err != nil {
			t.Fatalf("write zip body %s: %v", e.name, err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatalf("close zip: %v", err)
	}
	return buf.Bytes()
}

type zipEntry struct {
	name string
	body []byte
	mode os.FileMode
}

func sha256Hex(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

type mockReleaseFixture struct {
	server      *httptest.Server
	archiveName string
	archiveBody []byte
	sumsBody    []byte
	sigBody     []byte
	omitSig     bool
	pubB64      string
	pubPEM      string
	priv        ed25519.PrivateKey
}

func newMockReleaseServer(t *testing.T, tag, goos, goarch string, newBinary []byte) *mockReleaseFixture {
	t.Helper()
	_, priv, pubB64, pubPEM := generateTestKeypair(t)

	archiveName := PanelArchiveName(tag, goos, goarch)
	binName := PanelBinaryName(goos)
	var archiveBytes []byte
	if goos == "windows" {
		archiveBytes = buildZip(t, []zipEntry{{name: binName, body: newBinary, mode: 0o755}})
	} else {
		archiveBytes = buildTarGz(t, []tarEntry{{name: binName, body: newBinary, mode: 0o755}})
	}
	sums := []byte(fmt.Sprintf("%s  %s\n", sha256Hex(archiveBytes), archiveName))
	sig := []byte(base64.StdEncoding.EncodeToString(ed25519.Sign(priv, sums)) + "\n")

	fix := &mockReleaseFixture{
		archiveName: archiveName,
		archiveBody: archiveBytes,
		sumsBody:    sums,
		sigBody:     sig,
		pubB64:      pubB64,
		pubPEM:      pubPEM,
		priv:        priv,
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/repos/Aelion-Solutions/aelion-cloud/releases", func(w http.ResponseWriter, r *http.Request) {
		rel := fix.buildRelease(tag)
		_ = json.NewEncoder(w).Encode([]Release{rel})
	})
	mux.HandleFunc("/repos/Aelion-Solutions/aelion-cloud/releases/tags/"+tag, func(w http.ResponseWriter, r *http.Request) {
		rel := fix.buildRelease(tag)
		_ = json.NewEncoder(w).Encode(rel)
	})
	mux.HandleFunc("/download/"+archiveName, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(fix.archiveBody)
	})
	mux.HandleFunc("/download/SHA256SUMS", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(fix.sumsBody)
	})
	mux.HandleFunc("/download/SHA256SUMS.sig", func(w http.ResponseWriter, r *http.Request) {
		if fix.omitSig {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write(fix.sigBody)
	})

	fix.server = httptest.NewServer(mux)
	t.Cleanup(fix.server.Close)
	return fix
}

func (f *mockReleaseFixture) buildRelease(tag string) Release {
	assets := []Asset{
		{Name: f.archiveName, BrowserDownloadURL: f.server.URL + "/download/" + f.archiveName},
		{Name: "SHA256SUMS", BrowserDownloadURL: f.server.URL + "/download/SHA256SUMS"},
	}
	if !f.omitSig {
		assets = append(assets, Asset{
			Name:               "SHA256SUMS.sig",
			BrowserDownloadURL: f.server.URL + "/download/SHA256SUMS.sig",
		})
	}
	return Release{
		TagName:    tag,
		HTMLURL:    "https://github.com/Aelion-Solutions/aelion-cloud/releases/tag/" + tag,
		Prerelease: strings.Contains(tag, "-"),
		Assets:     assets,
	}
}

func TestVerifyChecksumsSignatureFormats(t *testing.T) {
	_, priv, pubB64, pubPEM := generateTestKeypair(t)
	_, otherPriv, _, _ := generateTestKeypair(t)

	payload := []byte("0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef  aelion-panel-v1.0.0-linux-amd64.tar.gz\n")
	rawSig := ed25519.Sign(priv, payload)
	b64Sig := []byte(base64.StdEncoding.EncodeToString(rawSig) + "\n")

	if err := VerifyChecksumsSignature(payload, b64Sig, pubB64); err != nil {
		t.Fatalf("expected valid b64 sig with raw b64 pubkey: %v", err)
	}
	if err := VerifyChecksumsSignature(payload, rawSig, pubPEM); err != nil {
		t.Fatalf("expected valid raw sig with PEM pubkey: %v", err)
	}

	// Tampered payload
	tampered := append([]byte{}, payload...)
	tampered[0] = 'f'
	if err := VerifyChecksumsSignature(tampered, b64Sig, pubB64); !errors.Is(err, ErrInvalidSignature) {
		t.Fatalf("expected ErrInvalidSignature for tampered payload, got %v", err)
	}

	// Tampered signature
	badSig := append([]byte{}, rawSig...)
	badSig[10] ^= 0xff
	if err := VerifyChecksumsSignature(payload, badSig, pubB64); !errors.Is(err, ErrInvalidSignature) {
		t.Fatalf("expected ErrInvalidSignature for tampered sig, got %v", err)
	}

	// Wrong signing key
	wrongSig := ed25519.Sign(otherPriv, payload)
	if err := VerifyChecksumsSignature(payload, wrongSig, pubB64); !errors.Is(err, ErrInvalidSignature) {
		t.Fatalf("expected ErrInvalidSignature for wrong key, got %v", err)
	}
}

func TestSelectReleaseForChannel(t *testing.T) {
	releases := []Release{
		{TagName: "v0.7.0", Prerelease: false},
		{TagName: "v0.8.0", Prerelease: false},
		{TagName: "v0.9.0", Draft: true},
		{TagName: "v0.8.1-rc.1", Prerelease: true},
		{TagName: "v0.8.1-rc.2", Prerelease: true},
		{TagName: "v0.9.0-nightly.2", Prerelease: true},
		{TagName: "v0.9.0-nightly.10", Prerelease: true},
	}

	gotStable, err := SelectReleaseForChannel(releases, ChannelStable)
	if err != nil || gotStable.TagName != "v0.8.0" {
		t.Fatalf("stable = (%v, %v), want v0.8.0", gotStable, err)
	}

	gotRC, err := SelectReleaseForChannel(releases, ChannelRC)
	if err != nil || gotRC.TagName != "v0.8.1-rc.2" {
		t.Fatalf("rc = (%v, %v), want v0.8.1-rc.2", gotRC, err)
	}

	gotNightly, err := SelectReleaseForChannel(releases, ChannelNightly)
	if err != nil || gotNightly.TagName != "v0.9.0-nightly.10" {
		t.Fatalf("nightly = (%v, %v), want v0.9.0-nightly.10", gotNightly, err)
	}
}

func TestExtractArchiveRejectsPathTraversalAndSymlinks(t *testing.T) {
	tmp := t.TempDir()

	t.Run("tar traversal dotdot", func(t *testing.T) {
		p := filepath.Join(tmp, "evil-dotdot.tar.gz")
		data := buildTarGz(t, []tarEntry{{name: "../../etc/evil", body: []byte("nope")}})
		if err := os.WriteFile(p, data, 0o600); err != nil {
			t.Fatal(err)
		}
		_, err := ExtractArchive(p, filepath.Join(tmp, "out1"))
		if !errors.Is(err, ErrUnsafeArchivePath) {
			t.Fatalf("expected ErrUnsafeArchivePath, got %v", err)
		}
	})

	t.Run("tar absolute path", func(t *testing.T) {
		p := filepath.Join(tmp, "evil-abs.tar.gz")
		data := buildTarGz(t, []tarEntry{{name: "/usr/bin/evil", body: []byte("nope")}})
		if err := os.WriteFile(p, data, 0o600); err != nil {
			t.Fatal(err)
		}
		_, err := ExtractArchive(p, filepath.Join(tmp, "out2"))
		if !errors.Is(err, ErrUnsafeArchivePath) {
			t.Fatalf("expected ErrUnsafeArchivePath, got %v", err)
		}
	})

	t.Run("tar symlink rejected", func(t *testing.T) {
		p := filepath.Join(tmp, "evil-sym.tar.gz")
		data := buildTarGz(t, []tarEntry{{
			name:     "aelion-panel",
			typeflag: tar.TypeSymlink,
			linkname: "/etc/passwd",
		}})
		if err := os.WriteFile(p, data, 0o600); err != nil {
			t.Fatal(err)
		}
		_, err := ExtractArchive(p, filepath.Join(tmp, "out3"))
		if !errors.Is(err, ErrUnsafeArchivePath) {
			t.Fatalf("expected ErrUnsafeArchivePath, got %v", err)
		}
	})

	t.Run("tar hardlink rejected", func(t *testing.T) {
		p := filepath.Join(tmp, "evil-hardlink.tar.gz")
		data := buildTarGz(t, []tarEntry{{
			name:     "aelion-panel",
			typeflag: tar.TypeLink,
			linkname: "/etc/shadow",
		}})
		if err := os.WriteFile(p, data, 0o600); err != nil {
			t.Fatal(err)
		}
		_, err := ExtractArchive(p, filepath.Join(tmp, "out4"))
		if !errors.Is(err, ErrUnsafeArchivePath) {
			t.Fatalf("expected ErrUnsafeArchivePath, got %v", err)
		}
	})

	t.Run("zip traversal rejected", func(t *testing.T) {
		p := filepath.Join(tmp, "evil-zip.zip")
		data := buildZip(t, []zipEntry{{name: "../escape.exe", body: []byte("nope")}})
		if err := os.WriteFile(p, data, 0o600); err != nil {
			t.Fatal(err)
		}
		_, err := ExtractArchive(p, filepath.Join(tmp, "out5"))
		if !errors.Is(err, ErrUnsafeArchivePath) {
			t.Fatalf("expected ErrUnsafeArchivePath, got %v", err)
		}
	})

	t.Run("zip symlink rejected", func(t *testing.T) {
		p := filepath.Join(tmp, "evil-zipsym.zip")
		data := buildZip(t, []zipEntry{{name: "aelion-panel.exe", body: []byte("/etc/passwd"), mode: os.ModeSymlink | 0o777}})
		if err := os.WriteFile(p, data, 0o600); err != nil {
			t.Fatal(err)
		}
		_, err := ExtractArchive(p, filepath.Join(tmp, "out6"))
		if !errors.Is(err, ErrUnsafeArchivePath) {
			t.Fatalf("expected ErrUnsafeArchivePath, got %v", err)
		}
	})
}

func TestRunSecurityFailClosedAndSHA256Enforcement(t *testing.T) {
	ctx := context.Background()
	goos, goarch := "linux", "amd64"
	target := filepath.Join(t.TempDir(), "aelion-panel")
	if err := os.WriteFile(target, []byte("old-panel"), 0o755); err != nil {
		t.Fatal(err)
	}

	t.Run("missing public key fails closed", func(t *testing.T) {
		origKey := ReleasePublicKeyBase64
		ReleasePublicKeyBase64 = ""
		t.Cleanup(func() { ReleasePublicKeyBase64 = origKey })
		t.Setenv("AELION_RELEASE_PUBLIC_KEY", "")

		fix := newMockReleaseServer(t, "v1.2.0", goos, goarch, []byte("new-panel"))
		_, err := Run(ctx, Options{
			APIBaseURL:       fix.server.URL,
			CurrentVersion:   "1.0.0",
			Channel:          ChannelStable,
			GOOS:             goos,
			GOARCH:           goarch,
			TargetBinaryPath: target,
			NoRestart:        true,
			PublicKeyBase64:  "",
			HTTPClient:       fix.server.Client(),
		})
		if !errors.Is(err, ErrMissingPublicKey) {
			t.Fatalf("expected ErrMissingPublicKey, got %v", err)
		}
	})

	t.Run("embedded default release public key is valid Ed25519", func(t *testing.T) {
		pub, err := ParsePublicKey(ReleasePublicKeyBase64)
		if err != nil {
			t.Fatalf("embedded ReleasePublicKeyBase64 invalid: %v", err)
		}
		if len(pub) != ed25519.PublicKeySize {
			t.Fatalf("embedded public key length = %d, want %d", len(pub), ed25519.PublicKeySize)
		}
	})

	t.Run("missing signature fails closed", func(t *testing.T) {
		fix := newMockReleaseServer(t, "v1.2.0", goos, goarch, []byte("new-panel"))
		fix.omitSig = true
		_, err := Run(ctx, Options{
			APIBaseURL:       fix.server.URL,
			CurrentVersion:   "1.0.0",
			Channel:          ChannelStable,
			GOOS:             goos,
			GOARCH:           goarch,
			TargetBinaryPath: target,
			NoRestart:        true,
			PublicKeyBase64:  fix.pubB64,
			HTTPClient:       fix.server.Client(),
		})
		if !errors.Is(err, ErrMissingSignature) {
			t.Fatalf("expected ErrMissingSignature, got %v", err)
		}
	})

	t.Run("tampered signature fails closed", func(t *testing.T) {
		fix := newMockReleaseServer(t, "v1.2.0", goos, goarch, []byte("new-panel"))
		fix.sigBody = []byte(base64.StdEncoding.EncodeToString(make([]byte, ed25519.SignatureSize)) + "\n")
		_, err := Run(ctx, Options{
			APIBaseURL:       fix.server.URL,
			CurrentVersion:   "1.0.0",
			Channel:          ChannelStable,
			GOOS:             goos,
			GOARCH:           goarch,
			TargetBinaryPath: target,
			NoRestart:        true,
			PublicKeyBase64:  fix.pubB64,
			HTTPClient:       fix.server.Client(),
		})
		if !errors.Is(err, ErrInvalidSignature) {
			t.Fatalf("expected ErrInvalidSignature, got %v", err)
		}
	})

	t.Run("sha256 mismatch rejected even with allow-unsigned", func(t *testing.T) {
		fix := newMockReleaseServer(t, "v1.2.0", goos, goarch, []byte("new-panel"))
		fix.archiveBody = append(fix.archiveBody, 'X')
		var stderr bytes.Buffer
		_, err := Run(ctx, Options{
			APIBaseURL:       fix.server.URL,
			CurrentVersion:   "1.0.0",
			Channel:          ChannelStable,
			GOOS:             goos,
			GOARCH:           goarch,
			TargetBinaryPath: target,
			AllowUnsigned:    true,
			NoRestart:        true,
			Stderr:           &stderr,
			HTTPClient:       fix.server.Client(),
		})
		if !errors.Is(err, ErrChecksumMismatch) {
			t.Fatalf("expected ErrChecksumMismatch, got %v", err)
		}
		if !strings.Contains(stderr.String(), "--allow-unsigned") {
			t.Fatalf("expected unsigned warning in stderr, got %q", stderr.String())
		}
	})
}

func TestRunAtomicSwapHealthCheckAndRollback(t *testing.T) {
	ctx := context.Background()
	goos, goarch := runtime.GOOS, runtime.GOARCH
	if goos != "windows" {
		goos, goarch = "linux", "amd64"
	} else {
		goarch = "amd64"
	}

	t.Run("successful signed upgrade with restorecon and health check", func(t *testing.T) {
		dir := t.TempDir()
		target := filepath.Join(dir, PanelBinaryName(goos))
		if err := os.WriteFile(target, []byte("old-binary-v1"), 0o755); err != nil {
			t.Fatal(err)
		}

		fix := newMockReleaseServer(t, "v1.3.0", goos, goarch, []byte("new-binary-v1.3.0"))

		var healthCalls atomic.Int32
		healthSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if healthCalls.Add(1) < 2 {
				w.WriteHeader(http.StatusServiceUnavailable)
				return
			}
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"status":"ok"}`))
		}))
		defer healthSrv.Close()

		var restoreconPaths []string
		var restarted []string

		res, err := Run(ctx, Options{
			APIBaseURL:       fix.server.URL,
			CurrentVersion:   "1.0.0",
			Channel:          ChannelStable,
			GOOS:             goos,
			GOARCH:           goarch,
			TargetBinaryPath: target,
			PublicKeyBase64:  fix.pubB64,
			HealthURL:        healthSrv.URL + "/api/health",
			HealthTimeout:    2 * time.Second,
			HealthInterval:   25 * time.Millisecond,
			HTTPClient:       fix.server.Client(),
			Restorecon: func(p string) error {
				restoreconPaths = append(restoreconPaths, p)
				return nil
			},
			RestartService: func(_ context.Context, name string) error {
				restarted = append(restarted, name)
				return nil
			},
		})
		if err != nil {
			t.Fatalf("Run failed: %v", err)
		}
		if !res.Applied || !res.VerifiedSignature || !res.VerifiedChecksum || res.RolledBack {
			t.Fatalf("unexpected result: %+v", res)
		}

		got, err := os.ReadFile(target)
		if err != nil {
			t.Fatal(err)
		}
		if string(got) != "new-binary-v1.3.0" {
			t.Fatalf("target content = %q, want new-binary-v1.3.0", string(got))
		}
		bak, err := os.ReadFile(target + ".bak")
		if err != nil {
			t.Fatal(err)
		}
		if string(bak) != "old-binary-v1" {
			t.Fatalf("backup content = %q, want old-binary-v1", string(bak))
		}
		if len(restoreconPaths) != 1 || restoreconPaths[0] != target {
			t.Fatalf("restorecon calls = %v, want [%s]", restoreconPaths, target)
		}
		if len(restarted) != 1 || restarted[0] != DefaultServiceName {
			t.Fatalf("restart calls = %v, want [%s]", restarted, DefaultServiceName)
		}
	})

	t.Run("automatic rollback when health check fails", func(t *testing.T) {
		dir := t.TempDir()
		target := filepath.Join(dir, PanelBinaryName(goos))
		if err := os.WriteFile(target, []byte("stable-binary-v1"), 0o755); err != nil {
			t.Fatal(err)
		}

		fix := newMockReleaseServer(t, "v1.4.0", goos, goarch, []byte("broken-binary-v1.4.0"))

		healthSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusInternalServerError)
		}))
		defer healthSrv.Close()

		var restoreconCount int
		var restartCount int

		res, err := Run(ctx, Options{
			APIBaseURL:       fix.server.URL,
			CurrentVersion:   "1.0.0",
			Channel:          ChannelStable,
			GOOS:             goos,
			GOARCH:           goarch,
			TargetBinaryPath: target,
			PublicKeyBase64:  fix.pubB64,
			HealthURL:        healthSrv.URL + "/api/health",
			HealthTimeout:    120 * time.Millisecond,
			HealthInterval:   25 * time.Millisecond,
			HTTPClient:       fix.server.Client(),
			Restorecon: func(_ string) error {
				restoreconCount++
				return nil
			},
			RestartService: func(_ context.Context, _ string) error {
				restartCount++
				return nil
			},
		})
		if !errors.Is(err, ErrHealthCheckFailed) {
			t.Fatalf("expected ErrHealthCheckFailed, got %v", err)
		}
		if res == nil || !res.RolledBack || res.Applied {
			t.Fatalf("expected RolledBack=true Applied=false, got %+v", res)
		}
		if restartCount != 2 {
			t.Fatalf("expected 2 restarts (upgrade + rollback), got %d", restartCount)
		}
		if restoreconCount != 2 {
			t.Fatalf("expected 2 restorecon calls (upgrade + rollback), got %d", restoreconCount)
		}
		restored, err := os.ReadFile(target)
		if err != nil {
			t.Fatal(err)
		}
		if string(restored) != "stable-binary-v1" {
			t.Fatalf("expected binary rolled back to stable-binary-v1, got %q", string(restored))
		}
	})

	t.Run("dry-run verifies without modifying target binary", func(t *testing.T) {
		dir := t.TempDir()
		target := filepath.Join(dir, PanelBinaryName(goos))
		if err := os.WriteFile(target, []byte("untouched-binary"), 0o755); err != nil {
			t.Fatal(err)
		}
		fix := newMockReleaseServer(t, "v1.5.0", goos, goarch, []byte("new-binary"))
		res, err := Run(ctx, Options{
			APIBaseURL:       fix.server.URL,
			CurrentVersion:   "1.0.0",
			Version:          "v1.5.0",
			GOOS:             goos,
			GOARCH:           goarch,
			TargetBinaryPath: target,
			PublicKeyBase64:  fix.pubB64,
			DryRun:           true,
			HTTPClient:       fix.server.Client(),
		})
		if err != nil {
			t.Fatalf("dry-run failed: %v", err)
		}
		if !res.DryRun || !res.VerifiedSignature || !res.VerifiedChecksum || res.Applied {
			t.Fatalf("unexpected dry-run result: %+v", res)
		}
		got, _ := os.ReadFile(target)
		if string(got) != "untouched-binary" {
			t.Fatalf("dry-run modified target binary: %q", string(got))
		}
	})
}
