-- +goose Up
-- Make job idempotency keys unique per creator to eliminate the
-- check-then-insert race in POST /api/jobs.
DROP INDEX IF EXISTS jobs_message_id_created_by_idx;
CREATE UNIQUE INDEX IF NOT EXISTS jobs_message_id_created_by_uidx ON jobs (message_id, created_by) WHERE message_id IS NOT NULL;

-- +goose Down
DROP INDEX IF EXISTS jobs_message_id_created_by_uidx;
CREATE INDEX IF NOT EXISTS jobs_message_id_created_by_idx ON jobs (message_id, created_by) WHERE message_id IS NOT NULL;
