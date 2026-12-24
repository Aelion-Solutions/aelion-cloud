// Package updater implements a pure-stdlib signed release checker and
// self-upgrader for aelion-daemon and daemonctl.
package updater

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"crypto/subtle"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"
)

// ReleasePublicKeyBase64 is the compile-time overridable Ed25519 public key
// (raw 32-byte base64, SPKI DER base64, or PEM) used to verify SHA256SUMS.sig.
// Override at build time via:
//
//	-ldflags "-X github.com/Aelion-Solutions/aelion-cloud/daemon/internal/updater.ReleasePublicKeyBase64=<base64>"
var ReleasePublicKeyBase64 = "nxs46zrzWzGhUhfYgmpK3wUgBXNTp/iYLNUt0JWZmyw="

const (
	DefaultRepo           = "Aelion-Solutions/aelion-cloud"
	DefaultAPIBaseURL     = "https://api.github.com"
	DefaultServiceName    = "aelion-daemon"
	DefaultHealthTimeout  = 15 * time.Second
	DefaultHealthInterval = 500 * time.Millisecond

	maxManifestBytes = 1 * 1024 * 1024   // 1 MiB for SHA256SUMS / sig / JSON
	maxArchiveBytes  = 512 * 1024 * 1024 // 512 MiB cap for release archive download
	maxExtractBytes  = 256 * 1024 * 1024 // 256 MiB cap per extracted binary
)

// Channel identifies a release track.
type Channel string

const (
	ChannelStable  Channel = "stable"
	ChannelRC      Channel = "rc"
	ChannelNightly Channel = "nightly"
)

var (
	ErrNoReleaseFound     = errors.New("no matching release found")
	ErrAssetNotFound      = errors.New("release asset not found")
	ErrMissingPublicKey   = errors.New("release signing public key is not configured")
	ErrMissingSignature   = errors.New("release is missing SHA256SUMS.sig")
	ErrInvalidSignature   = errors.New("invalid Ed25519 signature on SHA256SUMS")
	ErrChecksumNotFound   = errors.New("archive entry missing from SHA256SUMS")
	ErrChecksumMismatch   = errors.New("archive SHA256 checksum mismatch")
	ErrUnsafeArchivePath  = errors.New("archive contains unsafe path or link")
	ErrUnsupportedArchive = errors.New("unsupported archive format")
	ErrHealthCheckFailed  = errors.New("post-upgrade health check failed")
)

var validServiceNamePattern = regexp.MustCompile(`^[a-zA-Z0-9@._-]+$`)

// IsValidServiceName reports whether name is a safe systemd unit name.
func IsValidServiceName(name string) bool {
	return validServiceNamePattern.MatchString(name)
}

// Release is the subset of the GitHub Releases API payload used by the updater.
type Release struct {
	TagName     string  `json:"tag_name"`
	Name        string  `json:"name"`
	HTMLURL     string  `json:"html_url"`
	Draft       bool    `json:"draft"`
	Prerelease  bool    `json:"prerelease"`
	PublishedAt string  `json:"published_at"`
	Assets      []Asset `json:"assets"`
}

// Asset represents a single downloadable file attached to a GitHub Release.
type Asset struct {
	Name               string `json:"name"`
	BrowserDownloadURL string `json:"browser_download_url"`
	Size               int64  `json:"size"`
}

// Options configures a daemon + daemonctl upgrade or check operation.
type Options struct {
	Repo             string
	APIBaseURL       string
	CurrentVersion   string
	Channel          Channel
	Version          string
	CheckOnly        bool
	DryRun           bool
	AllowUnsigned    bool
	NoRestart        bool
	HealthURL        string
	HealthTimeout    time.Duration
	HealthInterval   time.Duration
	ServiceName      string
	PublicKeyBase64  string
	DaemonBinaryPath string
	CtlBinaryPath    string
	GOOS             string
	GOARCH           string
	HTTPClient       *http.Client
	Stdout           io.Writer
	Stderr           io.Writer

	// Optional hooks for testing or host integration.
	Restorecon     func(path string) error
	RestartService func(ctx context.Context, serviceName string) error
	CheckHealth    func(ctx context.Context, healthURL string) error
}

// Result summarizes what Run checked, verified, applied, or rolled back.
type Result struct {
	CurrentVersion    string
	TargetVersion     string
	Channel           Channel
	UpdateAvailable   bool
	ReleaseURL        string
	ArchiveName       string
	VerifiedSignature bool
	VerifiedChecksum  bool
	Applied           bool
	RolledBack        bool
	DaemonBackupPath  string
	CtlBackupPath     string
	DryRun            bool
}

// ParseChannel validates and normalizes a release channel name.
func ParseChannel(raw string) (Channel, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", string(ChannelStable):
		return ChannelStable, nil
	case string(ChannelRC):
		return ChannelRC, nil
	case string(ChannelNightly):
		return ChannelNightly, nil
	default:
		return "", fmt.Errorf("invalid channel %q: must be stable, rc, or nightly", raw)
	}
}

// DetectChannel infers a default release channel from a version string.
func DetectChannel(version string) Channel {
	lower := strings.ToLower(strings.TrimSpace(version))
	switch {
	case strings.Contains(lower, "-nightly"):
		return ChannelNightly
	case strings.Contains(lower, "-rc"):
		return ChannelRC
	default:
		return ChannelStable
	}
}

// NormalizeVersion trims whitespace and a leading "v" prefix.
func NormalizeVersion(v string) string {
	return strings.TrimPrefix(strings.TrimSpace(v), "v")
}

