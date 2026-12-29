-- +goose Up
-- Node drains and graceful stops that are still running, so a panel restart can continue them.
CREATE TABLE IF NOT EXISTS drain_operations (
  id text PRIMARY KEY,
  target_type text NOT NULL,
  target_id text NOT NULL,
  options jsonb NOT NULL DEFAULT '{}',
  run_id text NOT NULL DEFAULT '',
  started_at timestamptz NOT NULL DEFAULT now(),
  heartbeat_at timestamptz NOT NULL DEFAULT now()
);

-- +goose Down
DROP TABLE IF EXISTS drain_operations;
