import "../lib/aelion.tsp";
import "./enums.tsp";

using Aelion;

@Aelion.section("AUDIT & LOGGING")
@Aelion.table("audit_logs")
@Aelion.index("audit_logs_user_idx", "user_id")
@Aelion.index("audit_logs_action_idx", "action")
@Aelion.index("audit_logs_resource_idx", "resource")
@Aelion.index("audit_logs_created_idx", "created_at")
@Aelion.index("audit_logs_timestamp_idx", "timestamp")
model AuditLogs {
  @Aelion.pk
  @Aelion.pgType("text")
  id: string;

  @Aelion.pgType("text")
  @Aelion.fk("users", "id", "SET NULL")
  user_id?: string;

  @Aelion.pgType("text")
  username?: string;

  @Aelion.pgType("text")
  @Aelion.notNull
  action: string;

  @Aelion.pgType("text")
  @Aelion.notNull
  resource: string;

  @Aelion.pgType("text")
  resource_id?: string;

  @Aelion.pgType("jsonb")
  details?: string;

  @Aelion.pgType("text")
  ip_address?: string;

  @Aelion.pgType("text")
  user_agent?: string;

  @Aelion.pgType("timestamptz")
  @Aelion.notNull
  @Aelion.default("now()")
  timestamp: string;

  @Aelion.pgType("timestamptz")
  @Aelion.notNull
  @Aelion.default("now()")
  created_at: string;
}

@Aelion.table("system_logs")
@Aelion.index("system_logs_source_idx", "source")
@Aelion.index("system_logs_level_idx", "level")
@Aelion.index("system_logs_node_idx", "node_id")
@Aelion.index("system_logs_server_idx", "server_id")
@Aelion.index("system_logs_timestamp_idx", "timestamp")
model SystemLogs {
  @Aelion.pk
  @Aelion.pgType("text")
  id: string;

  @Aelion.pgType("log_source")
  @Aelion.notNull
  source: LogSourcePg;

  @Aelion.pgType("log_level")
  @Aelion.notNull
  level: LogLevelPg;

  @Aelion.pgType("text")
  @Aelion.notNull
  message: string;

  @Aelion.pgType("jsonb")
  context?: string;

  @Aelion.pgType("text")
  stack_trace?: string;

  @Aelion.pgType("text")
  node_id?: string;

  @Aelion.pgType("text")
  server_id?: string;

  @Aelion.pgType("text")
  user_id?: string;

  @Aelion.pgType("text")
  session_id?: string;

  @Aelion.pgType("timestamptz")
  @Aelion.notNull
  @Aelion.default("now()")
  timestamp: string;
}