type semver struct {
	major int
	minor int
	patch int
	pre   []string
	valid bool
}

func parseSemver(raw string) semver {
	s := NormalizeVersion(raw)
	if idx := strings.IndexByte(s, '+'); idx >= 0 {
		s = s[:idx]
	}
	var prePart string
	if idx := strings.IndexByte(s, '-'); idx >= 0 {
		prePart = s[idx+1:]
		s = s[:idx]
	}
	parts := strings.Split(s, ".")
	if len(parts) != 3 {
		return semver{}
	}
	maj, err1 := strconv.Atoi(parts[0])
	minVal, err2 := strconv.Atoi(parts[1])
	pat, err3 := strconv.Atoi(parts[2])
	if err1 != nil || err2 != nil || err3 != nil || maj < 0 || minVal < 0 || pat < 0 {
		return semver{}
	}
	var pre []string
	if prePart != "" {
		pre = strings.Split(prePart, ".")
	}
	return semver{major: maj, minor: minVal, patch: pat, pre: pre, valid: true}
}

// CompareSemver compares two version strings per SemVer 2.0.0.
// Returns -1 if a < b, 0 if equal, +1 if a > b.
func CompareSemver(a, b string) int {
	sa := parseSemver(a)
	sb := parseSemver(b)
	if !sa.valid || !sb.valid {
		return strings.Compare(NormalizeVersion(a), NormalizeVersion(b))
	}
	if sa.major != sb.major {
		return cmpInt(sa.major, sb.major)
	}
	if sa.minor != sb.minor {
		return cmpInt(sa.minor, sb.minor)
	}
	if sa.patch != sb.patch {
		return cmpInt(sa.patch, sb.patch)
	}
	if len(sa.pre) == 0 && len(sb.pre) == 0 {
		return 0
	}
	if len(sa.pre) == 0 {
		return 1
	}
	if len(sb.pre) == 0 {
		return -1
	}
	n := len(sa.pre)
	if len(sb.pre) < n {
		n = len(sb.pre)
	}
	for i := 0; i < n; i++ {
		pa, pb := sa.pre[i], sb.pre[i]
		if pa == pb {
			continue
		}
		na, erra := strconv.Atoi(pa)
		nb, errb := strconv.Atoi(pb)
		switch {
		case erra == nil && errb == nil:
			return cmpInt(na, nb)
		case erra == nil:
			return -1
		case errb == nil:
			return 1
		default:
			return strings.Compare(pa, pb)
		}
	}
	return cmpInt(len(sa.pre), len(sb.pre))
}

func cmpInt(a, b int) int {
	if a < b {
		return -1
	}
	if a > b {
		return 1
	}
	return 0
}

// IsNewer returns true when latest is strictly newer than current.
func IsNewer(current, latest string) bool {
	if strings.TrimSpace(latest) == "" {
		return false
	}
	if strings.TrimSpace(current) == "" {
		return true
	}
	return CompareSemver(latest, current) > 0
}

// MatchesChannel reports whether a GitHub release belongs to channel.
func MatchesChannel(rel Release, ch Channel) bool {
	if rel.Draft || strings.TrimSpace(rel.TagName) == "" {
		return false
	}
	lower := strings.ToLower(rel.TagName)
	isNightly := strings.Contains(lower, "-nightly")
	isRC := strings.Contains(lower, "-rc")
	hasPre := strings.Contains(NormalizeVersion(rel.TagName), "-")

	switch ch {
	case ChannelStable:
		return !rel.Prerelease && !hasPre
	case ChannelRC:
		return isRC
	case ChannelNightly:
		return isNightly
	default:
		return false
	}
}

// SelectReleaseForChannel picks the highest-version non-draft release in ch.
func SelectReleaseForChannel(releases []Release, ch Channel) (*Release, error) {
	var best *Release
	for i := range releases {
		rel := releases[i]
		if !MatchesChannel(rel, ch) {
			continue
		}
		if best == nil || CompareSemver(rel.TagName, best.TagName) > 0 {
			copyRel := rel
			best = &copyRel
		}
	}
	if best == nil {
		return nil, fmt.Errorf("%w for channel %q", ErrNoReleaseFound, ch)
	}
	return best, nil
}

// ParsePublicKey parses an Ed25519 public key from raw 32-byte base64,
// SPKI DER base64, or PEM format.
func ParsePublicKey(encoded string) (ed25519.PublicKey, error) {
	trimmed := strings.TrimSpace(encoded)
	if trimmed == "" {
		return nil, ErrMissingPublicKey
	}

	if strings.Contains(trimmed, "-----BEGIN") {
		block, _ := pem.Decode([]byte(trimmed))
		if block == nil {
			return nil, errors.New("invalid PEM public key")
		}
		return parseSPKIKey(block.Bytes)
	}

	compact := strings.Map(func(r rune) rune {
		if r == ' ' || r == '\t' || r == '\r' || r == '\n' {
			return -1
		}
		return r
	}, trimmed)

	raw, err := decodeBase64Flexible(compact)
	if err != nil {
		return nil, fmt.Errorf("decode public key base64: %w", err)
	}
	if len(raw) == ed25519.PublicKeySize {
		return ed25519.PublicKey(raw), nil
	}
	if strings.Contains(string(raw), "-----BEGIN") {
		block, _ := pem.Decode(raw)
		if block == nil {
			return nil, errors.New("invalid base64-wrapped PEM public key")
		}
		return parseSPKIKey(block.Bytes)
	}
	return parseSPKIKey(raw)
}

