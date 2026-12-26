-- F1: Notification channels and delivery history queries.

-- name: ListNotificationChannels :many
SELECT * FROM notification_channels
ORDER BY created_at ASC, name ASC;

-- name: ListEnabledNotificationChannels :many
SELECT * FROM notification_channels
WHERE enabled = true
ORDER BY created_at ASC;

-- name: GetNotificationChannelByID :one
SELECT * FROM notification_channels
WHERE id = $1;

-- name: InsertNotificationChannel :one
INSERT INTO notification_channels (
  id, name, type, url_encrypted, url_display, secret_encrypted,
  events, enabled, min_severity, cooldown_sec
) VALUES (
  $1, $2, $3, $4, $5, $6,
  $7, $8, $9, $10
)
RETURNING *;

-- name: UpdateNotificationChannel :one
UPDATE notification_channels
SET
  name             = $2,
  type             = $3,
  url_encrypted    = $4,
  url_display      = $5,
  secret_encrypted = $6,
  events           = $7,
  enabled          = $8,
  min_severity     = $9,
  cooldown_sec     = $10,
  updated_at       = now()
WHERE id = $1
RETURNING *;

-- name: DeleteNotificationChannel :execrows
DELETE FROM notification_channels WHERE id = $1;

-- name: InsertNotificationDelivery :one
INSERT INTO notification_deliveries (
  id, channel_id, channel_name, event_type, severity, resource_id,
  payload_summary, status, http_status, attempts, error, delivered_at
) VALUES (
  $1, $2, $3, $4, $5, $6,
  $7, $8, $9, $10, $11, $12
)
RETURNING *;

-- name: ListNotificationDeliveries :many
SELECT * FROM notification_deliveries
ORDER BY delivered_at DESC, id DESC
LIMIT $1;

-- name: PruneNotificationDeliveries :execrows
DELETE FROM notification_deliveries
WHERE id NOT IN (
  SELECT id FROM notification_deliveries
  ORDER BY delivered_at DESC, id DESC
  LIMIT $1
);
