package servers

import (
	"context"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/secrets"
)

type staticHostResolver struct {
	ips []net.IPAddr
}

func (r staticHostResolver) LookupIPAddr(_ context.Context, _ string) ([]net.IPAddr, error) {
	return r.ips, nil
}

func TestOpenContainedSnapshotFileSecurity(t *testing.T) {
	base := t.TempDir()
	rootDir := filepath.Join(base, "snapshots")
	if err := os.MkdirAll(filepath.Join(rootDir, "srv-1"), 0o755); err != nil {
		t.Fatal(err)
	}
	goodPath := filepath.Join(rootDir, "srv-1", "snap-1.tar.gz")
	if err := os.WriteFile(goodPath, []byte("snapshot-payload"), 0o644); err != nil {
		t.Fatal(err)
	}

	// Sibling directory with matching prefix ("snapshots-evil") must NOT bypass containment.
	evilDir := filepath.Join(base, "snapshots-evil")
	if err := os.MkdirAll(evilDir, 0o755); err != nil {
		t.Fatal(err)
	}
	evilFile := filepath.Join(evilDir, "secret.env")
	if err := os.WriteFile(evilFile, []byte("JWT_SECRET=topsecret"), 0o600); err != nil {
		t.Fatal(err)
	}

	// Positive: absolute and relative paths under root succeed.
	for _, candidate := range []string{goodPath, filepath.Join("srv-1", "snap-1.tar.gz")} {
		f, info, err := openContainedSnapshotFile(rootDir, candidate)
		if err != nil {
			t.Fatalf("expected %q to open cleanly: %v", candidate, err)
		}
		got, _ := io.ReadAll(f)
		_ = f.Close()
		if string(got) != "snapshot-payload" || info.Size() != int64(len("snapshot-payload")) {
			t.Fatalf("unexpected file contents %q size=%d", string(got), info.Size())
		}
	}

	// Negative: escape paths, prefix collision, directories, empty, NUL bytes.
	badPaths := []string{
		"",
		"   ",
		"bad\x00path",
		"../snapshots-evil/secret.env",
		evilFile,
		filepath.Join(rootDir, "srv-1"), // directory, not regular file
		rootDir,
	}
	for _, p := range badPaths {
		if f, _, err := openContainedSnapshotFile(rootDir, p); err == nil {
			_ = f.Close()
			t.Fatalf("expected openContainedSnapshotFile(%q) to fail", p)
		}
	}

	// Negative: symlinks (file symlink + directory symlink) must be rejected.
	fileLink := filepath.Join(rootDir, "srv-1", "link.tar.gz")
	if err := os.Symlink(evilFile, fileLink); err != nil {
		if runtime.GOOS == "windows" {
			t.Logf("skipping symlink assertion on unprivileged Windows runner: %v", err)
			return
		}
		t.Fatalf("create file symlink: %v", err)
	}
	if f, _, err := openContainedSnapshotFile(rootDir, fileLink); err == nil {
		_ = f.Close()
		t.Fatal("expected file symlink to be rejected")
	}

	dirLink := filepath.Join(rootDir, "linked-dir")
	if err := os.Symlink(evilDir, dirLink); err != nil {
		t.Fatalf("create dir symlink: %v", err)
	}
	if f, _, err := openContainedSnapshotFile(rootDir, filepath.Join(dirLink, "secret.env")); err == nil {
		_ = f.Close()
		t.Fatal("expected symlinked parent directory to be rejected")
	}
}

