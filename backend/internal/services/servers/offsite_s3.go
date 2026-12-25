package servers

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/appdir"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/netutil"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/secrets"
)

const (
	// EnvOffsiteAllowPrivateEndpoints enables private/loopback S3/MinIO
	// endpoints (e.g. self-hosted MinIO on a private network). Cloud metadata
	// endpoints (169.254.169.254, fd00:ec2::254, etc.), link-local, unspecified,
	// multicast, reserved ranges, and unsafe schemes/redirects remain blocked.
	EnvOffsiteAllowPrivateEndpoints = "OFFSITE_ALLOW_PRIVATE_ENDPOINTS"

	// EnvOffsiteSnapshotsRoot sets the trusted root directory on the panel host
	// from which S3OffsiteUploader may open snapshot files. Defaults to
	// filepath.Join(appdir.DataDir(), "snapshots").
	EnvOffsiteSnapshotsRoot = "OFFSITE_SNAPSHOTS_ROOT"
)

// OffsiteAllowPrivateFromEnv reports whether operator environment configuration
// explicitly opted into private-network S3/MinIO endpoints.
func OffsiteAllowPrivateFromEnv() bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv(EnvOffsiteAllowPrivateEndpoints))) {
	case "1", "true", "yes":
		return true
	default:
		return false
	}
}

// S3OffsiteUploader uploads snapshot archives to S3-compatible storage
// (ports backend/services/backups/offsite.ts with a real network client).
//
// Security invariants (P0-1):
//   - Panel-local snapshot reads are strictly confined to AllowedRoot (or
//     OFFSITE_SNAPSHOTS_ROOT / <dataDir>/snapshots) via os.OpenRoot with
//     symlink rejection and regular-file verification.
//   - Outbound S3/MinIO connections use netutil.SafeDialContext +
//     netutil.SafeRedirectTransport to block DNS rebinding, cloud metadata
//     endpoints, unsafe schemes/redirects, and (by default) private/loopback IPs.
//   - Encrypted secretAccessKey values are decrypted in memory via Secrets and
//     never logged or echoed in errors.
type S3OffsiteUploader struct {
	Log *slog.Logger

	// AllowedRoot overrides the trusted panel-local snapshots root directory.
	AllowedRoot string

	// AllowPrivateEndpoints permits private/loopback endpoints (e.g. explicitly
	// configured self-hosted MinIO or local test servers). Cloud metadata,
	// link-local, unspecified, and reserved ranges remain strictly blocked.
	AllowPrivateEndpoints bool

	// Resolver optionally overrides DNS lookup (used by deterministic tests).
	Resolver netutil.HostResolver

	mu      sync.RWMutex
	secrets *secrets.Manager
}

// SetSecrets attaches the panel secrets manager for decrypting at-rest
// encrypted offsite secretAccessKey values.
func (u *S3OffsiteUploader) SetSecrets(mgr *secrets.Manager) {
	u.mu.Lock()
	u.secrets = mgr
	u.mu.Unlock()
}

func (u *S3OffsiteUploader) secretsManager() *secrets.Manager {
	u.mu.RLock()
	defer u.mu.RUnlock()
	return u.secrets
}

func (u *S3OffsiteUploader) allowPrivate() bool {
	return u.AllowPrivateEndpoints || OffsiteAllowPrivateFromEnv()
}

func (u *S3OffsiteUploader) snapshotsRoot() string {
	if root := strings.TrimSpace(u.AllowedRoot); root != "" {
		return root
	}
	if root := strings.TrimSpace(os.Getenv(EnvOffsiteSnapshotsRoot)); root != "" {
		return root
	}
	return filepath.Join(appdir.DataDir(), "snapshots")
}