func parseSPKIKey(der []byte) (ed25519.PublicKey, error) {
	pub, err := x509.ParsePKIXPublicKey(der)
	if err != nil {
		return nil, fmt.Errorf("parse Ed25519 SPKI public key: %w", err)
	}
	edPub, ok := pub.(ed25519.PublicKey)
	if !ok || len(edPub) != ed25519.PublicKeySize {
		return nil, errors.New("public key is not an Ed25519 key")
	}
	return edPub, nil
}

func decodeBase64Flexible(s string) ([]byte, error) {
	if b, err := base64.StdEncoding.DecodeString(s); err == nil {
		return b, nil
	}
	if b, err := base64.RawStdEncoding.DecodeString(s); err == nil {
		return b, nil
	}
	if b, err := base64.URLEncoding.DecodeString(s); err == nil {
		return b, nil
	}
	return base64.RawURLEncoding.DecodeString(s)
}

// DecodeSignature parses a raw 64-byte or base64-encoded Ed25519 signature.
func DecodeSignature(data []byte) ([]byte, error) {
	if len(data) == ed25519.SignatureSize {
		return data, nil
	}
	trimmed := strings.Map(func(r rune) rune {
		if r == ' ' || r == '\t' || r == '\r' || r == '\n' {
			return -1
		}
		return r
	}, string(data))
	decoded, err := decodeBase64Flexible(trimmed)
	if err != nil {
		return nil, fmt.Errorf("%w: decode base64: %v", ErrInvalidSignature, err)
	}
	if len(decoded) != ed25519.SignatureSize {
		return nil, fmt.Errorf("%w: expected %d bytes, got %d", ErrInvalidSignature, ed25519.SignatureSize, len(decoded))
	}
	return decoded, nil
}

// VerifyChecksumsSignature verifies the Ed25519 signature over SHA256SUMS bytes.
func VerifyChecksumsSignature(checksums, sigData []byte, pubKeyEncoded string) error {
	pubKey, err := ParsePublicKey(pubKeyEncoded)
	if err != nil {
		return err
	}
	sig, err := DecodeSignature(sigData)
	if err != nil {
		return err
	}
	if !ed25519.Verify(pubKey, checksums, sig) {
		return ErrInvalidSignature
	}
	return nil
}

// ParseSHA256SUMS parses standard sha256sum lines ("<hex>  <filename>").
func ParseSHA256SUMS(data []byte) (map[string]string, error) {
	entries := make(map[string]string)
	lines := strings.Split(string(data), "\n")
	for _, rawLine := range lines {
		line := strings.TrimSpace(rawLine)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		digest := strings.ToLower(fields[0])
		if len(digest) != 64 {
			continue
		}
		if _, err := hex.DecodeString(digest); err != nil {
			continue
		}
		name := strings.TrimPrefix(fields[1], "*")
		name = strings.TrimPrefix(name, "./")
		entries[name] = digest
	}
	if len(entries) == 0 {
		return nil, errors.New("SHA256SUMS contains no valid entries")
	}
	return entries, nil
}

// VerifyFileSHA256 computes the SHA256 digest of filePath and compares it
// against expectedHex in constant time.
func VerifyFileSHA256(filePath, expectedHex string) error {
	expectedBytes, err := hex.DecodeString(strings.ToLower(strings.TrimSpace(expectedHex)))
	if err != nil || len(expectedBytes) != sha256.Size {
		return fmt.Errorf("%w: malformed expected digest", ErrChecksumMismatch)
	}
	f, err := os.Open(filePath)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()

	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return err
	}
	actual := h.Sum(nil)
	if subtle.ConstantTimeCompare(actual, expectedBytes) != 1 {
		return fmt.Errorf("%w: expected %s, got %s", ErrChecksumMismatch, hex.EncodeToString(expectedBytes), hex.EncodeToString(actual))
	}
	return nil
}

// DaemonArchiveName returns the expected release archive filename for aelion-daemon.
func DaemonArchiveName(tag, goos, goarch string) string {
	ext := ".tar.gz"
	if goos == "windows" {
		ext = ".zip"
	}
	return fmt.Sprintf("aelion-daemon-%s-%s-%s%s", tag, goos, goarch, ext)
}

// DaemonBinaryName returns the daemon binary filename inside a daemon release archive.
func DaemonBinaryName(goos string) string {
	if goos == "windows" {
		return "aelion-daemon.exe"
	}
	return "aelion-daemon"
}

// CtlBinaryName returns the daemonctl binary filename inside a daemon release archive.
func CtlBinaryName(goos string) string {
	if goos == "windows" {
		return "daemonctl.exe"
	}
	return "daemonctl"
}

// ExtractArchive safely extracts a .tar.gz or .zip archive into destDir.
// Every archive entry is validated against path traversal, absolute paths,
// symlinks/hardlinks, and decompression bombs.
func ExtractArchive(archivePath, destDir string, wantedNames ...string) (map[string]string, error) {
	wanted := make(map[string]string, len(wantedNames))
	for _, n := range wantedNames {
		base := filepath.Base(n)
		if base == "" || base == "." || base == ".." || strings.Contains(base, "..") {
			return nil, fmt.Errorf("%w: invalid wanted binary name %q", ErrUnsafeArchivePath, n)
		}
		wanted[base] = base
	}

	lower := strings.ToLower(archivePath)
	switch {
	case strings.HasSuffix(lower, ".tar.gz") || strings.HasSuffix(lower, ".tgz"):
		return extractTarGz(archivePath, destDir, wanted)
	case strings.HasSuffix(lower, ".zip"):
		return extractZip(archivePath, destDir, wanted)
	default:
		return nil, fmt.Errorf("%w: %s", ErrUnsupportedArchive, filepath.Base(archivePath))
	}
}

