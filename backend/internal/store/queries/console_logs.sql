-- Console log queries (ports backend/services/console.ts).

-- name: InsertConsoleLog :exec
INSERT INTO console_logs (server_id, type, content) VALUES ($1, $2, $3);

-- name: InsertConsoleLogs :exec
-- One statement for a whole batch; ids follow the order of the arrays.
INSERT INTO console_logs (server_id, type, content)
SELECT
  unnest(sqlc.arg('server_ids')::text[]),
  unnest(sqlc.arg('types')::text[])::console_line_type,
  unnest(sqlc.arg('contents')::text[]);

-- name: ListConsoleHistory :many
SELECT * FROM console_logs
WHERE server_id = sqlc.arg('server_id')
  AND (sqlc.narg('after_id')::bigint IS NULL OR id > sqlc.narg('after_id'))
  AND (sqlc.narg('before_id')::bigint IS NULL OR id < sqlc.narg('before_id'))
ORDER BY id ASC
LIMIT sqlc.arg('limit_count');

-- name: ListLatestConsoleMessages :many
SELECT * FROM console_logs
WHERE server_id = $1
ORDER BY id DESC
LIMIT $2;

-- name: GetMaxConsoleLogID :one
SELECT id FROM console_logs WHERE server_id = $1 ORDER BY id DESC LIMIT 1;

-- name: DeleteServerConsoleHistory :exec
DELETE FROM console_logs WHERE server_id = $1;

-- name: DeleteConsoleLogsBefore :execrows
-- Used by the log-retention-cleanup job (phase 5, new job kind - no TS
-- equivalent existed for console log retention).
DELETE FROM console_logs WHERE timestamp < $1;