func (u *S3OffsiteUploader) Upload(ctx context.Context, req OffsiteUploadRequest) OffsiteUploadResult {
	valid, reason := validateOffsiteConfig(req.Provider, req.Config)
	if !valid {
		if reason == "" {
			reason = "Invalid snapshot offsite configuration"
		}
		return OffsiteUploadResult{Success: false, Status: "FAILED", Error: &reason}
	}

	key := fmt.Sprintf("%s/%s", req.ServerID, req.SnapshotID)
	if req.SourcePath == nil || strings.TrimSpace(*req.SourcePath) == "" {
		if u.Log != nil {
			u.Log.Info("Snapshot offsite upload skipped: no source path",
				"source", "server", "serverId", req.ServerID, "snapshotId", req.SnapshotID,
				"provider", req.Provider, "offsiteKey", key)
		}
		return OffsiteUploadResult{Success: true, Status: "PENDING", Key: &key}
	}

	rawSecret := stringField(req.Config, "secretAccessKey")
	secretKey, err := OpenOffsiteSecret(rawSecret, req.ServerID, u.secretsManager())
	if err != nil {
		msg := "Failed to decrypt offsite credentials"
		return OffsiteUploadResult{Success: false, Status: "FAILED", Error: &msg}
	}

	client, bucket, objectKey, err := u.newMinioClient(ctx, req.Provider, req.Config, secretKey, key)
	if err != nil {
		msg := redactSecretFromError(err.Error(), secretKey)
		return OffsiteUploadResult{Success: false, Status: "FAILED", Error: &msg}
	}

	file, info, err := openContainedSnapshotFile(u.snapshotsRoot(), *req.SourcePath)
	if err != nil {
		msg := fmt.Sprintf("Snapshot source invalid or not found: %v", err)
		return OffsiteUploadResult{Success: false, Status: "FAILED", Error: &msg}
	}
	defer func() { _ = file.Close() }()

	contentType := "application/octet-stream"
	if _, err := client.PutObject(ctx, bucket, objectKey, file, info.Size(), minio.PutObjectOptions{
		ContentType: contentType,
	}); err != nil {
		msg := fmt.Sprintf("Offsite upload failed: %s", redactSecretFromError(err.Error(), secretKey))
		return OffsiteUploadResult{Success: false, Status: "FAILED", Error: &msg}
	}

	if u.Log != nil {
		u.Log.Info("Snapshot offsite upload completed",
			"source", "server", "serverId", req.ServerID, "snapshotId", req.SnapshotID,
			"provider", req.Provider, "offsiteKey", objectKey, "bytes", info.Size())
	}
	return OffsiteUploadResult{Success: true, Status: "UPLOADED", Key: &objectKey}
}

func redactSecretFromError(msg, secret string) string {
	if secret != "" && strings.Contains(msg, secret) {
		return strings.ReplaceAll(msg, secret, OffsiteSecretPlaceholder)
	}
	return msg
}

// ValidateOffsiteEndpoint parses and validates an S3/MinIO endpoint against
// unsafe schemes, embedded credentials, paths, and SSRF IP/host rules.
func ValidateOffsiteEndpoint(provider, raw string, allowPrivate bool) (hostPort string, useSSL bool, err error) {
	return validateOffsiteEndpointWithResolver(context.Background(), provider, raw, allowPrivate, nil)
}

func validateOffsiteEndpointWithResolver(ctx context.Context, provider, raw string, allowPrivate bool, resolver netutil.HostResolver) (hostPort string, useSSL bool, err error) {
	endpoint := strings.TrimSpace(raw)
	if provider == "minio" {
		if endpoint == "" {
			return "", false, errors.New("missing MinIO endpoint")
		}
	} else if endpoint == "" {
		return "s3.amazonaws.com", true, nil
	}

	var parsed *url.URL
	if strings.Contains(endpoint, "://") {
		parsed, err = url.Parse(endpoint)
		if err != nil {
			return "", false, fmt.Errorf("invalid endpoint URL: %w", err)
		}
		if parsed.Scheme != "http" && parsed.Scheme != "https" {
			return "", false, fmt.Errorf("endpoint must use http or https scheme, got %q", parsed.Scheme)
		}
		useSSL = parsed.Scheme == "https"
	} else {
		if strings.ContainsAny(endpoint, "/?#@ \t\r\n") {
			return "", false, errors.New("invalid endpoint host")
		}
		parsed, err = url.Parse("https://" + endpoint)
		if err != nil {
			return "", false, fmt.Errorf("invalid endpoint host: %w", err)
		}
		useSSL = true
	}

	if parsed.User != nil {
		return "", false, errors.New("endpoint must not include userinfo")
	}
	if (parsed.Path != "" && parsed.Path != "/") || parsed.RawQuery != "" || parsed.Fragment != "" {
		return "", false, errors.New("endpoint must not include path, query, or fragment")
	}
	hostname := parsed.Hostname()
	if hostname == "" {
		return "", false, errors.New("endpoint host is empty")
	}
	if err := netutil.ValidateHostWithResolver(ctx, hostname, allowPrivate, resolver); err != nil {
		return "", false, fmt.Errorf("endpoint host rejected: %w", err)
	}
	return parsed.Host, useSSL, nil
}

