-- +goose Up
-- Aelion Cloud — fresh Go-backend schema (pre-release reset; no data migration).
-- Generated from spec/models/*.tsp — do not edit by hand.
-- Regenerate: yarn codegen (or yarn spec:generate)
-- Differences from the old Prisma schema are documented in docs/BREAKING_CHANGES_GO.md:
-- snake_case columns, native enums, jsonb instead of JSON-in-text, legacy fields dropped.


-- +goose StatementBegin
CREATE FUNCTION set_updated_at() RETURNS trigger AS $$
BEGIN
  NEW.updated_at = now();
  RETURN NEW;
END;
$$ LANGUAGE plpgsql;
-- +goose StatementEnd

-- ==================== ENUMS (proto-aligned SCREAMING names) ====================

CREATE TYPE persisted_node_status AS ENUM ('MAINTENANCE','ERROR');
CREATE TYPE server_software AS ENUM ('UNSPECIFIED','PAPER','SPIGOT','VELOCITY','BUNGEECORD','FORGE','FABRIC','VANILLA','CUSTOM');
CREATE TYPE template_category AS ENUM ('UNSPECIFIED','LOBBY','GAME','SURVIVAL','CREATIVE','PROXY','CUSTOM');
CREATE TYPE template_sync_state AS ENUM ('UNSPECIFIED','PENDING','SYNCING','SYNCED','ERROR','OUTDATED');
CREATE TYPE server_type AS ENUM ('UNSPECIFIED','JAVA','PROXY','LOBBY','GAME','CUSTOM');
CREATE TYPE player_distribution_strategy AS ENUM ('UNSPECIFIED','FILL_FIRST','BALANCE','LOWEST_PING','RANDOM');
CREATE TYPE static_template_policy AS ENUM ('UNSPECIFIED','NONE','ON_ASSIGN','ENFORCE');
CREATE TYPE group_status AS ENUM ('UNSPECIFIED','ACTIVE','PAUSED','SCALING','ERROR');
CREATE TYPE server_status AS ENUM ('UNSPECIFIED','STOPPED','STARTING','RUNNING','STOPPING','CRASHED','RESTARTING','ERROR','PROVISIONING');
CREATE TYPE server_management_type AS ENUM ('UNSPECIFIED','STANDALONE','GROUP');
CREATE TYPE server_port_kind AS ENUM ('PRIMARY','AERO_CONTROL','EXTRA');
CREATE TYPE proxy_relation_role AS ENUM ('UNSPECIFIED','BACKEND','LOBBY','TRY');
CREATE TYPE server_access_level AS ENUM ('UNSPECIFIED','VIEWER','OPERATOR','OWNER');
CREATE TYPE console_line_type AS ENUM ('CONSOLE_LINE_UNSPECIFIED','CONSOLE_LINE_STDOUT','CONSOLE_LINE_STDERR','CONSOLE_LINE_SYSTEM','CONSOLE_LINE_COMMAND');
CREATE TYPE snapshot_status AS ENUM ('UNSPECIFIED','PENDING','COMPLETED','FAILED','CORRUPTED','AVAILABLE','DELETED','RESTORED');
CREATE TYPE snapshot_offsite_status AS ENUM ('UNSPECIFIED','NOT_CONFIGURED','PENDING','UPLOADED','FAILED');
CREATE TYPE log_source AS ENUM ('UNSPECIFIED','BACKEND','DAEMON','DATABASE','API','RPC','CLIENT','NODE','SERVER','JOBS','SYSTEM');
CREATE TYPE log_level AS ENUM ('UNSPECIFIED','DEBUG','INFO','WARN','ERROR','FATAL');
CREATE TYPE job_type AS ENUM ('UNSPECIFIED','SERVER_START','SERVER_STOP','SERVER_RESTART','SERVER_BACKUP','SERVER_RESTORE','SERVER_DEPLOY','NODE_SYNC','NODE_CLEANUP','SYSTEM_BACKUP','SYSTEM_CLEANUP','TEMPLATE_SYNC','TEMPLATE_DEPLOY','GROUP_TEMPLATE_ROLLOUT','PLUGIN_PREFETCH','OFFSITE_BACKUP_UPLOAD','LOG_RETENTION_CLEANUP','EMAIL_RETRY');
CREATE TYPE job_status AS ENUM ('UNSPECIFIED','PENDING','PROCESSING','COMPLETED','FAILED','CANCELLED');

-- ==================== SYSTEM SETTINGS ====================

CREATE TABLE system_settings (
  id                   text PRIMARY KEY,
  key                  text NOT NULL UNIQUE,
  value                text NOT NULL,
  type                 text NOT NULL DEFAULT 'string',
  category             text NOT NULL DEFAULT 'general',
  created_at           timestamptz NOT NULL DEFAULT now(),
  updated_at           timestamptz NOT NULL DEFAULT now()
);
CREATE TRIGGER trg_system_settings_updated BEFORE UPDATE ON system_settings FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE TABLE setup_state (
  id                   text PRIMARY KEY DEFAULT 'setup',
  is_completed         boolean NOT NULL DEFAULT false,
  completed_at         timestamptz,
  completed_by         text,
  initial_admin_id     text,
  created_at           timestamptz NOT NULL DEFAULT now()
);

-- ==================== USERS & AUTH ====================

CREATE TABLE roles (
  id                   text PRIMARY KEY,
  name                 text NOT NULL UNIQUE,
  slug                 text NOT NULL UNIQUE,
  description          text,
  color                text NOT NULL DEFAULT '#6b7280',
  permissions          jsonb NOT NULL DEFAULT '[]',
  hierarchy            integer NOT NULL DEFAULT 0,
  is_system            boolean NOT NULL DEFAULT false,
  is_default           boolean NOT NULL DEFAULT false,
  created_at           timestamptz NOT NULL DEFAULT now(),
  updated_at           timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX roles_hierarchy_idx ON roles (hierarchy);
CREATE TRIGGER trg_roles_updated BEFORE UPDATE ON roles FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE TABLE permissions (
  id                   text PRIMARY KEY,
  key                  text NOT NULL UNIQUE,
  resource             text NOT NULL,
  action               text NOT NULL,
  label                text NOT NULL,
  description          text NOT NULL,
  category             text NOT NULL,
  sort_order           integer NOT NULL DEFAULT 0,
  created_at           timestamptz NOT NULL DEFAULT now(),
  updated_at           timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX permissions_category_sort_idx ON permissions (category, sort_order);
CREATE INDEX permissions_resource_idx ON permissions (resource);
CREATE TRIGGER trg_permissions_updated BEFORE UPDATE ON permissions FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE TABLE permission_categories (
  id                   text PRIMARY KEY,
  slug                 text NOT NULL UNIQUE,
  name                 text NOT NULL,
  description          text NOT NULL,
  icon                 text NOT NULL,
  sort_order           integer NOT NULL DEFAULT 0,
  created_at           timestamptz NOT NULL DEFAULT now(),
  updated_at           timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX permission_categories_sort_idx ON permission_categories (sort_order);
CREATE TRIGGER trg_permission_categories_updated BEFORE UPDATE ON permission_categories FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- Legacy `role` slug column dropped: RBAC goes through role_id exclusively.
CREATE TABLE users (
  id                   text PRIMARY KEY,
  username             text NOT NULL UNIQUE,
  email                text NOT NULL UNIQUE,
  password_hash        text NOT NULL,
  first_name           text,
  last_name            text,
  avatar_url           text,
  role_id              text REFERENCES roles(id) ON DELETE SET NULL,
  permissions          jsonb NOT NULL DEFAULT '[]',
  is_active            boolean NOT NULL DEFAULT true,
  last_login           timestamptz,
  two_factor_enabled   boolean NOT NULL DEFAULT false,
  two_factor_secret    text,
  two_factor_backup_codes jsonb,
  two_factor_verified_at timestamptz,
  created_at           timestamptz NOT NULL DEFAULT now(),
  updated_at           timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX users_role_id_idx ON users (role_id);
CREATE TRIGGER trg_users_updated BEFORE UPDATE ON users FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE TABLE setting_history (
  id                   text PRIMARY KEY,
  key                  text NOT NULL,
  category             text NOT NULL,
  old_value            text,
  new_value            text NOT NULL,
  changed_by           text REFERENCES users(id) ON DELETE SET NULL,
  created_at           timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX setting_history_changed_by_idx ON setting_history (changed_by);
CREATE INDEX setting_history_category_idx ON setting_history (category, created_at);
CREATE INDEX setting_history_key_idx ON setting_history (key, created_at);

CREATE TABLE refresh_tokens (
  id                   text PRIMARY KEY,
  token                text NOT NULL UNIQUE,
  user_id              text NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  family_id            text NOT NULL,
  expires_at           timestamptz NOT NULL,
  ip_address           text,
  user_agent           text,
  device_name          text,
  last_used_at         timestamptz NOT NULL DEFAULT now(),
  is_revoked           boolean NOT NULL DEFAULT false,
  created_at           timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX refresh_tokens_family_idx ON refresh_tokens (family_id);
CREATE INDEX refresh_tokens_user_idx ON refresh_tokens (user_id, is_revoked);

CREATE TABLE api_keys (
  id                   text PRIMARY KEY,
  name                 text NOT NULL,
  key_prefix           text NOT NULL,
  key_hash             text NOT NULL UNIQUE,
  permissions          jsonb NOT NULL DEFAULT '[]',
  user_id              text NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  expires_at           timestamptz,
  last_used_at         timestamptz,
  is_active            boolean NOT NULL DEFAULT true,
  created_at           timestamptz NOT NULL DEFAULT now(),
  updated_at           timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX api_keys_user_idx ON api_keys (user_id);
CREATE TRIGGER trg_api_keys_updated BEFORE UPDATE ON api_keys FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- ==================== NODES ====================

CREATE TABLE nodes (
  id                   text PRIMARY KEY,
  name                 text NOT NULL UNIQUE,
  hostname             text NOT NULL,
  status               persisted_node_status,
  is_draining          boolean NOT NULL DEFAULT false,
  drain_started_at     timestamptz,
  drain_reason         text,
  location             text,
  tags                 jsonb NOT NULL DEFAULT '[]',
  last_heartbeat       timestamptz,
  created_at           timestamptz NOT NULL DEFAULT now(),
  updated_at           timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX nodes_is_draining_idx ON nodes (is_draining);
CREATE TRIGGER trg_nodes_updated BEFORE UPDATE ON nodes FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE TABLE node_resources (
  id                   text PRIMARY KEY,
  node_id              text NOT NULL UNIQUE REFERENCES nodes(id) ON DELETE CASCADE,
  total_cpu_cores      double precision NOT NULL,
  total_memory_mb      integer NOT NULL,
  total_disk_mb        bigint NOT NULL,
  allocated_cpu_cores  double precision NOT NULL DEFAULT 0,
  allocated_memory_mb  integer NOT NULL DEFAULT 0,
  allocated_disk_mb    bigint NOT NULL DEFAULT 0,
  max_allocatable_cpu_cores double precision,
  max_allocatable_memory_mb integer,
  max_allocatable_disk_mb bigint,
  reserved_cpu_cores   double precision NOT NULL DEFAULT 1,
  reserved_memory_mb   integer NOT NULL DEFAULT 1024,
  reserved_disk_mb     bigint NOT NULL DEFAULT 10240,
  allow_cpu_overallocation boolean NOT NULL DEFAULT true,
  allow_memory_overallocation boolean NOT NULL DEFAULT false,
  cpu_warning_threshold integer NOT NULL DEFAULT 80,
  memory_warning_threshold integer NOT NULL DEFAULT 85,
  disk_warning_threshold integer NOT NULL DEFAULT 90,
  port_range_start     integer NOT NULL DEFAULT 25565,
  port_range_end       integer NOT NULL DEFAULT 25665,
  reserved_ports       jsonb NOT NULL DEFAULT '[]',
  updated_at           timestamptz NOT NULL DEFAULT now()
);
CREATE TRIGGER trg_node_resources_updated BEFORE UPDATE ON node_resources FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE TABLE node_security (
  id                   text PRIMARY KEY,
  node_id              text NOT NULL UNIQUE REFERENCES nodes(id) ON DELETE CASCADE,
  public_key           text,
  backend_public_key   text,
  backend_private_key  text,
  registration_token   text,
  token_expires_at     timestamptz,
  is_registered        boolean NOT NULL DEFAULT false,
  last_auth_at         timestamptz,
  auth_failures        integer NOT NULL DEFAULT 0,
  locked_until         timestamptz,
  key_fingerprint      text,
  key_created_at       timestamptz,
  key_rotation_due     timestamptz,
  created_at           timestamptz NOT NULL DEFAULT now(),
  updated_at           timestamptz NOT NULL DEFAULT now()
);
CREATE TRIGGER trg_node_security_updated BEFORE UPDATE ON node_security FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE TABLE node_hardware (
  id                   text PRIMARY KEY,
  node_id              text NOT NULL UNIQUE REFERENCES nodes(id) ON DELETE CASCADE,
  cpu_model            text,
  cpu_cores            integer,
  cpu_threads          integer,
  cpu_frequency_mhz    integer,
  total_memory_mb      integer,
  available_memory_mb  integer,
  total_disk_mb        bigint,
  available_disk_mb    bigint,
  disk_type            text,
  platform             text,
  platform_version     text,
  architecture         text,
  hostname             text,
  daemon_version       text,
  detected_at          timestamptz NOT NULL DEFAULT now(),
  updated_at           timestamptz NOT NULL DEFAULT now()
);
CREATE TRIGGER trg_node_hardware_updated BEFORE UPDATE ON node_hardware FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE TABLE node_config (
  id                   text PRIMARY KEY,
  node_id              text NOT NULL UNIQUE REFERENCES nodes(id) ON DELETE CASCADE,
  config               jsonb NOT NULL DEFAULT '{}',
  config_version       integer NOT NULL DEFAULT 0,
  pushed_at            timestamptz,
  created_at           timestamptz NOT NULL DEFAULT now(),
  updated_at           timestamptz NOT NULL DEFAULT now()
);
CREATE TRIGGER trg_node_config_updated BEFORE UPDATE ON node_config FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- ==================== TEMPLATES ====================

-- Legacy `type` / `version` columns dropped: REST mappers derive them from
-- server_software / minecraft_version.
CREATE TABLE templates (
  id                   text PRIMARY KEY,
  name                 text NOT NULL UNIQUE,
  description          text,
  owner_id             text REFERENCES users(id) ON DELETE SET NULL,
  server_software      server_software NOT NULL DEFAULT 'PAPER',
  minecraft_version    text NOT NULL DEFAULT '1.21',
  category             template_category NOT NULL DEFAULT 'GAME',
  files                jsonb NOT NULL DEFAULT '[]',
  total_size           bigint NOT NULL DEFAULT 0,
  file_count           integer NOT NULL DEFAULT 0,
  checksum             text,
  entry_point_jar      text,
  revision             integer NOT NULL DEFAULT 1,
  default_config       jsonb NOT NULL DEFAULT '{}',
  default_ram          integer NOT NULL DEFAULT 2048,
  min_ram              integer NOT NULL DEFAULT 512,
  max_ram              integer NOT NULL DEFAULT 16384,
  default_disk         bigint NOT NULL DEFAULT 10240,
  min_disk             bigint NOT NULL DEFAULT 1024,
  max_disk             bigint NOT NULL DEFAULT 102400,
  default_cores        double precision NOT NULL DEFAULT 2,
  min_cores            double precision NOT NULL DEFAULT 0.5,
  max_cores            double precision NOT NULL DEFAULT 8,
  allowed_node_ids     jsonb NOT NULL DEFAULT '[]',
  created_at           timestamptz NOT NULL DEFAULT now(),
  updated_at           timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX templates_owner_idx ON templates (owner_id);
CREATE TRIGGER trg_templates_updated BEFORE UPDATE ON templates FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE TABLE template_node_sync (
  id                   text PRIMARY KEY,
  template_id          text NOT NULL REFERENCES templates(id) ON DELETE CASCADE,
  node_id              text NOT NULL REFERENCES nodes(id) ON DELETE CASCADE,
  status               template_sync_state NOT NULL DEFAULT 'PENDING',
  synced_at            timestamptz,
  checksum             text,
  error_message        text,
  created_at           timestamptz NOT NULL DEFAULT now(),
  updated_at           timestamptz NOT NULL DEFAULT now(),
  UNIQUE (template_id, node_id)
);
CREATE INDEX template_node_sync_node_idx ON template_node_sync (node_id);
CREATE TRIGGER trg_template_node_sync_updated BEFORE UPDATE ON template_node_sync FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- ==================== GROUPS ====================

CREATE TABLE server_groups (
  id                   text PRIMARY KEY,
  name                 text NOT NULL UNIQUE,
  description          text,
  type                 server_type NOT NULL,
  template_id          text NOT NULL REFERENCES templates(id) ON DELETE RESTRICT,
  template_deploy      jsonb NOT NULL DEFAULT '{}',
  scaling              jsonb NOT NULL DEFAULT '{}',
  server_config        jsonb NOT NULL DEFAULT '{}',
  node_selector        jsonb,
  player_distribution  player_distribution_strategy NOT NULL DEFAULT 'BALANCE',
  static_template_policy static_template_policy NOT NULL DEFAULT 'NONE',
  status               group_status NOT NULL DEFAULT 'PAUSED',
  owner_id             text REFERENCES users(id) ON DELETE SET NULL,
  created_at           timestamptz NOT NULL DEFAULT now(),
  updated_at           timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX server_groups_owner_idx ON server_groups (owner_id);
CREATE TRIGGER trg_server_groups_updated BEFORE UPDATE ON server_groups FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- ==================== SERVERS ====================

-- Legacy `type` column dropped: REST mappers derive it from software.
CREATE TABLE servers (
  id                   text PRIMARY KEY,
  name                 text NOT NULL,
  group_id             text REFERENCES server_groups(id) ON DELETE RESTRICT,
  node_id              text NOT NULL REFERENCES nodes(id) ON DELETE RESTRICT,
  software             server_software NOT NULL DEFAULT 'PAPER',
  version              text NOT NULL DEFAULT '1.21.4',
  custom_jar_url       text,
  proxy_mode           boolean NOT NULL DEFAULT false,
  aero_enabled         boolean NOT NULL DEFAULT false,
  aero_token_hash      text UNIQUE,
  aero_token_prefix    text,
  aero_panel_token     text,
  aero_control_token   text,
  aero_control_port    integer NOT NULL DEFAULT 25580,
  aero_config_hash     text,
  status               server_status NOT NULL DEFAULT 'STOPPED',
  last_error           text,
  management_type      server_management_type NOT NULL DEFAULT 'STANDALONE',
  port                 integer NOT NULL,
  memory               integer NOT NULL DEFAULT 2048,
  disk                 bigint,
  cores                double precision,
  max_players          integer NOT NULL DEFAULT 20,
  current_players      integer NOT NULL DEFAULT 0,
  owner_id             text REFERENCES users(id) ON DELETE SET NULL,
  template_id          text REFERENCES templates(id) ON DELETE RESTRICT,
  template_revision    integer,
  java_path            text,
  jvm_args             jsonb NOT NULL DEFAULT '[]',
  server_args          jsonb NOT NULL DEFAULT '[]',
  environment          jsonb NOT NULL DEFAULT '{}',
  auto_start           boolean NOT NULL DEFAULT false,
  auto_start_on_boot   boolean NOT NULL DEFAULT false,
  restart_on_crash     boolean NOT NULL DEFAULT true,
  max_restarts         integer NOT NULL DEFAULT 3,
  snapshot_schedule_enabled boolean NOT NULL DEFAULT false,
  snapshot_schedule_interval_minutes integer,
  snapshot_schedule_include_worlds boolean NOT NULL DEFAULT true,
  snapshot_schedule_include_logs boolean NOT NULL DEFAULT false,
  snapshot_schedule_include_cache boolean NOT NULL DEFAULT false,
  snapshot_schedule_last_run_at timestamptz,
  snapshot_offsite_enabled boolean NOT NULL DEFAULT false,
  snapshot_offsite_target text,
  snapshot_offsite_config jsonb NOT NULL DEFAULT '{}',
  started_at           timestamptz,
  stopped_at           timestamptz,
  last_boot_duration_ms integer,
  created_at           timestamptz NOT NULL DEFAULT now(),
  updated_at           timestamptz NOT NULL DEFAULT now(),
  UNIQUE (node_id, port)
);
CREATE INDEX servers_status_idx ON servers (status);
CREATE INDEX servers_group_idx ON servers (group_id);
CREATE INDEX servers_node_idx ON servers (node_id);
CREATE INDEX servers_owner_idx ON servers (owner_id);
CREATE TRIGGER trg_servers_updated BEFORE UPDATE ON servers FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE TABLE server_port_allocations (
  id                   text PRIMARY KEY,
  server_id            text NOT NULL REFERENCES servers(id) ON DELETE CASCADE,
  node_id              text NOT NULL,
  port                 integer NOT NULL,
  kind                 server_port_kind NOT NULL,
  label                text NOT NULL DEFAULT '',
  created_at           timestamptz NOT NULL DEFAULT now(),
  updated_at           timestamptz NOT NULL DEFAULT now(),
  UNIQUE (server_id, kind, label),
  UNIQUE (node_id, port)
);
CREATE INDEX server_port_allocations_node_idx ON server_port_allocations (node_id);
CREATE INDEX server_port_allocations_server_idx ON server_port_allocations (server_id);
CREATE TRIGGER trg_server_port_allocations_updated BEFORE UPDATE ON server_port_allocations FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE TABLE server_relations (
  id                   text PRIMARY KEY,
  parent_id            text NOT NULL REFERENCES servers(id) ON DELETE CASCADE,
  child_id             text NOT NULL REFERENCES servers(id) ON DELETE CASCADE,
  role                 proxy_relation_role NOT NULL DEFAULT 'BACKEND',
  config_name          text,
  address_override     text,
  created_at           timestamptz NOT NULL DEFAULT now(),
  UNIQUE (parent_id, child_id)
);
CREATE INDEX server_relations_child_idx ON server_relations (child_id);
CREATE INDEX server_relations_parent_idx ON server_relations (parent_id);

CREATE TABLE server_members (
  id                   text PRIMARY KEY,
  server_id            text NOT NULL REFERENCES servers(id) ON DELETE CASCADE,
  user_id              text NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  level                server_access_level NOT NULL DEFAULT 'VIEWER',
  created_at           timestamptz NOT NULL DEFAULT now(),
  updated_at           timestamptz NOT NULL DEFAULT now(),
  UNIQUE (server_id, user_id)
);
CREATE INDEX server_members_user_idx ON server_members (user_id);
CREATE TRIGGER trg_server_members_updated BEFORE UPDATE ON server_members FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE TABLE group_members (
  id                   text PRIMARY KEY,
  group_id             text NOT NULL REFERENCES server_groups(id) ON DELETE CASCADE,
  user_id              text NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  level                server_access_level NOT NULL DEFAULT 'VIEWER',
  created_at           timestamptz NOT NULL DEFAULT now(),
  updated_at           timestamptz NOT NULL DEFAULT now(),
  UNIQUE (group_id, user_id)
);
CREATE INDEX group_members_user_idx ON group_members (user_id);
CREATE TRIGGER trg_group_members_updated BEFORE UPDATE ON group_members FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE TABLE console_logs (
  id                   bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  server_id            text NOT NULL REFERENCES servers(id) ON DELETE CASCADE,
  timestamp            timestamptz NOT NULL DEFAULT now(),
  type                 console_line_type NOT NULL DEFAULT 'CONSOLE_LINE_STDOUT',
  content              text NOT NULL
);
CREATE INDEX console_logs_server_ts_idx ON console_logs (server_id, timestamp);
CREATE INDEX console_logs_server_id_idx ON console_logs (server_id, id);

CREATE TABLE server_snapshots (
  id                   text PRIMARY KEY,
  server_id            text NOT NULL REFERENCES servers(id) ON DELETE CASCADE,
  node_id              text NOT NULL,
  snapshot_id          text NOT NULL,
  server_name          text,
  backup_created_at    timestamptz,
  size_bytes           bigint,
  compressed           boolean,
  storage_path         text,
  status               snapshot_status NOT NULL DEFAULT 'AVAILABLE',
  last_error           text,
  metadata             jsonb NOT NULL DEFAULT '{}',
  offsite_status       snapshot_offsite_status NOT NULL DEFAULT 'NOT_CONFIGURED',
  offsite_provider     text,
  offsite_key          text,
  offsite_error        text,
  offsite_updated_at   timestamptz,
  restored_at          timestamptz,
  deleted_at           timestamptz,
  created_at           timestamptz NOT NULL DEFAULT now(),
  updated_at           timestamptz NOT NULL DEFAULT now(),
  UNIQUE (server_id, snapshot_id)
);
CREATE INDEX server_snapshots_status_idx ON server_snapshots (status);
CREATE INDEX server_snapshots_node_idx ON server_snapshots (node_id, created_at);
CREATE INDEX server_snapshots_server_created_idx ON server_snapshots (server_id, backup_created_at);
CREATE TRIGGER trg_server_snapshots_updated BEFORE UPDATE ON server_snapshots FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- ==================== AUDIT & LOGGING ====================

CREATE TABLE audit_logs (
  id                   text PRIMARY KEY,
  user_id              text REFERENCES users(id) ON DELETE SET NULL,
  username             text,
  action               text NOT NULL,
  resource             text NOT NULL,
  resource_id          text,
  details              jsonb,
  ip_address           text,
  user_agent           text,
  timestamp            timestamptz NOT NULL DEFAULT now(),
  created_at           timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX audit_logs_timestamp_idx ON audit_logs (timestamp);
CREATE INDEX audit_logs_created_idx ON audit_logs (created_at);
CREATE INDEX audit_logs_resource_idx ON audit_logs (resource);
CREATE INDEX audit_logs_action_idx ON audit_logs (action);
CREATE INDEX audit_logs_user_idx ON audit_logs (user_id);

CREATE TABLE system_logs (
  id                   text PRIMARY KEY,
  source               log_source NOT NULL,
  level                log_level NOT NULL,
  message              text NOT NULL,
  context              jsonb,
  stack_trace          text,
  node_id              text,
  server_id            text,
  user_id              text,
  session_id           text,
  timestamp            timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX system_logs_timestamp_idx ON system_logs (timestamp);
CREATE INDEX system_logs_server_idx ON system_logs (server_id);
CREATE INDEX system_logs_node_idx ON system_logs (node_id);
CREATE INDEX system_logs_level_idx ON system_logs (level);
CREATE INDEX system_logs_source_idx ON system_logs (source);

-- ==================== JOBS (user-facing history; execution runs on River) ====================

CREATE TABLE jobs (
  id                   text PRIMARY KEY,
  type                 job_type NOT NULL,
  status               job_status NOT NULL DEFAULT 'PENDING',
  priority             integer NOT NULL DEFAULT 0,
  version              integer NOT NULL DEFAULT 0,
  payload              jsonb NOT NULL DEFAULT '{}',
  result               jsonb,
  error                text,
  resource_type        text,
  resource_id          text,
  progress             integer NOT NULL DEFAULT 0,
  created_at           timestamptz NOT NULL DEFAULT now(),
  started_at           timestamptz,
  completed_at         timestamptz,
  created_by           text REFERENCES users(id) ON DELETE SET NULL,
  attempts             integer NOT NULL DEFAULT 0,
  max_attempts         integer NOT NULL DEFAULT 3,
  worker_id            text,
  claimed_at           timestamptz,
  river_job_id         bigint,
  cancel_requested_at  timestamptz,
  cancel_requested_by  text,
  message_id           text
);
CREATE INDEX jobs_status_cancel_idx ON jobs (status, cancel_requested_at);
CREATE INDEX jobs_river_idx ON jobs (river_job_id);
CREATE INDEX jobs_resource_idx ON jobs (resource_type, resource_id);
CREATE INDEX jobs_created_by_idx ON jobs (created_by);
CREATE INDEX jobs_type_status_idx ON jobs (type, status);
CREATE INDEX jobs_message_id_created_by_idx ON jobs (message_id, created_by) WHERE message_id IS NOT NULL;
CREATE INDEX jobs_status_created_idx ON jobs (status, created_at);

-- ==================== CLIENT HEALTH ====================

CREATE TABLE client_health_events (
  id                   text PRIMARY KEY,
  event_type           text NOT NULL,
  status_code          integer,
  endpoint             text,
  error_code           text,
  error_message        text,
  user_agent           text,
  client_id            text,
  user_id              text REFERENCES users(id) ON DELETE SET NULL,
  session_id           text,
  page_url             text,
  duration             integer,
  ip_address           text,
  timestamp            timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX client_health_events_user_idx ON client_health_events (user_id);
CREATE INDEX client_health_events_client_idx ON client_health_events (client_id);
CREATE INDEX client_health_events_timestamp_idx ON client_health_events (timestamp);
CREATE INDEX client_health_events_endpoint_idx ON client_health_events (endpoint);
CREATE INDEX client_health_events_status_idx ON client_health_events (status_code);
CREATE INDEX client_health_events_type_idx ON client_health_events (event_type);

-- +goose Down
DROP TABLE IF EXISTS client_health_events, jobs, system_logs, audit_logs, server_snapshots, console_logs, group_members, server_members, server_relations, server_port_allocations, servers, server_groups, template_node_sync, templates, node_config, node_hardware, node_security, node_resources, nodes, api_keys, refresh_tokens, setting_history, users, permission_categories, permissions, roles, setup_state, system_settings CASCADE;
DROP TYPE IF EXISTS job_status, job_type, log_level, log_source, snapshot_offsite_status, snapshot_status, console_line_type, server_access_level, proxy_relation_role, server_port_kind, server_management_type, server_status, group_status, static_template_policy, player_distribution_strategy, server_type, template_sync_state, template_category, server_software, persisted_node_status CASCADE;
DROP FUNCTION IF EXISTS set_updated_at();
