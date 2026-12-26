-- +goose Up

-- ==================== F1: ALERTING & NOTIFICATION WEBHOOKS ====================

CREATE TABLE notification_channels (
  id                text PRIMARY KEY,
  name              text NOT NULL,
  type              text NOT NULL CHECK (type IN ('discord', 'slack', 'webhook')),
  url_encrypted     text NOT NULL,
  url_display       text NOT NULL DEFAULT '',
  secret_encrypted  text,
  events            text[] NOT NULL DEFAULT '{}',
  enabled           boolean NOT NULL DEFAULT true,
  min_severity      text NOT NULL DEFAULT 'info' CHECK (min_severity IN ('info', 'warning', 'critical')),
  cooldown_sec      integer NOT NULL DEFAULT 300,
  created_at        timestamptz NOT NULL DEFAULT now(),
  updated_at        timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX notification_channels_enabled_idx ON notification_channels (enabled);
CREATE TRIGGER trg_notification_channels_updated
  BEFORE UPDATE ON notification_channels
  FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE TABLE notification_deliveries (
  id                text PRIMARY KEY,
  channel_id        text REFERENCES notification_channels(id) ON DELETE SET NULL,
  channel_name      text NOT NULL DEFAULT '',
  event_type        text NOT NULL,
  severity          text NOT NULL DEFAULT 'info',
  resource_id       text,
  payload_summary   text NOT NULL DEFAULT '',
  status            text NOT NULL CHECK (status IN ('delivered', 'failed', 'skipped')),
  http_status       integer,
  attempts          integer NOT NULL DEFAULT 1,
  error             text,
  delivered_at      timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX notification_deliveries_delivered_at_idx ON notification_deliveries (delivered_at DESC);
CREATE INDEX notification_deliveries_channel_id_idx ON notification_deliveries (channel_id, delivered_at DESC);

-- ==================== F2: HISTORICAL METRICS PERSISTENCE ====================

CREATE TABLE server_metrics_samples (
  server_id         text NOT NULL REFERENCES servers(id) ON DELETE CASCADE,
  sampled_at        timestamptz NOT NULL,
  cpu_percent       double precision NOT NULL DEFAULT 0,
  memory_bytes      bigint NOT NULL DEFAULT 0,
  players           integer NOT NULL DEFAULT 0,
  tps               double precision,
  mspt              double precision,
  PRIMARY KEY (server_id, sampled_at)
);
CREATE INDEX server_metrics_samples_sampled_at_idx ON server_metrics_samples (sampled_at);

CREATE TABLE server_metrics_hourly (
  server_id         text NOT NULL REFERENCES servers(id) ON DELETE CASCADE,
  bucket_hour       timestamptz NOT NULL,
  cpu_avg           double precision NOT NULL DEFAULT 0,
  cpu_max           double precision NOT NULL DEFAULT 0,
  memory_avg_bytes  bigint NOT NULL DEFAULT 0,
  memory_max_bytes  bigint NOT NULL DEFAULT 0,
  players_avg       double precision NOT NULL DEFAULT 0,
  players_max       integer NOT NULL DEFAULT 0,
  tps_avg           double precision,
  tps_min           double precision,
  mspt_avg          double precision,
  mspt_max          double precision,
  sample_count      integer NOT NULL DEFAULT 1,
  PRIMARY KEY (server_id, bucket_hour)
);
CREATE INDEX server_metrics_hourly_bucket_hour_idx ON server_metrics_hourly (bucket_hour);

CREATE TABLE node_metrics_samples (
  node_id           text NOT NULL REFERENCES nodes(id) ON DELETE CASCADE,
  sampled_at        timestamptz NOT NULL,
  cpu_percent       double precision NOT NULL DEFAULT 0,
  memory_used_mb    integer NOT NULL DEFAULT 0,
  memory_total_mb   integer NOT NULL DEFAULT 0,
  disk_used_mb      bigint NOT NULL DEFAULT 0,
  disk_total_mb     bigint NOT NULL DEFAULT 0,
  server_count      integer NOT NULL DEFAULT 0,
  player_count      integer NOT NULL DEFAULT 0,
  PRIMARY KEY (node_id, sampled_at)
);
CREATE INDEX node_metrics_samples_sampled_at_idx ON node_metrics_samples (sampled_at);

CREATE TABLE node_metrics_hourly (
  node_id             text NOT NULL REFERENCES nodes(id) ON DELETE CASCADE,
  bucket_hour         timestamptz NOT NULL,
  cpu_avg             double precision NOT NULL DEFAULT 0,
  cpu_max             double precision NOT NULL DEFAULT 0,
  memory_used_avg_mb  integer NOT NULL DEFAULT 0,
  memory_used_max_mb  integer NOT NULL DEFAULT 0,
  memory_total_mb     integer NOT NULL DEFAULT 0,
  disk_used_avg_mb    bigint NOT NULL DEFAULT 0,
  disk_used_max_mb    bigint NOT NULL DEFAULT 0,
  disk_total_mb       bigint NOT NULL DEFAULT 0,
  server_count_avg    double precision NOT NULL DEFAULT 0,
  server_count_max    integer NOT NULL DEFAULT 0,
  player_count_avg    double precision NOT NULL DEFAULT 0,
  player_count_max    integer NOT NULL DEFAULT 0,
  sample_count        integer NOT NULL DEFAULT 1,
  PRIMARY KEY (node_id, bucket_hour)
);
CREATE INDEX node_metrics_hourly_bucket_hour_idx ON node_metrics_hourly (bucket_hour);

-- ==================== F3: SCHEDULED TASKS / CRON ENGINE ====================

CREATE TABLE scheduled_tasks (
  id                text PRIMARY KEY,
  name              text NOT NULL,
  cron_expr         text NOT NULL,
  timezone          text NOT NULL DEFAULT 'UTC',
  target_type       text NOT NULL CHECK (target_type IN ('server', 'group', 'tag', 'fleet')),
  target_id         text,
  action            text NOT NULL CHECK (action IN ('graceful_restart', 'console_command', 'snapshot', 'template_rollout', 'plugin_update_check')),
  payload_json      jsonb NOT NULL DEFAULT '{}',
  enabled           boolean NOT NULL DEFAULT true,
  next_run_at       timestamptz,
  last_run_at       timestamptz,
  last_status       text,
  last_error        text,
  created_at        timestamptz NOT NULL DEFAULT now(),
  updated_at        timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX scheduled_tasks_due_idx ON scheduled_tasks (enabled, next_run_at) WHERE enabled = true;
CREATE TRIGGER trg_scheduled_tasks_updated
  BEFORE UPDATE ON scheduled_tasks
  FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE TABLE scheduled_task_runs (
  id                text PRIMARY KEY,
  task_id           text NOT NULL REFERENCES scheduled_tasks(id) ON DELETE CASCADE,
  started_at        timestamptz NOT NULL DEFAULT now(),
  finished_at       timestamptz,
  status            text NOT NULL CHECK (status IN ('running', 'succeeded', 'failed', 'partial')),
  targets_total     integer NOT NULL DEFAULT 0,
  targets_succeeded integer NOT NULL DEFAULT 0,
  targets_failed    integer NOT NULL DEFAULT 0,
  output            text,
  error             text,
  triggered_by      text NOT NULL DEFAULT 'schedule'
);
CREATE INDEX scheduled_task_runs_task_started_idx ON scheduled_task_runs (task_id, started_at DESC);

-- +goose Down
DROP TABLE IF EXISTS scheduled_task_runs;
DROP TABLE IF EXISTS scheduled_tasks;
DROP TABLE IF EXISTS node_metrics_hourly;
DROP TABLE IF EXISTS node_metrics_samples;
DROP TABLE IF EXISTS server_metrics_hourly;
DROP TABLE IF EXISTS server_metrics_samples;
DROP TABLE IF EXISTS notification_deliveries;
DROP TABLE IF EXISTS notification_channels;
