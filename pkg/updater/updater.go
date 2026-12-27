// Package updater implements a pure-stdlib signed release checker and
// atomic binary self-upgrader shared by aelion-panel and aelion-daemon.
package updater

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"crypto/subtle"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"
)

// ReleasePublicKeyBase64 is the compile-time overridable Ed25519 public key
// (raw 32-byte base64, SPKI DER base64, or PEM) used to verify SHA256SUMS.sig.
// Override at build time via:
//
//	-ldflags "-X github.com/Aelion-Solutions/aelion-cloud/pkg/updater.ReleasePublicKeyBase64=<base64>"
var ReleasePublicKeyBase64 = "nxs46zrzWzGhUhfYgmpK3wUgBXNTp/iYLNUt0JWZmyw="

// AllowInsecureLoopbackForTests permits plain http:// URLs strictly on loopback
// hosts (127.0.0.1, ::1, localhost) ONLY while running under `go test`
// (testing.Testing() == true). It has zero effect in production binaries.
var AllowInsecureLoopbackForTests bool

const (
	DefaultRepo            = "Aelion-Solutions/aelion-cloud"
	DefaultAPIBaseURL      = "https://api.github.com"
	DefaultUserAgent       = "aelion-updater"
	DefaultHealthTimeout   = 15 * time.Second
	DefaultHealthInterval  = 500 * time.Millisecond
	rollbackRestartTimeout = 105 * time.Second
	maxUpdaterRedirects    = 10

	checksumsAssetName    = "SHA256SUMS"
	checksumsSigAssetName = "SHA256SUMS.sig"
	githubAcceptHeader    = "application/vnd.github+json"
	osWindows             = "windows"
	osLinux               = "linux"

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
	ErrNoReleaseFound      = errors.New("no matching release found")
	ErrAssetNotFound       = errors.New("release asset not found")
	ErrMissingPublicKey    = errors.New("release signing public key is not configured")
	ErrMissingSignature    = errors.New("release is missing SHA256SUMS.sig")
	ErrInvalidSignature    = errors.New("invalid Ed25519 signature on SHA256SUMS")
	ErrChecksumNotFound    = errors.New("archive entry missing from SHA256SUMS")
	ErrChecksumMismatch    = errors.New("archive SHA256 checksum mismatch")
	ErrUnsafeArchivePath   = errors.New("archive contains unsafe path or link")
	ErrUnsupportedArchive  = errors.New("unsupported archive format")
	ErrHealthCheckFailed   = errors.New("post-upgrade health check failed")
	ErrDowngradeNotAllowed = errors.New("refusing to downgrade release without AllowDowngrade")
	ErrInvalidRepo         = errors.New("invalid repository format")
	ErrInvalidReleaseTag   = errors.New("invalid release tag or asset name")
)

var (
	validServiceNamePattern = regexp.MustCompile(`^[a-zA-Z0-9@._-]+$`)
	validRepoPattern        = regexp.MustCompile(`^[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+$`)
)

// ValidateRepo verifies repo matches strict owner/repo syntax without traversal.
func ValidateRepo(repo string) error {
	r := strings.TrimSpace(repo)
	if !validRepoPattern.MatchString(r) || strings.Contains(r, "..") {
		return fmt.Errorf("%w: %q", ErrInvalidRepo, repo)
	}
	return nil
}

