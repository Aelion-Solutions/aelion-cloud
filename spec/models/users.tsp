import "../lib/aelion.tsp";

using Aelion;

@Aelion.section("USERS & AUTH")
@Aelion.table("roles")
@Aelion.index("roles_hierarchy_idx", "hierarchy")
model Roles {
  @Aelion.pk
  @Aelion.pgType("text")
  id: string;

  @Aelion.pgType("text")
  @Aelion.notNull
  @Aelion.unique
  name: string;

  @Aelion.pgType("text")
  @Aelion.notNull
  @Aelion.unique
  slug: string;

  @Aelion.pgType("text")
  description?: string;

  @Aelion.pgType("text")
  @Aelion.notNull
  @Aelion.default("'#6b7280'")
  color: string;

  @Aelion.pgType("jsonb")
  @Aelion.notNull
  @Aelion.default("'[]'")
  permissions: string;

  @Aelion.pgType("integer")
  @Aelion.notNull
  @Aelion.default("0")
  hierarchy: int32;

  @Aelion.pgType("boolean")
  @Aelion.notNull
  @Aelion.default("false")
  is_system: boolean;

  @Aelion.pgType("boolean")
  @Aelion.notNull
  @Aelion.default("false")
  is_default: boolean;

  @Aelion.pgType("timestamptz")
  @Aelion.notNull
  @Aelion.default("now()")
  created_at: string;

  @Aelion.pgType("timestamptz")
  @Aelion.notNull
  @Aelion.default("now()")
  @Aelion.updatedAt
  updated_at: string;
}

@Aelion.table("permissions")
@Aelion.index("permissions_resource_idx", "resource")
@Aelion.index("permissions_category_sort_idx", "category", "sort_order")
model Permissions {
  @Aelion.pk
  @Aelion.pgType("text")
  id: string;

  @Aelion.pgType("text")
  @Aelion.notNull
  @Aelion.unique
  key: string;

  @Aelion.pgType("text")
  @Aelion.notNull
  resource: string;

  @Aelion.pgType("text")
  @Aelion.notNull
  action: string;

  @Aelion.pgType("text")
  @Aelion.notNull
  label: string;

  @Aelion.pgType("text")
  @Aelion.notNull
  description: string;

  @Aelion.pgType("text")
  @Aelion.notNull
  category: string;

  @Aelion.pgType("integer")
  @Aelion.notNull
  @Aelion.default("0")
  sort_order: int32;

  @Aelion.pgType("timestamptz")
  @Aelion.notNull
  @Aelion.default("now()")
  created_at: string;

  @Aelion.pgType("timestamptz")
  @Aelion.notNull
  @Aelion.default("now()")
  @Aelion.updatedAt
  updated_at: string;
}

@Aelion.table("permission_categories")
@Aelion.index("permission_categories_sort_idx", "sort_order")
model PermissionCategories {
  @Aelion.pk
  @Aelion.pgType("text")
  id: string;

  @Aelion.pgType("text")
  @Aelion.notNull
  @Aelion.unique
  slug: string;

  @Aelion.pgType("text")
  @Aelion.notNull
  name: string;

  @Aelion.pgType("text")
  @Aelion.notNull
  description: string;

  @Aelion.pgType("text")
  @Aelion.notNull
  icon: string;

  @Aelion.pgType("integer")
  @Aelion.notNull
  @Aelion.default("0")
  sort_order: int32;

  @Aelion.pgType("timestamptz")
  @Aelion.notNull
  @Aelion.default("now()")
  created_at: string;

  @Aelion.pgType("timestamptz")
  @Aelion.notNull
  @Aelion.default("now()")
  @Aelion.updatedAt
  updated_at: string;
}

