import "@typespec/protobuf";
import "../lib/aelion.tsp";

using TypeSpec.Protobuf;
using Aelion;

@package({ name: "aelion.cloud.v2" })
namespace Log {

alias Extern_AuditLogExtended = Extern<"aelion/cloud/v2/types/audit.proto", "aelion.cloud.v2.AuditLogExtended">;

enum LogSource {
  @Aelion.rest("backend")
  @Aelion.db("BACKEND")
  LOG_SOURCE_UNSPECIFIED: 0,
  @Aelion.rest("backend")
  @Aelion.db("BACKEND")
  LOG_SOURCE_BACKEND: 1,
  @Aelion.rest("daemon")
  @Aelion.db("DAEMON")
  LOG_SOURCE_DAEMON: 2,
  @Aelion.rest("database")
  @Aelion.db("DATABASE")
  LOG_SOURCE_DATABASE: 3,
  @Aelion.rest("api")
  @Aelion.db("API")
  LOG_SOURCE_API: 4,
  @Aelion.rest("rpc")
  @Aelion.db("RPC")
  LOG_SOURCE_RPC: 5,
  @Aelion.rest("client")
  @Aelion.db("CLIENT")
  LOG_SOURCE_CLIENT: 6,
  @Aelion.rest("node")
  @Aelion.db("NODE")
  LOG_SOURCE_NODE: 7,
  @Aelion.rest("server")
  @Aelion.db("SERVER")
  LOG_SOURCE_SERVER: 8,
  @Aelion.rest("jobs")
  @Aelion.db("JOBS")
  LOG_SOURCE_JOBS: 9,
  @Aelion.rest("system")
  @Aelion.db("SYSTEM")
  LOG_SOURCE_SYSTEM: 10,
}
enum LogLevel {
  @Aelion.rest("info")
  @Aelion.db("INFO")
  LOG_LEVEL_UNSPECIFIED: 0,
  @Aelion.rest("debug")
  @Aelion.db("DEBUG")
  LOG_LEVEL_DEBUG: 1,
  @Aelion.rest("info")
  @Aelion.db("INFO")
  LOG_LEVEL_INFO: 2,
  @Aelion.rest("warn")
  @Aelion.db("WARN")
  LOG_LEVEL_WARN: 3,
  @Aelion.rest("error")
  @Aelion.db("ERROR")
  LOG_LEVEL_ERROR: 4,
  @Aelion.rest("fatal")
  @Aelion.db("FATAL")
  LOG_LEVEL_FATAL: 5,
}
model LogEntry {
  @field(1)
  id: string;
  @field(2)
  source: LogSource;
  @field(3)
  level: LogLevel;
  @field(4)
  "message": string;
  @field(5)
  context?: string;
  @field(6)
  stack_trace?: string;
  @field(7)
  node_id?: string;
  @field(8)
  server_id?: string;
  @field(9)
  user_id?: string;
  @field(10)
  timestamp: Protobuf.WellKnown.Timestamp;
}
model LogQueryParams {
  @field(1)
  source: LogSource[];
  @field(2)
  level: LogLevel[];
  @field(3)
  node_id?: string;
  @field(4)
  server_id?: string;
  @field(5)
  user_id?: string;
  @field(6)
  search?: string;
  @field(7)
  start_date?: string;
  @field(8)
  end_date?: string;
  @field(9)
  limit?: int32;
  @field(10)
  offset?: int32;
  @field(11)
  sort_by?: string;
  @field(12)
  sort_order?: string;
}
model CreateSystemLogRequest {
  @field(1)
  source: LogSource;
  @field(2)
  level: LogLevel;
  @field(3)
  "message": string;
  @field(4)
  context?: string;
  @field(5)
  stack_trace?: string;
  @field(6)
  node_id?: string;
  @field(7)
  server_id?: string;
  @field(8)
  user_id?: string;
  @field(9)
  session_id?: string;
}
model LogStats {
  @field(1)
  total_logs: int32;
  @field(2)
  by_level: Protobuf.Map<string, int32>;
  @field(3)
  by_source: Protobuf.Map<string, int32>;
  @field(4)
  recent_errors: int32;
  @field(5)
  recent_warnings: int32;
}
model LogStreamEvent {
  @field(1)
  "type": string;
  @field(2)
  @Aelion.oneof("log")
  system_log?: LogEntry;
  @field(3)
  @Aelion.oneof("log")
  audit_log?: Extern_AuditLogExtended;
}
model SystemLogsResponse {
  @field(1)
  logs: LogEntry[];
  @field(2)
  total: int32;
  @field(3)
  limit: int32;
  @field(4)
  offset: int32;
  @field(5)
  has_more: boolean;
}
model AuditLogsResponse {
  @field(1)
  logs: Extern_AuditLogExtended[];
  @field(2)
  total: int32;
  @field(3)
  limit: int32;
  @field(4)
  offset: int32;
  @field(5)
  has_more: boolean;
}
model SubscribeLogsRequest {
  @field(1)
  filter: LogQueryParams;
}
}
