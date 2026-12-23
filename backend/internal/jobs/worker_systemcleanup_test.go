package jobs

import "testing"

func TestRetentionDays(t *testing.T) {
	t.Parallel()

	if got := retentionDays(0, defaultCleanupRetentionDays); got != 30 {
		t.Fatalf("zero configured should use default, got %d", got)
	}
	if got := retentionDays(14, defaultCleanupRetentionDays); got != 14 {
		t.Fatalf("positive configured should win, got %d", got)
	}
	if got := retentionDays(-5, DefaultLogRetentionDays); got != DefaultLogRetentionDays {
		t.Fatalf("negative configured should use default, got %d", got)
	}
}
