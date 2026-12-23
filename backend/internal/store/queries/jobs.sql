-- jobs queries (phase 5: River job system). Ports the Prisma access in
-- backend/services/jobs/queue.ts, queue-tracking.ts, queue-fail.ts and
-- queue-cancel.ts. River (river_job / river_leader / ... tables, migrated
-- separately via jobs.MigrateRiver) is the execution engine; this `jobs`
-- table remains the user-facing tracking record joined to it via
-- river_job_id.

-- name: CreateJob :one
-- Ports JobQueueService.createJob's prisma.job.create (insert-time status is
-- always PENDING; the caller commits this in the same transaction as the
-- River job insert so both rows are created atomically or not at all).
INSERT INTO jobs (
  id, type, status, priority, payload, resource_type, resource_id,
  max_attempts, created_by, message_id
) VALUES (
  $1, $2, 'PENDING', $3, $4, $5, $6, $7, $8, $9
)
RETURNING *;

-- name: CreateJobIdempotent :one
-- Atomic insert-or-return-existing for idempotency keys. The no-op
-- DO UPDATE clause lets RETURNING * return the existing row on conflict.
-- WHERE clause must match the partial unique index
-- jobs_message_id_created_by_uidx (message_id IS NOT NULL).
INSERT INTO jobs (
  id, type, status, priority, payload, resource_type, resource_id,
  max_attempts, created_by, message_id
) VALUES (
  $1, $2, 'PENDING', $3, $4, $5, $6, $7, $8, $9
)
ON CONFLICT (message_id, created_by) WHERE (message_id IS NOT NULL) DO UPDATE SET message_id = EXCLUDED.message_id
RETURNING *;

-- name: GetJobByMessageID :one
-- Ports getJobByMessageId (Idempotency-Key replay for job create).
SELECT * FROM jobs
WHERE message_id = $1
  AND (sqlc.narg('created_by')::text IS NULL OR created_by = sqlc.narg('created_by'))
ORDER BY created_at DESC
LIMIT 1;

-- name: SetJobRiverID :exec
-- Links a tracking row to its River job once InsertTx returns an ID
-- (still inside the same transaction as CreateJob).
UPDATE jobs SET river_job_id = $2 WHERE id = $1;

-- name: GetJobByID :one
SELECT * FROM jobs WHERE id = $1;

-- name: MarkJobProcessing :exec
-- Ports claimJob's status/startedAt/claimedAt/workerId/attempts update.
-- started_at is only set on the first attempt (COALESCE), matching the TS
-- row never resetting startedAt to a later attempt's time.
UPDATE jobs SET
  status     = 'PROCESSING',
  started_at = COALESCE(started_at, now()),
  claimed_at = now(),
  worker_id  = $2,
  attempts   = $3,
  version    = version + 1
WHERE id = $1;

-- name: CompleteJobRow :exec
-- Ports completeJob/completeTrackingJobById's success update.
UPDATE jobs SET
  status       = 'COMPLETED',
  progress     = 100,
  result       = $2,
  completed_at = now(),
  version      = version + 1
WHERE id = $1;

-- name: RetryJobRow :exec
-- Ports requeueAfterFailure: job goes back to PENDING pending River's own
-- retry scheduling (no messageId/queue dance needed - River owns the
-- schedule). worker_id/claimed_at are cleared like the TS row.
UPDATE jobs SET
  status     = 'PENDING',
  error      = $2,
  worker_id  = NULL,
  claimed_at = NULL,
  version    = version + 1
WHERE id = $1;

-- name: FailJobRowPermanently :exec
-- Ports permanentFailWithDeadLetter's row update (River's own discarded
-- job list is the dead-letter queue now; no separate DLQ message needed).
UPDATE jobs SET
  status       = 'FAILED',
  error        = $2,
  result       = $3,
  completed_at = now(),
  version      = version + 1
WHERE id = $1;

-- name: CancelJobRow :exec
-- Ports cancelAfterRequest / cancelJobById's PENDING-cancel branch.
UPDATE jobs SET
  status       = 'CANCELLED',
  error        = $2,
  completed_at = now(),
  version      = version + 1
WHERE id = $1;

-- name: RequestJobCancellation :exec
-- Ports cancelJobById's PROCESSING branch: record the request: the
-- WorkEnd hook resolves the actual CANCELLED transition once River's
-- context cancellation propagates and the worker returns.
UPDATE jobs SET
  cancel_requested_at = now(),
  cancel_requested_by = $2,
  version = version + 1
