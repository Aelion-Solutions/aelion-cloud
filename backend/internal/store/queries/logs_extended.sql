-- Extended audit/system log queries (phase 6c: logs REST API).

-- name: ListAuditLogs :many
SELECT * FROM audit_logs
WHERE (sqlc.narg('user_id')::text IS NULL OR user_id = sqlc.narg('user_id'))
  AND (sqlc.narg('resource')::text IS NULL OR resource = sqlc.narg('resource'))
  AND (sqlc.narg('resource_id')::text IS NULL OR resource_id = sqlc.narg('resource_id'))
  AND (
    sqlc.narg('actions')::text[] IS NULL
    OR cardinality(sqlc.narg('actions')::text[]) = 0
    OR action = ANY(sqlc.narg('actions')::text[])
  )
  AND (
    sqlc.narg('search')::text IS NULL
    OR username ILIKE '%' || replace(replace(replace(left(sqlc.narg('search')::text, 128), '\', '\\'), '%', '\%'), '_', '\_') || '%' ESCAPE '\'
    OR resource ILIKE '%' || replace(replace(replace(left(sqlc.narg('search')::text, 128), '\', '\\'), '%', '\%'), '_', '\_') || '%' ESCAPE '\'
    OR action ILIKE '%' || replace(replace(replace(left(sqlc.narg('search')::text, 128), '\', '\\'), '%', '\%'), '_', '\_') || '%' ESCAPE '\'
  )
  AND (sqlc.narg('start_date')::timestamptz IS NULL OR timestamp >= sqlc.narg('start_date'))
  AND (sqlc.narg('end_date')::timestamptz IS NULL OR timestamp <= sqlc.narg('end_date'))
ORDER BY
  CASE WHEN sqlc.arg('sort_asc')::bool THEN timestamp END ASC,
  CASE WHEN NOT sqlc.arg('sort_asc')::bool THEN timestamp END DESC
LIMIT sqlc.arg('limit') OFFSET sqlc.arg('offset');

-- name: CountAuditLogs :one
SELECT count(*)::int FROM audit_logs
WHERE (sqlc.narg('user_id')::text IS NULL OR user_id = sqlc.narg('user_id'))
  AND (sqlc.narg('resource')::text IS NULL OR resource = sqlc.narg('resource'))
  AND (sqlc.narg('resource_id')::text IS NULL OR resource_id = sqlc.narg('resource_id'))
  AND (
    sqlc.narg('actions')::text[] IS NULL
    OR cardinality(sqlc.narg('actions')::text[]) = 0
    OR action = ANY(sqlc.narg('actions')::text[])
  )
  AND (
    sqlc.narg('search')::text IS NULL
    OR username ILIKE '%' || replace(replace(replace(left(sqlc.narg('search')::text, 128), '\', '\\'), '%', '\%'), '_', '\_') || '%' ESCAPE '\'
    OR resource ILIKE '%' || replace(replace(replace(left(sqlc.narg('search')::text, 128), '\', '\\'), '%', '\%'), '_', '\_') || '%' ESCAPE '\'
    OR action ILIKE '%' || replace(replace(replace(left(sqlc.narg('search')::text, 128), '\', '\\'), '%', '\%'), '_', '\_') || '%' ESCAPE '\'
  )
  AND (sqlc.narg('start_date')::timestamptz IS NULL OR timestamp >= sqlc.narg('start_date'))
  AND (sqlc.narg('end_date')::timestamptz IS NULL OR timestamp <= sqlc.narg('end_date'));

-- name: DeleteAuditLogsBefore :execrows
DELETE FROM audit_logs WHERE timestamp < $1;

-- name: CountAuditLogsTotal :one
SELECT count(*)::int FROM audit_logs;

-- name: CountAuditLogsSince :one
SELECT count(*)::int FROM audit_logs WHERE timestamp >= $1;

-- name: AuditLogActionCounts :many
SELECT action, count(*)::int AS count FROM audit_logs GROUP BY action;

-- name: AuditLogUserCounts :many
SELECT user_id, username, count(*)::int AS count
FROM audit_logs
GROUP BY user_id, username
ORDER BY count DESC
LIMIT 10;

-- name: ListSystemLogs :many
SELECT * FROM system_logs
WHERE (
    sqlc.narg('sources')::text[] IS NULL
    OR cardinality(sqlc.narg('sources')::text[]) = 0
    OR source::text = ANY(sqlc.narg('sources')::text[])
  )
  AND (
    sqlc.narg('levels')::text[] IS NULL
    OR cardinality(sqlc.narg('levels')::text[]) = 0
    OR level::text = ANY(sqlc.narg('levels')::text[])
  )
  AND (sqlc.narg('server_id')::text IS NULL OR server_id = sqlc.narg('server_id'))
  AND (sqlc.narg('node_id')::text IS NULL OR node_id = sqlc.narg('node_id'))
  AND (
    sqlc.narg('search')::text IS NULL
    OR message ILIKE '%' || replace(replace(replace(left(sqlc.narg('search')::text, 128), '\', '\\'), '%', '\%'), '_', '\_') || '%' ESCAPE '\'
    OR source::text ILIKE '%' || replace(replace(replace(left(sqlc.narg('search')::text, 128), '\', '\\'), '%', '\%'), '_', '\_') || '%' ESCAPE '\'
  )
  AND (sqlc.narg('start_date')::timestamptz IS NULL OR timestamp >= sqlc.narg('start_date'))
  AND (sqlc.narg('end_date')::timestamptz IS NULL OR timestamp <= sqlc.narg('end_date'))
ORDER BY
  CASE WHEN sqlc.arg('sort_asc')::bool THEN timestamp END ASC,
  CASE WHEN NOT sqlc.arg('sort_asc')::bool THEN timestamp END DESC
LIMIT sqlc.arg('limit') OFFSET sqlc.arg('offset');

-- name: CountSystemLogs :one
SELECT count(*)::int FROM system_logs
WHERE (
    sqlc.narg('sources')::text[] IS NULL
    OR cardinality(sqlc.narg('sources')::text[]) = 0
    OR source::text = ANY(sqlc.narg('sources')::text[])
  )
  AND (
    sqlc.narg('levels')::text[] IS NULL
    OR cardinality(sqlc.narg('levels')::text[]) = 0
    OR level::text = ANY(sqlc.narg('levels')::text[])
  )
  AND (sqlc.narg('server_id')::text IS NULL OR server_id = sqlc.narg('server_id'))
  AND (sqlc.narg('node_id')::text IS NULL OR node_id = sqlc.narg('node_id'))
  AND (
    sqlc.narg('search')::text IS NULL
    OR message ILIKE '%' || replace(replace(replace(left(sqlc.narg('search')::text, 128), '\', '\\'), '%', '\%'), '_', '\_') || '%' ESCAPE '\'
    OR source::text ILIKE '%' || replace(replace(replace(left(sqlc.narg('search')::text, 128), '\', '\\'), '%', '\%'), '_', '\_') || '%' ESCAPE '\'
  )
  AND (sqlc.narg('start_date')::timestamptz IS NULL OR timestamp >= sqlc.narg('start_date'))
  AND (sqlc.narg('end_date')::timestamptz IS NULL OR timestamp <= sqlc.narg('end_date'));

-- name: CountSystemLogsTotal :one
SELECT count(*)::int FROM system_logs;

-- name: CountSystemLogsSinceByLevel :one
SELECT count(*)::int FROM system_logs WHERE level = $1 AND timestamp >= $2;

-- name: SystemLogLevelCounts :many
SELECT level, count(*)::int AS count FROM system_logs GROUP BY level;

-- name: SystemLogSourceCounts :many
SELECT source, count(*)::int AS count FROM system_logs GROUP BY source;
