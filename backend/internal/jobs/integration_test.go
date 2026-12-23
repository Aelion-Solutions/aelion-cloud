//go:build integration

package jobs_test

import (
	"testing"
	"time"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/jobs"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/testutil"
)

func TestRiver_SystemCleanupJobTransitions(t *testing.T) {
	h := testutil.NewHarness(t)
	ctx := h.Ctx

	row, err := jobs.Enqueue(ctx, h.Dispatcher, db.JobTypeSYSTEMCLEANUP, jobs.SystemCleanupArgs{OlderThanDays: 30}, jobs.DispatchOptions{})
	if err != nil {
		t.Fatalf("enqueue: %v", err)
	}

	var terminal db.JobStatus
	testutil.WaitFor(t, 15*time.Second, func() bool {
		got, err := h.Store.Queries.GetJobByID(ctx, row.ID)
		if err != nil {
			return false
		}
		terminal = got.Status
		return got.Status == db.JobStatusCOMPLETED || got.Status == db.JobStatusFAILED
	})

	if terminal != db.JobStatusCOMPLETED {
		t.Fatalf("expected completed job, got %s", terminal)
	}
}
