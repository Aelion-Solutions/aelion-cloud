// offsite.go ports backend/services/backups/offsite.ts. Production uploads
// use S3OffsiteUploader. ScaffoldOffsiteUploader is test-only (no network I/O).
// FailClosedOffsiteUploader is the nil-uploader fallback for live paths.
package servers

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
)

// OffsiteUploadRequest ports SnapshotOffsiteUploadRequest.
type OffsiteUploadRequest struct {
	ServerID   string
	SnapshotID string
	Provider   string // "s3" | "minio"
	SourcePath *string
	SizeBytes  *int64
	Config     map[string]any
}

// OffsiteUploadResult ports SnapshotOffsiteUploadResult.
type OffsiteUploadResult struct {
	Success bool
	Status  string // "UPLOADED" | "FAILED" | "PENDING"
	Key     *string
	Error   *string
}

// OffsiteUploader ports runOffsiteUploadScaffold's adapter contract.
type OffsiteUploader interface {
	Upload(ctx context.Context, req OffsiteUploadRequest) OffsiteUploadResult
}

// FailClosedOffsiteUploader rejects uploads when no real uploader was wired.
type FailClosedOffsiteUploader struct{}

func (FailClosedOffsiteUploader) Upload(_ context.Context, _ OffsiteUploadRequest) OffsiteUploadResult {
	msg := "Offsite uploader not configured"
	return OffsiteUploadResult{Success: false, Status: "FAILED", Error: &msg}
}

// ScaffoldOffsiteUploader validates config and records intent without network I/O.
// Test-only - do not wire into production RegisterWorkers or routes.
type ScaffoldOffsiteUploader struct {
	Log *slog.Logger
}

func stringField(config map[string]any, key string) string {
	if v, ok := config[key].(string); ok {
		return v
	}
	return ""
}

// validateOffsiteConfig ports S3LikeAdapter.validateConfig.
func validateOffsiteConfig(provider string, config map[string]any) (bool, string) {
	bucket := stringField(config, "bucket")
	endpoint := stringField(config, "endpoint")
	accessKeyID := stringField(config, "accessKeyId")
	secretAccessKey := stringField(config, "secretAccessKey")

	if strings.TrimSpace(bucket) == "" {
		return false, "Missing snapshot offsite bucket"
	}
	if provider == "minio" && strings.TrimSpace(endpoint) == "" {
		return false, "Missing MinIO endpoint"
	}
	if strings.TrimSpace(accessKeyID) == "" {
		return false, "Missing accessKeyId"
	}
	if strings.TrimSpace(secretAccessKey) == "" {
		return false, "Missing secretAccessKey"
	}
	return true, ""
}

// Upload ports runOffsiteUploadScaffold (test helper).
func (u *ScaffoldOffsiteUploader) Upload(_ context.Context, req OffsiteUploadRequest) OffsiteUploadResult {
	valid, reason := validateOffsiteConfig(req.Provider, req.Config)
	if !valid {
		if reason == "" {
			reason = "Invalid snapshot offsite configuration"
		}
		return OffsiteUploadResult{Success: false, Status: "FAILED", Error: &reason}
	}

	key := fmt.Sprintf("%s/%s", req.ServerID, req.SnapshotID)
	if u.Log != nil {
		u.Log.Info("Snapshot offsite scaffold upload invoked",
			"source", "server", "serverId", req.ServerID, "snapshotId", req.SnapshotID,
			"provider", req.Provider, "offsiteKey", key)
	}
	return OffsiteUploadResult{Success: true, Status: "PENDING", Key: &key}
}
