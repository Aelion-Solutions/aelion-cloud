-- name: UpsertPermissionCategory :exec
INSERT INTO permission_categories (id, slug, name, description, icon, sort_order)
VALUES ($1, $2, $3, $4, $5, $6)
ON CONFLICT (slug) DO UPDATE SET
  name = EXCLUDED.name,
  description = EXCLUDED.description,
  icon = EXCLUDED.icon,
  sort_order = EXCLUDED.sort_order;

-- name: UpsertPermission :exec
INSERT INTO permissions (id, key, resource, action, label, description, category, sort_order)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
ON CONFLICT (key) DO UPDATE SET
  resource = EXCLUDED.resource,
  action = EXCLUDED.action,
  label = EXCLUDED.label,
  description = EXCLUDED.description,
  category = EXCLUDED.category,
  sort_order = EXCLUDED.sort_order;

-- name: DeletePermissionsNotIn :execrows
DELETE FROM permissions WHERE key <> ALL($1::text[]);

-- name: DeletePermissionCategoriesNotIn :execrows
DELETE FROM permission_categories WHERE slug <> ALL($1::text[]);

-- name: ListPermissionCategories :many
SELECT * FROM permission_categories ORDER BY sort_order ASC;

-- name: ListPermissionsBySort :many
SELECT * FROM permissions ORDER BY sort_order ASC;

-- name: ListPermissionsByCategorySort :many
SELECT * FROM permissions ORDER BY category ASC, sort_order ASC;
