-- +goose Up
-- Treat NULL created_by values as equal in the partial unique index so
-- idempotency keys deduplicate system-initiated jobs (created_by IS NULL)
-- as well as user-initiated jobs.
DROP INDEX IF EXISTS jobs_message_id_created_by_uidx;
CREATE UNIQUE INDEX IF NOT EXISTS jobs_message_id_created_by_uidx
  ON jobs (message_id, created_by) NULLS NOT DISTINCT
  WHERE message_id IS NOT NULL;

-- +goose Down
DROP INDEX IF EXISTS jobs_message_id_created_by_uidx;
CREATE UNIQUE INDEX IF NOT EXISTS jobs_message_id_created_by_uidx
  ON jobs (message_id, created_by)
  WHERE message_id IS NOT NULL;
