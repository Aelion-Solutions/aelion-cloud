package jobs

import (
	"encoding/json"
	"testing"
)

func TestJobArgsRoundTrip(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name string
		args any
	}{
		{"server_start", ServerStartArgs{ServerActionArgs: ServerActionArgs{Tracked: Tracked{TrackingID: "trk-1"}, ServerID: "srv-1"}}},
		{"server_stop", ServerStopArgs{ServerActionArgs: ServerActionArgs{Tracked: Tracked{TrackingID: "trk-2"}, ServerID: "srv-2"}}},
		{"server_restart", ServerRestartArgs{ServerActionArgs: ServerActionArgs{Tracked: Tracked{TrackingID: "trk-3"}, ServerID: "srv-3"}}},
		{"server_backup", ServerBackupArgs{Tracked: Tracked{TrackingID: "trk-4"}, ServerID: "srv-4", Compress: true}},
		{"system_cleanup", SystemCleanupArgs{Tracked: Tracked{TrackingID: "trk-5"}, OlderThanDays: 30}},
		{"template_sync", TemplateSyncArgs{Tracked: Tracked{TrackingID: "trk-6"}, TemplateID: "tpl-1", NodeIDs: []string{"n1"}}},
		{"offsite_upload", OffsiteBackupUploadArgs{Tracked: Tracked{TrackingID: "trk-7"}, ServerID: "srv-5", SnapshotID: "snap-1"}},
		{"log_retention", LogRetentionCleanupArgs{Tracked: Tracked{TrackingID: "trk-8"}, OlderThanDays: 14}},
		{"email_retry", EmailRetryArgs{Tracked: Tracked{TrackingID: "trk-9"}, To: "a@b.c", Subject: "hi", Body: "body"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			raw, err := json.Marshal(tc.args)
			if err != nil {
				t.Fatalf("marshal: %v", err)
			}
			got := trackingIDFromArgs(raw)
			var tracked Tracked
			if err := json.Unmarshal(raw, &tracked); err != nil {
				t.Fatalf("unmarshal tracked: %v", err)
			}
			if tracked.TrackingID == "" {
				t.Fatalf("expected trackingId in payload, got %s", string(raw))
			}
			if got != tracked.TrackingID {
				t.Fatalf("trackingIDFromArgs = %q, want %q", got, tracked.TrackingID)
			}
		})
	}
}

func TestJobArgsKindMatchesConstant(t *testing.T) {
	t.Parallel()

	if (ServerStartArgs{}).Kind() != KindServerStart {
		t.Fatalf("server start kind mismatch")
	}
	if (SystemCleanupArgs{}).Kind() != KindSystemCleanup {
		t.Fatalf("system cleanup kind mismatch")
	}
	if (OffsiteBackupUploadArgs{}).Kind() != KindOffsiteBackupUpload {
		t.Fatalf("offsite upload kind mismatch")
	}
}
