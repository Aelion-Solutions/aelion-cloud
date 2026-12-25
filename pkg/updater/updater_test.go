package updater

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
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

type tarEntry struct {
	name     string
	body     []byte
	mode     int64
	typeflag byte
	linkname string
}

type zipEntry struct {
	name string
	body []byte
	mode os.FileMode
}

func generateTestKeypair(t *testing.T) (ed25519.PublicKey, ed25519.PrivateKey, string, string, string) {
	t.Helper()
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("generate ed25519 key: %v", err)
	}
	pubB64 := base64.StdEncoding.EncodeToString(pub)
	spki, err := x509.MarshalPKIXPublicKey(pub)
	if err != nil {
		t.Fatalf("marshal spki: %v", err)
	}
	spkiB64 := base64.RawStdEncoding.EncodeToString(spki)
	pubPEM := string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: spki}))
	return pub, priv, pubB64, spkiB64, pubPEM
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
		if hdr.Mode == 0 && e.typeflag != tar.TypeDir {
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

func buildZip(t *testing.T, entries []zipEntry) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, e := range entries {
		hdr := &zip.FileHeader{
			Name:   e.name,
			Method: zip.Deflate,
		}
		if e.mode != 0 {
			hdr.SetMode(e.mode)
		}
		w, err := zw.CreateHeader(hdr)
		if err != nil {
			t.Fatalf("create zip entry %s: %v", e.name, err)
		}
		if !strings.HasSuffix(e.name, "/") {
			if _, err := w.Write(e.body); err != nil {
				t.Fatalf("write zip body %s: %v", e.name, err)
			}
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

type mockFixture struct {
	server      *httptest.Server
	archiveName string
	archiveBody []byte
	sumsBody    []byte
	sigBody     []byte
	omitSig     bool
	omitSums    bool
	omitArchive bool
	pubB64      string
	pubPEM      string
	priv        ed25519.PrivateKey
}

func newMockFixture(t *testing.T, prefix, tag, goos, goarch string, files map[string][]byte) *mockFixture {
	t.Helper()
	_, priv, pubB64, _, pubPEM := generateTestKeypair(t)
	archiveName := ArchiveName(prefix, tag, goos, goarch)

	var archiveBytes []byte
	if goos == "windows" {
		entries := make([]zipEntry, 0, len(files))
		for name, body := range files {
			entries = append(entries, zipEntry{name: name, body: body, mode: 0o755})
		}
		archiveBytes = buildZip(t, entries)
	} else {
		entries := make([]tarEntry, 0, len(files))
		for name, body := range files {
			entries = append(entries, tarEntry{name: name, body: body, mode: 0o755})
		}
		archiveBytes = buildTarGz(t, entries)
	}
	sums := []byte(fmt.Sprintf("%s  %s\n", sha256Hex(archiveBytes), archiveName))
	sig := []byte(base64.StdEncoding.EncodeToString(ed25519.Sign(priv, sums)) + "\n")

	fix := &mockFixture{
		archiveName: archiveName,
		archiveBody: archiveBytes,
		sumsBody:    sums,
		sigBody:     sig,
		pubB64:      pubB64,
		pubPEM:      pubPEM,
		priv:        priv,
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
	origLoopback := AllowInsecureLoopbackForTests
	AllowInsecureLoopbackForTests = true
	t.Cleanup(func() {
		AllowInsecureLoopbackForTests = origLoopback
		fix.server.Close()
	})
	return fix
}

func (f *mockFixture) buildRelease(tag string) Release {
	var assets []Asset
	if !f.omitArchive {
		assets = append(assets, Asset{Name: f.archiveName, BrowserDownloadURL: f.server.URL + "/download/" + f.archiveName})
	}
	if !f.omitSums {
		assets = append(assets, Asset{Name: "SHA256SUMS", BrowserDownloadURL: f.server.URL + "/download/SHA256SUMS"})
	}
	if !f.omitSig {
		assets = append(assets, Asset{Name: "SHA256SUMS.sig", BrowserDownloadURL: f.server.URL + "/download/SHA256SUMS.sig"})
	}
	return Release{
		TagName:    tag,
		HTMLURL:    "https://github.com/Aelion-Solutions/aelion-cloud/releases/tag/" + tag,
		Prerelease: strings.Contains(tag, "-"),
		Assets:     assets,
	}
}

func TestVersionAndChannelHelpers(t *testing.T) {
	if got := ArchiveName("aelion-panel", "v1.0.0", "linux", "amd64"); got != "aelion-panel-v1.0.0-linux-amd64.tar.gz" {
		t.Fatalf("unexpected linux archive name: %s", got)
	}
	if got := ArchiveName("aelion-panel", "v1.0.0", "windows", "amd64"); got != "aelion-panel-v1.0.0-windows-amd64.zip" {
		t.Fatalf("unexpected windows archive name: %s", got)
	}
	if BinaryName("aelion-panel", "linux") != "aelion-panel" || BinaryName("aelion-panel", "windows") != "aelion-panel.exe" {
		t.Fatal("unexpected BinaryName output")
	}
	if !IsValidServiceName("aelion-panel@1.service") || IsValidServiceName("bad;rm -rf /") {
		t.Fatal("unexpected IsValidServiceName result")
	}

	for _, tc := range []struct {
		in      string
		want    Channel
		wantErr bool
	}{
		{"", ChannelStable, false},
		{"stable", ChannelStable, false},
		{"RC", ChannelRC, false},
		{"nightly", ChannelNightly, false},
		{"beta", "", true},
	} {
		got, err := ParseChannel(tc.in)
		if (err != nil) != tc.wantErr || got != tc.want {
			t.Fatalf("ParseChannel(%q) = (%q, %v), want (%q, err=%v)", tc.in, got, err, tc.want, tc.wantErr)
		}
	}

	if DetectChannel("0.8.0-nightly.1") != ChannelNightly ||
		DetectChannel("0.8.0-rc.2") != ChannelRC ||
		DetectChannel("0.8.0") != ChannelStable {
		t.Fatal("DetectChannel mismatch")
	}

	if IsNewer("1.0.0", "") || !IsNewer("", "1.0.0") || !IsNewer("1.0.0-rc.1", "1.0.0") || IsNewer("1.0.0", "1.0.0-rc.1") {
		t.Fatal("IsNewer mismatch")
	}

	cmpCases := []struct {
		a, b string
		want int
	}{
		{"1.0.0", "2.0.0", -1},
		{"2.0.0", "1.0.0", 1},
		{"1.1.0", "1.2.0", -1},
		{"1.0.1", "1.0.2", -1},
		{"1.0.0+build1", "1.0.0+build2", 0},
		{"1.0.0-1", "1.0.0-alpha", -1},
		{"1.0.0-alpha", "1.0.0-1", 1},
		{"1.0.0-alpha", "1.0.0-beta", -1},
		{"1.0.0-rc.1", "1.0.0-rc.1.1", -1},
		{"1.0.0-rc.2", "1.0.0-rc.10", -1},
		{"not-semver", "other", -1},
		{"1.a.0", "1.b.0", -1},
	}
	for _, tc := range cmpCases {
		if got := CompareSemver(tc.a, tc.b); got != tc.want {
			t.Fatalf("CompareSemver(%q, %q) = %d, want %d", tc.a, tc.b, got, tc.want)
		}
	}

	if MatchesChannel(Release{TagName: "v1.0.0"}, Channel("unknown")) {
		t.Fatal("unknown channel should not match")
	}
	if _, err := SelectReleaseForChannel(nil, ChannelStable); !errors.Is(err, ErrNoReleaseFound) {
		t.Fatalf("expected ErrNoReleaseFound, got %v", err)
	}
	releases := []Release{
		{TagName: "v0.7.0"},
		{TagName: "v0.8.0"},
		{TagName: "v0.9.0", Draft: true},
		{TagName: "v0.8.1-rc.1", Prerelease: true},
		{TagName: "v0.8.1-rc.2", Prerelease: true},
		{TagName: "v0.9.0-nightly.2", Prerelease: true},
		{TagName: "v0.9.0-nightly.10", Prerelease: true},
	}
	if r, err := SelectReleaseForChannel(releases, ChannelStable); err != nil || r.TagName != "v0.8.0" {
		t.Fatalf("stable = (%v, %v)", r, err)
	}
	if r, err := SelectReleaseForChannel(releases, ChannelRC); err != nil || r.TagName != "v0.8.1-rc.2" {
		t.Fatalf("rc = (%v, %v)", r, err)
	}
	if r, err := SelectReleaseForChannel(releases, ChannelNightly); err != nil || r.TagName != "v0.9.0-nightly.10" {
		t.Fatalf("nightly = (%v, %v)", r, err)
	}
}

func TestCryptoAndChecksums(t *testing.T) {
	pub, priv, pubB64, spkiB64, pubPEM := generateTestKeypair(t)
	_, otherPriv, _, _, _ := generateTestKeypair(t)

	// Embedded release public key must be valid.
	embeddedPub, err := ParsePublicKey(ReleasePublicKeyBase64)
	if err != nil || len(embeddedPub) != ed25519.PublicKeySize {
		t.Fatalf("embedded ReleasePublicKeyBase64 invalid: %v", err)
	}

	// All supported key encodings: raw b64, SPKI DER raw-b64, PEM, base64-wrapped PEM, URL-safe b64.
	b64PEM := base64.StdEncoding.EncodeToString([]byte(pubPEM))
	urlPub := base64.URLEncoding.EncodeToString(pub)
	rawURLPub := base64.RawURLEncoding.EncodeToString(pub)
	for _, enc := range []string{pubB64, spkiB64, pubPEM, b64PEM, urlPub, rawURLPub} {
		got, err := ParsePublicKey(enc)
		if err != nil || !bytes.Equal(got, pub) {
			t.Fatalf("ParsePublicKey failed for encoding %q: %v", enc[:12], err)
		}
	}

	// Non-Ed25519 key rejected.
	ecKey, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	ecDER, _ := x509.MarshalPKIXPublicKey(&ecKey.PublicKey)
	if _, err := ParsePublicKey(base64.StdEncoding.EncodeToString(ecDER)); err == nil {
		t.Fatal("expected non-Ed25519 key error")
	}
	for _, bad := range []string{"", "-----BEGIN PUBLIC KEY-----\ninvalid", "!!!not-base64!!!", base64.StdEncoding.EncodeToString([]byte("-----BEGIN PUBLIC KEY-----\nbad")), base64.StdEncoding.EncodeToString([]byte("short"))} {
		if _, err := ParsePublicKey(bad); err == nil {
			t.Fatalf("expected ParsePublicKey(%q) error", bad)
		}
	}

	// Signature decoding & verification.
	payload := []byte("0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef  file.tar.gz\n")
	rawSig := ed25519.Sign(priv, payload)
	b64Sig := []byte(base64.StdEncoding.EncodeToString(rawSig) + "\n")
	if err := VerifyChecksumsSignature(payload, b64Sig, pubB64); err != nil {
		t.Fatalf("b64 sig verify failed: %v", err)
	}
	if err := VerifyChecksumsSignature(payload, rawSig, pubPEM); err != nil {
		t.Fatalf("raw sig verify failed: %v", err)
	}
	if err := VerifyChecksumsSignature(payload, []byte("not-base64!!!"), pubB64); !errors.Is(err, ErrInvalidSignature) {
		t.Fatalf("expected ErrInvalidSignature, got %v", err)
	}
	if err := VerifyChecksumsSignature(payload, []byte(base64.StdEncoding.EncodeToString([]byte("short"))), pubB64); !errors.Is(err, ErrInvalidSignature) {
		t.Fatalf("expected ErrInvalidSignature for short sig, got %v", err)
	}
	if err := VerifyChecksumsSignature(payload, ed25519.Sign(otherPriv, payload), pubB64); !errors.Is(err, ErrInvalidSignature) {
		t.Fatalf("expected ErrInvalidSignature for wrong key, got %v", err)
	}
	if err := VerifyChecksumsSignature(payload, rawSig, ""); !errors.Is(err, ErrMissingPublicKey) {
		t.Fatalf("expected ErrMissingPublicKey, got %v", err)
	}

	// ParseSHA256SUMS edge cases.
	sumsText := "# comment\n\nshortline\nnot64hex  foo\n" + strings.Repeat("z", 64) + "  badhex\n" +
		"0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef  *./a.tar.gz\n"
	parsed, err := ParseSHA256SUMS([]byte(sumsText))
	if err != nil || parsed["a.tar.gz"] != "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef" {
		t.Fatalf("ParseSHA256SUMS = (%v, %v)", parsed, err)
	}
	if _, err := ParseSHA256SUMS([]byte("# empty\n")); err == nil {
		t.Fatal("expected error for empty SHA256SUMS")
	}

	// VerifyFileSHA256.
	fp := filepath.Join(t.TempDir(), "sample.bin")
	content := []byte("hello-sha256")
	_ = os.WriteFile(fp, content, 0o600)
	if err := VerifyFileSHA256(fp, sha256Hex(content)); err != nil {
		t.Fatalf("VerifyFileSHA256 failed: %v", err)
	}
	if err := VerifyFileSHA256(fp, "badhex"); !errors.Is(err, ErrChecksumMismatch) {
		t.Fatalf("expected ErrChecksumMismatch for bad hex, got %v", err)
	}
	if err := VerifyFileSHA256(fp, strings.Repeat("0", 64)); !errors.Is(err, ErrChecksumMismatch) {
		t.Fatalf("expected ErrChecksumMismatch, got %v", err)
	}
	if err := VerifyFileSHA256(filepath.Join(t.TempDir(), "missing"), sha256Hex(content)); err == nil {
		t.Fatal("expected error for missing file")
	}
}

func TestExtractArchiveAllCases(t *testing.T) {
	tmp := t.TempDir()

	// Unsupported archive & invalid wanted name.
	if _, err := ExtractArchive(filepath.Join(tmp, "file.rar"), filepath.Join(tmp, "u1")); !errors.Is(err, ErrUnsupportedArchive) {
		t.Fatalf("expected ErrUnsupportedArchive, got %v", err)
	}
	if _, err := ExtractArchive(filepath.Join(tmp, "file.tar.gz"), filepath.Join(tmp, "u2"), ".."); !errors.Is(err, ErrUnsafeArchivePath) {
		t.Fatalf("expected ErrUnsafeArchivePath for bad wanted name, got %v", err)
	}

	// Valid tar.gz with directory, nested file, and wanted filter.
	goodTar := filepath.Join(tmp, "good.tgz")
	_ = os.WriteFile(goodTar, buildTarGz(t, []tarEntry{
		{name: "dir/", typeflag: tar.TypeDir, mode: 0o755},
		{name: "dir/bin-a", body: []byte("aaa"), mode: 0o755},
		{name: "dir/ignored.txt", body: []byte("bbb"), mode: 0o644},
	}), 0o600)
	got, err := ExtractArchive(goodTar, filepath.Join(tmp, "ok-tar"), "bin-a")
	if err != nil || len(got) != 1 {
		t.Fatalf("ExtractArchive good.tgz = (%v, %v)", got, err)
	}
	// Extract all (empty wantedNames) including subdirectory creation.
	gotAll, err := ExtractArchive(goodTar, filepath.Join(tmp, "ok-tar-all"))
	if err != nil || len(gotAll) != 2 {
		t.Fatalf("ExtractArchive all = (%v, %v)", gotAll, err)
	}

	// Valid zip with dir, default mode 0, and wanted filter.
	goodZip := filepath.Join(tmp, "good.zip")
	_ = os.WriteFile(goodZip, buildZip(t, []zipEntry{
		{name: "sub/", mode: os.ModeDir | 0o755},
		{name: "sub/app.exe", body: []byte("exe"), mode: 0},
		{name: "sub/other.txt", body: []byte("txt"), mode: 0o644},
	}), 0o600)
	gotZip, err := ExtractArchive(goodZip, filepath.Join(tmp, "ok-zip"), "app.exe")
	if err != nil || len(gotZip) != 1 {
		t.Fatalf("ExtractArchive good.zip = (%v, %v)", gotZip, err)
	}

	// Security rejections.
	badTars := []struct {
		name    string
		entries []tarEntry
	}{
		{"dotdot", []tarEntry{{name: "../../etc/evil", body: []byte("x")}}},
		{"abs", []tarEntry{{name: "/usr/bin/evil", body: []byte("x")}}},
		{"drive", []tarEntry{{name: "C:/evil", body: []byte("x")}}},
		{"symlink", []tarEntry{{name: "bin", typeflag: tar.TypeSymlink, linkname: "/etc/passwd"}}},
		{"hardlink", []tarEntry{{name: "bin", typeflag: tar.TypeLink, linkname: "/etc/shadow"}}},
		{"fifo", []tarEntry{{name: "pipe", typeflag: tar.TypeFifo}}},
	}
	for _, tc := range badTars {
		p := filepath.Join(tmp, tc.name+".tar.gz")
		_ = os.WriteFile(p, buildTarGz(t, tc.entries), 0o600)
		if _, err := ExtractArchive(p, filepath.Join(tmp, "out-"+tc.name)); !errors.Is(err, ErrUnsafeArchivePath) {
			t.Fatalf("%s: expected ErrUnsafeArchivePath, got %v", tc.name, err)
		}
	}

	badZips := []struct {
		name    string
		entries []zipEntry
	}{
		{"dotdot", []zipEntry{{name: `..\..\evil.exe`, body: []byte("x")}}},
		{"symlink", []zipEntry{{name: "link", body: []byte("/etc/passwd"), mode: os.ModeSymlink | 0o777}}},
	}
	for _, tc := range badZips {
		p := filepath.Join(tmp, tc.name+".zip")
		_ = os.WriteFile(p, buildZip(t, tc.entries), 0o600)
		if _, err := ExtractArchive(p, filepath.Join(tmp, "outz-"+tc.name)); !errors.Is(err, ErrUnsafeArchivePath) {
			t.Fatalf("zip %s: expected ErrUnsafeArchivePath, got %v", tc.name, err)
		}
	}

	// Corrupt archives.
	corrupt := filepath.Join(tmp, "bad.tar.gz")
	_ = os.WriteFile(corrupt, []byte("not-gzip"), 0o600)
	if _, err := ExtractArchive(corrupt, filepath.Join(tmp, "out-corrupt")); err == nil {
		t.Fatal("expected error on corrupt gzip")
	}
	corruptZip := filepath.Join(tmp, "bad.zip")
	_ = os.WriteFile(corruptZip, []byte("not-zip"), 0o600)
	if _, err := ExtractArchive(corruptZip, filepath.Join(tmp, "out-corrupt-zip")); err == nil {
		t.Fatal("expected error on corrupt zip")
	}
}

func TestHTTPFetchAndDownloadErrors(t *testing.T) {
	origLoopback := AllowInsecureLoopbackForTests
	AllowInsecureLoopbackForTests = true
	t.Cleanup(func() { AllowInsecureLoopbackForTests = origLoopback })

	ctx := context.Background()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/org/repo/releases":
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte("boom"))
		case "/repos/org/badjson/releases":
			_, _ = w.Write([]byte("{invalid"))
		case "/repos/org/repo/releases/tags/v1.0.0":
			_ = json.NewEncoder(w).Encode(Release{TagName: "v1.0.0"})
		case "/repos/org/badjson/releases/tags/v1.0.0":
			_, _ = w.Write([]byte("{invalid"))
		case "/big":
			_, _ = w.Write(bytes.Repeat([]byte("a"), 32))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	if err := validateHTTPURL("ftp://example.com"); err == nil {
		t.Fatal("expected unsupported scheme error")
	}
	if err := validateHTTPURL("https:///nohost"); err == nil {
		t.Fatal("expected missing host error")
	}
	if _, err := FetchReleases(ctx, srv.Client(), "ftp://bad", "org/repo"); err == nil {
		t.Fatal("expected invalid base URL error")
	}
	if _, err := FetchReleases(ctx, srv.Client(), srv.URL, "org/repo"); err == nil {
		t.Fatal("expected HTTP 500 error")
	}
	if _, err := FetchReleases(ctx, srv.Client(), srv.URL, "org/badjson"); err == nil {
		t.Fatal("expected JSON decode error")
	}
	if _, err := FetchReleaseByTag(ctx, srv.Client(), srv.URL, "org/repo", ""); err == nil {
		t.Fatal("expected empty tag error")
	}
	// Fallback from "1.0.0" -> "v1.0.0".
	rel, err := FetchReleaseByTag(ctx, srv.Client(), srv.URL, "org/repo", "1.0.0")
	if err != nil || rel.TagName != "v1.0.0" {
		t.Fatalf("FetchReleaseByTag fallback = (%v, %v)", rel, err)
	}
	if _, err := FetchReleaseByTag(ctx, srv.Client(), srv.URL, "org/badjson", "v1.0.0"); err == nil {
		t.Fatal("expected decode error for tag")
	}
	if _, err := FetchReleaseByTag(ctx, srv.Client(), srv.URL, "org/repo", "v9.9.9"); !errors.Is(err, ErrNoReleaseFound) {
		t.Fatalf("expected ErrNoReleaseFound, got %v", err)
	}

	if _, err := downloadBytes(ctx, srv.Client(), srv.URL+"/missing", "", 16); err == nil {
		t.Fatal("expected 404 error")
	}
	if _, err := downloadBytes(ctx, srv.Client(), srv.URL+"/big", "", 10); err == nil {
		t.Fatal("expected size limit error")
	}
	if err := downloadToFile(ctx, srv.Client(), srv.URL+"/big", "", filepath.Join(t.TempDir(), "f"), 10); err == nil {
		t.Fatal("expected file size limit error")
	}
	if err := downloadToFile(ctx, srv.Client(), srv.URL+"/missing", "", filepath.Join(t.TempDir(), "f"), 100); err == nil {
		t.Fatal("expected 404 file download error")
	}
}

func TestRunFlowsAndRollback(t *testing.T) {
	ctx := context.Background()
	goos, goarch := "linux", "amd64"
	if runtime.GOOS == "windows" {
		goos = "windows"
	}
	binA := BinaryName("app-a", goos)
	binB := BinaryName("app-b", goos)

	t.Run("check-only and dry-run", func(t *testing.T) {
		fix := newMockFixture(t, "aelion-app", "v1.2.0", goos, goarch, map[string][]byte{binA: []byte("new-a")})
		res, err := Run(ctx, Options{
			APIBaseURL:     fix.server.URL,
			CurrentVersion: "1.0.0",
			Channel:        ChannelStable,
			CheckOnly:      true,
			HTTPClient:     fix.server.Client(),
		})
		if err != nil || !res.UpdateAvailable || res.TargetVersion != "v1.2.0" {
			t.Fatalf("check-only = (%+v, %v)", res, err)
		}

		resDry, err := Run(ctx, Options{
			APIBaseURL:      fix.server.URL,
			CurrentVersion:  "1.0.0",
			Version:         "v1.2.0",
			GOOS:            goos,
			GOARCH:          goarch,
			DryRun:          true,
			PublicKeyBase64: fix.pubB64,
			ArchiveNameFunc: func(tag, g, a string) string { return ArchiveName("aelion-app", tag, g, a) },
			WantedBinaries:  []string{binA},
			HTTPClient:      fix.server.Client(),
		})
		if err != nil || !resDry.DryRun || !resDry.VerifiedSignature || !resDry.VerifiedChecksum || resDry.Applied {
			t.Fatalf("dry-run = (%+v, %v)", resDry, err)
		}
	})

	t.Run("security fail-closed errors", func(t *testing.T) {
		origKey := ReleasePublicKeyBase64
		ReleasePublicKeyBase64 = ""
		t.Cleanup(func() { ReleasePublicKeyBase64 = origKey })
		t.Setenv("AELION_RELEASE_PUBLIC_KEY", "")

		fix := newMockFixture(t, "aelion-app", "v1.2.0", goos, goarch, map[string][]byte{binA: []byte("new-a")})
		baseOpts := Options{
			APIBaseURL:      fix.server.URL,
			CurrentVersion:  "1.0.0",
			Channel:         ChannelStable,
			GOOS:            goos,
			GOARCH:          goarch,
			NoRestart:       true,
			ArchiveNameFunc: func(tag, g, a string) string { return ArchiveName("aelion-app", tag, g, a) },
			WantedBinaries:  []string{binA},
			HTTPClient:      fix.server.Client(),
		}
		if _, err := Run(ctx, baseOpts); !errors.Is(err, ErrMissingPublicKey) {
			t.Fatalf("expected ErrMissingPublicKey, got %v", err)
		}

		optsWithKey := baseOpts
		optsWithKey.PublicKeyBase64 = fix.pubB64
		fix.omitSig = true
		if _, err := Run(ctx, optsWithKey); !errors.Is(err, ErrMissingSignature) {
			t.Fatalf("expected ErrMissingSignature, got %v", err)
		}
		fix.omitSig = false
		fix.omitSums = true
		if _, err := Run(ctx, optsWithKey); !errors.Is(err, ErrAssetNotFound) {
			t.Fatalf("expected ErrAssetNotFound for missing sums, got %v", err)
		}
		fix.omitSums = false
		fix.omitArchive = true
		if _, err := Run(ctx, optsWithKey); !errors.Is(err, ErrAssetNotFound) {
			t.Fatalf("expected ErrAssetNotFound for missing archive, got %v", err)
		}
		fix.omitArchive = false

		// Checksum mismatch rejected even with AllowUnsigned.
		fix.archiveBody = append(fix.archiveBody, 'Z')
		var stderr bytes.Buffer
		unsignedOpts := baseOpts
		unsignedOpts.AllowUnsigned = true
		unsignedOpts.Stderr = &stderr
		if _, err := Run(ctx, unsignedOpts); !errors.Is(err, ErrChecksumMismatch) {
			t.Fatalf("expected ErrChecksumMismatch, got %v", err)
		}
		if !strings.Contains(stderr.String(), "--allow-unsigned") {
			t.Fatalf("expected warning in stderr, got %q", stderr.String())
		}
	})

	t.Run("multi-binary upgrade, health check retry, and rollback on restart or health failure", func(t *testing.T) {
		dir := t.TempDir()
		pathA := filepath.Join(dir, binA)
		pathB := filepath.Join(dir, binB)
		_ = os.WriteFile(pathA, []byte("old-a"), 0o755)
		_ = os.WriteFile(pathB, []byte("old-b"), 0o755)

		fix := newMockFixture(t, "aelion-app", "v2.0.0", goos, goarch, map[string][]byte{
			binA: []byte("new-a"),
			binB: []byte("new-b"),
		})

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
			APIBaseURL:      fix.server.URL,
			CurrentVersion:  "1.0.0",
			Channel:         ChannelStable,
			GOOS:            goos,
			GOARCH:          goarch,
			PublicKeyBase64: fix.pubB64,
			HealthURL:       healthSrv.URL + "/health",
			HealthTimeout:   time.Second,
			HealthInterval:  10 * time.Millisecond,
			ArchiveNameFunc: func(tag, g, a string) string { return ArchiveName("aelion-app", tag, g, a) },
			WantedBinaries:  []string{binA, binB},
			ResolveTargets: func(_ string) ([]BinarySpec, error) {
				return []BinarySpec{{ArchiveName: binA, TargetPath: pathA}, {ArchiveName: binB, TargetPath: pathB}}, nil
			},
			HTTPClient:     fix.server.Client(),
			Restorecon:     func(_ string) error { return nil },
			RestartService: func(_ context.Context, _ string) error { return nil },
		})
		if err != nil || !res.Applied || res.RolledBack {
			t.Fatalf("upgrade failed: res=%+v err=%v", res, err)
		}
		gotA, _ := os.ReadFile(pathA)
		gotB, _ := os.ReadFile(pathB)
		if string(gotA) != "new-a" || string(gotB) != "new-b" {
			t.Fatalf("unexpected contents: (%q, %q)", string(gotA), string(gotB))
		}

		// Restart failure rolls back both binaries.
		var restartAttempts int
		resFail, err := Run(ctx, Options{
			APIBaseURL:      fix.server.URL,
			CurrentVersion:  "1.0.0",
			Channel:         ChannelStable,
			GOOS:            goos,
			GOARCH:          goarch,
			PublicKeyBase64: fix.pubB64,
			ArchiveNameFunc: func(tag, g, a string) string { return ArchiveName("aelion-app", tag, g, a) },
			WantedBinaries:  []string{binA, binB},
			ResolveTargets: func(_ string) ([]BinarySpec, error) {
				return []BinarySpec{{ArchiveName: binA, TargetPath: pathA}, {ArchiveName: binB, TargetPath: pathB}}, nil
			},
			HTTPClient: fix.server.Client(),
			Restorecon: func(_ string) error { return nil },
			RestartService: func(_ context.Context, _ string) error {
				restartAttempts++
				if restartAttempts == 1 {
					return errors.New("restart failed")
				}
				return nil
			},
		})
		if err == nil || !resFail.RolledBack || resFail.Applied {
			t.Fatalf("expected rollback on restart failure, got res=%+v err=%v", resFail, err)
		}

		// Health failure rolls back both binaries.
		resHealthFail, err := Run(ctx, Options{
			APIBaseURL:      fix.server.URL,
			CurrentVersion:  "1.0.0",
			Channel:         ChannelStable,
			GOOS:            goos,
			GOARCH:          goarch,
			PublicKeyBase64: fix.pubB64,
			HealthTimeout:   60 * time.Millisecond,
			HealthInterval:  15 * time.Millisecond,
			ArchiveNameFunc: func(tag, g, a string) string { return ArchiveName("aelion-app", tag, g, a) },
			WantedBinaries:  []string{binA, binB},
			ResolveTargets: func(_ string) ([]BinarySpec, error) {
				return []BinarySpec{{ArchiveName: binA, TargetPath: pathA}, {ArchiveName: binB, TargetPath: pathB}}, nil
			},
			HTTPClient:     fix.server.Client(),
			Restorecon:     func(_ string) error { return nil },
			RestartService: func(_ context.Context, _ string) error { return nil },
			CheckHealth:    func(_ context.Context, _ string) error { return errors.New("unhealthy") },
		})
		if !errors.Is(err, ErrHealthCheckFailed) || !resHealthFail.RolledBack {
			t.Fatalf("expected ErrHealthCheckFailed rollback, got res=%+v err=%v", resHealthFail, err)
		}
	})
}

func TestHelpersCLIAndMiscErrors(t *testing.T) {
	// ResolveCurrentExecutable succeeds.
	if exe, err := ResolveCurrentExecutable(); err != nil || exe == "" {
		t.Fatalf("ResolveCurrentExecutable = (%q, %v)", exe, err)
	}

	// RollbackBinary missing backup.
	if err := RollbackBinary(filepath.Join(t.TempDir(), "bin"), filepath.Join(t.TempDir(), "missing.bak"), nil); err == nil {
		t.Fatal("expected error for missing backup")
	}

	// PollHealth context cancel.
	cancelCtx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := PollHealth(cancelCtx, "", time.Second, time.Second, func(_ context.Context, _ string) error {
		return errors.New("nope")
	}); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled, got %v", err)
	}

	// DefaultRestartService rejects invalid name and non-linux.
	if err := DefaultRestartService(context.Background(), "bad name!"); err == nil {
		t.Fatal("expected invalid service name error")
	}
	if runtime.GOOS != "linux" {
		if err := DefaultRestorecon("dummy"); err != nil {
			t.Fatalf("expected nil restorecon on non-linux, got %v", err)
		}
		if err := DefaultRestartService(context.Background(), "aelion-panel"); err == nil {
			t.Fatal("expected non-linux restart error")
		}
	}

	// copyFileAtomic direct test & DefaultCheckHealthHTTP error paths.
	tmp := t.TempDir()
	srcFile := filepath.Join(tmp, "src.bin")
	dstFile := filepath.Join(tmp, "dst.bin")
	_ = os.WriteFile(srcFile, []byte("atomic-copy-payload"), 0o644)
	if err := copyFileAtomic(srcFile, dstFile, 0o644); err != nil {
		t.Fatalf("copyFileAtomic failed: %v", err)
	}
	if got, _ := os.ReadFile(dstFile); string(got) != "atomic-copy-payload" {
		t.Fatalf("copyFileAtomic content = %q", string(got))
	}
	if err := copyFileAtomic(filepath.Join(tmp, "missing"), dstFile, 0o644); err == nil {
		t.Fatal("expected copyFileAtomic error for missing src")
	}
	if sanitizeExtractMode(0) != 0o755 {
		t.Fatal("expected 0o755 for zero mode")
	}

	httpHealth := DefaultCheckHealthHTTP(http.DefaultClient)
	if err := httpHealth(context.Background(), "ftp://bad"); err == nil {
		t.Fatal("expected invalid scheme error")
	}

	// Run errors when ArchiveNameFunc or ResolveTargets omitted, and partial swap rollback.
	fix := newMockFixture(t, "aelion-app", "v3.0.0", "linux", "amd64", map[string][]byte{"a": []byte("1"), "b": []byte("2")})
	if _, err := Run(context.Background(), Options{APIBaseURL: fix.server.URL, HTTPClient: fix.server.Client()}); err == nil {
		t.Fatal("expected error when ArchiveNameFunc is nil")
	}
	if _, err := Run(context.Background(), Options{
		APIBaseURL:      fix.server.URL,
		GOOS:            "linux",
		GOARCH:          "amd64",
		PublicKeyBase64: fix.pubB64,
		ArchiveNameFunc: func(tag, g, a string) string { return ArchiveName("aelion-app", tag, g, a) },
		WantedBinaries:  []string{"a"},
		HTTPClient:      fix.server.Client(),
	}); err == nil {
		t.Fatal("expected error when ResolveTargets is nil")
	}
	targetA := filepath.Join(tmp, "a")
	_ = os.WriteFile(targetA, []byte("orig-a"), 0o755)
	_, err := Run(context.Background(), Options{
		APIBaseURL:      fix.server.URL,
		GOOS:            "linux",
		GOARCH:          "amd64",
		PublicKeyBase64: fix.pubB64,
		NoRestart:       true,
		ArchiveNameFunc: func(tag, g, a string) string { return ArchiveName("aelion-app", tag, g, a) },
		WantedBinaries:  []string{"a", "b"},
		ResolveTargets: func(_ string) ([]BinarySpec, error) {
			return []BinarySpec{
				{ArchiveName: "a", TargetPath: targetA},
				{ArchiveName: "b", TargetPath: filepath.Join(tmp, "nonexistent-dir", "b")},
			}, nil
		},
		HTTPClient: fix.server.Client(),
	})
	if err == nil {
		t.Fatal("expected partial swap error")
	}
	if got, _ := os.ReadFile(targetA); string(got) != "orig-a" {
		t.Fatalf("expected targetA rolled back to orig-a, got %q", string(got))
	}

	// Extra edge-case coverage: NoRestart, nil CheckHealth, missing archive binary, missing SHA256SUMS entry, double-failure rollback, invalid URLs & paths.
	if cmpInt(5, 5) != 0 {
		t.Fatal("cmpInt(5,5) != 0")
	}
	if _, _, err := validateArchiveEntryPath(tmp, ""); !errors.Is(err, ErrUnsafeArchivePath) {
		t.Fatalf("expected ErrUnsafeArchivePath for empty name, got %v", err)
	}
	if _, _, err := validateArchiveEntryPath(tmp, "a\x00b"); !errors.Is(err, ErrUnsafeArchivePath) {
		t.Fatalf("expected ErrUnsafeArchivePath for NUL byte, got %v", err)
	}
	if _, rel, err := validateArchiveEntryPath(tmp, "."); err != nil || rel != "." {
		t.Fatalf("expected dot entry allowed, got rel=%q err=%v", rel, err)
	}
	if _, err := FetchReleaseByTag(context.Background(), http.DefaultClient, "ftp://bad", "org/repo", "v1.0.0"); err == nil {
		t.Fatal("expected invalid base URL error")
	}
	if _, err := downloadBytes(context.Background(), http.DefaultClient, "ftp://bad", "", 10); err == nil {
		t.Fatal("expected invalid URL error")
	}
	if err := downloadToFile(context.Background(), http.DefaultClient, "ftp://bad", "", filepath.Join(tmp, "x"), 10); err == nil {
		t.Fatal("expected invalid URL error")
	}
	if _, err := swapAllTargets([]BinarySpec{{ArchiveName: "missing", TargetPath: targetA}}, map[string]string{}, nil); !errors.Is(err, ErrAssetNotFound) {
		t.Fatalf("expected ErrAssetNotFound, got %v", err)
	}

	// NoRestart + nil CheckHealth success.
	resNoRestart, err := Run(context.Background(), Options{
		APIBaseURL:      fix.server.URL,
		GOOS:            "linux",
		GOARCH:          "amd64",
		PublicKeyBase64: fix.pubB64,
		NoRestart:       true,
		ArchiveNameFunc: func(tag, g, a string) string { return ArchiveName("aelion-app", tag, g, a) },
		WantedBinaries:  []string{"a"},
		ResolveTargets: func(_ string) ([]BinarySpec, error) {
			return []BinarySpec{{ArchiveName: "a", TargetPath: targetA}}, nil
		},
		HTTPClient: fix.server.Client(),
	})
	if err != nil || !resNoRestart.Applied {
		t.Fatalf("NoRestart failed: res=%+v err=%v", resNoRestart, err)
	}

	resNoHealth, err := Run(context.Background(), Options{
		APIBaseURL:      fix.server.URL,
		GOOS:            "linux",
		GOARCH:          "amd64",
		PublicKeyBase64: fix.pubB64,
		ArchiveNameFunc: func(tag, g, a string) string { return ArchiveName("aelion-app", tag, g, a) },
		WantedBinaries:  []string{"a"},
		ResolveTargets: func(_ string) ([]BinarySpec, error) {
			return []BinarySpec{{ArchiveName: "a", TargetPath: targetA}}, nil
		},
		HTTPClient:     fix.server.Client(),
		Restorecon:     func(_ string) error { return nil },
		RestartService: func(_ context.Context, _ string) error { return nil },
	})
	if err != nil || !resNoHealth.Applied {
		t.Fatalf("nil CheckHealth failed: res=%+v err=%v", resNoHealth, err)
	}

	// Missing wanted binary inside archive.
	if _, err := Run(context.Background(), Options{
		APIBaseURL:      fix.server.URL,
		GOOS:            "linux",
		GOARCH:          "amd64",
		PublicKeyBase64: fix.pubB64,
		DryRun:          true,
		ArchiveNameFunc: func(tag, g, a string) string { return ArchiveName("aelion-app", tag, g, a) },
		WantedBinaries:  []string{"nonexistent-bin"},
		HTTPClient:      fix.server.Client(),
	}); !errors.Is(err, ErrAssetNotFound) {
		t.Fatalf("expected ErrAssetNotFound for missing binary inside archive, got %v", err)
	}

	// Both restart AND rollback restart fail (and health check + rollback restart fail).
	if _, err := Run(context.Background(), Options{
		APIBaseURL:      fix.server.URL,
		GOOS:            "linux",
		GOARCH:          "amd64",
		PublicKeyBase64: fix.pubB64,
		ArchiveNameFunc: func(tag, g, a string) string { return ArchiveName("aelion-app", tag, g, a) },
		WantedBinaries:  []string{"a"},
		ResolveTargets: func(_ string) ([]BinarySpec, error) {
			return []BinarySpec{{ArchiveName: "a", TargetPath: targetA}}, nil
		},
		HTTPClient:     fix.server.Client(),
		Restorecon:     func(_ string) error { return nil },
		RestartService: func(_ context.Context, _ string) error { return errors.New("always fails") },
	}); err == nil || !strings.Contains(err.Error(), "rollback also failed") {
		t.Fatalf("expected rollback also failed error, got %v", err)
	}
	var calls int
	if _, err := Run(context.Background(), Options{
		APIBaseURL:      fix.server.URL,
		GOOS:            "linux",
		GOARCH:          "amd64",
		PublicKeyBase64: fix.pubB64,
		HealthTimeout:   20 * time.Millisecond,
		HealthInterval:  5 * time.Millisecond,
		ArchiveNameFunc: func(tag, g, a string) string { return ArchiveName("aelion-app", tag, g, a) },
		WantedBinaries:  []string{"a"},
		ResolveTargets: func(_ string) ([]BinarySpec, error) {
			return []BinarySpec{{ArchiveName: "a", TargetPath: targetA}}, nil
		},
		HTTPClient: fix.server.Client(),
		Restorecon: func(_ string) error { return nil },
		RestartService: func(_ context.Context, _ string) error {
			calls++
			if calls == 2 {
				return errors.New("rollback restart failed")
			}
			return nil
		},
		CheckHealth: func(_ context.Context, _ string) error { return errors.New("bad health") },
	}); !errors.Is(err, ErrHealthCheckFailed) || !strings.Contains(err.Error(), "rollback failed") {
		t.Fatalf("expected ErrHealthCheckFailed rollback failed, got %v", err)
	}

	// Missing entry in SHA256SUMS.
	fix.sumsBody = []byte("0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef  other.tar.gz\n")
	if _, err := Run(context.Background(), Options{
		APIBaseURL:      fix.server.URL,
		GOOS:            "linux",
		GOARCH:          "amd64",
		AllowUnsigned:   true,
		ArchiveNameFunc: func(tag, g, a string) string { return ArchiveName("aelion-app", tag, g, a) },
		WantedBinaries:  []string{"a"},
		HTTPClient:      fix.server.Client(),
	}); !errors.Is(err, ErrChecksumNotFound) {
		t.Fatalf("expected ErrChecksumNotFound, got %v", err)
	}

	// CLI parsing & execution across all output branches.
	var stdout, stderr bytes.Buffer
	if err := ExecuteCLI(context.Background(), []string{"--help"}, CLIRunConfig{
		Parse:  CLIParseConfig{UsageHeader: "Usage:\n", CurrentVersion: "1.0.0", Stderr: &stderr},
		Stdout: &stdout,
	}); err != nil {
		t.Fatalf("help failed: %v", err)
	}
	if err := ExecuteCLI(context.Background(), []string{"--channel", "invalid"}, CLIRunConfig{
		Parse: CLIParseConfig{UsageHeader: "Usage:\n", CurrentVersion: "1.0.0", Stderr: &stderr},
	}); err == nil {
		t.Fatal("expected invalid channel error")
	}

	cases := []struct {
		args []string
		res  Result
		want string
	}{
		{[]string{"--check"}, Result{Channel: ChannelStable, CurrentVersion: "1.0.0", TargetVersion: "v1.1.0", UpdateAvailable: true, ReleaseURL: "https://example.com"}, "Update available"},
		{[]string{"--check"}, Result{Channel: ChannelStable, CurrentVersion: "1.1.0", TargetVersion: "v1.1.0", UpdateAvailable: false}, "Up to date"},
		{[]string{"--dry-run"}, Result{ArchiveName: "a.tar.gz", VerifiedSignature: true, VerifiedChecksum: true, DryRun: true}, "Dry run succeeded"},
		{[]string{"--no-restart"}, Result{TargetVersion: "v1.1.0"}, "Restart manually"},
		{nil, Result{TargetVersion: "v1.1.0"}, "Successfully upgraded"},
	}
	for _, tc := range cases {
		stdout.Reset()
		err := ExecuteCLI(context.Background(), tc.args, CLIRunConfig{
			Parse:       CLIParseConfig{UsageHeader: "Usage:\n", CurrentVersion: "1.0.0", DefaultServiceName: "svc", Stderr: &stderr},
			Subject:     "app",
			RestartHint: "Restart manually",
			Stdout:      &stdout,
			Run: func(_ context.Context, _ Options) (*Result, string, error) {
				cp := tc.res
				return &cp, "backup: /tmp/a.bak", nil
			},
		})
		if err != nil || !strings.Contains(stdout.String(), tc.want) {
			t.Fatalf("args=%v stdout=%q err=%v want substring %q", tc.args, stdout.String(), err, tc.want)
		}
	}
}
