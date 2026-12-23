-- name: ListTags :many
SELECT id, name, color, description, created_at, updated_at
FROM tags
ORDER BY lower(name) ASC;

-- name: GetTagByID :one
SELECT id, name, color, description, created_at, updated_at
FROM tags
WHERE id = $1;

-- name: FindTagIDByNameLower :one
SELECT id FROM tags WHERE lower(name) = lower($1);

-- name: InsertTag :one
INSERT INTO tags (id, name, color, description)
VALUES ($1, $2, $3, $4)
RETURNING id, name, color, description, created_at, updated_at;

-- name: UpdateTag :one
UPDATE tags
SET
  name = COALESCE(sqlc.narg('name'), name),
  color = COALESCE(sqlc.narg('color'), color),
  description = COALESCE(sqlc.narg('description'), description),
  updated_at = now()
WHERE id = sqlc.arg('id')
RETURNING id, name, color, description, created_at, updated_at;

-- name: DeleteTag :exec
DELETE FROM tags WHERE id = $1;

-- name: ListTagsForServer :many
SELECT t.id, t.name, t.color, t.description, t.created_at, t.updated_at
FROM tags t
INNER JOIN server_tags st ON st.tag_id = t.id
WHERE st.server_id = $1
ORDER BY lower(t.name) ASC;

-- name: ListTagsForGroup :many
SELECT t.id, t.name, t.color, t.description, t.created_at, t.updated_at
FROM tags t
INNER JOIN group_tags gt ON gt.tag_id = t.id
WHERE gt.group_id = $1
ORDER BY lower(t.name) ASC;

-- name: ListServerTagLinksByServerIDs :many
SELECT st.server_id, t.id, t.name, t.color, t.description, t.created_at, t.updated_at
FROM server_tags st
INNER JOIN tags t ON t.id = st.tag_id
WHERE st.server_id = ANY(sqlc.arg('server_ids')::text[])
ORDER BY st.server_id, lower(t.name) ASC;

-- name: ListGroupTagLinksByGroupIDs :many
SELECT gt.group_id, t.id, t.name, t.color, t.description, t.created_at, t.updated_at
FROM group_tags gt
INNER JOIN tags t ON t.id = gt.tag_id
WHERE gt.group_id = ANY(sqlc.arg('group_ids')::text[])
ORDER BY gt.group_id, lower(t.name) ASC;

-- name: DeleteServerTags :exec
DELETE FROM server_tags WHERE server_id = $1;

-- name: DeleteGroupTags :exec
DELETE FROM group_tags WHERE group_id = $1;

-- name: InsertServerTag :exec
INSERT INTO server_tags (id, server_id, tag_id)
VALUES ($1, $2, $3)
ON CONFLICT (server_id, tag_id) DO NOTHING;

-- name: InsertGroupTag :exec
INSERT INTO group_tags (id, group_id, tag_id)
VALUES ($1, $2, $3)
ON CONFLICT (group_id, tag_id) DO NOTHING;

-- name: CountTagsByIDs :one
SELECT count(*)::bigint FROM tags WHERE id = ANY(sqlc.arg('ids')::text[]);
