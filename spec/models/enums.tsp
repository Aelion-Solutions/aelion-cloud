import "../lib/aelion.tsp";

using Aelion;

// Postgres enum types - wire values match backend/internal/store/migrations/00001_init.sql.

@Aelion.pgEnum("server_software")
enum ServerSoftwarePg {
  @Aelion.pgValue("UNSPECIFIED") UNSPECIFIED: 0,
  @Aelion.pgValue("PAPER") PAPER: 1,
  @Aelion.pgValue("SPIGOT") SPIGOT: 2,
  @Aelion.pgValue("VELOCITY") VELOCITY: 3,
  @Aelion.pgValue("BUNGEECORD") BUNGEECORD: 4,
  @Aelion.pgValue("FORGE") FORGE: 5,
  @Aelion.pgValue("FABRIC") FABRIC: 6,
  @Aelion.pgValue("VANILLA") VANILLA: 7,
  @Aelion.pgValue("CUSTOM") CUSTOM: 8,
}

@Aelion.pgEnum("server_type")
enum ServerTypePg {
  @Aelion.pgValue("UNSPECIFIED") UNSPECIFIED: 0,
  @Aelion.pgValue("JAVA") JAVA: 1,
  @Aelion.pgValue("PROXY") PROXY: 2,
  @Aelion.pgValue("LOBBY") LOBBY: 3,
  @Aelion.pgValue("GAME") GAME: 4,
  @Aelion.pgValue("CUSTOM") CUSTOM: 5,
}

@Aelion.pgEnum("server_status")
enum ServerStatusPg {
  @Aelion.pgValue("UNSPECIFIED") UNSPECIFIED: 0,
  @Aelion.pgValue("STOPPED") STOPPED: 1,
  @Aelion.pgValue("STARTING") STARTING: 2,
  @Aelion.pgValue("RUNNING") RUNNING: 3,
  @Aelion.pgValue("STOPPING") STOPPING: 4,
  @Aelion.pgValue("CRASHED") CRASHED: 5,
  @Aelion.pgValue("RESTARTING") RESTARTING: 6,
  @Aelion.pgValue("ERROR") ERROR: 7,
  @Aelion.pgValue("PROVISIONING") PROVISIONING: 8,
}

@Aelion.pgEnum("server_management_type")
enum ServerManagementTypePg {
  @Aelion.pgValue("UNSPECIFIED") UNSPECIFIED: 0,
  @Aelion.pgValue("STANDALONE") STANDALONE: 1,
  @Aelion.pgValue("GROUP") GROUP: 2,
}

@Aelion.pgEnum("server_access_level")
enum ServerAccessLevelPg {
  @Aelion.pgValue("UNSPECIFIED") UNSPECIFIED: 0,
  @Aelion.pgValue("VIEWER") VIEWER: 1,
  @Aelion.pgValue("OPERATOR") OPERATOR: 2,
  @Aelion.pgValue("OWNER") OWNER: 3,
}

@Aelion.pgEnum("proxy_relation_role")
enum ProxyRelationRolePg {
  @Aelion.pgValue("UNSPECIFIED") UNSPECIFIED: 0,
  @Aelion.pgValue("BACKEND") BACKEND: 1,
  @Aelion.pgValue("LOBBY") LOBBY: 2,
  @Aelion.pgValue("TRY") TRY: 3,
}

@Aelion.pgEnum("server_port_kind")
enum ServerPortKindPg {
  @Aelion.pgValue("PRIMARY") PRIMARY: 0,
  @Aelion.pgValue("AERO_CONTROL") AERO_CONTROL: 1,
  @Aelion.pgValue("EXTRA") EXTRA: 2,
}

@Aelion.pgEnum("persisted_node_status")
enum PersistedNodeStatusPg {
  @Aelion.pgValue("MAINTENANCE") MAINTENANCE: 0,
  @Aelion.pgValue("ERROR") ERROR: 1,
}

