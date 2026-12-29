-- Backup restore upserts (ports backend/routes/backup.ts restore branches).

-- name: UpsertRoleFromBackup :exec
INSERT INTO roles (id, name, slug, description, color, permissions, hierarchy, is_system, is_default)
VALUES ($1, $2, $3, $4, $5, $6, $7, false, $8)
ON CONFLICT (slug) DO UPDATE SET
  name        = EXCLUDED.name,
  description = EXCLUDED.description,
  color       = EXCLUDED.color,
  permissions = EXCLUDED.permissions,
  hierarchy   = EXCLUDED.hierarchy,
  is_default  = EXCLUDED.is_default
WHERE roles.is_system = false;

-- name: UpsertTemplateFromBackup :exec
INSERT INTO templates (
  id, name, description, server_software, minecraft_version, category,
  default_config, default_ram, default_disk, default_cores, modules
) VALUES (
  $1, $2, $3, $4, $5, $6, $7, $8, $9, $10, sqlc.narg('modules')
)
ON CONFLICT (id) DO UPDATE SET
  name              = EXCLUDED.name,
  description       = EXCLUDED.description,
  server_software   = EXCLUDED.server_software,
  minecraft_version = EXCLUDED.minecraft_version,
  category          = EXCLUDED.category,
  default_config    = EXCLUDED.default_config,
  default_ram       = EXCLUDED.default_ram,
  default_disk      = EXCLUDED.default_disk,
  default_cores     = EXCLUDED.default_cores,
  modules           = COALESCE(EXCLUDED.modules, templates.modules);

-- name: UpsertServerGroupFromBackup :exec
INSERT INTO server_groups (
  id, name, description, type, template_id, scaling, server_config,
  node_selector, player_distribution, status, module_overrides
) VALUES (
  $1, $2, $3, $4, $5, $6, $7, $8, $9, $10, sqlc.narg('module_overrides')
)
ON CONFLICT (id) DO UPDATE SET
  name                 = EXCLUDED.name,
  description          = EXCLUDED.description,
  type                 = EXCLUDED.type,
  template_id          = EXCLUDED.template_id,
  scaling              = EXCLUDED.scaling,
  server_config        = EXCLUDED.server_config,
  node_selector        = EXCLUDED.node_selector,
  player_distribution  = EXCLUDED.player_distribution,
  status               = EXCLUDED.status,
  module_overrides     = COALESCE(EXCLUDED.module_overrides, server_groups.module_overrides);
