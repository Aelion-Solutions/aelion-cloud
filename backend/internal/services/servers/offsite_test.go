package servers

import "testing"

func TestFailClosedOffsiteUploader(t *testing.T) {
	t.Parallel()

	res := FailClosedOffsiteUploader{}.Upload(t.Context(), OffsiteUploadRequest{
		ServerID: "srv-1", SnapshotID: "snap-1", Provider: "s3",
		Config: map[string]any{
			"bucket": "b", "accessKeyId": "k", "secretAccessKey": "s",
		},
	})
	if res.Success || res.Status != "FAILED" || res.Error == nil || *res.Error == "" {
		t.Fatalf("expected fail-closed result, got %+v", res)
	}
}

func TestValidateOffsiteConfig(t *testing.T) {
	t.Parallel()

	valid, reason := validateOffsiteConfig("s3", map[string]any{
		"bucket": "snapshots", "accessKeyId": "key", "secretAccessKey": "secret",
	})
	if !valid || reason != "" {
		t.Fatalf("expected valid s3 config, got valid=%v reason=%q", valid, reason)
	}

	valid, reason = validateOffsiteConfig("minio", map[string]any{
		"bucket": "snapshots", "accessKeyId": "key", "secretAccessKey": "secret",
	})
	if valid || reason != "Missing MinIO endpoint" {
		t.Fatalf("expected minio endpoint error, got valid=%v reason=%q", valid, reason)
	}

	valid, reason = validateOffsiteConfig("minio", map[string]any{
		"bucket": "snapshots", "endpoint": "http://127.0.0.1:9000",
		"accessKeyId": "key", "secretAccessKey": "secret",
	})
	if !valid {
		t.Fatalf("expected valid minio config, got reason=%q", reason)
	}
}

func TestS3OffsiteUploaderMissingSourcePath(t *testing.T) {
	t.Parallel()

	u := &S3OffsiteUploader{}
	path := ""
	res := u.Upload(t.Context(), OffsiteUploadRequest{
		ServerID: "srv-1", SnapshotID: "snap-1", Provider: "s3",
		SourcePath: &path,
		Config: map[string]any{
			"bucket": "b", "accessKeyId": "k", "secretAccessKey": "s",
		},
	})
	if !res.Success || res.Status != "PENDING" {
		t.Fatalf("expected pending scaffold result, got %+v", res)
	}
}

func TestS3OffsiteUploaderInvalidConfig(t *testing.T) {
	t.Parallel()

	u := &S3OffsiteUploader{}
	path := "/tmp/snap.tar.gz"
	res := u.Upload(t.Context(), OffsiteUploadRequest{
		ServerID: "srv-1", SnapshotID: "snap-1", Provider: "s3",
		SourcePath: &path,
		Config:     map[string]any{"bucket": ""},
	})
	if res.Success || res.Status != "FAILED" || res.Error == nil {
		t.Fatalf("expected failed validation, got %+v", res)
	}
}
