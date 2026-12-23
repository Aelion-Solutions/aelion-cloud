-- Client health event queries (phase 6c).

-- name: InsertClientHealthEvent :exec
INSERT INTO client_health_events (
  id, event_type, status_code, endpoint, error_code, error_message,
  user_agent, client_id, user_id, session_id, page_url, duration, ip_address, timestamp
) VALUES (
  $1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, COALESCE($14, now())
);

-- name: CountClientHealthEventsSince :one
SELECT count(*)::int FROM client_health_events WHERE timestamp >= $1;

-- name: CountClientHealthEventsSinceByType :one
SELECT count(*)::int FROM client_health_events WHERE timestamp >= $1 AND event_type = $2;

-- name: CountDistinctClientHealthClientsSince :one
SELECT count(DISTINCT client_id)::int FROM client_health_events WHERE timestamp >= $1;

-- name: ClientHealthStatusCodeBreakdown :many
SELECT status_code, count(*)::int AS count
FROM client_health_events
WHERE timestamp >= $1 AND status_code IS NOT NULL
GROUP BY status_code
ORDER BY count DESC
LIMIT 10;

-- name: ClientHealthTopErrorEndpoints :many
SELECT endpoint, count(*)::int AS count
FROM client_health_events
WHERE timestamp >= $1 AND endpoint IS NOT NULL AND event_type = 'error'
GROUP BY endpoint
ORDER BY count DESC
LIMIT 10;

-- name: ListRecentClientHealthEvents :many
SELECT id, event_type, status_code, endpoint, error_code, error_message, page_url, duration, timestamp
FROM client_health_events
WHERE timestamp >= $1
ORDER BY timestamp DESC
LIMIT 50;

-- name: ListClientHealthEventsForTrend :many
SELECT timestamp, event_type FROM client_health_events WHERE timestamp >= $1;

-- name: DeleteClientHealthEventsBefore :execrows
DELETE FROM client_health_events WHERE timestamp < $1;