@Aelion.pgEnum("template_category")
enum TemplateCategoryPg {
  @Aelion.pgValue("UNSPECIFIED") UNSPECIFIED: 0,
  @Aelion.pgValue("LOBBY") LOBBY: 1,
  @Aelion.pgValue("GAME") GAME: 2,
  @Aelion.pgValue("SURVIVAL") SURVIVAL: 3,
  @Aelion.pgValue("CREATIVE") CREATIVE: 4,
  @Aelion.pgValue("PROXY") PROXY: 5,
  @Aelion.pgValue("CUSTOM") CUSTOM: 6,
}

@Aelion.pgEnum("template_sync_state")
enum TemplateSyncStatePg {
  @Aelion.pgValue("UNSPECIFIED") UNSPECIFIED: 0,
  @Aelion.pgValue("PENDING") PENDING: 1,
  @Aelion.pgValue("SYNCING") SYNCING: 2,
  @Aelion.pgValue("SYNCED") SYNCED: 3,
  @Aelion.pgValue("ERROR") ERROR: 4,
  @Aelion.pgValue("OUTDATED") OUTDATED: 5,
}

@Aelion.pgEnum("group_status")
enum GroupStatusPg {
  @Aelion.pgValue("UNSPECIFIED") UNSPECIFIED: 0,
  @Aelion.pgValue("ACTIVE") ACTIVE: 1,
  @Aelion.pgValue("PAUSED") PAUSED: 2,
  @Aelion.pgValue("SCALING") SCALING: 3,
  @Aelion.pgValue("ERROR") ERROR: 4,
}

@Aelion.pgEnum("player_distribution_strategy")
enum PlayerDistributionStrategyPg {
  @Aelion.pgValue("UNSPECIFIED") UNSPECIFIED: 0,
  @Aelion.pgValue("FILL_FIRST") FILL_FIRST: 1,
  @Aelion.pgValue("BALANCE") BALANCE: 2,
  @Aelion.pgValue("LOWEST_PING") LOWEST_PING: 3,
  @Aelion.pgValue("RANDOM") RANDOM: 4,
  @Aelion.pgValue("ROUND_ROBIN") ROUND_ROBIN: 5,
}

@Aelion.pgEnum("static_template_policy")
enum StaticTemplatePolicyPg {
  @Aelion.pgValue("UNSPECIFIED") UNSPECIFIED: 0,
  @Aelion.pgValue("NONE") NONE: 1,
  @Aelion.pgValue("ON_ASSIGN") ON_ASSIGN: 2,
  @Aelion.pgValue("ENFORCE") ENFORCE: 3,
}

@Aelion.pgEnum("snapshot_status")
enum SnapshotStatusPg {
  @Aelion.pgValue("UNSPECIFIED") UNSPECIFIED: 0,
  @Aelion.pgValue("PENDING") PENDING: 1,
  @Aelion.pgValue("COMPLETED") COMPLETED: 2,
  @Aelion.pgValue("FAILED") FAILED: 3,
  @Aelion.pgValue("CORRUPTED") CORRUPTED: 4,
  @Aelion.pgValue("AVAILABLE") AVAILABLE: 5,
  @Aelion.pgValue("DELETED") DELETED: 6,
  @Aelion.pgValue("RESTORED") RESTORED: 7,
}

@Aelion.pgEnum("snapshot_offsite_status")
enum SnapshotOffsiteStatusPg {
  @Aelion.pgValue("UNSPECIFIED") UNSPECIFIED: 0,
  @Aelion.pgValue("NOT_CONFIGURED") NOT_CONFIGURED: 1,
  @Aelion.pgValue("PENDING") PENDING: 2,
  @Aelion.pgValue("UPLOADED") UPLOADED: 3,
  @Aelion.pgValue("FAILED") FAILED: 4,
}

@Aelion.pgEnum("console_line_type")
enum ConsoleLineTypePg {
  @Aelion.pgValue("CONSOLE_LINE_UNSPECIFIED") CONSOLE_LINE_UNSPECIFIED: 0,
  @Aelion.pgValue("CONSOLE_LINE_STDOUT") CONSOLE_LINE_STDOUT: 1,
  @Aelion.pgValue("CONSOLE_LINE_STDERR") CONSOLE_LINE_STDERR: 2,
  @Aelion.pgValue("CONSOLE_LINE_SYSTEM") CONSOLE_LINE_SYSTEM: 3,
  @Aelion.pgValue("CONSOLE_LINE_COMMAND") CONSOLE_LINE_COMMAND: 4,
}

