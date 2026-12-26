-- F2: Historical server/node metrics samples, hourly rollups, and pruning queries.

-- name: UpsertServerMetricsSample :exec
INSERT INTO server_metrics_samples (
  server_id, sampled_at, cpu_percent, memory_bytes, players, tps, mspt
)
SELECT s.id, $2, $3, $4, $5, $6, $7
FROM servers s
WHERE s.id = $1
ON CONFLICT (server_id, sampled_at) DO UPDATE SET
  cpu_percent  = EXCLUDED.cpu_percent,
  memory_bytes = EXCLUDED.memory_bytes,
  players      = EXCLUDED.players,
  tps          = COALESCE(EXCLUDED.tps, server_metrics_samples.tps),
  mspt         = COALESCE(EXCLUDED.mspt, server_metrics_samples.mspt);

-- name: BatchUpsertServerMetricsSamples :exec
INSERT INTO server_metrics_samples (
  server_id, sampled_at, cpu_percent, memory_bytes, players, tps, mspt
)
SELECT
  x.server_id,
  sqlc.arg('sampled_at')::timestamptz,
  x.cpu_percent,
  x.memory_bytes,
  x.players,
  x.tps,
  x.mspt
FROM jsonb_to_recordset(sqlc.arg('samples_json')::jsonb) AS x(
  server_id text,
  cpu_percent double precision,
  memory_bytes bigint,
  players integer,
  tps double precision,
  mspt double precision
)
JOIN servers s ON s.id = x.server_id
ON CONFLICT (server_id, sampled_at) DO UPDATE SET
  cpu_percent  = EXCLUDED.cpu_percent,
  memory_bytes = EXCLUDED.memory_bytes,
  players      = EXCLUDED.players,
  tps          = COALESCE(EXCLUDED.tps, server_metrics_samples.tps),
  mspt         = COALESCE(EXCLUDED.mspt, server_metrics_samples.mspt);

-- name: UpsertNodeMetricsSample :exec
INSERT INTO node_metrics_samples (
  node_id, sampled_at, cpu_percent, memory_used_mb, memory_total_mb,
  disk_used_mb, disk_total_mb, server_count, player_count
)
SELECT n.id, $2, $3, $4, $5, $6, $7, $8, $9
FROM nodes n
WHERE n.id = $1
ON CONFLICT (node_id, sampled_at) DO UPDATE SET
  cpu_percent     = EXCLUDED.cpu_percent,
  memory_used_mb  = EXCLUDED.memory_used_mb,
  memory_total_mb = EXCLUDED.memory_total_mb,
  disk_used_mb    = EXCLUDED.disk_used_mb,
  disk_total_mb   = EXCLUDED.disk_total_mb,
  server_count    = EXCLUDED.server_count,
  player_count    = EXCLUDED.player_count;

-- name: BatchUpsertNodeMetricsSamples :exec
INSERT INTO node_metrics_samples (
  node_id, sampled_at, cpu_percent, memory_used_mb, memory_total_mb,
  disk_used_mb, disk_total_mb, server_count, player_count
)
SELECT
  x.node_id,
  sqlc.arg('sampled_at')::timestamptz,
  x.cpu_percent,
  x.memory_used_mb,
  x.memory_total_mb,
  x.disk_used_mb,
  x.disk_total_mb,
  x.server_count,
  x.player_count
FROM jsonb_to_recordset(sqlc.arg('samples_json')::jsonb) AS x(
  node_id text,
  cpu_percent double precision,
  memory_used_mb integer,
  memory_total_mb integer,
  disk_used_mb bigint,
  disk_total_mb bigint,
  server_count integer,
  player_count integer
)
JOIN nodes n ON n.id = x.node_id
ON CONFLICT (node_id, sampled_at) DO UPDATE SET
  cpu_percent     = EXCLUDED.cpu_percent,
  memory_used_mb  = EXCLUDED.memory_used_mb,
  memory_total_mb = EXCLUDED.memory_total_mb,
  disk_used_mb    = EXCLUDED.disk_used_mb,
  disk_total_mb   = EXCLUDED.disk_total_mb,
  server_count    = EXCLUDED.server_count,
  player_count    = EXCLUDED.player_count;

-- name: RollupServerMetricsHourly :exec
INSERT INTO server_metrics_hourly (
  server_id, bucket_hour, cpu_avg, cpu_max, memory_avg_bytes, memory_max_bytes,
  players_avg, players_max, tps_avg, tps_min, mspt_avg, mspt_max, sample_count
)
SELECT
  server_id,
  date_trunc('hour', sampled_at) AS bucket_hour,
  avg(cpu_percent)::double precision,
  max(cpu_percent)::double precision,
  round(avg(memory_bytes))::bigint,
  max(memory_bytes)::bigint,
  avg(players)::double precision,
  max(players)::integer,
  avg(tps)::double precision,
  min(tps)::double precision,
  avg(mspt)::double precision,
  max(mspt)::double precision,
  count(*)::integer