WHERE id = $1 AND status IN ('PENDING', 'PROCESSING');

-- name: UpdateJobProgress :exec
-- Ports updateProgress.
UPDATE jobs SET
  progress = $2,
  result   = COALESCE($3, result),
  version  = version + 1
WHERE id = $1;

-- name: ListStaleTrackingOnlyJobs :many
-- Ports recoverStaleTrackingJobsByCutoff, scoped to tracking-only rows
-- (river_job_id IS NULL - the debt-fix replacement for the TS
-- queueName = 'jobs.tracking' filter). Rows with a River job are covered
-- by River's own stuck-job rescuer (RescueStuckJobsAfter) instead.
SELECT * FROM jobs
WHERE river_job_id IS NULL
  AND (
    (status = 'PENDING' AND created_at < $1)
    OR (status = 'PROCESSING' AND (started_at < $1 OR (started_at IS NULL AND created_at < $1)))
  );

-- name: FailTrackingJobsByResource :execrows
-- Ports the provisioning-recovery loop's tx.job.updateMany tail (fails any
-- in-flight tracking row for a resource, e.g. a stale SERVER_DEPLOY row for
-- a server that was just force-errored).
UPDATE jobs SET
  status       = 'FAILED',
  error        = $4,
  completed_at = now(),
  version      = version + 1
WHERE type = $1 AND resource_type = $2 AND resource_id = $3
  AND river_job_id IS NULL
  AND status IN ('PENDING', 'PROCESSING');

-- name: CleanupOldJobs :execrows
-- Ports cleanupOldJobs (system.cleanup processor).
DELETE FROM jobs
WHERE status IN ('COMPLETED', 'FAILED', 'CANCELLED') AND completed_at < $1;

-- name: ListJobs :many
SELECT * FROM jobs
WHERE (
    sqlc.narg('types')::job_type[] IS NULL
    OR cardinality(sqlc.narg('types')::job_type[]) = 0
    OR type = ANY(sqlc.narg('types')::job_type[])
  )
  AND (
    sqlc.narg('statuses')::job_status[] IS NULL
    OR cardinality(sqlc.narg('statuses')::job_status[]) = 0
    OR status = ANY(sqlc.narg('statuses')::job_status[])
  )
  AND (sqlc.narg('created_by')::text IS NULL OR created_by = sqlc.narg('created_by'))
  AND (sqlc.narg('resource_type')::text IS NULL OR resource_type = sqlc.narg('resource_type'))
  AND (sqlc.narg('resource_id')::text IS NULL OR resource_id = sqlc.narg('resource_id'))
ORDER BY priority DESC, created_at DESC
LIMIT sqlc.arg('limit') OFFSET sqlc.arg('offset');

-- name: CountJobs :one
SELECT count(*)::int FROM jobs
WHERE (
    sqlc.narg('types')::job_type[] IS NULL
    OR cardinality(sqlc.narg('types')::job_type[]) = 0
    OR type = ANY(sqlc.narg('types')::job_type[])
  )
  AND (
    sqlc.narg('statuses')::job_status[] IS NULL
    OR cardinality(sqlc.narg('statuses')::job_status[]) = 0
    OR status = ANY(sqlc.narg('statuses')::job_status[])
  )
  AND (sqlc.narg('created_by')::text IS NULL OR created_by = sqlc.narg('created_by'))
  AND (sqlc.narg('resource_type')::text IS NULL OR resource_type = sqlc.narg('resource_type'))
  AND (sqlc.narg('resource_id')::text IS NULL OR resource_id = sqlc.narg('resource_id'));

-- name: JobStatusCounts :many
SELECT status, count(*)::int AS count FROM jobs GROUP BY status;

-- name: JobTypeCounts :many
SELECT type, count(*)::int AS count FROM jobs GROUP BY type;

-- name: ClearTerminalJobs :execrows
DELETE FROM jobs WHERE status IN ('COMPLETED', 'FAILED', 'CANCELLED');

-- name: ClearAllTrackingJobs :execrows
DELETE FROM jobs WHERE sqlc.arg('include_terminal')::bool OR status NOT IN ('COMPLETED', 'FAILED', 'CANCELLED');