@Aelion.pgEnum("log_source")
enum LogSourcePg {
  @Aelion.pgValue("UNSPECIFIED") UNSPECIFIED: 0,
  @Aelion.pgValue("BACKEND") BACKEND: 1,
  @Aelion.pgValue("DAEMON") DAEMON: 2,
  @Aelion.pgValue("DATABASE") DATABASE: 3,
  @Aelion.pgValue("API") API: 4,
  @Aelion.pgValue("RPC") RPC: 5,
  @Aelion.pgValue("CLIENT") CLIENT: 6,
  @Aelion.pgValue("NODE") NODE: 7,
  @Aelion.pgValue("SERVER") SERVER: 8,
  @Aelion.pgValue("JOBS") JOBS: 9,
  @Aelion.pgValue("SYSTEM") SYSTEM: 10,
}

@Aelion.pgEnum("log_level")
enum LogLevelPg {
  @Aelion.pgValue("UNSPECIFIED") UNSPECIFIED: 0,
  @Aelion.pgValue("DEBUG") DEBUG: 1,
  @Aelion.pgValue("INFO") INFO: 2,
  @Aelion.pgValue("WARN") WARN: 3,
  @Aelion.pgValue("ERROR") ERROR: 4,
  @Aelion.pgValue("FATAL") FATAL: 5,
}

// DB-only job kinds beyond proto JobType (phase 5 River port).
@Aelion.pgEnum("job_type")
enum JobTypePg {
  @Aelion.pgValue("UNSPECIFIED") UNSPECIFIED: 0,
  @Aelion.pgValue("SERVER_START") SERVER_START: 1,
  @Aelion.pgValue("SERVER_STOP") SERVER_STOP: 2,
  @Aelion.pgValue("SERVER_RESTART") SERVER_RESTART: 3,
  @Aelion.pgValue("SERVER_BACKUP") SERVER_BACKUP: 4,
  @Aelion.pgValue("SERVER_RESTORE") SERVER_RESTORE: 5,
  @Aelion.pgValue("SERVER_DEPLOY") SERVER_DEPLOY: 6,
  @Aelion.pgValue("NODE_SYNC") NODE_SYNC: 7,
  @Aelion.pgValue("NODE_CLEANUP") NODE_CLEANUP: 8,
  @Aelion.pgValue("SYSTEM_BACKUP") SYSTEM_BACKUP: 9,
  @Aelion.pgValue("SYSTEM_CLEANUP") SYSTEM_CLEANUP: 10,
  @Aelion.pgValue("TEMPLATE_SYNC") TEMPLATE_SYNC: 11,
  @Aelion.pgValue("TEMPLATE_DEPLOY") TEMPLATE_DEPLOY: 12,
  @Aelion.pgValue("GROUP_TEMPLATE_ROLLOUT") GROUP_TEMPLATE_ROLLOUT: 13,
  @Aelion.pgValue("PLUGIN_PREFETCH") PLUGIN_PREFETCH: 14,
  @Aelion.pgValue("OFFSITE_BACKUP_UPLOAD") OFFSITE_BACKUP_UPLOAD: 15,
  @Aelion.pgValue("LOG_RETENTION_CLEANUP") LOG_RETENTION_CLEANUP: 16,
  @Aelion.pgValue("EMAIL_RETRY") EMAIL_RETRY: 17,
}

@Aelion.pgEnum("job_status")
enum JobStatusPg {
  @Aelion.pgValue("UNSPECIFIED") UNSPECIFIED: 0,
  @Aelion.pgValue("PENDING") PENDING: 1,
  @Aelion.pgValue("PROCESSING") PROCESSING: 2,
  @Aelion.pgValue("COMPLETED") COMPLETED: 3,
  @Aelion.pgValue("FAILED") FAILED: 4,
  @Aelion.pgValue("CANCELLED") CANCELLED: 5,
}
