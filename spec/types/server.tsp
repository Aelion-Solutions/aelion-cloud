import "@typespec/protobuf";
import "../lib/aelion.tsp";

using TypeSpec.Protobuf;
using Aelion;

@package({ name: "aelion.cloud.v2" })
namespace Server {
enum ServerSoftware {
  @Aelion.rest("paper")
  @Aelion.db("PAPER")
  SERVER_SOFTWARE_UNSPECIFIED: 0,
  @Aelion.rest("paper")
  @Aelion.db("PAPER")
  SERVER_SOFTWARE_PAPER: 1,
  @Aelion.rest("spigot")
  @Aelion.db("SPIGOT")
  SERVER_SOFTWARE_SPIGOT: 2,
  @Aelion.rest("velocity")
  @Aelion.db("VELOCITY")
  SERVER_SOFTWARE_VELOCITY: 3,
  @Aelion.rest("bungeecord")
  @Aelion.db("BUNGEECORD")
  SERVER_SOFTWARE_BUNGEECORD: 4,
  @Aelion.rest("forge")
  @Aelion.db("FORGE")
  SERVER_SOFTWARE_FORGE: 5,
  @Aelion.rest("fabric")
  @Aelion.db("FABRIC")
  SERVER_SOFTWARE_FABRIC: 6,
  @Aelion.rest("vanilla")
  @Aelion.db("VANILLA")
  SERVER_SOFTWARE_VANILLA: 7,
  @Aelion.rest("custom")
  @Aelion.db("CUSTOM")
  SERVER_SOFTWARE_CUSTOM: 8,
}
enum ServerType {
  @Aelion.rest("java")
  @Aelion.db("JAVA")
  SERVER_TYPE_UNSPECIFIED: 0,
  @Aelion.rest("java")
  @Aelion.db("JAVA")
  SERVER_TYPE_JAVA: 1,
  @Aelion.rest("proxy")
  @Aelion.db("PROXY")
  SERVER_TYPE_PROXY: 2,
  @Aelion.rest("lobby")
  @Aelion.db("LOBBY")
  SERVER_TYPE_LOBBY: 3,
  @Aelion.rest("game")
  @Aelion.db("GAME")
  SERVER_TYPE_GAME: 4,
  @Aelion.rest("custom")
  @Aelion.db("CUSTOM")
  SERVER_TYPE_CUSTOM: 5,
}
enum ServerStatus {
  @Aelion.rest("stopped")
  @Aelion.db("STOPPED")
  SERVER_STATUS_UNSPECIFIED: 0,
  @Aelion.rest("stopped")
  @Aelion.db("STOPPED")
  SERVER_STATUS_STOPPED: 1,
  @Aelion.rest("starting")
  @Aelion.db("STARTING")
  SERVER_STATUS_STARTING: 2,
  @Aelion.rest("running")
  @Aelion.db("RUNNING")
  SERVER_STATUS_RUNNING: 3,
  @Aelion.rest("stopping")
  @Aelion.db("STOPPING")
  SERVER_STATUS_STOPPING: 4,
  @Aelion.rest("crashed")
  @Aelion.db("CRASHED")
  SERVER_STATUS_CRASHED: 5,
  @Aelion.rest("restarting")
  @Aelion.db("RESTARTING")
  SERVER_STATUS_RESTARTING: 6,
  @Aelion.rest("error")
  @Aelion.db("ERROR")
  SERVER_STATUS_ERROR: 7,
  @Aelion.rest("provisioning")
  @Aelion.db("PROVISIONING")
  SERVER_STATUS_PROVISIONING: 8,
}
enum ServerManagementType {
  @Aelion.rest("standalone")
  @Aelion.db("STANDALONE")
  SERVER_MANAGEMENT_TYPE_UNSPECIFIED: 0,
  @Aelion.rest("standalone")
  @Aelion.db("STANDALONE")
  SERVER_MANAGEMENT_TYPE_STANDALONE: 1,
  @Aelion.rest("group")
  @Aelion.db("GROUP")
  SERVER_MANAGEMENT_TYPE_GROUP: 2,
}
enum ServerAccessLevel {
  @Aelion.rest("viewer")
  @Aelion.db("VIEWER")
  SERVER_ACCESS_LEVEL_UNSPECIFIED: 0,
  @Aelion.rest("viewer")
  @Aelion.db("VIEWER")
  SERVER_ACCESS_LEVEL_VIEWER: 1,
  @Aelion.rest("operator")
  @Aelion.db("OPERATOR")
  SERVER_ACCESS_LEVEL_OPERATOR: 2,
  @Aelion.rest("owner")
  @Aelion.db("OWNER")
  SERVER_ACCESS_LEVEL_OWNER: 3,
}
/**
 * Role of a child server registered on a proxy (Velocity/BungeeCord).
 */
enum ProxyRelationRole {
  @Aelion.rest("backend")
  @Aelion.db("BACKEND")
  PROXY_RELATION_ROLE_UNSPECIFIED: 0,
  @Aelion.rest("backend")
  @Aelion.db("BACKEND")
  PROXY_RELATION_ROLE_BACKEND: 1,
  @Aelion.rest("lobby")
  @Aelion.db("LOBBY")
  PROXY_RELATION_ROLE_LOBBY: 2,
  @Aelion.rest("try")
  @Aelion.db("TRY")
  PROXY_RELATION_ROLE_TRY: 3,
}
model Server {
  @field(1)
  id: string;
  @field(2)
  name: string;
  @field(3)
  group_id?: string;
  @field(4)
  node_id: string;
  @field(5)
  "type": ServerType;
  @field(6)
  software: ServerSoftware;
  @field(7)
  version: string;
  @field(8)
  proxy_mode: boolean;
  @field(9)
  status: ServerStatus;
  @field(10)
  management_type: ServerManagementType;
  @field(11)
  port: int32;
  @field(12)
  memory: int32;
  @field(13)
  disk?: int32;
  @field(14)
  cores?: float64;
  @field(15)
  max_players: int32;
  @field(16)
  current_players: int32;
  @field(17)
  template_id?: string;
  @field(18)
  java_path?: string;
  @field(19)
  jvm_args: string[];
  @field(20)
  server_args: string[];
  @field(21)
  environment: Protobuf.Map<string, string>;
  @field(22)
  auto_start: boolean;
  @field(23)
  restart_on_crash: boolean;
  @field(24)
  max_restarts: int32;
  @field(25)
  created_at: Protobuf.WellKnown.Timestamp;
  @field(26)
  updated_at: Protobuf.WellKnown.Timestamp;
  @field(27)
  started_at?: Protobuf.WellKnown.Timestamp;
  @field(28)
  stopped_at?: Protobuf.WellKnown.Timestamp;
}
model ServerStats {
  @field(1)
  server_id: string;
  @field(2)
  cpu: float64;
  @field(3)
  memory: int32;
  @field(4)
  memory_max: int32;
  @field(5)
  tps?: float64;
  @field(6)
  players: int32;
  @field(7)
  uptime: int32;
  @field(8)
  timestamp: Protobuf.WellKnown.Timestamp;
}
model ServerStatusEvent {
  @field(1)
  server_id: string;
  @field(2)
  status: ServerStatus;
  @field(3)
  reason?: string;
  @field(4)
  exit_code?: int32;
  @field(5)
  signal?: string;
  @field(6)
  boot_duration_ms?: int64;
}
model ServerStartConfig {
  @field(1)
  id: string;
  @field(2)
  name: string;
  @field(3)
  port: int32;
  @field(4)
  memory: int32;
  @field(5)
  java_path: string;
  @field(6)
  jvm_args: string[];
  @field(7)
  server_args: string[];
  @field(8)
  environment: Protobuf.Map<string, string>;
  @field(9)
  restart_on_crash: boolean;
  @field(10)
  max_restarts: int32;
}
model CreateServerRequest {
  @field(1)
  name: string;
  @field(2)
  group_id?: string;
  @field(3)
  node_id?: string;
  @field(4)
  "type"?: ServerType;
  @field(5)
  software?: ServerSoftware;
  @field(6)
  version?: string;
  @field(7)
  proxy_mode?: boolean;
  @field(8)
  port?: int32;
  @field(9)
  memory: int32;
  @field(10)
  disk?: int32;
  @field(11)
  cores?: float64;
  @field(12)
  max_players?: int32;
  @field(13)
  template_id?: string;
  @field(14)
  java_path?: string;
  @field(15)
  jvm_args: string[];
  @field(16)
  server_args: string[];
  @field(17)
  environment: Protobuf.Map<string, string>;
  @field(18)
  auto_start?: boolean;
  @field(19)
  restart_on_crash?: boolean;
  @field(20)
  max_restarts?: int32;
}
model UpdateServerRequest {
  @field(1)
  name?: string;
  @field(2)
  group_id?: string;
  @field(3)
  proxy_mode?: boolean;
  @field(4)
  memory?: int32;
  @field(5)
  disk?: int32;
  @field(6)
  cores?: float64;
  @field(7)
  max_players?: int32;
  @field(8)
  java_path?: string;
  @field(9)
  jvm_args: string[];
  @field(10)
  server_args: string[];
  @field(11)
  environment: Protobuf.Map<string, string>;
  @field(12)
  auto_start?: boolean;
  @field(13)
  restart_on_crash?: boolean;
  @field(14)
  max_restarts?: int32;
}
model ProvisionProgress {
  @field(1)
  node_id: string;
  @field(2)
  server_id: string;
  @field(3)
  stage?: string;
  @field(4)
  progress: int32;
  @field(5)
  "message"?: string;
}
model ProxyBackend {
  @field(1)
  name: string;
  /** host:port reachable from the proxy JVM */
  @field(2)
  address: string;
  @field(3)
  role: ProxyRelationRole;
  /** Panel group id when this backend is group-managed (lobby/game fleets). */
  @field(4)
  group_id?: string;
  /**
   * Group player-distribution tactic for initial join / transfers:
   * fill_first | balance | random | round_robin | lowest_ping.
   */
  @field(5)
  player_distribution?: string;
  /** Soft capacity ceiling from panel (Aero may prefer live proxy counts). */
  @field(6)
  max_players?: int32;
  /** Panel snapshot of online players (stale between syncs). */
  @field(7)
  current_players?: int32;
  /**
   * Panel joinability hint (running and under max). Game plugins may later
   * override soft-full / premium rules via Aero control APIs.
   */
  @field(8)
  joinable?: boolean;
}
model UpdateProxyBackendsRequest {
  /** proxy server on this node */
  @field(1)
  server_id: string;
  @field(2)
  backends: ProxyBackend[];
}
/**
 * Replace only the server JAR (keep world/plugins/config). Used for version switches.
 */
model ReplaceServerJarRequest {
  @field(1)
  server_id: string;
  @field(2)
  software: ServerSoftware;
  @field(3)
  version: string;
  @field(4)
  custom_jar_url?: string;
}
/**
 * Ensure Velocity modern player-info forwarding; returns secret in ControlResponse payload.
 */
model EnsureVelocityForwardingRequest {
  @field(1)
  server_id: string;
}
/**
 * Ensure Aelion Aero identity (aero.ae + sidecar) match content_hash.
 * Daemon hashes/compares local files and writes when missing or mismatched.
 * content_hash is sha256 hex of the canonical JSON
 * {"panelUrl","serverId","token","panelInsecureSsl","control":{"enabled","bind","port","token"}}.
 */
model EnsureAeroConfigRequest {
  @field(1)
  server_id: string;
  @field(2)
  content_hash: string;
  @field(3)
  panel_url: string;
  @field(4)
  token: string;
  @field(5)
  control_enabled: boolean;
  @field(6)
  control_bind: string;
  @field(7)
  control_port: int32;
  @field(8)
  control_token: string;
  @field(9)
  panel_insecure_ssl: boolean;
  @field(10)
  readiness_gate_json?: string;
}
/**
 * One JAR that a server should have. target is "module" (Aero's modules folder)
 * or "plugin" (the plugins folder).
 */
model ServerModuleFile {
  @field(1)
  id: string;
  @field(2)
  version: string;
  @field(3)
  file: string;
  /** Lowercase hex SHA-256 of the whole JAR. */
  @field(4)
  sha256: string;
  @field(5)
  target: string;
  @field(6)
  required: boolean;
}
/**
 * Store the module set of a server. AEmon answers with the JARs it doesn't have yet
 * and applies the set at the next start, before the process runs.
 */
model SyncServerModulesRequest {
  @field(1)
  server_id: string;
  @field(2)
  files: ServerModuleFile[];
  /** Write modules.json if there are modules. False removes it, so Aero keeps its loader off. */
  @field(3)
  loader_enabled: boolean;
  /** Plugin JARs with these name prefixes are removed unless they are in files. */
  @field(4)
  cleanup_prefixes: string[];
  /** Apply once, then forget the set: the server no longer has a module list. */
  @field(5)
  release: boolean;
  /** Listed ids without a JAR in files. What the server has of them stays as it is. */
  @field(6)
  keep_ids: string[];
}
/**
 * Upload one part of a JAR into the node's module cache. Parts arrive in order.
 */
model PutModuleChunkRequest {
  @field(1)
  sha256: string;
  @field(2)
  upload_id: string;
  @field(3)
  offset: int64;
  @field(4)
  content: bytes;
  @field(5)
  final: boolean;
}
/**
 * Kick a player via localhost Aero control API (POST /v1/players/kick).
 */
model AeroKickPlayerRequest {
  @field(1)
  server_id: string;
  @field(2)
  player_uuid: string;
  @field(3)
  "message": string;
}
/**
 * Transfer a player via localhost Aero control API (POST /v1/players/transfer).
 */
model AeroTransferPlayerRequest {
  @field(1)
  server_id: string;
  @field(2)
  player_uuid: string;
  @field(3)
  proxy_server_name: string;
  @field(4)
  target_server_id: string;
  @field(5)
  target_server_name: string;
  @field(6)
  target_group_id: string;
  @field(7)
  target_group_name: string;
}
/**
 * List online players via localhost Aero control API (GET /v1/players).
 */
model AeroListPlayersRequest {
  @field(1)
  server_id: string;
}
model AeroPlayerEntry {
  @field(1)
  uuid: string;
  @field(2)
  name: string;
  @field(3)
  ping_ms?: int64;
  @field(4)
  protocol_version?: int32;
  @field(5)
  connected_at_epoch_ms?: int64;
}
model AeroListPlayersResponse {
  @field(1)
  players: AeroPlayerEntry[];
}
/**
 * Broadcast a chat, title, or actionbar message via localhost Aero control API (POST /v1/broadcast).
 */
model AeroBroadcastRequest {
  @field(1)
  server_id: string;
  @field(2)
  "type": string;
  @field(3)
  "message": string;
  @field(4)
  subtitle?: string;
  @field(5)
  fade_in_ms?: int32;
  @field(6)
  stay_ms?: int32;
  @field(7)
  fade_out_ms?: int32;
  @field(8)
  target_players?: string[];
}
/**
 * Push fleet lifecycle chat to a proxy Aero (POST /v1/fleet-notify).
 */
model AeroFleetNotifyEvent {
  @field(1)
  id: string;
  @field(2)
  name: string;
  @field(3)
  status: string;
  @field(4)
  group_id: string;
  @field(5)
  group_name: string;
}
model AeroFleetNotifyRequest {
  @field(1)
  server_id: string;
  @field(2)
  events: AeroFleetNotifyEvent[];
}
/**
 * Configure Paper (etc.) for Velocity modern forwarding (paper-global.yml proxies.velocity).
 */
model ConfigureBackendProxyModeRequest {
  @field(1)
  server_id: string;
  @field(2)
  enabled: boolean;
  @field(3)
  forwarding_secret: string;
  @field(4)
  velocity_online_mode: boolean;
}
}
