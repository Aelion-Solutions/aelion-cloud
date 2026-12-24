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

type tarEntry struct {
	name     string
	body     []byte
	mode     int64
	typeflag byte
	linkname string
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

type zipEntry struct {
	name string
	body []byte
	mode os.FileMode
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

func sha256Hex(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

type daemonReleaseFixture struct {
	server      *httptest.Server
	archiveName string
	archiveBody []byte
	sumsBody    []byte
	sigBody     []byte
	omitSig     bool
	pubB64      string
	pubPEM      string
}

func newDaemonReleaseServer(t *testing.T, tag, goos, goarch string, newDaemon, newCtl []byte) *daemonReleaseFixture {
	t.Helper()
	_, priv, pubB64, pubPEM := generateTestKeypair(t)

	archiveName := DaemonArchiveName(tag, goos, goarch)
	dName := DaemonBinaryName(goos)
	cName := CtlBinaryName(goos)

	var archiveBytes []byte
	if goos == "windows" {
		archiveBytes = buildZip(t, []zipEntry{
			{name: dName, body: newDaemon, mode: 0o755},
			{name: cName, body: newCtl, mode: 0o755},
		})
	} else {
		archiveBytes = buildTarGz(t, []tarEntry{
			{name: dName, body: newDaemon, mode: 0o755},
			{name: cName, body: newCtl, mode: 0o755},
		})
	}
	sums := []byte(fmt.Sprintf("%s  %s\n", sha256Hex(archiveBytes), archiveName))
	sig := []byte(base64.StdEncoding.EncodeToString(ed25519.Sign(priv, sums)) + "\n")

	fix := &daemonReleaseFixture{
		archiveName: archiveName,
		archiveBody: archiveBytes,
		sumsBody:    sums,
		sigBody:     sig,
		pubB64:      pubB64,
		pubPEM:      pubPEM,
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/repos/Aelion-Solutions/aelion-cloud/releases", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode([]Release{fix.buildRelease(tag)})
	})
	mux.HandleFunc("/repos/Aelion-Solutions/aelion-cloud/releases/tags/"+tag, func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(fix.buildRelease(tag))
	})
	mux.HandleFunc("/download/"+archiveName, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write(fix.archiveBody)
	})
	mux.HandleFunc("/download/SHA256SUMS", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write(fix.sumsBody)
	})
	mux.HandleFunc("/download/SHA256SUMS.sig", func(w http.ResponseWriter, _ *http.Request) {
		if fix.omitSig {
			http.NotFound(w, nil)
			return
		}
		_, _ = w.Write(fix.sigBody)
	})

	fix.server = httptest.NewServer(mux)
	t.Cleanup(fix.server.Close)
	return fix
}