FROM server_metrics_samples
WHERE sampled_at >= $1
GROUP BY server_id, date_trunc('hour', sampled_at)
ON CONFLICT (server_id, bucket_hour) DO UPDATE SET
  cpu_avg          = EXCLUDED.cpu_avg,
  cpu_max          = EXCLUDED.cpu_max,
  memory_avg_bytes = EXCLUDED.memory_avg_bytes,
  memory_max_bytes = EXCLUDED.memory_max_bytes,
  players_avg      = EXCLUDED.players_avg,
  players_max      = EXCLUDED.players_max,
  tps_avg          = EXCLUDED.tps_avg,
  tps_min          = EXCLUDED.tps_min,
  mspt_avg         = EXCLUDED.mspt_avg,
  mspt_max         = EXCLUDED.mspt_max,
  sample_count     = EXCLUDED.sample_count;

-- name: RollupNodeMetricsHourly :exec
INSERT INTO node_metrics_hourly (
  node_id, bucket_hour, cpu_avg, cpu_max,
  memory_used_avg_mb, memory_used_max_mb, memory_total_mb,
  disk_used_avg_mb, disk_used_max_mb, disk_total_mb,
  server_count_avg, server_count_max, player_count_avg, player_count_max, sample_count
)
SELECT
  node_id,
  date_trunc('hour', sampled_at) AS bucket_hour,
  avg(cpu_percent)::double precision,
  max(cpu_percent)::double precision,
  round(avg(memory_used_mb))::integer,
  max(memory_used_mb)::integer,
  max(memory_total_mb)::integer,
  round(avg(disk_used_mb))::bigint,
  max(disk_used_mb)::bigint,
  max(disk_total_mb)::bigint,
  avg(server_count)::double precision,
  max(server_count)::integer,
  avg(player_count)::double precision,
  max(player_count)::integer,
  count(*)::integer
FROM node_metrics_samples
WHERE sampled_at >= $1
GROUP BY node_id, date_trunc('hour', sampled_at)
ON CONFLICT (node_id, bucket_hour) DO UPDATE SET
  cpu_avg            = EXCLUDED.cpu_avg,
  cpu_max            = EXCLUDED.cpu_max,
  memory_used_avg_mb = EXCLUDED.memory_used_avg_mb,
  memory_used_max_mb = EXCLUDED.memory_used_max_mb,
  memory_total_mb    = EXCLUDED.memory_total_mb,
  disk_used_avg_mb   = EXCLUDED.disk_used_avg_mb,
  disk_used_max_mb   = EXCLUDED.disk_used_max_mb,
  disk_total_mb      = EXCLUDED.disk_total_mb,
  server_count_avg   = EXCLUDED.server_count_avg,
  server_count_max   = EXCLUDED.server_count_max,
  player_count_avg   = EXCLUDED.player_count_avg,
  player_count_max   = EXCLUDED.player_count_max,
  sample_count       = EXCLUDED.sample_count;

-- name: ListServerMetricsSamples :many
SELECT server_id, sampled_at, cpu_percent, memory_bytes, players, tps, mspt
FROM server_metrics_samples
WHERE server_id = $1 AND sampled_at >= $2
ORDER BY sampled_at ASC;

-- name: ListServerMetricsHourly :many
SELECT server_id, bucket_hour, cpu_avg, cpu_max, memory_avg_bytes, memory_max_bytes,
       players_avg, players_max, tps_avg, tps_min, mspt_avg, mspt_max, sample_count
FROM server_metrics_hourly
WHERE server_id = $1 AND bucket_hour >= $2
ORDER BY bucket_hour ASC;

-- name: ListNodeMetricsSamples :many
SELECT node_id, sampled_at, cpu_percent, memory_used_mb, memory_total_mb,
       disk_used_mb, disk_total_mb, server_count, player_count
FROM node_metrics_samples
WHERE node_id = $1 AND sampled_at >= $2
ORDER BY sampled_at ASC;

-- name: ListNodeMetricsHourly :many
SELECT node_id, bucket_hour, cpu_avg, cpu_max,
       memory_used_avg_mb, memory_used_max_mb, memory_total_mb,
       disk_used_avg_mb, disk_used_max_mb, disk_total_mb,
       server_count_avg, server_count_max, player_count_avg, player_count_max, sample_count
FROM node_metrics_hourly
WHERE node_id = $1 AND bucket_hour >= $2
ORDER BY bucket_hour ASC;

-- name: PruneServerMetricsSamplesBefore :execrows
DELETE FROM server_metrics_samples WHERE sampled_at < $1;

-- name: PruneServerMetricsHourlyBefore :execrows
DELETE FROM server_metrics_hourly WHERE bucket_hour < $1;

-- name: PruneNodeMetricsSamplesBefore :execrows
DELETE FROM node_metrics_samples WHERE sampled_at < $1;

-- name: PruneNodeMetricsHourlyBefore :execrows
DELETE FROM node_metrics_hourly WHERE bucket_hour < $1;
