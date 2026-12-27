package jobs

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivertype"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/events"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/common"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

// trackingIDFromArgs extracts the embedded Tracked.TrackingID from a job's
// encoded args without a type switch over every registered JobArgs type.
// Unregistered/legacy jobs with no trackingId simply no-op in the hooks
// below.
func trackingIDFromArgs(encodedArgs []byte) string {
	var t Tracked
	_ = json.Unmarshal(encodedArgs, &t)
	return t.TrackingID
}

// TrackingHooks returns the global River hooks that keep the panel-visible
// `jobs` tracking row in sync with River's own job lifecycle. This is the
// Go replacement for the explicit claimJob/completeJob/failJob calls TS
// workers made around every processor (process-message.ts) - registering a
// hook once here means a new job kind can never forget to update its
// tracking row.
func TrackingHooks(q *db.Queries, pub events.Publisher, log *slog.Logger) []rivertype.Hook {
	if pub == nil {
		pub = events.NopPublisher{}
	}
	return []rivertype.Hook{
		river.HookWorkBeginFunc(func(ctx context.Context, job *rivertype.JobRow) error {
			trackingID := trackingIDFromArgs(job.EncodedArgs)
			if trackingID == "" {
				return nil
			}
			workerID := fmt.Sprintf("river-%d", job.ID)
			if err := q.MarkJobProcessing(ctx, db.MarkJobProcessingParams{
				ID:       trackingID,
				WorkerID: &workerID,
				Attempts: int32(job.Attempt),
			}); err != nil {
				log.Warn("failed to mark tracking job processing", "trackingId", trackingID, "riverJobId", job.ID, "error", err)
			} else {
				emitJobUpdated(ctx, q, pub, trackingID)
			}
			return nil
		}),
		river.HookWorkEndFunc(func(ctx context.Context, job *rivertype.JobRow, workErr error) error {
			workErr = unwrapTypedNil(workErr)
			trackingID := trackingIDFromArgs(job.EncodedArgs)
			if trackingID == "" {
				return workErr
			}
			hookCtx, cancel := detachedHookContext(ctx)
			defer cancel()
			resolveTrackingRow(hookCtx, q, log, trackingID, job, workErr)
			emitJobUpdated(hookCtx, q, pub, trackingID)
			return workErr
		}),
	}
}

const trackingHookTimeout = 10 * time.Second

// detachedHookContext returns a bounded context detached from the worker's
// cancellation/deadline so WorkEnd tracking-row updates succeed even when
// the job itself timed out or was cancelled.
func detachedHookContext(ctx context.Context) (context.Context, context.CancelFunc) {
	if ctx == nil {
		ctx = context.Background()
	}
	return context.WithTimeout(context.WithoutCancel(ctx), trackingHookTimeout)
}

// EmitJobUpdated ports queue.ts emitJobUpdate / publishJobUpdated.
func EmitJobUpdated(ctx context.Context, q *db.Queries, pub events.Publisher, jobID string) {
	emitJobUpdated(ctx, q, pub, jobID)
}

func emitJobUpdated(ctx context.Context, q *db.Queries, pub events.Publisher, jobID string) {
	if pub == nil {
		return
	}
	row, err := q.GetJobByID(ctx, jobID)
	if err != nil || row.CreatedBy == nil {
		return
	}
	pub.PublishJobUpdated(JobToProto(row), row.CreatedBy)
}

// resolveTrackingRow ports failClaimedJob's cancel/retry/permanent-fail
// branching (queue-fail.ts) plus completeJob's success path
// (queue-tracking.ts), driven by River's own attempt bookkeeping instead of
// a manually-tracked attempts column.
func resolveTrackingRow(ctx context.Context, q *db.Queries, log *slog.Logger, trackingID string, job *rivertype.JobRow, workErr error) {
	workErr = unwrapTypedNil(workErr)
	if ctx == nil || ctx.Err() != nil {
		var cancel context.CancelFunc
		ctx, cancel = detachedHookContext(ctx)
		defer cancel()
	}
	if workErr == nil {
		if err := q.CompleteJobRow(ctx, db.CompleteJobRowParams{ID: trackingID}); err != nil {
			log.Warn("failed to complete tracking job", "trackingId", trackingID, "error", err)
		}
		return
	}

	var cancelErr *rivertype.JobCancelError
	cancelled := errors.As(workErr, &cancelErr) || errors.Is(workErr, context.Canceled)

	reason := ClassifyFailureReason(workErr.Error())
	enriched := fmt.Sprintf("[%s] %s", reason, workErr.Error())

	if cancelled {
		if err := q.CancelJobRow(ctx, db.CancelJobRowParams{ID: trackingID, Error: &enriched}); err != nil {
			log.Warn("failed to cancel tracking job", "trackingId", trackingID, "error", err)
		}
		return
	}

	if trackingWillRetry(job.Attempt, job.MaxAttempts) {
		if err := q.RetryJobRow(ctx, db.RetryJobRowParams{ID: trackingID, Error: &enriched}); err != nil {
			log.Warn("failed to requeue tracking job", "trackingId", trackingID, "error", err)
		}
		return
	}

	resultJSON, _ := json.Marshal(map[string]string{"reason": reason})
	if err := q.FailJobRowPermanently(ctx, db.FailJobRowPermanentlyParams{ID: trackingID, Error: &enriched, Result: resultJSON}); err != nil {
		log.Warn("failed to permanently fail tracking job", "trackingId", trackingID, "error", err)
	}
}

// ErrorHandler ports the logger.error/warn calls scattered through
// queue-fail.ts into River's structured error/panic callbacks. The actual
// tracking-row transition happens in the WorkEnd hook above; this only
// logs (River invokes both independently for every failed attempt).
type ErrorHandler struct {
	Log *slog.Logger
}

func (h *ErrorHandler) HandleError(_ context.Context, job *rivertype.JobRow, err error) *river.ErrorHandlerResult {
	err = unwrapTypedNil(err)
	if err == nil {
		return nil
	}
	reason := ClassifyFailureReason(err.Error())
	h.Log.Error("job failed", "kind", job.Kind, "riverJobId", job.ID, "attempt", job.Attempt, "maxAttempts", job.MaxAttempts, "reason", reason, "error", err)
	return nil
}

func (h *ErrorHandler) HandlePanic(_ context.Context, job *rivertype.JobRow, panicVal any, trace string) *river.ErrorHandlerResult {
	h.Log.Error("job panicked", "kind", job.Kind, "riverJobId", job.ID, "panic", panicVal, "trace", trace)
	return nil
}

// unwrapTypedNil returns nil when err is a nil interface or a typed-nil
// pointer stored in an error interface (classic Go pitfall: err != nil is
// true, but calling Error() panics).
func unwrapTypedNil(err error) error {
	if err == nil {
		return nil
	}
	var se *common.ServiceError
	if errors.As(err, &se) && se == nil {
		return nil
	}
	return err
}

// trackingWillRetry mirrors River's retry decision: another attempt is
// scheduled while attempt < maxAttempts.
func trackingWillRetry(attempt, maxAttempts int) bool {
	return attempt < maxAttempts
}
