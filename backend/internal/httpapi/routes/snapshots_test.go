package routes

import "testing"

func TestValidateSnapshotSettingsPayload(t *testing.T) {
	i32 := func(v int32) *int32 { return &v }
	str := func(v string) *string { return &v }

	cases := []struct {
		name    string
		payload snapshotSettingsUpdatePayload
		wantErr bool
	}{
		{"empty payload is valid", snapshotSettingsUpdatePayload{}, false},
		{"intervalMinutes at lower bound", snapshotSettingsUpdatePayload{IntervalMinutes: i32(5)}, false},
		{"intervalMinutes at upper bound", snapshotSettingsUpdatePayload{IntervalMinutes: i32(10080)}, false},
		{"intervalMinutes below minimum", snapshotSettingsUpdatePayload{IntervalMinutes: i32(4)}, true},
		{"intervalMinutes above maximum", snapshotSettingsUpdatePayload{IntervalMinutes: i32(10081)}, true},
		{"intervalMinutes negative", snapshotSettingsUpdatePayload{IntervalMinutes: i32(-1)}, true},
		{"offsiteTarget s3 is valid", snapshotSettingsUpdatePayload{OffsiteTarget: str("s3")}, false},
		{"offsiteTarget minio is valid", snapshotSettingsUpdatePayload{OffsiteTarget: str("minio")}, false},
		{"offsiteTarget invalid value", snapshotSettingsUpdatePayload{OffsiteTarget: str("gcs")}, true},
		{"offsiteTarget empty string is invalid", snapshotSettingsUpdatePayload{OffsiteTarget: str("")}, true},
		{
			"valid combo of all fields",
			snapshotSettingsUpdatePayload{
				IntervalMinutes: i32(60),
				OffsiteTarget:   str("s3"),
				OffsiteConfig:   map[string]any{"bucket": "backups"},
			},
			false,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := validateSnapshotSettingsPayload(tc.payload)
			if tc.wantErr && got == "" {
				t.Errorf("expected validation error, got none")
			}
			if !tc.wantErr && got != "" {
				t.Errorf("expected no validation error, got %q", got)
			}
		})
	}
}
