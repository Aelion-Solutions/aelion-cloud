import "../lib/aelion.tsp";
import "./enums.tsp";

using Aelion;

@Aelion.section("SERVERS")
@Aelion.comment("Legacy `type` column dropped: REST mappers derive it from software.")
@Aelion.table("servers")
@Aelion.index("servers_owner_idx", "owner_id")
@Aelion.index("servers_node_idx", "node_id")
@Aelion.index("servers_group_idx", "group_id")
@Aelion.index("servers_status_idx", "status")
@Aelion.tableUnique("node_id", "port")
model Servers {
  @Aelion.pk
  @Aelion.pgType("text")
  id: string;

  @Aelion.pgType("text")
  @Aelion.notNull
  name: string;

  @Aelion.pgType("text")
  @Aelion.fk("server_groups", "id", "RESTRICT")
  group_id?: string;

  @Aelion.pgType("text")
  @Aelion.notNull
  @Aelion.fk("nodes", "id", "RESTRICT")
  node_id: string;

  @Aelion.pgType("server_software")
  @Aelion.notNull
  @Aelion.default("'PAPER'")
  software: ServerSoftwarePg;

  @Aelion.pgType("text")
  @Aelion.notNull
  @Aelion.default("'1.21.4'")
  version: string;

  @Aelion.pgType("text")
  custom_jar_url?: string;

  @Aelion.pgType("boolean")
  @Aelion.notNull
  @Aelion.default("false")
  proxy_mode: boolean;

  @Aelion.pgType("boolean")
  @Aelion.notNull
  @Aelion.default("false")
  aero_enabled: boolean;

  @Aelion.pgType("text")
  @Aelion.unique
  aero_token_hash?: string;

  @Aelion.pgType("text")
  aero_token_prefix?: string;

  @Aelion.pgType("text")
  aero_panel_token?: string;

  @Aelion.pgType("text")
  aero_control_token?: string;

  @Aelion.pgType("integer")
  @Aelion.notNull
  @Aelion.default("25580")
  aero_control_port: int32;

  @Aelion.pgType("text")
  aero_config_hash?: string;

  @Aelion.pgType("server_status")
  @Aelion.notNull
  @Aelion.default("'STOPPED'")
  status: ServerStatusPg;

  @Aelion.pgType("text")
  last_error?: string;

  @Aelion.pgType("server_management_type")
  @Aelion.notNull
  @Aelion.default("'STANDALONE'")
  management_type: ServerManagementTypePg;

  @Aelion.pgType("integer")
  @Aelion.notNull
  port: int32;

  @Aelion.pgType("integer")
  @Aelion.notNull
  @Aelion.default("2048")
  memory: int32;

  @Aelion.pgType("bigint")
  disk?: int64;

  @Aelion.pgType("double precision")
  cores?: float64;

  @Aelion.pgType("integer")
  @Aelion.notNull
  @Aelion.default("20")
  max_players: int32;

  @Aelion.pgType("integer")
  @Aelion.notNull
  @Aelion.default("0")
  current_players: int32;

  @Aelion.pgType("text")
  @Aelion.fk("users", "id", "SET NULL")
  owner_id?: string;

  @Aelion.pgType("text")
  @Aelion.fk("templates", "id", "RESTRICT")
  template_id?: string;

  @Aelion.pgType("integer")
  template_revision?: int32;

  @Aelion.pgType("jsonb")
  modules?: string;

  @Aelion.pgType("jsonb")
  module_state?: string;

  @Aelion.pgType("text")
  java_path?: string;

  @Aelion.pgType("jsonb")
  @Aelion.notNull
  @Aelion.default("'[]'")
  jvm_args: string;

  @Aelion.pgType("jsonb")
  @Aelion.notNull
  @Aelion.default("'[]'")
  server_args: string;

  @Aelion.pgType("jsonb")
  @Aelion.notNull
  @Aelion.default("'{}'")
  environment: string;

  @Aelion.pgType("boolean")
  @Aelion.notNull
  @Aelion.default("false")
  auto_start: boolean;

  @Aelion.pgType("boolean")
  @Aelion.notNull
  @Aelion.default("false")
  auto_start_on_boot: boolean;

  @Aelion.pgType("boolean")
  @Aelion.notNull
  @Aelion.default("true")
  restart_on_crash: boolean;

  @Aelion.pgType("integer")
  @Aelion.notNull
  @Aelion.default("3")
  max_restarts: int32;

  @Aelion.pgType("boolean")
  @Aelion.notNull
  @Aelion.default("false")
  snapshot_schedule_enabled: boolean;

  @Aelion.pgType("integer")
  snapshot_schedule_interval_minutes?: int32;

  @Aelion.pgType("boolean")
  @Aelion.notNull
  @Aelion.default("true")
  snapshot_schedule_include_worlds: boolean;

  @Aelion.pgType("boolean")
  @Aelion.notNull
  @Aelion.default("false")
  snapshot_schedule_include_logs: boolean;

  @Aelion.pgType("boolean")
  @Aelion.notNull
  @Aelion.default("false")
  snapshot_schedule_include_cache: boolean;

  @Aelion.pgType("timestamptz")
  snapshot_schedule_last_run_at?: string;

  @Aelion.pgType("boolean")
  @Aelion.notNull
  @Aelion.default("false")
  snapshot_offsite_enabled: boolean;

  @Aelion.pgType("text")
  snapshot_offsite_target?: string;

  @Aelion.pgType("jsonb")
  @Aelion.notNull
  @Aelion.default("'{}'")
  snapshot_offsite_config: string;

  @Aelion.pgType("timestamptz")
  started_at?: string;

  @Aelion.pgType("timestamptz")
  stopped_at?: string;

  @Aelion.pgType("integer")
  last_boot_duration_ms?: int32;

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

@Aelion.table("server_port_allocations")
@Aelion.index("server_port_allocations_server_idx", "server_id")
@Aelion.index("server_port_allocations_node_idx", "node_id")
@Aelion.tableUnique("node_id", "port")
@Aelion.tableUnique("server_id", "kind", "label")
model ServerPortAllocations {
  @Aelion.pk
  @Aelion.pgType("text")
  id: string;

  @Aelion.pgType("text")
  @Aelion.notNull
  @Aelion.fk("servers", "id", "CASCADE")
  server_id: string;

  @Aelion.pgType("text")
  @Aelion.notNull
  node_id: string;

  @Aelion.pgType("integer")
  @Aelion.notNull
  port: int32;

  @Aelion.pgType("server_port_kind")
  @Aelion.notNull
  kind: ServerPortKindPg;

  @Aelion.pgType("text")
  @Aelion.notNull
  @Aelion.default("''")
  label: string;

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

@Aelion.table("server_relations")
@Aelion.index("server_relations_parent_idx", "parent_id")
@Aelion.index("server_relations_child_idx", "child_id")
@Aelion.tableUnique("parent_id", "child_id")
model ServerRelations {
  @Aelion.pk
  @Aelion.pgType("text")
  id: string;

  @Aelion.pgType("text")
  @Aelion.notNull
  @Aelion.fk("servers", "id", "CASCADE")
  parent_id: string;

  @Aelion.pgType("text")
  @Aelion.notNull
  @Aelion.fk("servers", "id", "CASCADE")
  child_id: string;

  @Aelion.pgType("proxy_relation_role")
  @Aelion.notNull
  @Aelion.default("'BACKEND'")
  role: ProxyRelationRolePg;

  @Aelion.pgType("text")
  config_name?: string;

  @Aelion.pgType("text")
  address_override?: string;

  @Aelion.pgType("timestamptz")
  @Aelion.notNull
  @Aelion.default("now()")
  created_at: string;
}

@Aelion.table("server_members")
@Aelion.index("server_members_user_idx", "user_id")
@Aelion.tableUnique("server_id", "user_id")
model ServerMembers {
  @Aelion.pk
  @Aelion.pgType("text")
  id: string;

  @Aelion.pgType("text")
  @Aelion.notNull
  @Aelion.fk("servers", "id", "CASCADE")
  server_id: string;

  @Aelion.pgType("text")
  @Aelion.notNull
  @Aelion.fk("users", "id", "CASCADE")
  user_id: string;

  @Aelion.pgType("server_access_level")
  @Aelion.notNull
  @Aelion.default("'VIEWER'")
  level: ServerAccessLevelPg;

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

@Aelion.table("group_members")
@Aelion.index("group_members_user_idx", "user_id")
@Aelion.tableUnique("group_id", "user_id")
model GroupMembers {
  @Aelion.pk
  @Aelion.pgType("text")
  id: string;

  @Aelion.pgType("text")
  @Aelion.notNull
  @Aelion.fk("server_groups", "id", "CASCADE")
  group_id: string;

  @Aelion.pgType("text")
  @Aelion.notNull
  @Aelion.fk("users", "id", "CASCADE")
  user_id: string;

  @Aelion.pgType("server_access_level")
  @Aelion.notNull
  @Aelion.default("'VIEWER'")
  level: ServerAccessLevelPg;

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

@Aelion.table("console_logs")
@Aelion.index("console_logs_server_id_idx", "server_id", "id")
@Aelion.index("console_logs_server_ts_idx", "server_id", "timestamp")
model ConsoleLogs {
  @Aelion.identity
  @Aelion.pgType("bigint")
  id: int64;

  @Aelion.pgType("text")
  @Aelion.notNull
  @Aelion.fk("servers", "id", "CASCADE")
  server_id: string;

  @Aelion.pgType("timestamptz")
  @Aelion.notNull
  @Aelion.default("now()")
  timestamp: string;

  @Aelion.pgType("console_line_type")
  @Aelion.notNull
  @Aelion.default("'CONSOLE_LINE_STDOUT'")
  type: ConsoleLineTypePg;

  @Aelion.pgType("text")
  @Aelion.notNull
  content: string;
}

@Aelion.table("server_snapshots")
@Aelion.index("server_snapshots_server_created_idx", "server_id", "backup_created_at")
@Aelion.index("server_snapshots_node_idx", "node_id", "created_at")
@Aelion.index("server_snapshots_status_idx", "status")
@Aelion.tableUnique("server_id", "snapshot_id")
model ServerSnapshots {
  @Aelion.pk
  @Aelion.pgType("text")
  id: string;

  @Aelion.pgType("text")
  @Aelion.notNull
  @Aelion.fk("servers", "id", "CASCADE")
  server_id: string;

  @Aelion.pgType("text")
  @Aelion.notNull
  node_id: string;

  @Aelion.pgType("text")
  @Aelion.notNull
  snapshot_id: string;

  @Aelion.pgType("text")
  server_name?: string;

  @Aelion.pgType("timestamptz")
  backup_created_at?: string;

  @Aelion.pgType("bigint")
  size_bytes?: int64;

  @Aelion.pgType("boolean")
  compressed?: boolean;

  @Aelion.pgType("text")
  storage_path?: string;

  @Aelion.pgType("snapshot_status")
  @Aelion.notNull
  @Aelion.default("'AVAILABLE'")
  status: SnapshotStatusPg;

  @Aelion.pgType("text")
  last_error?: string;

  @Aelion.pgType("jsonb")
  @Aelion.notNull
  @Aelion.default("'{}'")
  metadata: string;

  @Aelion.pgType("snapshot_offsite_status")
  @Aelion.notNull
  @Aelion.default("'NOT_CONFIGURED'")
  offsite_status: SnapshotOffsiteStatusPg;

  @Aelion.pgType("text")
  offsite_provider?: string;

  @Aelion.pgType("text")
  offsite_key?: string;

  @Aelion.pgType("text")
  offsite_error?: string;

  @Aelion.pgType("timestamptz")
  offsite_updated_at?: string;

  @Aelion.pgType("timestamptz")
  restored_at?: string;

  @Aelion.pgType("timestamptz")
  deleted_at?: string;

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
