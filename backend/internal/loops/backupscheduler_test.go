package loops

import (
	"testing"
	"time"
)

func TestSnapshotScheduleDue(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 7, 29, 12, 0, 0, 0, time.UTC)

	if !snapshotScheduleDue(now, time.Time{}, 60) {
		t.Fatal("never-run schedule should be due")
	}

	lastRun := now.Add(-30 * time.Minute)
	if snapshotScheduleDue(now, lastRun, 60) {
		t.Fatal("30m since last run with 60m interval should not be due")
	}

	lastRun = now.Add(-61 * time.Minute)
	if !snapshotScheduleDue(now, lastRun, 60) {
		t.Fatal("61m since last run with 60m interval should be due")
	}
}