func TestS3OffsiteUploaderSSRFContainmentAndEncryption(t *testing.T) {
	snapRoot := t.TempDir()
	snapPath := filepath.Join(snapRoot, "snap-1.tar.gz")
	if err := os.WriteFile(snapPath, []byte("backup-archive"), 0o644); err != nil {
		t.Fatal(err)
	}
	outsidePath := filepath.Join(t.TempDir(), "secrets.enc")
	if err := os.WriteFile(outsidePath, []byte("panel-master-secret"), 0o600); err != nil {
		t.Fatal(err)
	}

	var uploadedBody string
	s3Srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPut {
			b, _ := io.ReadAll(r.Body)
			uploadedBody = string(b)
			w.Header().Set("ETag", `"etag-ok"`)
			w.WriteHeader(http.StatusOK)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer s3Srv.Close()

	// 1. Default uploader blocks localhost/private endpoints (SSRF default-deny).
	defaultUploader := &S3OffsiteUploader{
		Log:         slog.Default(),
		AllowedRoot: snapRoot,
	}
	resBlockedLoopback := defaultUploader.Upload(context.Background(), OffsiteUploadRequest{
		ServerID: "srv-1", SnapshotID: "snap-1", Provider: "minio",
		SourcePath: &snapPath,
		Config: map[string]any{
			"bucket": "backups", "endpoint": s3Srv.URL,
			"accessKeyId": "ak", "secretAccessKey": "sk-super-secret",
		},
	})
	if resBlockedLoopback.Success || resBlockedLoopback.Status != "FAILED" {
		t.Fatalf("expected default uploader to block loopback endpoint, got %+v", resBlockedLoopback)
	}
	if resBlockedLoopback.Error != nil && strings.Contains(*resBlockedLoopback.Error, "sk-super-secret") {
		t.Fatalf("secret leaked in error message: %q", *resBlockedLoopback.Error)
	}

	// 2. Cloud metadata & unsafe schemes are blocked EVEN with AllowPrivateEndpoints=true.
	privUploader := &S3OffsiteUploader{
		Log:                   slog.Default(),
		AllowedRoot:           snapRoot,
		AllowPrivateEndpoints: true,
	}
	for _, badEP := range []string{
		"http://169.254.169.254",
		"http://169.254.169.254:80",
		"http://metadata.google.internal",
		"http://[fd00:ec2::254]",
		"file:///etc/passwd",
		"ftp://s3.example.com",
		"https://user:pass@s3.example.com",
		"https://s3.example.com/path/inject",
		"s3.example.com/bad",
	} {
		res := privUploader.Upload(context.Background(), OffsiteUploadRequest{
			ServerID: "srv-1", SnapshotID: "snap-1", Provider: "minio",
			SourcePath: &snapPath,
			Config: map[string]any{
				"bucket": "backups", "endpoint": badEP,
				"accessKeyId": "ak", "secretAccessKey": "sk",
			},
		})
		if res.Success || res.Status != "FAILED" {
			t.Fatalf("expected endpoint %q to be rejected, got %+v", badEP, res)
		}
	}

	// 3. Redirect from allowed S3 server to cloud metadata is blocked!
	redirSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Location", "http://169.254.169.254/latest/meta-data/")
		w.WriteHeader(http.StatusTemporaryRedirect)
	}))
	defer redirSrv.Close()
	resRedir := privUploader.Upload(context.Background(), OffsiteUploadRequest{
		ServerID: "srv-1", SnapshotID: "snap-1", Provider: "minio",
		SourcePath: &snapPath,
		Config: map[string]any{
			"bucket": "backups", "endpoint": redirSrv.URL,
			"accessKeyId": "ak", "secretAccessKey": "sk",
		},
	})
	if resRedir.Success || resRedir.Status != "FAILED" {
		t.Fatalf("expected redirect to metadata IP to fail, got %+v", resRedir)
	}

	// 4. File outside AllowedRoot is rejected (blocks arbitrary panel-host file exfil).
	resOutside := privUploader.Upload(context.Background(), OffsiteUploadRequest{
		ServerID: "srv-1", SnapshotID: "snap-1", Provider: "minio",
		SourcePath: &outsidePath,
		Config: map[string]any{
			"bucket": "backups", "endpoint": s3Srv.URL,
			"accessKeyId": "ak", "secretAccessKey": "sk",
		},
	})
	if resOutside.Success || resOutside.Status != "FAILED" {
		t.Fatalf("expected file outside AllowedRoot to be rejected, got %+v", resOutside)
	}

	// 5. Encrypted secretAccessKey round-trip (encrypt -> sanitize -> decrypt -> upload).
	secMgr := secrets.NewManager()
	secMgr.SetMasterSecret("0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef")
	sealedCfg, err := SealOffsiteConfig(map[string]any{
		"bucket": "backups", "endpoint": s3Srv.URL,
		"accessKeyId": "ak", "secretAccessKey": "my-plain-s3-secret",
	}, "srv-1", secMgr)
	if err != nil {
		t.Fatalf("SealOffsiteConfig: %v", err)
	}
	cipherVal, _ := sealedCfg["secretAccessKey"].(string)
	if !secrets.IsRecoverableSecretCiphertext(cipherVal) || strings.Contains(cipherVal, "my-plain-s3-secret") {
		t.Fatalf("expected encrypted secretAccessKey, got %q", cipherVal)
	}
	sanitized := SanitizeOffsiteConfigForResponse(sealedCfg)
	if sanitized["secretAccessKey"] != OffsiteSecretPlaceholder {
		t.Fatalf("expected redacted placeholder, got %v", sanitized["secretAccessKey"])
	}

	// Without Secrets manager attached, encrypted secret fails closed.
	resNoKey := privUploader.Upload(context.Background(), OffsiteUploadRequest{
		ServerID: "srv-1", SnapshotID: "snap-1", Provider: "minio",
		SourcePath: &snapPath, Config: sealedCfg,
	})
	if resNoKey.Success || resNoKey.Status != "FAILED" {
		t.Fatalf("expected encrypted secret without secrets manager to fail closed, got %+v", resNoKey)
	}

	// With Secrets manager attached, upload decrypts and succeeds cleanly!
	privUploader.SetSecrets(secMgr)
	resOK := privUploader.Upload(context.Background(), OffsiteUploadRequest{
		ServerID: "srv-1", SnapshotID: "snap-1", Provider: "minio",
		SourcePath: &snapPath, Config: sealedCfg,
	})
	if !resOK.Success || resOK.Status != "UPLOADED" || !strings.Contains(uploadedBody, "backup-archive") {
		t.Fatalf("expected encrypted upload to succeed, got %+v body=%q", resOK, uploadedBody)
	}

	// 6. Env opt-in OFFSITE_ALLOW_PRIVATE_ENDPOINTS + OFFSITE_SNAPSHOTS_ROOT works for self-hosted MinIO.
	t.Setenv(EnvOffsiteAllowPrivateEndpoints, "true")
	t.Setenv(EnvOffsiteSnapshotsRoot, snapRoot)
	envUploader := &S3OffsiteUploader{Log: slog.Default()}
	envUploader.SetSecrets(secMgr)
	resEnv := envUploader.Upload(context.Background(), OffsiteUploadRequest{
		ServerID: "srv-1", SnapshotID: "snap-1", Provider: "minio",
		SourcePath: &snapPath, Config: sealedCfg,
	})
	if !resEnv.Success || resEnv.Status != "UPLOADED" {
		t.Fatalf("expected env-configured self-hosted MinIO upload to succeed, got %+v", resEnv)
	}
}