func (u *S3OffsiteUploader) newMinioClient(ctx context.Context, provider string, config map[string]any, secretKey, objectKey string) (*minio.Client, string, string, error) {
	bucket := stringField(config, "bucket")
	accessKey := stringField(config, "accessKeyId")
	region := stringField(config, "region")
	if region == "" {
		region = "us-east-1"
	}

	allowPrivate := u.allowPrivate()
	host, useSSL, err := validateOffsiteEndpointWithResolver(ctx, provider, stringField(config, "endpoint"), allowPrivate, u.Resolver)
	if err != nil {
		return nil, "", "", err
	}

	transport := &netutil.SafeRedirectTransport{
		Base: netutil.SafeHTTPTransport(netutil.SafeDialOptions{
			AllowPrivate: allowPrivate,
			Timeout:      15 * time.Second,
			KeepAlive:    30 * time.Second,
			Resolver:     u.Resolver,
		}),
		AllowPrivate: allowPrivate,
		Resolver:     u.Resolver,
	}

	client, err := minio.New(host, &minio.Options{
		Creds:     credentials.NewStaticV4(accessKey, secretKey, ""),
		Secure:    useSSL,
		Region:    region,
		Transport: transport,
	})
	if err != nil {
		return nil, "", "", err
	}

	key := objectKey
	if prefix := strings.Trim(stringField(config, "prefix"), "/"); prefix != "" {
		key = prefix + "/" + objectKey
	}

	return client, bucket, key, nil
}

// openContainedSnapshotFile enforces strict root containment via os.OpenRoot,
// rejects symlinks at every path segment, and verifies the target is a regular
// file before returning the opened descriptor.
func openContainedSnapshotFile(rootDir, sourcePath string) (*os.File, os.FileInfo, error) {
	rootDir = strings.TrimSpace(rootDir)
	sourcePath = strings.TrimSpace(sourcePath)
	if rootDir == "" || sourcePath == "" {
		return nil, nil, errors.New("snapshot path is empty")
	}
	if strings.ContainsRune(rootDir, '\x00') || strings.ContainsRune(sourcePath, '\x00') {
		return nil, nil, errors.New("snapshot path contains NUL byte")
	}

	absRoot, err := filepath.Abs(rootDir)
	if err != nil {
		return nil, nil, fmt.Errorf("resolve snapshots root: %w", err)
	}
	absRoot = filepath.Clean(absRoot)

	var absSource string
	if filepath.IsAbs(sourcePath) {
		absSource = filepath.Clean(sourcePath)
	} else {
		absSource = filepath.Clean(filepath.Join(absRoot, sourcePath))
	}

	rel, err := filepath.Rel(absRoot, absSource)
	if err != nil || rel == "." || rel == ".." ||
		strings.HasPrefix(rel, ".."+string(os.PathSeparator)) || filepath.IsAbs(rel) {
		return nil, nil, errors.New("snapshot path escapes trusted snapshots root")
	}

	// Defense-in-depth prefix check alongside filepath.Rel.
	rootPrefix := absRoot
	if !strings.HasSuffix(rootPrefix, string(os.PathSeparator)) {
		rootPrefix += string(os.PathSeparator)
	}
	if !strings.HasPrefix(absSource, rootPrefix) {
		return nil, nil, errors.New("snapshot path escapes trusted snapshots root")
	}

	root, err := os.OpenRoot(absRoot)
	if err != nil {
		return nil, nil, fmt.Errorf("open snapshots root: %w", err)
	}
	defer func() { _ = root.Close() }()

	if err := rejectSymlinkComponents(root, rel); err != nil {
		return nil, nil, err
	}

	linfo, err := root.Lstat(rel)
	if err != nil {
		return nil, nil, err
	}
	if linfo.Mode()&os.ModeSymlink != 0 {
		return nil, nil, errors.New("snapshot source must not be a symlink")
	}
	if !linfo.Mode().IsRegular() {
		return nil, nil, errors.New("snapshot source must be a regular file")
	}

	file, err := root.Open(rel)
	if err != nil {
		return nil, nil, err
	}
	info, err := file.Stat()
	if err != nil {
		_ = file.Close()
		return nil, nil, err
	}
	if !info.Mode().IsRegular() {
		_ = file.Close()
		return nil, nil, errors.New("snapshot source must be a regular file")
	}
	return file, info, nil
}

func rejectSymlinkComponents(root *os.Root, rel string) error {
	parts := strings.Split(filepath.ToSlash(rel), "/")
	cur := ""
	for _, part := range parts {
		if part == "" || part == "." {
			continue
		}
		if cur == "" {
			cur = part
		} else {
			cur = cur + "/" + part
		}
		st, err := root.Lstat(filepath.FromSlash(cur))
		if err != nil {
			return err
		}
		if st.Mode()&os.ModeSymlink != 0 {
			return errors.New("snapshot path must not traverse symlinks")
		}
	}
	return nil
}