func isSafeReleaseSegment(name string) bool {
	s := strings.TrimSpace(name)
	if s == "" || len(s) > 255 || s == "." || s == ".." || strings.Contains(s, "..") {
		return false
	}
	return !strings.ContainsAny(s, `/\`+"\x00")
}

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

// BinarySpec maps a binary entry inside the release archive to its on-disk target path.
type BinarySpec struct {
	ArchiveName string
	TargetPath  string
}

// Options configures a signed release check, dry-run, or atomic upgrade.
type Options struct {
	Repo           string
	APIBaseURL     string
	UserAgent      string
	TempDirPrefix  string
	CurrentVersion string
	Channel        Channel
	Version        string
	CheckOnly      bool
	DryRun         bool
	AllowUnsigned  bool
	AllowDowngrade bool
	NoRestart      bool
	// AllowInsecureLoopback permits plain http:// URLs strictly on loopback hosts
	// (127.0.0.1, ::1, localhost) and ONLY when running under `go test`.
	AllowInsecureLoopback bool
	HealthURL             string
	HealthTLSServerName   string
	HealthTimeout         time.Duration
	HealthInterval        time.Duration
	ServiceName           string
	PublicKeyBase64       string
	GOOS                  string
	GOARCH                string
	ArchiveNameFunc       func(tag, goos, goarch string) string
	WantedBinaries        []string
	ResolveTargets        func(goos string) ([]BinarySpec, error)
	HTTPClient            *http.Client
	Stdout                io.Writer
	Stderr                io.Writer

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
	RestartSkipped    bool
	BackupPaths       map[string]string
	DryRun            bool
}

// ArchiveName formats a release archive filename for prefix, tag, goos, and goarch.
func ArchiveName(prefix, tag, goos, goarch string) string {
	ext := ".tar.gz"
	if goos == osWindows {
		ext = ".zip"
	}
	return fmt.Sprintf("%s-%s-%s-%s%s", prefix, tag, goos, goarch, ext)
}

// BinaryName appends ".exe" when goos is Windows.
func BinaryName(base, goos string) string {
	if goos == osWindows {
		return base + ".exe"
	}
	return base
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

// IsValidSemver reports whether raw parses as a valid SemVer 2.0.0 version.
func IsValidSemver(raw string) bool {
	return parseSemver(raw).valid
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
	return comparePrerelease(sa.pre, sb.pre)
}

func comparePrerelease(a, b []string) int {
	if len(a) == 0 && len(b) == 0 {
		return 0
	}
	if len(a) == 0 {
		return 1
	}
	if len(b) == 0 {
		return -1
	}
	limit := min(len(a), len(b))
	for i := range limit {
		if a[i] == b[i] {
			continue
		}
		return comparePreIdentifier(a[i], b[i])
	}
	return cmpInt(len(a), len(b))
}

func comparePreIdentifier(pa, pb string) int {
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
	hasPre := strings.Contains(NormalizeVersion(rel.TagName), "-")

	switch ch {
	case ChannelStable:
		return !rel.Prerelease && !hasPre
	case ChannelRC:
		return strings.Contains(lower, "-rc")
	case ChannelNightly:
		return strings.Contains(lower, "-nightly")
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
		return parsePEMKey([]byte(trimmed), "invalid PEM public key")
	}

	raw, err := decodeBase64Flexible(stripWhitespace(trimmed))
	if err != nil {
		return nil, fmt.Errorf("decode public key base64: %w", err)
	}
	if len(raw) == ed25519.PublicKeySize {
		return ed25519.PublicKey(raw), nil
	}
	if strings.Contains(string(raw), "-----BEGIN") {
		return parsePEMKey(raw, "invalid base64-wrapped PEM public key")
	}
	return parseSPKIKey(raw)
}

func parsePEMKey(data []byte, errMsg string) (ed25519.PublicKey, error) {
	block, _ := pem.Decode(data)
	if block == nil {
		return nil, errors.New(errMsg)
	}
	return parseSPKIKey(block.Bytes)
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

func stripWhitespace(s string) string {
	return strings.Map(func(r rune) rune {
		if r == ' ' || r == '\t' || r == '\r' || r == '\n' {
			return -1
		}
		return r
	}, s)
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
	decoded, err := decodeBase64Flexible(stripWhitespace(string(data)))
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
	for _, rawLine := range strings.Split(string(data), "\n") {
		name, digest, ok := parseChecksumLine(rawLine)
		if ok {
			entries[name] = digest
		}
	}
	if len(entries) == 0 {
		return nil, errors.New("SHA256SUMS contains no valid entries")
	}
	return entries, nil
}

func parseChecksumLine(rawLine string) (string, string, bool) {
	line := strings.TrimSpace(rawLine)
	if line == "" || strings.HasPrefix(line, "#") {
		return "", "", false
	}
	fields := strings.Fields(line)
	if len(fields) < 2 {
		return "", "", false
	}
	digest := strings.ToLower(fields[0])
	if len(digest) != 64 {
		return "", "", false
	}
	if _, err := hex.DecodeString(digest); err != nil {
		return "", "", false
	}
	name := strings.TrimPrefix(strings.TrimPrefix(fields[1], "*"), "./")
	return name, digest, true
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

// ExtractArchive safely extracts a .tar.gz or .zip archive into destDir.
// Every archive entry is validated against path traversal, absolute paths,
// symlinks/hardlinks, and decompression bombs. If wantedNames is non-empty,
// only regular files whose base name matches one of wantedNames are written
// to disk (while still inspecting all entries for unsafe paths/links).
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

func openExtractRoot(destDir string) (*os.Root, string, error) {
	absDest, err := filepath.Abs(destDir)
	if err != nil {
		return nil, "", err
	}
	if err := os.MkdirAll(absDest, 0o750); err != nil {
		return nil, "", err
	}
	root, err := os.OpenRoot(absDest)
	if err != nil {
		return nil, "", err
	}
	return root, absDest, nil
}

func validateArchiveEntryPath(absDest, rawName string) (string, string, error) {
	if rawName == "" || strings.ContainsRune(rawName, '\x00') {
		return "", "", fmt.Errorf("%w: invalid entry name %q", ErrUnsafeArchivePath, rawName)
	}
	if strings.HasPrefix(rawName, "/") || strings.HasPrefix(rawName, `\`) || strings.Contains(rawName, ":") {
		return "", "", fmt.Errorf("%w: absolute or drive-qualified path %q", ErrUnsafeArchivePath, rawName)
	}
	if strings.Contains(rawName, "..") {
		return "", "", fmt.Errorf("%w: path traversal sequence in %q", ErrUnsafeArchivePath, rawName)
	}

	normalized := strings.ReplaceAll(rawName, `\`, "/")
	cleanRel := filepath.Clean(filepath.FromSlash(normalized))
	if cleanRel == "." {
		return "", ".", nil
	}
	if filepath.IsAbs(cleanRel) || cleanRel == ".." || strings.HasPrefix(cleanRel, ".."+string(os.PathSeparator)) {
		return "", "", fmt.Errorf("%w: %q escapes destination", ErrUnsafeArchivePath, rawName)
	}

	target := filepath.Join(absDest, cleanRel)
	if err := verifyContainedPath(absDest, target, rawName); err != nil {
		return "", "", err
	}
	return target, cleanRel, nil
}

func verifyContainedPath(absDest, target, rawName string) error {
	destPrefix := absDest + string(os.PathSeparator)
	if !strings.HasPrefix(target, destPrefix) {
		return fmt.Errorf("%w: %q escapes %q", ErrUnsafeArchivePath, rawName, absDest)
	}
	rel, err := filepath.Rel(absDest, target)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
		return fmt.Errorf("%w: %q escapes %q", ErrUnsafeArchivePath, rawName, absDest)
	}
	return nil
}

func selectExtractTarget(absDest, target, cleanRel string, wanted map[string]string) (base, relOut, outTarget string, extract bool) {
	base = filepath.Base(cleanRel)
	if len(wanted) == 0 {
		return base, cleanRel, target, true
	}
	safeName, ok := wanted[base]
	if !ok {
		return "", "", "", false
	}
	return base, safeName, filepath.Join(absDest, safeName), true
}

func extractTarGz(archivePath, destDir string, wanted map[string]string) (map[string]string, error) {
	root, absDest, err := openExtractRoot(destDir)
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
	for {
		hdr, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return extracted, nil
		}
		if err != nil {
			return nil, fmt.Errorf("read tar entry: %w", err)
		}
		if err := extractTarEntry(root, absDest, hdr, tr, wanted, extracted); err != nil {
			return nil, err
		}
	}
}

func extractTarEntry(root *os.Root, absDest string, hdr *tar.Header, r io.Reader, wanted, extracted map[string]string) error {
	if hdr.Typeflag == tar.TypeSymlink || hdr.Typeflag == tar.TypeLink || hdr.FileInfo().Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("%w: link entry %q is not allowed", ErrUnsafeArchivePath, hdr.Name)
	}
	if hdr.Typeflag != tar.TypeReg && hdr.Typeflag != tar.TypeDir {
		return fmt.Errorf("%w: unsupported tar entry type %q for %q", ErrUnsafeArchivePath, hdr.Typeflag, hdr.Name)
	}
	target, cleanRel, err := validateArchiveEntryPath(absDest, hdr.Name)
	if err != nil {
		return err
	}
	if hdr.Typeflag == tar.TypeDir || cleanRel == "." {
		return nil
	}
	base, relOut, outTarget, ok := selectExtractTarget(absDest, target, cleanRel, wanted)
	if !ok {
		return nil
	}
	if err := writeLimitedFileInRoot(root, relOut, r, sanitizeExtractMode(hdr.FileInfo().Mode())); err != nil {
		return err
	}
	extracted[base] = outTarget
	return nil
}

func extractZip(archivePath, destDir string, wanted map[string]string) (map[string]string, error) {
	root, absDest, err := openExtractRoot(destDir)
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
	for _, zf := range zr.File {
		if err := extractZipEntry(root, absDest, zf, wanted, extracted); err != nil {
			return nil, err
		}
	}
	return extracted, nil
}

func extractZipEntry(root *os.Root, absDest string, zf *zip.File, wanted, extracted map[string]string) error {
	if zf.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("%w: symlink entry %q is not allowed", ErrUnsafeArchivePath, zf.Name)
	}
	target, cleanRel, err := validateArchiveEntryPath(absDest, zf.Name)
	if err != nil {
		return err
	}
	if zf.FileInfo().IsDir() || cleanRel == "." {
		return nil
	}
	base, relOut, outTarget, ok := selectExtractTarget(absDest, target, cleanRel, wanted)
	if !ok {
		return nil
	}
	rc, err := zf.Open()
	if err != nil {
		return fmt.Errorf("open zip entry %q: %w", zf.Name, err)
	}
	writeErr := writeLimitedFileInRoot(root, relOut, rc, sanitizeExtractMode(zf.Mode()))
	_ = rc.Close()
	if writeErr != nil {
		return writeErr
	}
	extracted[base] = outTarget
	return nil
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
	return fetchReleasesWithUA(ctx, client, apiBaseURL, repo, DefaultUserAgent, false)
}

// FetchReleasesWithOptions lists releases using Options (including test-only loopback opt-in).
func FetchReleasesWithOptions(ctx context.Context, opts Options) ([]Release, error) {
	return fetchReleasesWithUA(ctx, opts.HTTPClient, opts.APIBaseURL, opts.Repo, opts.UserAgent, opts.AllowInsecureLoopback)
}

func fetchReleasesWithUA(ctx context.Context, client *http.Client, apiBaseURL, repo, ua string, allowLoopbackOpt bool) ([]Release, error) {
	allowLoopback := loopbackHTTPAllowed(allowLoopbackOpt)
	httpClient := wrapSecureHTTPClient(client, 30*time.Second, allowLoopback)
	base := strings.TrimRight(FirstNonEmpty(apiBaseURL, DefaultAPIBaseURL), "/")
	if err := validateDownloadURL(base, allowLoopback); err != nil {
		return nil, err
	}
	effectiveRepo := FirstNonEmpty(repo, DefaultRepo)
	if err := ValidateRepo(effectiveRepo); err != nil {
		return nil, err
	}
	endpoint := fmt.Sprintf("%s/repos/%s/releases?per_page=30", base, effectiveRepo)
	req, err := newGitHubRequest(ctx, endpoint, ua)
	if err != nil {
		return nil, err
	}
	resp, err := httpClient.Do(req)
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
	return fetchReleaseByTagWithUA(ctx, client, apiBaseURL, repo, tag, DefaultUserAgent, false)
}

func fetchReleaseByTagWithUA(ctx context.Context, client *http.Client, apiBaseURL, repo, tag, ua string, allowLoopbackOpt bool) (*Release, error) {
	allowLoopback := loopbackHTTPAllowed(allowLoopbackOpt)
	httpClient := wrapSecureHTTPClient(client, 30*time.Second, allowLoopback)
	base := strings.TrimRight(FirstNonEmpty(apiBaseURL, DefaultAPIBaseURL), "/")
	if err := validateDownloadURL(base, allowLoopback); err != nil {
		return nil, err
	}
	effectiveRepo := FirstNonEmpty(repo, DefaultRepo)
	if err := ValidateRepo(effectiveRepo); err != nil {
		return nil, err
	}
	tag = strings.TrimSpace(tag)
	if tag == "" {
		return nil, errors.New("version tag is empty")
	}
	if !isSafeReleaseSegment(tag) {
		return nil, fmt.Errorf("%w: %q", ErrInvalidReleaseTag, tag)
	}

	candidates := []string{tag}
	if !strings.HasPrefix(tag, "v") {
		candidates = append(candidates, "v"+tag)
	}

	var lastErr error
	for _, candidate := range candidates {
		rel, err := fetchSingleReleaseTag(ctx, httpClient, base, effectiveRepo, candidate, ua)
		if err == nil {
			return rel, nil
		}
		if !errors.Is(err, ErrNoReleaseFound) {
			return nil, err
		}
		lastErr = err
	}
	return nil, lastErr
}

func fetchSingleReleaseTag(ctx context.Context, client *http.Client, base, repo, candidate, ua string) (*Release, error) {
	endpoint := fmt.Sprintf("%s/repos/%s/releases/tags/%s", base, repo, url.PathEscape(candidate))
	req, err := newGitHubRequest(ctx, endpoint, ua)
	if err != nil {
		return nil, err
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode == http.StatusOK {
		var rel Release
		if err := json.NewDecoder(io.LimitReader(resp.Body, maxManifestBytes)).Decode(&rel); err != nil {
			return nil, fmt.Errorf("decode release response: %w", err)
		}
		return &rel, nil
	}
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
	return nil, fmt.Errorf("%w: tag %q (HTTP %d: %s)", ErrNoReleaseFound, candidate, resp.StatusCode, strings.TrimSpace(string(body)))
}

func newGitHubRequest(ctx context.Context, endpoint, ua string) (*http.Request, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", githubAcceptHeader)
	req.Header.Set("User-Agent", FirstNonEmpty(ua, DefaultUserAgent))
	return req, nil
}

func loopbackHTTPAllowed(optFlag bool) bool {
	return testing.Testing() && (optFlag || AllowInsecureLoopbackForTests)
}

func isLoopbackHost(host string) bool {
	h := strings.TrimSpace(strings.TrimSuffix(strings.ToLower(host), "."))
	if h == "localhost" {
		return true
	}
	ip := net.ParseIP(h)
	return ip != nil && ip.IsLoopback()
}

func isTrustedGitHubHost(host string) bool {
	h := strings.TrimSuffix(strings.ToLower(strings.TrimSpace(host)), ".")
	return h == "github.com" ||
		h == "api.github.com" ||
		strings.HasSuffix(h, ".github.com") ||
		strings.HasSuffix(h, ".githubusercontent.com")
}

func validateDownloadURL(raw string, allowLoopback bool) error {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return fmt.Errorf("invalid URL %q: %w", raw, err)
	}
	if u.Host == "" || u.Hostname() == "" {
		return fmt.Errorf("missing host in URL %q", raw)
	}
	switch u.Scheme {
	case "https":
		return nil
	case "http":
		if allowLoopback && isLoopbackHost(u.Hostname()) {
			return nil
		}
		return fmt.Errorf("insecure http URL %q is not allowed (https required)", raw)
	default:
		return fmt.Errorf("unsupported URL scheme %q", u.Scheme)
	}
}

func validateHealthURL(raw string) error {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return fmt.Errorf("invalid health URL %q: %w", raw, err)
	}
	if u.Host == "" || u.Hostname() == "" {
		return fmt.Errorf("missing host in health URL %q", raw)
	}
	switch u.Scheme {
	case "https":
		return nil
	case "http":
		if isLoopbackHost(u.Hostname()) {
			return nil
		}
		return fmt.Errorf("insecure non-loopback health URL %q is not allowed (https required)", raw)
	default:
		return fmt.Errorf("unsupported URL scheme %q", u.Scheme)
	}
}

func validateHTTPURL(raw string) error {
	return validateDownloadURL(raw, loopbackHTTPAllowed(false))
}

func validateUpdaterRedirect(req *http.Request, via []*http.Request, allowLoopback bool) error {
	if len(via) >= maxUpdaterRedirects {
		return fmt.Errorf("too many redirects")
	}
	if req.URL == nil {
		return fmt.Errorf("redirect missing URL")
	}
	if err := validateDownloadURL(req.URL.String(), allowLoopback); err != nil {
		return fmt.Errorf("redirect blocked: %w", err)
	}
	if len(via) > 0 && via[len(via)-1].URL != nil {
		prev := via[len(via)-1].URL
		if prev.Scheme == "https" && req.URL.Scheme != "https" {
			return fmt.Errorf("redirect blocked: scheme downgrade from https to %s", req.URL.Scheme)
		}
		sameOrigin := strings.EqualFold(prev.Scheme, req.URL.Scheme) && strings.EqualFold(prev.Host, req.URL.Host)
		trustedGitHub := req.URL.Scheme == "https" && isTrustedGitHubHost(prev.Hostname()) && isTrustedGitHubHost(req.URL.Hostname())
		if !sameOrigin && !trustedGitHub {
			return fmt.Errorf("redirect blocked: cross-origin redirect from %s to %s", prev.Host, req.URL.Host)
		}
		if !strings.EqualFold(prev.Host, req.URL.Host) {
			req.Header.Del("Authorization")
			req.Header.Del("Cookie")
		}
	}
	return nil
}

func wrapSecureHTTPClient(base *http.Client, defaultTimeout time.Duration, allowLoopback bool) *http.Client {
	var clone http.Client
	if base != nil {
		clone = *base
	} else {
		clone = http.Client{Timeout: defaultTimeout}
	}
	prevCheck := clone.CheckRedirect
	clone.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if err := validateUpdaterRedirect(req, via, allowLoopback); err != nil {
			return err
		}
		if prevCheck != nil {
			return prevCheck(req, via)
		}
		return nil
	}
	return &clone
}

func findAsset(rel *Release, name string) (Asset, bool) {
	for _, a := range rel.Assets {
		if a.Name == name {
			return a, true
		}
	}
	return Asset{}, false
}

func downloadBytes(ctx context.Context, client *http.Client, rawURL, ua string, maxBytes int64) ([]byte, error) {
	return downloadBytesWithPolicy(ctx, client, rawURL, ua, maxBytes, false)
}

func downloadBytesWithPolicy(ctx context.Context, client *http.Client, rawURL, ua string, maxBytes int64, allowLoopbackOpt bool) ([]byte, error) {
	allowLoopback := loopbackHTTPAllowed(allowLoopbackOpt)
	if err := validateDownloadURL(rawURL, allowLoopback); err != nil {
		return nil, err
	}
	httpClient := wrapSecureHTTPClient(client, 2*time.Minute, allowLoopback)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", FirstNonEmpty(ua, DefaultUserAgent))

	resp, err := httpClient.Do(req)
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

func downloadToFile(ctx context.Context, client *http.Client, rawURL, ua, destPath string, maxBytes int64) error {
	return downloadToFileWithPolicy(ctx, client, rawURL, ua, destPath, maxBytes, false)
}

func downloadToFileWithPolicy(ctx context.Context, client *http.Client, rawURL, ua, destPath string, maxBytes int64, allowLoopbackOpt bool) error {
	allowLoopback := loopbackHTTPAllowed(allowLoopbackOpt)
	if err := validateDownloadURL(rawURL, allowLoopback); err != nil {
		return err
	}
	httpClient := wrapSecureHTTPClient(client, 2*time.Minute, allowLoopback)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", FirstNonEmpty(ua, DefaultUserAgent))

	resp, err := httpClient.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("download %s: HTTP %d", rawURL, resp.StatusCode)
	}
	return writeResponseToFile(resp.Body, destPath, rawURL, maxBytes)
}

func writeResponseToFile(body io.Reader, destPath, rawURL string, maxBytes int64) error {
	out, err := os.OpenFile(destPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	n, copyErr := io.Copy(out, io.LimitReader(body, maxBytes+1))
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

func applyDefaultOptions(opts *Options) {
	if opts.Stdout == nil {
		opts.Stdout = os.Stdout
	}
	if opts.Stderr == nil {
		opts.Stderr = os.Stderr
	}
	allowLoopback := loopbackHTTPAllowed(opts.AllowInsecureLoopback)
	opts.HTTPClient = wrapSecureHTTPClient(opts.HTTPClient, 2*time.Minute, allowLoopback)
	opts.Repo = FirstNonEmpty(opts.Repo, DefaultRepo)
	opts.APIBaseURL = FirstNonEmpty(opts.APIBaseURL, os.Getenv("AELION_UPDATE_API_BASE"), DefaultAPIBaseURL)
	opts.UserAgent = FirstNonEmpty(opts.UserAgent, DefaultUserAgent)
	opts.TempDirPrefix = FirstNonEmpty(opts.TempDirPrefix, "aelion-upgrade-*")
	if opts.Channel == "" {
		opts.Channel = DetectChannel(opts.CurrentVersion)
	}
	opts.GOOS = FirstNonEmpty(opts.GOOS, runtime.GOOS)
	opts.GOARCH = FirstNonEmpty(opts.GOARCH, runtime.GOARCH)
	if opts.HealthTimeout <= 0 {
		opts.HealthTimeout = DefaultHealthTimeout
	}
	if opts.HealthInterval <= 0 {
		opts.HealthInterval = DefaultHealthInterval
	}
	if opts.Restorecon == nil {
		opts.Restorecon = DefaultRestorecon
	}
	// On non-Linux hosts (e.g. Windows), DefaultRestartService is unsupported;
	// automatically default to NoRestart when no custom RestartService hook was supplied
	// so upgrades do not swap and immediately roll back.
	if !opts.NoRestart && opts.RestartService == nil && runtime.GOOS != osLinux {
		opts.NoRestart = true
		_, _ = fmt.Fprintf(opts.Stderr, "note: automatic systemd restart is not supported on %s; skipping restart (restart manually to activate)\n", runtime.GOOS)
	}
	if opts.RestartService == nil {
		opts.RestartService = DefaultRestartService
	}
	if opts.CheckHealth == nil && opts.HealthURL != "" {
		opts.CheckHealth = DefaultCheckHealthHTTPWithServerName(opts.HTTPClient, opts.HealthTLSServerName)
	}
}

func resolveRelease(ctx context.Context, opts *Options) (*Release, error) {
	if strings.TrimSpace(opts.Version) != "" {
		return fetchReleaseByTagWithUA(ctx, opts.HTTPClient, opts.APIBaseURL, opts.Repo, opts.Version, opts.UserAgent, opts.AllowInsecureLoopback)
	}
	releases, err := fetchReleasesWithUA(ctx, opts.HTTPClient, opts.APIBaseURL, opts.Repo, opts.UserAgent, opts.AllowInsecureLoopback)
	if err != nil {
		return nil, err
	}
	return SelectReleaseForChannel(releases, opts.Channel)
}

func verifyChecksumsAndSignature(ctx context.Context, opts *Options, rel *Release, res *Result) (map[string]string, error) {
	sumsAsset, ok := findAsset(rel, checksumsAssetName)
	if !ok {
		return nil, fmt.Errorf("%w: %s", ErrAssetNotFound, checksumsAssetName)
	}
	sumsBytes, err := downloadBytesWithPolicy(ctx, opts.HTTPClient, sumsAsset.BrowserDownloadURL, opts.UserAgent, maxManifestBytes, opts.AllowInsecureLoopback)
	if err != nil {
		return nil, fmt.Errorf("download %s: %w", checksumsAssetName, err)
	}

	if opts.AllowUnsigned {
		_, _ = fmt.Fprintf(opts.Stderr, "warning: Ed25519 signature verification bypassed via --allow-unsigned\n")
	} else {
		if err := verifyReleaseSignature(ctx, opts, rel, sumsBytes); err != nil {
			return nil, err
		}
		res.VerifiedSignature = true
	}
	return ParseSHA256SUMS(sumsBytes)
}

func verifyReleaseSignature(ctx context.Context, opts *Options, rel *Release, sumsBytes []byte) error {
	pubKey := FirstNonEmpty(opts.PublicKeyBase64, ReleasePublicKeyBase64, os.Getenv("AELION_RELEASE_PUBLIC_KEY"))
	if pubKey == "" {
		return fmt.Errorf("%w (pass --allow-unsigned to bypass signature verification)", ErrMissingPublicKey)
	}
	sigAsset, hasSig := findAsset(rel, checksumsSigAssetName)
	if !hasSig {
		return fmt.Errorf("%w (pass --allow-unsigned to bypass signature verification)", ErrMissingSignature)
	}
	sigBytes, err := downloadBytesWithPolicy(ctx, opts.HTTPClient, sigAsset.BrowserDownloadURL, opts.UserAgent, maxManifestBytes, opts.AllowInsecureLoopback)
	if err != nil {
		return fmt.Errorf("download %s: %w", checksumsSigAssetName, err)
	}
	return VerifyChecksumsSignature(sumsBytes, sigBytes, pubKey)
}

func downloadVerifyAndExtract(ctx context.Context, opts *Options, archiveAsset Asset, expectedHash, workDir string) (map[string]string, error) {
	if !isSafeReleaseSegment(archiveAsset.Name) {
		return nil, fmt.Errorf("%w: %q", ErrInvalidReleaseTag, archiveAsset.Name)
	}
	archivePath := filepath.Join(workDir, archiveAsset.Name)
	if err := downloadToFileWithPolicy(ctx, opts.HTTPClient, archiveAsset.BrowserDownloadURL, opts.UserAgent, archivePath, maxArchiveBytes, opts.AllowInsecureLoopback); err != nil {
		return nil, fmt.Errorf("download %s: %w", archiveAsset.Name, err)
	}
	if err := VerifyFileSHA256(archivePath, expectedHash); err != nil {
		return nil, err
	}
	extracted, err := ExtractArchive(archivePath, filepath.Join(workDir, "extract"), opts.WantedBinaries...)
	if err != nil {
		return nil, err
	}
	for _, wanted := range opts.WantedBinaries {
		if _, ok := extracted[wanted]; !ok {
			return nil, fmt.Errorf("%w: binary %s missing inside %s", ErrAssetNotFound, wanted, archiveAsset.Name)
		}
	}
	return extracted, nil
}

type swappedBinary struct {
	archiveName string
	targetPath  string
	backupPath  string
	hadExisting bool
}

func swapAllTargets(targets []BinarySpec, extracted map[string]string, restorecon func(string) error) ([]swappedBinary, error) {
	swapped := make([]swappedBinary, 0, len(targets))
	for _, spec := range targets {
		newPath, ok := extracted[spec.ArchiveName]
		if !ok {
			_ = rollbackSwapped(swapped, restorecon)
			return nil, fmt.Errorf("%w: binary %s not extracted", ErrAssetNotFound, spec.ArchiveName)
		}
		backup, err := SwapBinaryAtomic(spec.TargetPath, newPath, restorecon)
		if err != nil {
			_ = rollbackSwapped(swapped, restorecon)
			return nil, fmt.Errorf("replace %s: %w", spec.TargetPath, err)
		}
		swapped = append(swapped, swappedBinary{
			archiveName: spec.ArchiveName,
			targetPath:  spec.TargetPath,
			backupPath:  backup,
			hadExisting: backup != "",
		})
	}
	return swapped, nil
}

func rollbackSwapped(swapped []swappedBinary, restorecon func(string) error) error {
	var errs []error
	for i := len(swapped) - 1; i >= 0; i-- {
		s := swapped[i]
		if !s.hadExisting || s.backupPath == "" {
			if err := os.Remove(s.targetPath); err != nil && !os.IsNotExist(err) {
				errs = append(errs, fmt.Errorf("remove newly installed %s: %w", s.targetPath, err))
			}
			continue
		}
		if err := RollbackBinary(s.targetPath, s.backupPath, restorecon); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

func restartAndCheckHealth(ctx context.Context, opts *Options, swapped []swappedBinary, res *Result) error {
	rollbackAndRestart := func() error {
		rbErr := rollbackSwapped(swapped, opts.Restorecon)
		var restartErr error
		if opts.RestartService != nil {
			// Always use a fresh bounded context for rollback restart so a canceled
			// or expired parent ctx cannot prevent restoring the previous service.
			rbCtx, rbCancel := context.WithTimeout(context.Background(), rollbackRestartTimeout)
			defer rbCancel()
			restartErr = opts.RestartService(rbCtx, opts.ServiceName)
		}
		return errors.Join(rbErr, restartErr)
	}

	if err := opts.RestartService(ctx, opts.ServiceName); err != nil {
		rbErr := rollbackAndRestart()
		res.Applied = false
		res.RolledBack = rbErr == nil
		if rbErr != nil {
			return fmt.Errorf("restart service %s failed: %v; rollback also failed: %w", opts.ServiceName, err, rbErr)
		}
		return fmt.Errorf("restart service %s failed (rolled back): %w", opts.ServiceName, err)
	}

	if opts.CheckHealth == nil {
		return nil
	}
	if err := PollHealth(ctx, opts.HealthURL, opts.HealthTimeout, opts.HealthInterval, opts.CheckHealth); err != nil {
		rbErr := rollbackAndRestart()
		res.Applied = false
		res.RolledBack = rbErr == nil
		if rbErr != nil {
			return fmt.Errorf("%w: %v; rollback failed: %v", ErrHealthCheckFailed, err, rbErr)
		}
		return fmt.Errorf("%w (rolled back): %v", ErrHealthCheckFailed, err)
	}
	return nil
}

// Run executes a check, dry-run, or full signed multi-binary upgrade.
func Run(ctx context.Context, opts Options) (*Result, error) {
	applyDefaultOptions(&opts)
	if err := ValidateRepo(opts.Repo); err != nil {
		return nil, err
	}

	rel, err := resolveRelease(ctx, &opts)
	if err != nil {
		return nil, err
	}
	if !isSafeReleaseSegment(rel.TagName) {
		return nil, fmt.Errorf("%w: %q", ErrInvalidReleaseTag, rel.TagName)
	}

	res := &Result{
		CurrentVersion:  opts.CurrentVersion,
		TargetVersion:   rel.TagName,
		Channel:         opts.Channel,
		UpdateAvailable: IsNewer(opts.CurrentVersion, rel.TagName),
		ReleaseURL:      rel.HTMLURL,
		BackupPaths:     make(map[string]string),
		DryRun:          opts.DryRun,
	}
	if opts.CheckOnly {
		return res, nil
	}
	if !opts.AllowDowngrade && parseSemver(opts.CurrentVersion).valid && parseSemver(rel.TagName).valid && CompareSemver(rel.TagName, opts.CurrentVersion) < 0 {
		return res, fmt.Errorf("%w: target %s is older than current %s", ErrDowngradeNotAllowed, rel.TagName, opts.CurrentVersion)
	}
	if !res.UpdateAvailable && strings.TrimSpace(opts.Version) == "" {
		return res, nil
	}
	if opts.ArchiveNameFunc == nil {
		return res, errors.New("ArchiveNameFunc is required")
	}

	archiveName := opts.ArchiveNameFunc(rel.TagName, opts.GOOS, opts.GOARCH)
	if !isSafeReleaseSegment(archiveName) {
		return res, fmt.Errorf("%w: %q", ErrInvalidReleaseTag, archiveName)
	}
	res.ArchiveName = archiveName
	archiveAsset, ok := findAsset(rel, archiveName)
	if !ok {
		return res, fmt.Errorf("%w: %s", ErrAssetNotFound, archiveName)
	}
	if !isSafeReleaseSegment(archiveAsset.Name) {
		return res, fmt.Errorf("%w: %q", ErrInvalidReleaseTag, archiveAsset.Name)
	}

	checksums, err := verifyChecksumsAndSignature(ctx, &opts, rel, res)
	if err != nil {
		return res, err
	}
	expectedHash, ok := checksums[archiveName]
	if !ok {
		return res, fmt.Errorf("%w: %s", ErrChecksumNotFound, archiveName)
	}

	workDir, err := os.MkdirTemp("", opts.TempDirPrefix)
	if err != nil {
		return res, fmt.Errorf("create temp workspace: %w", err)
	}
	defer func() { _ = os.RemoveAll(workDir) }()

	extracted, err := downloadVerifyAndExtract(ctx, &opts, archiveAsset, expectedHash, workDir)
	if err != nil {
		return res, err
	}
	res.VerifiedChecksum = true
	if opts.DryRun {
		return res, nil
	}

	if opts.ResolveTargets == nil {
		return res, errors.New("ResolveTargets is required")
	}
	targets, err := opts.ResolveTargets(opts.GOOS)
	if err != nil {
		return res, err
	}

	swapped, err := swapAllTargets(targets, extracted, opts.Restorecon)
	if err != nil {
		return res, err
	}
	for _, s := range swapped {
		res.BackupPaths[s.archiveName] = s.backupPath
	}
	res.Applied = true

	if opts.NoRestart {
		res.RestartSkipped = true
		return res, nil
	}
	if err := restartAndCheckHealth(ctx, &opts, swapped, res); err != nil {
		return res, err
	}
	return res, nil
}

// ResolveCurrentExecutable resolves the current process binary path, dereferencing symlinks.
func ResolveCurrentExecutable() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", fmt.Errorf("resolve executable path: %w", err)
	}
	if resolved, err := filepath.EvalSymlinks(exe); err == nil {
		return resolved, nil
	}
	return exe, nil
}

// SwapBinaryAtomic stages newBinaryPath beside targetPath, writes a .bak backup
// when an existing binary is present, and atomically replaces targetPath.
// Returns an empty backup path when targetPath did not previously exist.
func SwapBinaryAtomic(targetPath, newBinaryPath string, restorecon func(string) error) (string, error) {
	perm, hadExisting := statBinaryPerm(targetPath)
	stagedPath, err := stageBinaryBeside(targetPath, newBinaryPath, perm)
	if err != nil {
		return "", err
	}

	backupPath := ""
	if hadExisting {
		backupPath = targetPath + ".bak"
	}
	if err := commitStagedBinary(targetPath, stagedPath, backupPath, perm, hadExisting); err != nil {
		_ = os.Remove(stagedPath)
		return "", err
	}
	if restorecon != nil {
		_ = restorecon(targetPath)
	}
	return backupPath, nil
}

func statBinaryPerm(targetPath string) (os.FileMode, bool) {
	st, err := os.Stat(targetPath)
	if err != nil {
		return 0o755, false
	}
	if perm := st.Mode().Perm(); perm != 0 {
		return perm, true
	}
	return 0o755, true
}

func stageBinaryBeside(targetPath, newBinaryPath string, perm os.FileMode) (string, error) {
	dir := filepath.Dir(targetPath)
	base := filepath.Base(targetPath)
	staged, err := os.CreateTemp(dir, "."+base+".new-*")
	if err != nil {
		return "", fmt.Errorf("create staged file in %s: %w", dir, err)
	}
	stagedPath := staged.Name()
	if err := copyIntoFile(staged, newBinaryPath, perm); err != nil {
		_ = os.Remove(stagedPath)
		return "", err
	}
	return stagedPath, nil
}

func copyIntoFile(dst *os.File, srcPath string, perm os.FileMode) error {
	src, err := os.Open(srcPath)
	if err != nil {
		_ = dst.Close()
		return err
	}
	_, copyErr := io.Copy(dst, src)
	_ = src.Close()
	if copyErr != nil {
		_ = dst.Close()
		return copyErr
	}
	if err := dst.Chmod(perm); err != nil {
		_ = dst.Close()
		return err
	}
	if err := dst.Sync(); err != nil {
		_ = dst.Close()
		return err
	}
	return dst.Close()
}

func commitStagedBinary(targetPath, stagedPath, backupPath string, perm os.FileMode, hadExisting bool) error {
	if runtime.GOOS == osWindows {
		if hadExisting {
			_ = os.Remove(backupPath)
			if err := os.Rename(targetPath, backupPath); err != nil {
				return fmt.Errorf("backup existing binary: %w", err)
			}
		}
		if err := os.Rename(stagedPath, targetPath); err != nil {
			if hadExisting {
				_ = os.Rename(backupPath, targetPath)
			}
			return fmt.Errorf("move staged binary into place: %w", err)
		}
		return nil
	}
	if hadExisting {
		if err := copyFileAtomic(targetPath, backupPath, perm); err != nil {
			return fmt.Errorf("backup existing binary to %s: %w", backupPath, err)
		}
	}
	if err := os.Rename(stagedPath, targetPath); err != nil {
		return fmt.Errorf("atomic rename into place: %w", err)
	}
	return nil
}

func copyFileAtomic(srcPath, dstPath string, perm os.FileMode) error {
	dir := filepath.Dir(dstPath)
	tmp, err := os.CreateTemp(dir, "."+filepath.Base(dstPath)+".tmp-*")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	if err := copyIntoFile(tmp, srcPath, perm); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}
	if err := os.Rename(tmpPath, dstPath); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}
	return nil
}

// RollbackBinary restores targetPath from backupPath and optionally re-applies SELinux context.
func RollbackBinary(targetPath, backupPath string, restorecon func(string) error) error {
	st, err := os.Stat(backupPath)
	if err != nil {
		return fmt.Errorf("backup binary %s unavailable: %w", backupPath, err)
	}
	perm := st.Mode().Perm()
	if perm == 0 {
		perm = 0o755
	}

	if err := restoreBackupFile(targetPath, backupPath, perm); err != nil {
		return err
	}
	if restorecon != nil {
		_ = restorecon(targetPath)
	}
	return nil
}

func restoreBackupFile(targetPath, backupPath string, perm os.FileMode) error {
	if runtime.GOOS != osWindows {
		if err := copyFileAtomic(backupPath, targetPath, perm); err != nil {
			return fmt.Errorf("restore backup binary: %w", err)
		}
		return nil
	}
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
	return nil
}

// PollHealth retries check until it succeeds, timeout elapses, or ctx is canceled.
func PollHealth(
	ctx context.Context,
	healthURL string,
	timeout, interval time.Duration,
	check func(context.Context, string) error,
) error {
	if interval <= 0 {
		interval = DefaultHealthInterval
	}
	deadline := time.Now().Add(timeout)
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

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
		case <-ticker.C:
		}
	}
}

// RollbackTarget pairs an installed binary path with its pre-upgrade backup.
type RollbackTarget struct {
	TargetPath string
	BackupPath string
}

// CompleteRestartOptions configures a post-swap service restart with health
// verification and automatic rollback of swapped binaries on failure.
type CompleteRestartOptions struct {
	Delay               time.Duration
	ServiceName         string
	Targets             []RollbackTarget
	HealthURL           string
	HealthTLSServerName string
	HealthTimeout       time.Duration
	HealthInterval      time.Duration
	HTTPClient          *http.Client
	Restorecon          func(path string) error
	RestartService      func(ctx context.Context, serviceName string) error
	CheckHealth         func(ctx context.Context, healthURL string) error
}

// CompleteRestart waits for Delay, restarts ServiceName, polls health, and
// rolls back Targets (restarting ServiceName again) if restart or health fails.
func CompleteRestart(ctx context.Context, opts CompleteRestartOptions) error {
	if !IsValidServiceName(opts.ServiceName) {
		return fmt.Errorf("invalid service name %q", opts.ServiceName)
	}
	if opts.Delay > 0 {
		timer := time.NewTimer(opts.Delay)
		select {
		case <-ctx.Done():
			timer.Stop()
			return ctx.Err()
		case <-timer.C:
		}
	}
	if opts.HealthTimeout <= 0 {
		opts.HealthTimeout = DefaultHealthTimeout
	}
	if opts.HealthInterval <= 0 {
		opts.HealthInterval = DefaultHealthInterval
	}
	if opts.Restorecon == nil {
		opts.Restorecon = DefaultRestorecon
	}
	if opts.RestartService == nil {
		opts.RestartService = DefaultRestartService
	}
	if opts.CheckHealth == nil && strings.TrimSpace(opts.HealthURL) != "" {
		opts.CheckHealth = DefaultCheckHealthHTTPWithServerName(opts.HTTPClient, opts.HealthTLSServerName)
	}

	swapped := make([]swappedBinary, 0, len(opts.Targets))
	for _, t := range opts.Targets {
		target := strings.TrimSpace(t.TargetPath)
		if target == "" {
			continue
		}
		backup := strings.TrimSpace(t.BackupPath)
		if backup == "" {
			candidate := target + ".bak"
			if _, err := os.Stat(candidate); err == nil {
				backup = candidate
			}
		}
		swapped = append(swapped, swappedBinary{
			archiveName: filepath.Base(target),
			targetPath:  target,
			backupPath:  backup,
			hadExisting: backup != "",
		})
	}

	runOpts := &Options{
		ServiceName:         opts.ServiceName,
		HealthURL:           opts.HealthURL,
		HealthTLSServerName: opts.HealthTLSServerName,
		HealthTimeout:       opts.HealthTimeout,
		HealthInterval:      opts.HealthInterval,
		Restorecon:          opts.Restorecon,
		RestartService:      opts.RestartService,
		CheckHealth:         opts.CheckHealth,
	}
	res := &Result{Applied: true}
	return restartAndCheckHealth(ctx, runOpts, swapped, res)
}

// BuildCompleteRestartArgs builds the CLI argument vector for invoking
// `<binary> upgrade --complete-restart ...` in a detached helper process.
func BuildCompleteRestartArgs(opts CompleteRestartOptions) []string {
	args := []string{
		"upgrade",
		"--complete-restart",
		"--service", opts.ServiceName,
	}
	if opts.Delay > 0 {
		args = append(args, "--delay", opts.Delay.String())
	}
	if strings.TrimSpace(opts.HealthURL) != "" {
		args = append(args, "--health-url", strings.TrimSpace(opts.HealthURL))
	}
	if strings.TrimSpace(opts.HealthTLSServerName) != "" {
		args = append(args, "--health-tls-server-name", strings.TrimSpace(opts.HealthTLSServerName))
	}
	for _, t := range opts.Targets {
		if target := strings.TrimSpace(t.TargetPath); target != "" {
			args = append(args, "--rollback-target", target)
		}
	}
	return args
}

// LaunchDetachedCompleteRestart launches `<helperBin> upgrade --complete-restart`
// inside a transient systemd unit via systemd-run so the helper survives
// `systemctl restart <service>` killing the triggering service's cgroup.
func LaunchDetachedCompleteRestart(ctx context.Context, helperBin string, opts CompleteRestartOptions) error {
	if runtime.GOOS != osLinux {
		return fmt.Errorf("detached systemd restart helper is only supported on Linux")
	}
	if !IsValidServiceName(opts.ServiceName) {
		return fmt.Errorf("invalid service name %q", opts.ServiceName)
	}
	helper := strings.TrimSpace(helperBin)
	if helper == "" {
		return errors.New("helper binary path is required")
	}
	systemdRun, err := exec.LookPath("systemd-run")
	if err != nil {
		return fmt.Errorf("systemd-run not found: %w", err)
	}
	unit := fmt.Sprintf("aelion-upgrade-%s-%d", opts.ServiceName, time.Now().UnixNano())
	cmdArgs := []string{"--no-block", "--collect", "--unit=" + unit, "--", helper}
	cmdArgs = append(cmdArgs, BuildCompleteRestartArgs(opts)...)
	out, err := exec.CommandContext(ctx, systemdRun, cmdArgs...).CombinedOutput()
	if err != nil {
		return fmt.Errorf("systemd-run %s: %w: %s", unit, err, strings.TrimSpace(string(out)))
	}
	return nil
}

// DefaultCheckHealthHTTP performs a simple HTTP 200 GET probe against healthURL.
func DefaultCheckHealthHTTP(client *http.Client) func(context.Context, string) error {
	return DefaultCheckHealthHTTPWithServerName(client, "")
}

// DefaultCheckHealthHTTPWithServerName performs an HTTP 200 GET probe against
// healthURL. When tlsServerName is non-empty and healthURL targets an HTTPS
// loopback address (e.g. https://127.0.0.1/api/health), TLS SNI/certificate
// verification and the HTTP Host header use tlsServerName while still dialing
// loopback directly.
func DefaultCheckHealthHTTPWithServerName(client *http.Client, tlsServerName string) func(context.Context, string) error {
	serverName := strings.TrimSpace(tlsServerName)
	return func(ctx context.Context, healthURL string) error {
		if err := validateHealthURL(healthURL); err != nil {
			return err
		}
		parsed, err := url.Parse(strings.TrimSpace(healthURL))
		if err != nil {
			return err
		}
		healthClient := wrapHealthHTTPClient(client, serverName, parsed)
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, healthURL, nil)
		if err != nil {
			return err
		}
		if serverName != "" && parsed.Scheme == "https" && isLoopbackHost(parsed.Hostname()) {
			req.Host = serverName
		}
		resp, err := healthClient.Do(req)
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

func wrapHealthHTTPClient(base *http.Client, tlsServerName string, parsed *url.URL) *http.Client {
	var clone http.Client
	if base != nil {
		clone = *base
	} else {
		clone = http.Client{Timeout: 5 * time.Second}
	}
	if tlsServerName != "" && parsed != nil && parsed.Scheme == "https" && isLoopbackHost(parsed.Hostname()) {
		clone.Transport = cloneTransportWithServerName(clone.Transport, tlsServerName)
	}
	clone.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if len(via) >= maxUpdaterRedirects {
			return fmt.Errorf("too many redirects")
		}
		if req.URL == nil {
			return fmt.Errorf("redirect missing URL")
		}
		if err := validateHealthURL(req.URL.String()); err != nil {
			return fmt.Errorf("health redirect blocked: %w", err)
		}
		if len(via) > 0 && via[len(via)-1].URL != nil {
			prev := via[len(via)-1].URL
			if prev.Scheme == "https" && req.URL.Scheme != "https" {
				return fmt.Errorf("health redirect blocked: scheme downgrade from https to %s", req.URL.Scheme)
			}
			if !strings.EqualFold(prev.Host, req.URL.Host) {
				return fmt.Errorf("health redirect blocked: cross-origin redirect from %s to %s", prev.Host, req.URL.Host)
			}
		}
		return nil
	}
	return &clone
}

func cloneTransportWithServerName(rt http.RoundTripper, serverName string) http.RoundTripper {
	var tr *http.Transport
	switch typed := rt.(type) {
	case *http.Transport:
		tr = typed.Clone()
	case nil:
		if def, ok := http.DefaultTransport.(*http.Transport); ok {
			tr = def.Clone()
		} else {
			tr = &http.Transport{}
		}
	default:
		return rt
	}
	var tlsCfg *tls.Config
	if tr.TLSClientConfig != nil {
		tlsCfg = tr.TLSClientConfig.Clone()
	} else {
		tlsCfg = &tls.Config{MinVersion: tls.VersionTLS12}
	}
	if tlsCfg.MinVersion == 0 {
		tlsCfg.MinVersion = tls.VersionTLS12
	}
	tlsCfg.ServerName = serverName
	tr.TLSClientConfig = tlsCfg
	return tr
}

// DefaultRestorecon runs restorecon -F on Linux hosts when available.
func DefaultRestorecon(path string) error {
	if runtime.GOOS != osLinux {
		return nil
	}
	restoreconBin, err := exec.LookPath("restorecon")
	if err != nil {
		return nil
	}
	return exec.Command(restoreconBin, "-F", path).Run()
}

// DefaultRestartService restarts a validated systemd unit on Linux hosts.
func DefaultRestartService(ctx context.Context, serviceName string) error {
	if !IsValidServiceName(serviceName) {
		return fmt.Errorf("invalid service name %q", serviceName)
	}
	if runtime.GOOS != osLinux {
		return fmt.Errorf("automatic service restart is only supported on Linux systemd (re-run with --no-restart)")
	}
	systemctl, err := exec.LookPath("systemctl")
	if err != nil {
		return fmt.Errorf("systemctl not found (re-run with --no-restart to skip service restart)")
	}
	out, err := exec.CommandContext(ctx, systemctl, "restart", serviceName).CombinedOutput()
	if err != nil {
		return fmt.Errorf("systemctl restart %s: %w: %s", serviceName, err, strings.TrimSpace(string(out)))
	}
	return nil
}

// FirstNonEmpty returns the first trimmed non-empty string in values.
func FirstNonEmpty(values ...string) string {
	for _, v := range values {
		if s := strings.TrimSpace(v); s != "" {
			return s
		}
	}
	return ""
}