@Aelion.comment("Legacy `role` slug column dropped: RBAC goes through role_id exclusively.")
@Aelion.table("users")
@Aelion.index("users_role_id_idx", "role_id")
model Users {
  @Aelion.pk
  @Aelion.pgType("text")
  id: string;

  @Aelion.pgType("text")
  @Aelion.notNull
  @Aelion.unique
  username: string;

  @Aelion.pgType("text")
  @Aelion.notNull
  @Aelion.unique
  email: string;

  @Aelion.pgType("text")
  @Aelion.notNull
  password_hash: string;

  @Aelion.pgType("text")
  first_name?: string;

  @Aelion.pgType("text")
  last_name?: string;

  @Aelion.pgType("text")
  avatar_url?: string;

  @Aelion.pgType("text")
  @Aelion.fk("roles", "id", "SET NULL")
  role_id?: string;

  @Aelion.pgType("jsonb")
  @Aelion.notNull
  @Aelion.default("'[]'")
  permissions: string;

  @Aelion.pgType("boolean")
  @Aelion.notNull
  @Aelion.default("true")
  is_active: boolean;

  @Aelion.pgType("timestamptz")
  last_login?: string;

  @Aelion.pgType("boolean")
  @Aelion.notNull
  @Aelion.default("false")
  two_factor_enabled: boolean;

  @Aelion.pgType("text")
  two_factor_secret?: string;

  @Aelion.pgType("jsonb")
  two_factor_backup_codes?: string;

  @Aelion.pgType("timestamptz")
  two_factor_verified_at?: string;

  @Aelion.pgType("timestamptz")
  @Aelion.notNull
  @Aelion.default("now()")
  created_at: string;

  @Aelion.pgType("timestamptz")
  @Aelion.notNull
  @Aelion.default("now()")
  @Aelion.updatedAt
  updated_at: string;
}

@Aelion.table("setting_history")
@Aelion.index("setting_history_key_idx", "key", "created_at")
@Aelion.index("setting_history_category_idx", "category", "created_at")
@Aelion.index("setting_history_changed_by_idx", "changed_by")
model SettingHistory {
  @Aelion.pk
  @Aelion.pgType("text")
  id: string;

  @Aelion.pgType("text")
  @Aelion.notNull
  key: string;

  @Aelion.pgType("text")
  @Aelion.notNull
  category: string;

  @Aelion.pgType("text")
  old_value?: string;

  @Aelion.pgType("text")
  @Aelion.notNull
  new_value: string;

  @Aelion.pgType("text")
  @Aelion.fk("users", "id", "SET NULL")
  changed_by?: string;

  @Aelion.pgType("timestamptz")
  @Aelion.notNull
  @Aelion.default("now()")
  created_at: string;
}

@Aelion.table("refresh_tokens")
@Aelion.index("refresh_tokens_user_idx", "user_id", "is_revoked")
@Aelion.index("refresh_tokens_family_idx", "family_id")
model RefreshTokens {
  @Aelion.pk
  @Aelion.pgType("text")
  id: string;

  @Aelion.pgType("text")
  @Aelion.notNull
  @Aelion.unique
  token: string;

  @Aelion.pgType("text")
  @Aelion.notNull
  @Aelion.fk("users", "id", "CASCADE")
  user_id: string;

  @Aelion.pgType("text")
  @Aelion.notNull
  family_id: string;

  @Aelion.pgType("timestamptz")
  @Aelion.notNull
  expires_at: string;

  @Aelion.pgType("text")
  ip_address?: string;

  @Aelion.pgType("text")
  user_agent?: string;

  @Aelion.pgType("text")
  device_name?: string;

  @Aelion.pgType("timestamptz")
  @Aelion.notNull
  @Aelion.default("now()")
  last_used_at: string;

  @Aelion.pgType("boolean")
  @Aelion.notNull
  @Aelion.default("false")
  is_revoked: boolean;

  @Aelion.pgType("timestamptz")
  @Aelion.notNull
  @Aelion.default("now()")
  created_at: string;
}

@Aelion.table("api_keys")
@Aelion.index("api_keys_user_idx", "user_id")
model ApiKeys {
  @Aelion.pk
  @Aelion.pgType("text")
  id: string;

  @Aelion.pgType("text")
  @Aelion.notNull
  name: string;

  @Aelion.pgType("text")
  @Aelion.notNull
  key_prefix: string;

  @Aelion.pgType("text")
  @Aelion.notNull
  @Aelion.unique
  key_hash: string;

  @Aelion.pgType("jsonb")
  @Aelion.notNull
  @Aelion.default("'[]'")
  permissions: string;

  @Aelion.pgType("text")
  @Aelion.notNull
  @Aelion.fk("users", "id", "CASCADE")
  user_id: string;

  @Aelion.pgType("timestamptz")
  expires_at?: string;

  @Aelion.pgType("timestamptz")
  last_used_at?: string;

  @Aelion.pgType("boolean")
  @Aelion.notNull
  @Aelion.default("true")
  is_active: boolean;

  @Aelion.pgType("timestamptz")
  @Aelion.notNull
  @Aelion.default("now()")
  created_at: string;

  @Aelion.pgType("timestamptz")
  @Aelion.notNull
  @Aelion.default("now()")
  @Aelion.updatedAt
  updated_at: string;
}