func validateArchiveEntryPath(absDest, rawName string) (string, string, error) {
	if rawName == "" {
		return "", "", fmt.Errorf("%w: empty entry name", ErrUnsafeArchivePath)
	}
	if strings.ContainsRune(rawName, '\x00') {
		return "", "", fmt.Errorf("%w: NUL byte in %q", ErrUnsafeArchivePath, rawName)
	}
	if strings.HasPrefix(rawName, "/") || strings.HasPrefix(rawName, `\`) || strings.Contains(rawName, ":") {
		return "", "", fmt.Errorf("%w: absolute or drive-qualified path %q", ErrUnsafeArchivePath, rawName)
	}
	if strings.Contains(rawName, "..") {
		return "", "", fmt.Errorf("%w: path traversal sequence in %q", ErrUnsafeArchivePath, rawName)
	}

	normalized := strings.ReplaceAll(rawName, `\`, "/")
	segments := strings.Split(normalized, "/")
	for _, seg := range segments {
		if seg == ".." {
			return "", "", fmt.Errorf("%w: path traversal segment in %q", ErrUnsafeArchivePath, rawName)
		}
	}

	cleanRel := filepath.Clean(filepath.FromSlash(normalized))
	if cleanRel == "." {
		return "", ".", nil
	}
	if filepath.IsAbs(cleanRel) || cleanRel == ".." || strings.HasPrefix(cleanRel, ".."+string(os.PathSeparator)) {
		return "", "", fmt.Errorf("%w: %q escapes destination", ErrUnsafeArchivePath, rawName)
	}

	target := filepath.Join(absDest, cleanRel)
	destPrefix := absDest + string(os.PathSeparator)
	if !strings.HasPrefix(target, destPrefix) {
		return "", "", fmt.Errorf("%w: %q escapes %q", ErrUnsafeArchivePath, rawName, absDest)
	}
	rel, err := filepath.Rel(absDest, target)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
		return "", "", fmt.Errorf("%w: %q escapes %q", ErrUnsafeArchivePath, rawName, absDest)
	}
	return target, cleanRel, nil
}

func extractTarGz(archivePath, destDir string, wanted map[string]string) (map[string]string, error) {
	absDest, err := filepath.Abs(destDir)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(absDest, 0o750); err != nil {
		return nil, err
	}
	root, err := os.OpenRoot(absDest)
	if err != nil {
		return nil, err
	}
	defer func() { _ = root.Close() }()

	f, err := os.Open(archivePath)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()

	gz, err := gzip.NewReader(f)
	if err != nil {
		return nil, fmt.Errorf("open gzip: %w", err)
	}
	defer func() { _ = gz.Close() }()

	tr := tar.NewReader(gz)
	extracted := make(map[string]string)
	destPrefix := absDest + string(os.PathSeparator)

	for {
		hdr, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("read tar entry: %w", err)
		}

		if hdr.Typeflag == tar.TypeSymlink || hdr.Typeflag == tar.TypeLink || hdr.FileInfo().Mode()&os.ModeSymlink != 0 {
			return nil, fmt.Errorf("%w: link entry %q is not allowed", ErrUnsafeArchivePath, hdr.Name)
		}
		if hdr.Typeflag != tar.TypeReg && hdr.Typeflag != tar.TypeDir {
			return nil, fmt.Errorf("%w: unsupported tar entry type %q for %q", ErrUnsafeArchivePath, hdr.Typeflag, hdr.Name)
		}
		if strings.Contains(hdr.Name, "..") {
			return nil, fmt.Errorf("%w: path traversal in %q", ErrUnsafeArchivePath, hdr.Name)
		}

		target, cleanRel, err := validateArchiveEntryPath(absDest, hdr.Name)
		if err != nil {
			return nil, err
		}
		if hdr.Typeflag == tar.TypeDir || cleanRel == "." {
			continue
		}
		if !strings.HasPrefix(target, destPrefix) {
			return nil, fmt.Errorf("%w: %q escapes %q", ErrUnsafeArchivePath, hdr.Name, destDir)
		}

		base := filepath.Base(cleanRel)
		relOut := cleanRel
		if len(wanted) > 0 {
			safeName, ok := wanted[base]
			if !ok {
				continue
			}
			relOut = safeName
			target = filepath.Join(absDest, safeName)
		}

		if err := writeLimitedFileInRoot(root, relOut, tr, sanitizeExtractMode(hdr.FileInfo().Mode())); err != nil {
			return nil, err
		}
		extracted[base] = target
	}
	return extracted, nil
}

func extractZip(archivePath, destDir string, wanted map[string]string) (map[string]string, error) {
	absDest, err := filepath.Abs(destDir)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(absDest, 0o750); err != nil {
		return nil, err
	}
	root, err := os.OpenRoot(absDest)
	if err != nil {
		return nil, err
	}
	defer func() { _ = root.Close() }()

	zr, err := zip.OpenReader(archivePath)
	if err != nil {
		return nil, fmt.Errorf("open zip: %w", err)
	}
	defer func() { _ = zr.Close() }()

	extracted := make(map[string]string)
	destPrefix := absDest + string(os.PathSeparator)

	for _, zf := range zr.File {
		if zf.Mode()&os.ModeSymlink != 0 {
			return nil, fmt.Errorf("%w: symlink entry %q is not allowed", ErrUnsafeArchivePath, zf.Name)
		}
		if strings.Contains(zf.Name, "..") {
			return nil, fmt.Errorf("%w: path traversal in %q", ErrUnsafeArchivePath, zf.Name)
		}
		target, cleanRel, err := validateArchiveEntryPath(absDest, zf.Name)
		if err != nil {
			return nil, err
		}
		if zf.FileInfo().IsDir() || cleanRel == "." {
			continue
		}
		if !strings.HasPrefix(target, destPrefix) {
			return nil, fmt.Errorf("%w: %q escapes %q", ErrUnsafeArchivePath, zf.Name, destDir)
		}

		base := filepath.Base(cleanRel)
		relOut := cleanRel
		if len(wanted) > 0 {
			safeName, ok := wanted[base]
			if !ok {
				continue
			}
			relOut = safeName
			target = filepath.Join(absDest, safeName)
		}

		rc, err := zf.Open()
		if err != nil {
			return nil, fmt.Errorf("open zip entry %q: %w", zf.Name, err)
		}
		writeErr := writeLimitedFileInRoot(root, relOut, rc, sanitizeExtractMode(zf.Mode()))
		_ = rc.Close()
		if writeErr != nil {
			return nil, writeErr
		}
		extracted[base] = target
	}
	return extracted, nil
}

func sanitizeExtractMode(m os.FileMode) os.FileMode {
	perm := m.Perm()
	if perm == 0 {
		return 0o755
	}
	return perm & 0o755
}

func writeLimitedFileInRoot(root *os.Root, relPath string, r io.Reader, perm os.FileMode) error {
	clean := filepath.Clean(relPath)
	if strings.Contains(clean, "..") || filepath.IsAbs(clean) {
		return fmt.Errorf("%w: invalid relative path %q", ErrUnsafeArchivePath, relPath)
	}
	if dir := filepath.Dir(clean); dir != "." {
		if err := root.MkdirAll(dir, 0o750); err != nil {
			return err
		}
	}
	out, err := root.OpenFile(clean, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, perm)
	if err != nil {
		return err
	}
	n, copyErr := io.Copy(out, io.LimitReader(r, maxExtractBytes+1))
	closeErr := out.Close()
	if copyErr != nil {
		_ = root.Remove(clean)
		return copyErr
	}
	if closeErr != nil {
		_ = root.Remove(clean)
		return closeErr
	}
	if n > maxExtractBytes {
		_ = root.Remove(clean)
		return fmt.Errorf("%w: extracted entry exceeds %d bytes", ErrUnsafeArchivePath, maxExtractBytes)
	}
	return nil
}

// FetchReleases lists releases from the GitHub Releases API.
func FetchReleases(ctx context.Context, client *http.Client, apiBaseURL, repo string) ([]Release, error) {
	if client == nil {
		client = &http.Client{Timeout: 30 * time.Second}
	}
	base := strings.TrimRight(firstNonEmpty(apiBaseURL, DefaultAPIBaseURL), "/")
	if err := validateHTTPURL(base); err != nil {
		return nil, err
	}
	endpoint := fmt.Sprintf("%s/repos/%s/releases?per_page=30", base, firstNonEmpty(repo, DefaultRepo))
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "aelion-daemon-updater")

	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return nil, fmt.Errorf("github releases API returned HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}

	var releases []Release
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxManifestBytes)).Decode(&releases); err != nil {
		return nil, fmt.Errorf("decode releases response: %w", err)
	}
	return releases, nil
}

// FetchReleaseByTag fetches a specific release tag from the GitHub Releases API.
func FetchReleaseByTag(ctx context.Context, client *http.Client, apiBaseURL, repo, tag string) (*Release, error) {
	if client == nil {
		client = &http.Client{Timeout: 30 * time.Second}
	}
	base := strings.TrimRight(firstNonEmpty(apiBaseURL, DefaultAPIBaseURL), "/")
	if err := validateHTTPURL(base); err != nil {
		return nil, err
	}
	tag = strings.TrimSpace(tag)
	if tag == "" {
		return nil, errors.New("version tag is empty")
	}

	candidates := []string{tag}
	if !strings.HasPrefix(tag, "v") {
		candidates = append(candidates, "v"+tag)
	}

	var lastErr error
	for _, candidate := range candidates {
		endpoint := fmt.Sprintf("%s/repos/%s/releases/tags/%s", base, firstNonEmpty(repo, DefaultRepo), url.PathEscape(candidate))
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("Accept", "application/vnd.github+json")
		req.Header.Set("User-Agent", "aelion-daemon-updater")

		resp, err := client.Do(req)
		if err != nil {
			return nil, err
		}
		if resp.StatusCode == http.StatusOK {
			var rel Release
			decErr := json.NewDecoder(io.LimitReader(resp.Body, maxManifestBytes)).Decode(&rel)
			_ = resp.Body.Close()
			if decErr != nil {
				return nil, fmt.Errorf("decode release response: %w", decErr)
			}
			return &rel, nil
		}
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		_ = resp.Body.Close()
		lastErr = fmt.Errorf("%w: tag %q (HTTP %d: %s)", ErrNoReleaseFound, candidate, resp.StatusCode, strings.TrimSpace(string(body)))
	}
	return nil, lastErr
}

func validateHTTPURL(raw string) error {
	u, err := url.Parse(raw)
	if err != nil {
		return fmt.Errorf("invalid URL %q: %w", raw, err)
	}
	if u.Scheme != "https" && u.Scheme != "http" {
		return fmt.Errorf("unsupported URL scheme %q", u.Scheme)
	}
	if u.Host == "" {
		return fmt.Errorf("missing host in URL %q", raw)
	}
	return nil
}

func findAsset(rel *Release, name string) (Asset, bool) {
	for _, a := range rel.Assets {
		if a.Name == name {
			return a, true
		}
	}
	return Asset{}, false
}

func downloadBytes(ctx context.Context, client *http.Client, rawURL string, maxBytes int64) ([]byte, error) {
	if err := validateHTTPURL(rawURL); err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "aelion-daemon-updater")

	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("download %s: HTTP %d", rawURL, resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxBytes+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > maxBytes {
		return nil, fmt.Errorf("download %s exceeded %d bytes", rawURL, maxBytes)
	}
	return data, nil
}

func downloadToFile(ctx context.Context, client *http.Client, rawURL, destPath string, maxBytes int64) error {
	if err := validateHTTPURL(rawURL); err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "aelion-daemon-updater")

	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("download %s: HTTP %d", rawURL, resp.StatusCode)
	}

	out, err := os.OpenFile(destPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	n, copyErr := io.Copy(out, io.LimitReader(resp.Body, maxBytes+1))
	closeErr := out.Close()
	if copyErr != nil {
		_ = os.Remove(destPath)
		return copyErr
	}
	if closeErr != nil {
		_ = os.Remove(destPath)
		return closeErr
	}
	if n > maxBytes {
		_ = os.Remove(destPath)
		return fmt.Errorf("download %s exceeded %d bytes", rawURL, maxBytes)
	}
	return nil
}

// Run executes a check, dry-run, or full signed upgrade of both aelion-daemon
// and daemonctl from the aelion-daemon release archive.
func Run(ctx context.Context, opts Options) (*Result, error) {
	if opts.Stdout == nil {
		opts.Stdout = os.Stdout
	}
	if opts.Stderr == nil {
		opts.Stderr = os.Stderr
	}
	if opts.HTTPClient == nil {
		opts.HTTPClient = &http.Client{Timeout: 2 * time.Minute}
	}
	if opts.Repo == "" {
		opts.Repo = DefaultRepo
	}
	if opts.APIBaseURL == "" {
		opts.APIBaseURL = firstNonEmpty(os.Getenv("AELION_UPDATE_API_BASE"), DefaultAPIBaseURL)
	}
	if opts.Channel == "" {
		opts.Channel = DetectChannel(opts.CurrentVersion)
	}
	if opts.GOOS == "" {
		opts.GOOS = runtime.GOOS
	}
	if opts.GOARCH == "" {
		opts.GOARCH = runtime.GOARCH
	}
	if opts.ServiceName == "" {
		opts.ServiceName = DefaultServiceName
	}
	if opts.HealthTimeout <= 0 {
		opts.HealthTimeout = DefaultHealthTimeout
	}
	if opts.HealthInterval <= 0 {
		opts.HealthInterval = DefaultHealthInterval
	}
	if opts.Restorecon == nil {
		opts.Restorecon = defaultRestorecon
	}
	if opts.RestartService == nil {
		opts.RestartService = defaultRestartService
	}
	if opts.CheckHealth == nil && opts.HealthURL != "" {
		opts.CheckHealth = defaultCheckHealthHTTP(opts.HTTPClient)
	}

	var rel *Release
	var err error
	if strings.TrimSpace(opts.Version) != "" {
		rel, err = FetchReleaseByTag(ctx, opts.HTTPClient, opts.APIBaseURL, opts.Repo, opts.Version)
	} else {
		var releases []Release
		releases, err = FetchReleases(ctx, opts.HTTPClient, opts.APIBaseURL, opts.Repo)
		if err == nil {
			rel, err = SelectReleaseForChannel(releases, opts.Channel)
		}
	}
	if err != nil {
		return nil, err
	}

	res := &Result{
		CurrentVersion:  opts.CurrentVersion,
		TargetVersion:   rel.TagName,
		Channel:         opts.Channel,
		UpdateAvailable: IsNewer(opts.CurrentVersion, rel.TagName),
		ReleaseURL:      rel.HTMLURL,
		DryRun:          opts.DryRun,
	}

	if opts.CheckOnly {
		return res, nil
	}

	archiveName := DaemonArchiveName(rel.TagName, opts.GOOS, opts.GOARCH)
	res.ArchiveName = archiveName

	archiveAsset, ok := findAsset(rel, archiveName)
	if !ok {
		return res, fmt.Errorf("%w: %s", ErrAssetNotFound, archiveName)
	}
	sumsAsset, ok := findAsset(rel, "SHA256SUMS")
	if !ok {
		return res, fmt.Errorf("%w: SHA256SUMS", ErrAssetNotFound)
	}

	sumsBytes, err := downloadBytes(ctx, opts.HTTPClient, sumsAsset.BrowserDownloadURL, maxManifestBytes)
	if err != nil {
		return res, fmt.Errorf("download SHA256SUMS: %w", err)
	}

	if opts.AllowUnsigned {
		_, _ = fmt.Fprintf(opts.Stderr, "warning: Ed25519 signature verification bypassed via --allow-unsigned\n")
	} else {
		pubKey := firstNonEmpty(opts.PublicKeyBase64, ReleasePublicKeyBase64, os.Getenv("AELION_RELEASE_PUBLIC_KEY"))
		if pubKey == "" {
			return res, fmt.Errorf("%w (pass --allow-unsigned to bypass signature verification)", ErrMissingPublicKey)
		}
		sigAsset, hasSig := findAsset(rel, "SHA256SUMS.sig")
		if !hasSig {
			return res, fmt.Errorf("%w (pass --allow-unsigned to bypass signature verification)", ErrMissingSignature)
		}
		sigBytes, err := downloadBytes(ctx, opts.HTTPClient, sigAsset.BrowserDownloadURL, maxManifestBytes)
		if err != nil {
			return res, fmt.Errorf("download SHA256SUMS.sig: %w", err)
		}
		if err := VerifyChecksumsSignature(sumsBytes, sigBytes, pubKey); err != nil {
			return res, err
		}
		res.VerifiedSignature = true
	}

	checksums, err := ParseSHA256SUMS(sumsBytes)
	if err != nil {
		return res, err
	}
	expectedHash, ok := checksums[archiveName]
	if !ok {
		return res, fmt.Errorf("%w: %s", ErrChecksumNotFound, archiveName)
	}

	workDir, err := os.MkdirTemp("", "aelion-daemon-upgrade-*")
	if err != nil {
		return res, fmt.Errorf("create temp workspace: %w", err)
	}
	defer func() { _ = os.RemoveAll(workDir) }()

	archivePath := filepath.Join(workDir, archiveName)
	if err := downloadToFile(ctx, opts.HTTPClient, archiveAsset.BrowserDownloadURL, archivePath, maxArchiveBytes); err != nil {
		return res, fmt.Errorf("download %s: %w", archiveName, err)
	}

	// ALWAYS verify SHA256 against SHA256SUMS, even with --allow-unsigned.
	if err := VerifyFileSHA256(archivePath, expectedHash); err != nil {
		return res, err
	}
	res.VerifiedChecksum = true

	extractDir := filepath.Join(workDir, "extract")
	daemonName := DaemonBinaryName(opts.GOOS)
	ctlName := CtlBinaryName(opts.GOOS)
	extracted, err := ExtractArchive(archivePath, extractDir, daemonName, ctlName)
	if err != nil {
		return res, err
	}
	newDaemonPath, ok := extracted[daemonName]
	if !ok {
		return res, fmt.Errorf("%w: binary %s missing inside %s", ErrAssetNotFound, daemonName, archiveName)
	}
	newCtlPath, ok := extracted[ctlName]
	if !ok {
		return res, fmt.Errorf("%w: binary %s missing inside %s", ErrAssetNotFound, ctlName, archiveName)
	}

	if opts.DryRun {
		return res, nil
	}

	ctlTarget := opts.CtlBinaryPath
	if ctlTarget == "" {
		exe, err := os.Executable()
		if err != nil {
			return res, fmt.Errorf("resolve daemonctl executable path: %w", err)
		}
		if resolved, err := filepath.EvalSymlinks(exe); err == nil {
			exe = resolved
		}
		ctlTarget = exe
	}
	daemonTarget := opts.DaemonBinaryPath
	if daemonTarget == "" {
		daemonTarget = filepath.Join(filepath.Dir(ctlTarget), daemonName)
	}

	daemonBackup, err := swapBinaryAtomic(daemonTarget, newDaemonPath, opts.Restorecon)
	if err != nil {
		return res, fmt.Errorf("replace %s: %w", daemonTarget, err)
	}
	res.DaemonBackupPath = daemonBackup

	ctlBackup, err := swapBinaryAtomic(ctlTarget, newCtlPath, opts.Restorecon)
	if err != nil {
		_ = rollbackBinary(daemonTarget, daemonBackup, opts.Restorecon)
		return res, fmt.Errorf("replace %s (rolled back %s): %w", ctlTarget, daemonTarget, err)
	}
	res.CtlBackupPath = ctlBackup
	res.Applied = true

	if opts.NoRestart {
		return res, nil
	}

	rollbackBoth := func() error {
		err1 := rollbackBinary(daemonTarget, daemonBackup, opts.Restorecon)
		err2 := rollbackBinary(ctlTarget, ctlBackup, opts.Restorecon)
		err3 := opts.RestartService(ctx, opts.ServiceName)
		return errors.Join(err1, err2, err3)
	}

	if err := opts.RestartService(ctx, opts.ServiceName); err != nil {
		rbErr := rollbackBoth()
		res.Applied = false
		res.RolledBack = rbErr == nil
		if rbErr != nil {
			return res, fmt.Errorf("restart service %s failed: %v; rollback also failed: %w", opts.ServiceName, err, rbErr)
		}
		return res, fmt.Errorf("restart service %s failed (rolled back both binaries): %w", opts.ServiceName, err)
	}

	if opts.CheckHealth != nil {
		if err := pollHealth(ctx, opts.HealthURL, opts.HealthTimeout, opts.HealthInterval, opts.CheckHealth); err != nil {
			rbErr := rollbackBoth()
			res.Applied = false
			res.RolledBack = rbErr == nil
			if rbErr != nil {
				return res, fmt.Errorf("%w: %v; rollback failed: %v", ErrHealthCheckFailed, err, rbErr)
			}
			return res, fmt.Errorf("%w (rolled back both binaries): %v", ErrHealthCheckFailed, err)
		}
	}

	return res, nil
}

func swapBinaryAtomic(targetPath, newBinaryPath string, restorecon func(string) error) (string, error) {
	perm := os.FileMode(0o755)
	hadExisting := false
	if st, err := os.Stat(targetPath); err == nil {
		hadExisting = true
		if st.Mode().Perm() != 0 {
			perm = st.Mode().Perm()
		}
	}

	dir := filepath.Dir(targetPath)
	base := filepath.Base(targetPath)
	staged, err := os.CreateTemp(dir, "."+base+".new-*")
	if err != nil {
		return "", fmt.Errorf("create staged file in %s: %w", dir, err)
	}
	stagedPath := staged.Name()
	cleanupStaged := true
	defer func() {
		if cleanupStaged {
			_ = os.Remove(stagedPath)
		}
	}()

	src, err := os.Open(newBinaryPath)
	if err != nil {
		_ = staged.Close()
		return "", err
	}
	if _, err := io.Copy(staged, src); err != nil {
		_ = src.Close()
		_ = staged.Close()
		return "", err
	}
	_ = src.Close()
	if err := staged.Chmod(perm); err != nil {
		_ = staged.Close()
		return "", err
	}
	if err := staged.Sync(); err != nil {
		_ = staged.Close()
		return "", err
	}
	if err := staged.Close(); err != nil {
		return "", err
	}

	backupPath := targetPath + ".bak"
	if runtime.GOOS == "windows" {
		if hadExisting {
			_ = os.Remove(backupPath)
			if err := os.Rename(targetPath, backupPath); err != nil {
				return "", fmt.Errorf("backup existing binary: %w", err)
			}
		}
		if err := os.Rename(stagedPath, targetPath); err != nil {
			if hadExisting {
				_ = os.Rename(backupPath, targetPath)
			}
			return "", fmt.Errorf("move staged binary into place: %w", err)
		}
		cleanupStaged = false
	} else {
		if hadExisting {
			if err := copyFileAtomic(targetPath, backupPath, perm); err != nil {
				return "", fmt.Errorf("backup existing binary to %s: %w", backupPath, err)
			}
		}
		if err := os.Rename(stagedPath, targetPath); err != nil {
			return "", fmt.Errorf("atomic rename into place: %w", err)
		}
		cleanupStaged = false
	}

	if restorecon != nil {
		_ = restorecon(targetPath)
	}
	return backupPath, nil
}

func copyFileAtomic(srcPath, dstPath string, perm os.FileMode) error {
	dir := filepath.Dir(dstPath)
	tmp, err := os.CreateTemp(dir, "."+filepath.Base(dstPath)+".tmp-*")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()

	src, err := os.Open(srcPath)
	if err != nil {
		_ = tmp.Close()
		return err
	}
	if _, err := io.Copy(tmp, src); err != nil {
		_ = src.Close()
		_ = tmp.Close()
		return err
	}
	_ = src.Close()
	if err := tmp.Chmod(perm); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpPath, dstPath); err != nil {
		return err
	}
	cleanup = false
	return nil
}

func rollbackBinary(targetPath, backupPath string, restorecon func(string) error) error {
	st, err := os.Stat(backupPath)
	if err != nil {
		return fmt.Errorf("backup binary %s unavailable: %w", backupPath, err)
	}
	perm := st.Mode().Perm()
	if perm == 0 {
		perm = 0o755
	}

	if runtime.GOOS == "windows" {
		failedPath := targetPath + ".failed"
		_ = os.Remove(failedPath)
		if _, err := os.Stat(targetPath); err == nil {
			if err := os.Rename(targetPath, failedPath); err != nil {
				return fmt.Errorf("move failed binary aside: %w", err)
			}
		}
		if err := os.Rename(backupPath, targetPath); err != nil {
			return fmt.Errorf("restore backup binary: %w", err)
		}
		_ = os.Remove(failedPath)
	} else {
		if err := copyFileAtomic(backupPath, targetPath, perm); err != nil {
			return fmt.Errorf("restore backup binary: %w", err)
		}
	}

	if restorecon != nil {
		_ = restorecon(targetPath)
	}
	return nil
}

func pollHealth(
	ctx context.Context,
	healthURL string,
	timeout, interval time.Duration,
	check func(context.Context, string) error,
) error {
	deadline := time.Now().Add(timeout)
	var lastErr error
	for {
		checkCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
		err := check(checkCtx, healthURL)
		cancel()
		if err == nil {
			return nil
		}
		lastErr = err
		if time.Now().After(deadline) {
			return fmt.Errorf("health check failed after %s: %w", timeout, lastErr)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(interval):
		}
	}
}

func defaultCheckHealthHTTP(client *http.Client) func(context.Context, string) error {
	return func(ctx context.Context, healthURL string) error {
		if err := validateHTTPURL(healthURL); err != nil {
			return err
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, healthURL, nil)
		if err != nil {
			return err
		}
		resp, err := client.Do(req)
		if err != nil {
			return err
		}
		defer func() { _ = resp.Body.Close() }()
		if resp.StatusCode != http.StatusOK {
			return fmt.Errorf("HTTP %d", resp.StatusCode)
		}
		return nil
	}
}

func defaultRestorecon(path string) error {
	if runtime.GOOS != "linux" {
		return nil
	}
	restoreconBin, err := exec.LookPath("restorecon")
	if err != nil {
		return nil
	}
	cmd := exec.Command(restoreconBin, "-F", path)
	return cmd.Run()
}

func defaultRestartService(ctx context.Context, serviceName string) error {
	if !validServiceNamePattern.MatchString(serviceName) {
		return fmt.Errorf("invalid service name %q", serviceName)
	}
	if runtime.GOOS == "linux" {
		systemctl, err := exec.LookPath("systemctl")
		if err != nil {
			return fmt.Errorf("systemctl not found (re-run with --no-restart to skip service restart)")
		}
		cmd := exec.CommandContext(ctx, systemctl, "restart", serviceName)
		out, err := cmd.CombinedOutput()
		if err != nil {
			return fmt.Errorf("systemctl restart %s: %w: %s", serviceName, err, strings.TrimSpace(string(out)))
		}
		return nil
	}
	return fmt.Errorf("automatic service restart is only supported on Linux systemd (re-run with --no-restart)")
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if s := strings.TrimSpace(v); s != "" {
			return s
		}
	}
	return ""
}
