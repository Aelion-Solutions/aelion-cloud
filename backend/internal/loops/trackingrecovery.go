// trackingrecovery.go ports backend/services/jobs/tracking-recovery.ts
// and tracking-resolve.ts.
//
// TS's recoverStaleProcessingJobsByCutoff (real-queue jobs stuck by a
// worker crash) has no port here: River's own RescueStuckJobsAfter
// maintenance service (configured on the client, internal/jobs/client.go)
// covers every job with a river_job_id, which is now all of them except
// tracking-only rows. Only the tracking-only recovery path
// (recoverStaleTrackingJobsByCutoff) is ported, scoped via
// ListStaleTrackingOnlyJobs's `river_job_id IS NULL` filter.
package loops

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"

	applog "github.com/Aelion-Solutions/aelion-cloud/backend/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/ha"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

// DefaultTrackingRecoveryInterval matches TS's default intervalMs (60s).
const DefaultTrackingRecoveryInterval = 60 * time.Second

// DefaultStaleTrackingMinutes matches TS's DEFAULT_STALE_MINUTES.
const DefaultStaleTrackingMinutes = 5

// TrackingRecovery ports startTrackingJobRecoveryLoop's tracking-only path.
type TrackingRecovery struct {
	q            *db.Queries
	leader       *ha.Manager
	staleMinutes int
	log          *slog.Logger
}

// SetLeader attaches an optional HA distributed leader manager.
func (r *TrackingRecovery) SetLeader(leader *ha.Manager) {
	if r != nil {
		r.leader = leader
	}
}

func NewTrackingRecovery(q *db.Queries, staleMinutes int) *TrackingRecovery {
	if staleMinutes <= 0 {
		staleMinutes = DefaultStaleTrackingMinutes
	}
	return &TrackingRecovery{q: q, staleMinutes: staleMinutes, log: applog.With("jobs")}
}

// StartLoop ports startTrackingJobRecoveryLoop.
func (r *TrackingRecovery) StartLoop(ctx context.Context) {
	Start(ctx, DefaultTrackingRecoveryInterval, r.tick)
	r.log.Info("Tracking job recovery loop started", "source", "jobs", "intervalMs", DefaultTrackingRecoveryInterval.Milliseconds(), "staleMinutes", r.staleMinutes)
}

func (r *TrackingRecovery) tick(ctx context.Context) {
	defer recoverPanic(r.log, "tracking-recovery")
	leaseCtx, releaseLease, ok := r.leader.AcquireOrHoldContext(ctx, ha.LockTrackingRecovery, ha.TTLTrackingRecovery)
	if !ok {
		return
	}
	defer releaseLease()
	ctx = leaseCtx

	cutoff := time.Now().Add(-time.Duration(r.staleMinutes) * time.Minute)
	stale, err := r.q.ListStaleTrackingOnlyJobs(ctx, cutoff)
	if err != nil {
		r.log.Error("Failed to recover stale tracking jobs", "source", "jobs", "staleMinutes", r.staleMinutes, "error", err)
		return
	}
	if len(stale) == 0 {
		return
	}

	recovered := 0
	for _, job := range stale {
		if r.resolve(ctx, job) {
			recovered++
		}
	}
	if recovered > 0 {
		r.log.Warn("Recovered stale tracking jobs", "source", "jobs", "staleMinutes", r.staleMinutes, "recovered", recovered, "total", len(stale))
	}
}

// resolve ports resolveStaleTrackingJob.
func (r *TrackingRecovery) resolve(ctx context.Context, job db.Job) bool {
	if job.ResourceType != nil && *job.ResourceType == "server" && job.ResourceID != nil {
		server, err := r.q.GetServerByID(ctx, *job.ResourceID)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return r.fail(ctx, job.ID, fmt.Sprintf("[STALE_TRACKING] Deploy tracking expired after %d minute(s); server record was removed", r.staleMinutes))
			}
			r.log.Error("Failed to load server for stale tracking job", "source", "jobs", "jobId", job.ID, "error", err)
			return false
		}

		switch server.Status {
		case db.ServerStatusPROVISIONING:
			return r.fail(ctx, job.ID, fmt.Sprintf("[STALE_TRACKING] Provisioning did not finish within %d minute(s)", r.staleMinutes))
		case db.ServerStatusERROR:
			return r.fail(ctx, job.ID, "[STALE_TRACKING] Server provisioning failed")
		default:
			return r.complete(ctx, job.ID, map[string]any{
				"serverId": server.ID,
				"stage":    "complete",
				"message":  "Recovered from stale deploy tracking job",
			})
		}
	}

	if job.Progress >= 100 {
		return r.complete(ctx, job.ID, map[string]any{
			"stage":   "complete",
			"message": "Recovered stale tracking job at 100% progress",
		})
	}

	return r.fail(ctx, job.ID, fmt.Sprintf("[STALE_TRACKING] Tracking job exceeded %d minute(s) without terminal status", r.staleMinutes))
}

func (r *TrackingRecovery) complete(ctx context.Context, jobID string, data map[string]any) bool {
	result, _ := json.Marshal(data)
	if err := r.q.CompleteJobRow(ctx, db.CompleteJobRowParams{ID: jobID, Result: result}); err != nil {
		r.log.Error("Failed to complete tracking job", "source", "jobs", "jobId", jobID, "error", err)
		return false
	}
	return true
}

func (r *TrackingRecovery) fail(ctx context.Context, jobID, message string) bool {
	result, _ := json.Marshal(map[string]string{"reason": "STALE_TRACKING"})
	if err := r.q.FailJobRowPermanently(ctx, db.FailJobRowPermanentlyParams{ID: jobID, Error: &message, Result: result}); err != nil {
		r.log.Error("Failed to fail tracking job", "source", "jobs", "jobId", jobID, "error", err)
		return false
	}
	return true
}
