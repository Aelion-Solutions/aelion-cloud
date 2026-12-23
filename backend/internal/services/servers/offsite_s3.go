package servers

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"strings"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
)

// S3OffsiteUploader uploads snapshot archives to S3-compatible storage
// (ports backend/services/backups/offsite.ts with a real network client).
type S3OffsiteUploader struct {
	Log *slog.Logger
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

	client, bucket, objectKey, err := newMinioClient(req.Provider, req.Config, key)
	if err != nil {
		msg := err.Error()
		return OffsiteUploadResult{Success: false, Status: "FAILED", Error: &msg}
	}

	sourcePath := *req.SourcePath
	info, err := os.Stat(sourcePath)
	if err != nil {
		msg := fmt.Sprintf("Snapshot source not found: %v", err)
		return OffsiteUploadResult{Success: false, Status: "FAILED", Error: &msg}
	}

	contentType := "application/octet-stream"
	if _, err := client.FPutObject(ctx, bucket, objectKey, sourcePath, minio.PutObjectOptions{
		ContentType: contentType,
	}); err != nil {
		msg := fmt.Sprintf("Offsite upload failed: %v", err)
		return OffsiteUploadResult{Success: false, Status: "FAILED", Error: &msg}
	}

	if u.Log != nil {
		u.Log.Info("Snapshot offsite upload completed",
			"source", "server", "serverId", req.ServerID, "snapshotId", req.SnapshotID,
			"provider", req.Provider, "offsiteKey", objectKey, "bytes", info.Size())
	}
	status := "UPLOADED"
	return OffsiteUploadResult{Success: true, Status: status, Key: &objectKey}
}

func newMinioClient(provider string, config map[string]any, objectKey string) (*minio.Client, string, string, error) {
	bucket := stringField(config, "bucket")
	accessKey := stringField(config, "accessKeyId")
	secretKey := stringField(config, "secretAccessKey")
	region := stringField(config, "region")
	if region == "" {
		region = "us-east-1"
	}

	endpoint := stringField(config, "endpoint")
	secure := true
	if provider == "minio" {
		if endpoint == "" {
			return nil, "", "", fmt.Errorf("missing MinIO endpoint")
		}
	} else if endpoint == "" {
		endpoint = "s3.amazonaws.com"
	}

	useSSL := secure
	if strings.HasPrefix(endpoint, "http://") {
		useSSL = false
	}
	host := strings.TrimPrefix(strings.TrimPrefix(endpoint, "https://"), "http://")
	host = strings.TrimSuffix(host, "/")

	client, err := minio.New(host, &minio.Options{
		Creds:  credentials.NewStaticV4(accessKey, secretKey, ""),
		Secure: useSSL,
		Region: region,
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