func TestMergeAndSealAndOpenOffsiteSecretBackwardCompat(t *testing.T) {
	secMgr := secrets.NewManager()
	secMgr.SetMasterSecret("fedcba9876543210fedcba9876543210fedcba9876543210fedcba9876543210")

	// Legacy plaintext reads cleanly.
	plain, err := OpenOffsiteSecret("legacy-plaintext-key", "srv-1", secMgr)
	if err != nil || plain != "legacy-plaintext-key" {
		t.Fatalf("legacy plaintext read failed: %q err=%v", plain, err)
	}

	// Re-saving with placeholder preserves and upgrades legacy plaintext to ciphertext.
	upgraded, err := MergeAndSealOffsiteConfig(
		map[string]any{"bucket": "b", "secretAccessKey": OffsiteSecretPlaceholder},
		map[string]any{"bucket": "b", "secretAccessKey": "legacy-plaintext-key"},
		"srv-1", secMgr,
	)
	if err != nil {
		t.Fatalf("MergeAndSealOffsiteConfig: %v", err)
	}
	sealed, _ := upgraded["secretAccessKey"].(string)
	if !secrets.IsRecoverableSecretCiphertext(sealed) {
		t.Fatalf("expected upgraded ciphertext, got %q", sealed)
	}
	opened, err := OpenOffsiteSecret(sealed, "srv-1", secMgr)
	if err != nil || opened != "legacy-plaintext-key" {
		t.Fatalf("OpenOffsiteSecret roundtrip failed: %q err=%v", opened, err)
	}

	// SealOffsiteConfig is idempotent on existing ciphertext and falls back cleanly when master secret unavailable.
	again, err := SealOffsiteConfig(upgraded, "srv-1", secMgr)
	if err != nil || again["secretAccessKey"] != sealed {
		t.Fatalf("expected idempotent seal, got %+v err=%v", again, err)
	}
	emptyMgr := secrets.NewManager()
	unsealed, err := SealOffsiteConfig(map[string]any{"secretAccessKey": "plain"}, "srv-1", emptyMgr)
	if err != nil || unsealed["secretAccessKey"] != "plain" {
		t.Fatalf("expected fallback without master secret, got %+v err=%v", unsealed, err)
	}

	// ValidateOffsiteEndpoint allows default S3 (empty endpoint) and valid public hostnames.
	host, useSSL, err := ValidateOffsiteEndpoint("s3", "", false)
	if err != nil || host != "s3.amazonaws.com" || !useSSL {
		t.Fatalf("default s3 endpoint: host=%q ssl=%v err=%v", host, useSSL, err)
	}
	host, useSSL, err = validateOffsiteEndpointWithResolver(
		context.Background(), "s3", "s3.eu-central-1.example.com", false,
		staticHostResolver{ips: []net.IPAddr{{IP: net.ParseIP("8.8.8.8")}}},
	)
	if err != nil || host != "s3.eu-central-1.example.com" || !useSSL {
		t.Fatalf("bare public host: host=%q ssl=%v err=%v", host, useSSL, err)
	}
	if _, _, err := ValidateOffsiteEndpoint("minio", "", false); err == nil {
		t.Fatal("expected missing MinIO endpoint error")
	}

	// redactSecretFromError masks secret material if ever echoed in an error string.
	if got := redactSecretFromError("dial failed with secret=my-secret-xyz", "my-secret-xyz"); strings.Contains(got, "my-secret-xyz") || !strings.Contains(got, OffsiteSecretPlaceholder) {
		t.Fatalf("expected secret redacted from error, got %q", got)
	}
	// Default snapshotsRoot falls back cleanly to <dataDir>/snapshots when AllowedRoot & env are unset.
	t.Setenv(EnvOffsiteSnapshotsRoot, "")
	if root := (&S3OffsiteUploader{}).snapshotsRoot(); !strings.HasSuffix(filepath.ToSlash(root), "/snapshots") {
		t.Fatalf("unexpected default snapshotsRoot: %q", root)
	}
}
