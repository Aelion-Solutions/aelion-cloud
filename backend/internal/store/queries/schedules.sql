-- F3: Scheduled tasks and execution run history queries.

-- name: ListScheduledTasks :many
SELECT * FROM scheduled_tasks
ORDER BY created_at ASC, name ASC;

-- name: GetScheduledTaskByID :one
SELECT * FROM scheduled_tasks
WHERE id = $1;

-- name: InsertScheduledTask :one
INSERT INTO scheduled_tasks (
  id, name, cron_expr, timezone, target_type, target_id,
  action, payload_json, enabled, next_run_at
) VALUES (
  $1, $2, $3, $4, $5, $6,
  $7, $8, $9, $10
)
RETURNING *;

-- name: UpdateScheduledTask :one
UPDATE scheduled_tasks
SET
  name         = $2,
  cron_expr    = $3,
  timezone     = $4,
  target_type  = $5,
  target_id    = $6,
  action       = $7,
  payload_json = $8,
  enabled      = $9,
  next_run_at  = $10,
  updated_at   = now()
WHERE id = $1
RETURNING *;

-- name: DeleteScheduledTask :execrows
DELETE FROM scheduled_tasks WHERE id = $1;

-- name: ClaimDueScheduledTasks :many
SELECT * FROM scheduled_tasks
WHERE enabled = true
  AND next_run_at IS NOT NULL
  AND next_run_at <= $1
ORDER BY next_run_at ASC
FOR UPDATE SKIP LOCKED
LIMIT $2;

-- name: AdvanceScheduledTaskNextRun :exec
UPDATE scheduled_tasks
SET
  next_run_at = $2,
  last_run_at = $3,
  updated_at  = now()
WHERE id = $1;

-- name: UpdateScheduledTaskResult :exec
UPDATE scheduled_tasks
SET
  last_run_at = $2,
  last_status = $3,
  last_error  = $4,
  updated_at  = now()
WHERE id = $1;

-- name: InsertScheduledTaskRun :one
INSERT INTO scheduled_task_runs (
  id, task_id, started_at, status, targets_total, triggered_by
) VALUES (
  $1, $2, $3, $4, $5, $6
)
RETURNING *;

-- name: CompleteScheduledTaskRun :one
UPDATE scheduled_task_runs
SET
  finished_at       = $2,
  status            = $3,
  targets_total     = $4,
  targets_succeeded = $5,
  targets_failed    = $6,
  output            = $7,
  error             = $8
WHERE id = $1
RETURNING *;

-- name: ListScheduledTaskRuns :many
SELECT * FROM scheduled_task_runs
WHERE task_id = $1
ORDER BY started_at DESC, id DESC
LIMIT $2;

-- name: ListServersByTagID :many
SELECT s.*
FROM servers s
INNER JOIN server_tags st ON st.server_id = s.id
WHERE st.tag_id = $1
ORDER BY s.name ASC;

-- name: ListGroupIDsByTagID :many
SELECT gt.group_id
FROM group_tags gt
WHERE gt.tag_id = $1
ORDER BY gt.group_id ASC;