func (f *daemonReleaseFixture) buildRelease(tag string) Release {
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

func TestDaemonSignatureAndChannelSelection(t *testing.T) {
	_, priv, pubB64, pubPEM := generateTestKeypair(t)
	sums := []byte("aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa  aelion-daemon-v0.8.0-linux-amd64.tar.gz\n")
	sig := ed25519.Sign(priv, sums)

	if err := VerifyChecksumsSignature(sums, sig, pubB64); err != nil {
		t.Fatalf("raw sig verify failed: %v", err)
	}
	if err := VerifyChecksumsSignature(sums, []byte(base64.StdEncoding.EncodeToString(sig)), pubPEM); err != nil {
		t.Fatalf("b64 sig + PEM pubkey verify failed: %v", err)
	}
	tampered := append([]byte{}, sums...)
	tampered[1] = 'b'
	if err := VerifyChecksumsSignature(tampered, sig, pubB64); !errors.Is(err, ErrInvalidSignature) {
		t.Fatalf("expected ErrInvalidSignature, got %v", err)
	}

	releases := []Release{
		{TagName: "v0.8.0", Prerelease: false},
		{TagName: "v0.8.1-rc.1", Prerelease: true},
		{TagName: "v0.9.0-nightly.3", Prerelease: true},
	}
	for _, tc := range []struct {
		ch   Channel
		want string
	}{
		{ChannelStable, "v0.8.0"},
		{ChannelRC, "v0.8.1-rc.1"},
		{ChannelNightly, "v0.9.0-nightly.3"},
	} {
		rel, err := SelectReleaseForChannel(releases, tc.ch)
		if err != nil || rel.TagName != tc.want {
			t.Fatalf("channel %s = (%v, %v), want %s", tc.ch, rel, err, tc.want)
		}
	}
}

func TestDaemonExtractArchiveDefense(t *testing.T) {
	tmp := t.TempDir()

	evilTar := filepath.Join(tmp, "evil.tar.gz")
	if err := os.WriteFile(evilTar, buildTarGz(t, []tarEntry{
		{name: "aelion-daemon", body: []byte("ok")},
		{name: "../evil", body: []byte("escape")},
	}), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := ExtractArchive(evilTar, filepath.Join(tmp, "d1"), "aelion-daemon"); !errors.Is(err, ErrUnsafeArchivePath) {
		t.Fatalf("expected ErrUnsafeArchivePath for tar traversal even with wanted filter, got %v", err)
	}

	symTar := filepath.Join(tmp, "sym.tar.gz")
	if err := os.WriteFile(symTar, buildTarGz(t, []tarEntry{
		{name: "daemonctl", typeflag: tar.TypeSymlink, linkname: "/bin/sh"},
	}), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := ExtractArchive(symTar, filepath.Join(tmp, "d2")); !errors.Is(err, ErrUnsafeArchivePath) {
		t.Fatalf("expected ErrUnsafeArchivePath for tar symlink, got %v", err)
	}

	evilZip := filepath.Join(tmp, "evil.zip")
	if err := os.WriteFile(evilZip, buildZip(t, []zipEntry{
		{name: `..\..\windows\evil.exe`, body: []byte("escape")},
	}), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := ExtractArchive(evilZip, filepath.Join(tmp, "d3")); !errors.Is(err, ErrUnsafeArchivePath) {
		t.Fatalf("expected ErrUnsafeArchivePath for zip backslash traversal, got %v", err)
	}
}

func TestDaemonUpgradeBothBinariesAndRollback(t *testing.T) {
	ctx := context.Background()
	goos, goarch := "linux", "amd64"
	if runtime.GOOS == "windows" {
		goos = "windows"
	}

	t.Run("upgrades both aelion-daemon and daemonctl cleanly", func(t *testing.T) {
		dir := t.TempDir()
		daemonPath := filepath.Join(dir, DaemonBinaryName(goos))
		ctlPath := filepath.Join(dir, CtlBinaryName(goos))
		if err := os.WriteFile(daemonPath, []byte("old-daemon"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(ctlPath, []byte("old-ctl"), 0o755); err != nil {
			t.Fatal(err)
		}

		fix := newDaemonReleaseServer(t, "v0.9.0", goos, goarch, []byte("new-daemon-0.9"), []byte("new-ctl-0.9"))

		var restoreconCalls []string
		var restartCalls int
		var healthCalls int

		res, err := Run(ctx, Options{
			APIBaseURL:       fix.server.URL,
			CurrentVersion:   "0.5.0",
			Channel:          ChannelStable,
			GOOS:             goos,
			GOARCH:           goarch,
			DaemonBinaryPath: daemonPath,
			CtlBinaryPath:    ctlPath,
			PublicKeyBase64:  fix.pubB64,
			HealthTimeout:    time.Second,
			HealthInterval:   20 * time.Millisecond,
			HTTPClient:       fix.server.Client(),
			Restorecon: func(p string) error {
				restoreconCalls = append(restoreconCalls, p)
				return nil
			},
			RestartService: func(_ context.Context, _ string) error {
				restartCalls++
				return nil
			},
			CheckHealth: func(_ context.Context, _ string) error {
				healthCalls++
				return nil
			},
		})
		if err != nil {
			t.Fatalf("daemon Run failed: %v", err)
		}
		if !res.Applied || !res.VerifiedSignature || !res.VerifiedChecksum || res.RolledBack {
			t.Fatalf("unexpected result: %+v", res)
		}
		gotD, _ := os.ReadFile(daemonPath)
		gotC, _ := os.ReadFile(ctlPath)
		if string(gotD) != "new-daemon-0.9" || string(gotC) != "new-ctl-0.9" {
			t.Fatalf("upgraded contents = (%q, %q)", string(gotD), string(gotC))
		}
		bakD, _ := os.ReadFile(daemonPath + ".bak")
		bakC, _ := os.ReadFile(ctlPath + ".bak")
		if string(bakD) != "old-daemon" || string(bakC) != "old-ctl" {
			t.Fatalf("backup contents = (%q, %q)", string(bakD), string(bakC))
		}
		if len(restoreconCalls) != 2 || restartCalls != 1 || healthCalls != 1 {
			t.Fatalf("restorecon=%d restart=%d health=%d", len(restoreconCalls), restartCalls, healthCalls)
		}
	})

	t.Run("rolls back BOTH binaries on failed health check", func(t *testing.T) {
		dir := t.TempDir()
		daemonPath := filepath.Join(dir, DaemonBinaryName(goos))
		ctlPath := filepath.Join(dir, CtlBinaryName(goos))
		if err := os.WriteFile(daemonPath, []byte("good-daemon"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(ctlPath, []byte("good-ctl"), 0o755); err != nil {
			t.Fatal(err)
		}

		fix := newDaemonReleaseServer(t, "v0.9.1", goos, goarch, []byte("bad-daemon"), []byte("bad-ctl"))

		var restartCalls int
		res, err := Run(ctx, Options{
			APIBaseURL:       fix.server.URL,
			CurrentVersion:   "0.5.0",
			Channel:          ChannelStable,
			GOOS:             goos,
			GOARCH:           goarch,
			DaemonBinaryPath: daemonPath,
			CtlBinaryPath:    ctlPath,
			PublicKeyBase64:  fix.pubB64,
			HealthTimeout:    100 * time.Millisecond,
			HealthInterval:   20 * time.Millisecond,
			HTTPClient:       fix.server.Client(),
			Restorecon:       func(_ string) error { return nil },
			RestartService: func(_ context.Context, _ string) error {
				restartCalls++
				return nil
			},
			CheckHealth: func(_ context.Context, _ string) error {
				return errors.New("daemon rpc disconnected")
			},
		})
		if !errors.Is(err, ErrHealthCheckFailed) {
			t.Fatalf("expected ErrHealthCheckFailed, got %v", err)
		}
		if res == nil || !res.RolledBack || res.Applied {
			t.Fatalf("expected RolledBack=true Applied=false, got %+v", res)
		}
		if restartCalls != 2 {
			t.Fatalf("expected 2 restarts (upgrade + rollback), got %d", restartCalls)
		}
		gotD, _ := os.ReadFile(daemonPath)
		gotC, _ := os.ReadFile(ctlPath)
		if string(gotD) != "good-daemon" || string(gotC) != "good-ctl" {
			t.Fatalf("expected BOTH binaries rolled back, got (%q, %q)", string(gotD), string(gotC))
		}
	})

	t.Run("checksum mismatch rejected even with allow-unsigned", func(t *testing.T) {
		dir := t.TempDir()
		daemonPath := filepath.Join(dir, DaemonBinaryName(goos))
		ctlPath := filepath.Join(dir, CtlBinaryName(goos))
		if err := os.WriteFile(daemonPath, []byte("orig-daemon"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(ctlPath, []byte("orig-ctl"), 0o755); err != nil {
			t.Fatal(err)
		}
		fix := newDaemonReleaseServer(t, "v0.9.2", goos, goarch, []byte("d"), []byte("c"))
		fix.archiveBody = append(fix.archiveBody, 0x00)

		_, err := Run(ctx, Options{
			APIBaseURL:       fix.server.URL,
			CurrentVersion:   "0.5.0",
			Channel:          ChannelStable,
			GOOS:             goos,
			GOARCH:           goarch,
			DaemonBinaryPath: daemonPath,
			CtlBinaryPath:    ctlPath,
			AllowUnsigned:    true,
			NoRestart:        true,
			HTTPClient:       fix.server.Client(),
		})
		if !errors.Is(err, ErrChecksumMismatch) {
			t.Fatalf("expected ErrChecksumMismatch, got %v", err)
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
}
