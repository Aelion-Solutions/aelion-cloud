import "@typespec/http";
import "@typespec/openapi";

using TypeSpec.Http;
using TypeSpec.OpenAPI;

namespace AelionCloud;

/** Sibling pagination metadata emitted on list endpoints. */
model PaginationMeta {
  total: int32;
  limit: int32;
  offset: int32;
  hasMore: boolean;
}

/** Standard success envelope: `{ "success": true, "data": T, "pagination"?: PaginationMeta }`. */
model ApiSuccess<T> {
  success: true;
  data: T;
  message?: string;
  pagination?: PaginationMeta;
}

/** Standard error envelope. */
model ApiError {
  success: false;
  error: {
    code: string;
    message: string;
    details?: unknown;
  };
}

model EmptyData {}

model IdParam {
  @path id: string;
}

model UserIdParam {
  @path userId: string;
}

model KeyIdParam {
  @path keyId: string;
}

model FilePathParam {
  @path path: string;
}

/** Session JWT in `Authorization: Bearer <token>`. */
model BearerAuth is Http.BearerAuth;

/** Panel API key in `X-API-Key` header. */
model ApiKeyAuth is Http.ApiKeyAuth<ApiKeyLocation.header, "X-API-Key">;

// ---- Shared REST DTOs (camelCase JSON wire format) ----

model RestUser {
  id: string;
  username: string;
  email: string;
  firstName?: string;
  lastName?: string;
  avatarUrl?: string;
  role: string;
  roleDetails?: RestRoleSummary;
  permissions?: string[];
  isActive: boolean;
  twoFactorEnabled?: boolean;
  createdAt?: string;
  updatedAt?: string;
  lastLogin?: string;
}

model RestRoleSummary {
  id: string;
  slug: string;
  name: string;
  color?: string;
  hierarchy?: int32;
}

model RestRole {
  id: string;
  slug: string;
  name: string;
  description?: string;
  color?: string;
  hierarchy: int32;
  permissions: string[];
  isSystem?: boolean;
  createdAt?: string;
  updatedAt?: string;
}

model RestNode {
  id: string;
  name: string;
  hostname?: string;
  status?: string;
  isActive?: boolean;
  createdAt?: string;
  updatedAt?: string;
}

model RestServer {
  id: string;
  name: string;
  nodeId?: string;
  status?: string;
  software?: string;
  version?: string;
  type?: string;
  managementType?: string;
  memory?: int32;
  disk?: int32;
  port?: int32;
  createdAt?: string;
  updatedAt?: string;
}

model RestGroup {
  id: string;
  name: string;
  description?: string;
  templateId?: string;
  nodeId?: string;
  createdAt?: string;
  updatedAt?: string;
}

/** Organization tag (GitHub-style label). Not node placement tags. */
model RestTag {
  id: string;
  name: string;
  /** Hex color, e.g. #d73a4a */
  color: string;
  description?: string;
  createdAt?: string;
  updatedAt?: string;
}

model CreateTagRequest {
  name: string;
  color: string;
  description?: string;
}

model UpdateTagRequest {
  name?: string;
  color?: string;
  description?: string;
}

model SetResourceTagsRequest {
  tagIds: string[];
}

model RestTemplate {
  id: string;
  name: string;
  description?: string;
  software?: string;
  version?: string;
  createdAt?: string;
  updatedAt?: string;
}

model RestJob {
  id: string;
  type: string;
  status: string;
  createdAt?: string;
  updatedAt?: string;
  completedAt?: string;
  error?: string;
}

model RestApiKey {
  id: string;
  name: string;
  keyPrefix: string;
  permissions: string[];
  createdAt?: string;
  lastUsedAt?: string;
  expiresAt?: string;
}

model RestSession {
  id: string;
  userAgent?: string;
  ipAddress?: string;
  createdAt?: string;
  lastActiveAt?: string;
  isCurrent?: boolean;
}

// ---- Auth ----

model LoginRequest {
  username: string;
  password: string;
  totpCode?: string;
  twoFactorToken?: string;
  rememberMe?: boolean;
}

model LoginSuccessData {
  user: RestUser;
  accessToken: string;
  refreshToken?: string;
  expiresAt?: string;
  recoveryKey?: string;
}

model TwoFactorChallenge {
  requiresTwoFactor: true;
  twoFactorToken: string;
}

model RefreshTokenData {
  accessToken: string;
  expiresAt: string;
  refreshExpiresAt: string;
}

model CsrfTokenData {
  csrfToken: string;
}

// ---- Setup ----

model SetupStatusData {
  required: boolean;
  completed: boolean;
}

model SetupVerifyTokenData {
  valid: boolean;
}

model SetupCompleteRequest {
  username: string;
  password: string;
  email?: string;
  panelName?: string;

  /** Minutes until an inactive session ends, 1 to 525600. */
  sessionTimeout?: int32;
}

// ---- 2FA ----

model TwoFactorStatusData {
  enabled: boolean;
  enforced?: boolean;
}

model TwoFactorSetupData {
  secret: string;
  qrCodeUrl: string;
  backupCodes: string[];
}

model TwoFactorVerifyRequest {
  code: string;
}

model TwoFactorDisableRequest {
  password: string;
  code: string;
}

model TwoFactorValidateRequest {
  twoFactorToken: string;
  code: string;
}

// ---- Users ----

model CreateUserRequest {
  username: string;
  email: string;
  password: string;
  role?: string;
  firstName?: string;
  lastName?: string;
}

model UpdateUserRequest {
  email?: string;
  role?: string;
  firstName?: string;
  lastName?: string;
  isActive?: boolean;
}

model UpdateMeRequest {
  email?: string;
  firstName?: string;
  lastName?: string;
}

model ChangePasswordRequest {
  currentPassword: string;
  newPassword: string;
}

model CreateApiKeyRequest {
  name: string;
  permissions: string[];
  expiresAt?: string;
  userId?: string;
}

model CreateApiKeyData {
  apiKey: RestApiKey;
  key: string;
}

// ---- Roles ----

model CreateRoleRequest {
  slug: string;
  name: string;
  description?: string;
  color?: string;
  hierarchy?: int32;
  permissions: string[];
}

model UpdateRoleRequest {
  name?: string;
  description?: string;
  color?: string;
  hierarchy?: int32;
  permissions?: string[];
}

model RoleUsersRequest {
  userIds: string[];
}

// ---- Nodes ----

model CreateNodeRequest {
  name: string;
  hostname?: string;
  description?: string;
}

model UpdateNodeRequest {
  name?: string;
  hostname?: string;
  description?: string;
  isActive?: boolean;
}

model NodeRegisterRequest {
  token: string;
  publicKey: string;
  hostname?: string;
}

model NodeRegisterData {
  nodeId: string;
  accessToken?: string;
}

model RegistrationTokenData {
  token: string;
  expiresAt?: string;
}

model RemoteConfigData {
  config: Record<unknown>;
}

model UpdateRemoteConfigRequest {
  config: Record<unknown>;
}

// ---- Servers ----

model CreateServerRequest {
  name: string;
  nodeId: string;
  templateId?: string;
  software?: string;
  version?: string;
  type?: string;
  memory?: int32;
  disk?: int32;
}

model UpdateServerRequest {
  name?: string;
  memory?: int32;
  disk?: int32;
  version?: string;
}

model ServerMemberRequest {
  level: string;
}

model ValidateResourcesRequest {
  nodeId: string;
  memory: int32;
  disk: int32;
}

model ServerActionRequest {
  @header("Idempotency-Key")
  idempotencyKey?: string;
}

model ChangeVersionRequest {
  version: string;
}

model ProxyChildRequest {
  childServerId: string;
  priority?: int32;
}

model PortAllocationRequest {
  port?: int32;
  purpose?: string;
}

// ---- Groups ----

model CreateGroupRequest {
  name: string;
  description?: string;
  templateId?: string;
  nodeId?: string;
}

model UpdateGroupRequest {
  name?: string;
  description?: string;
  templateId?: string;
  nodeId?: string;
}

model GroupMemberRequest {
  level: string;
}

model TemplateRolloutRequest {
  mode: "gradual" | "full";
}

// ---- Templates ----

model CreateTemplateRequest {
  name: string;
  description?: string;
  software?: string;
  version?: string;
}

model UpdateTemplateRequest {
  name?: string;
  description?: string;
  software?: string;
  version?: string;
}

model TemplateEntrypointRequest {
  entrypoint: string;
}

model TemplateFileContentRequest {
  content: string;
}

model TemplateMoveRequest {
  sourcePath: string;
  destPath: string;
}

model TemplateFolderRequest {
  path: string;
}

// ---- Jobs ----

model CreateJobRequest {
  type: string;
  payload?: Record<unknown>;
}

model JobMaintenanceRequest {
  action: string;
}

// ---- Logs ----

model CreateSystemLogRequest {
  level: string;
  message: string;
  source?: string;
  metadata?: Record<unknown>;
}

model LogExportRequest {
  type: "audit" | "system";
  format: "json" | "csv";
  startDate?: string;
  endDate?: string;
}

model LogCleanupRequest {
  olderThanDays?: int32;
}

// ---- Settings ----

model UpdateSettingRequest {
  value: unknown;
}

model UpdateCategorySettingsRequest {
  settings: Record<unknown>;
}

model UpdateRoleSettingsRequest {
  roles: Record<unknown>;
}

model TestEmailRequest {
  to: string;
}

// ---- Backup ----

model BackupRestoreRequest {
  backup: Record<unknown>;
}

model BackupValidateRequest {
  backup: Record<unknown>;
}

// ---- Health ----

model HealthStatusData {
  status: string;
}

model LivenessData {
  status: string;
  uptime?: float64;
}

// ---- Client health ----

model ClientHealthEvent {
  type: string;
  message?: string;
  metadata?: Record<unknown>;
}

model ClientHealthBatchRequest {
  events: ClientHealthEvent[];
}

// ---- Files ----

model FileContentRequest {
  content: string;
}

model FilePathRequest {
  path: string;
}

model FileMoveRequest {
  sourcePath: string;
  destPath: string;
}

model FileZipDownloadRequest {
  paths: string[];
}

model FileExtractZipRequest {
  targetPath?: string;
}

// ---- Snapshots / backups ----

model BackupSettingsRequest {
  enabled?: boolean;
  schedule?: string;
  retention?: int32;
}

model CreateBackupRequest {
  name?: string;
}

// ---- Aero ----

model AeroKickRequest {
  player: string;
  reason?: string;
}

model AeroTransferRequest {
  player: string;
  targetServerId: string;
}

model AeroStatusRequest {
  motd?: string;
  currentPlayers?: int32;
  maxPlayers?: int32;
  tps?: float64;
  mspt?: float64;
  /** Optional plugin-reported game phase (e.g. LOBBY, STARTING, INGAME, ENDING, MAINTENANCE). */
  customState?: string;
  /** When explicitly false, overrides fleet joinable to false for this server. */
  localJoinable?: boolean;
}

model AeroHealthData {
  ok: boolean;
  version: string;
}

model AeroServerInfo {
  id: string;
  name: string;
  status: string;
  software: string;
  liveStatus: string;
  currentPlayers: int32;
  maxPlayers: int32;
  groupId?: string | null;
  groupName?: string | null;
  joinable: boolean;
  draining: boolean;
  proxyName: string;
  motd?: string;
  tps?: float64;
  mspt?: float64;
  customState?: string;
}

model AeroGroupMember {
  id: string;
  name: string;
  proxyName: string;
  liveStatus: string;
  currentPlayers: int32;
  maxPlayers: int32;
  joinable: boolean;
  draining: boolean;
  motd?: string;
  customState?: string;
}

model AeroGroupInfo {
  id: string;
  name: string;
  status: string;
  currentPlayers: int32;
  maxPlayers: int32;
  memberCount: int32;
  liveStatus: string;
  playerDistribution?: string;
  members: AeroGroupMember[];
}

model AeroCreateServerRequest {
  name: string;
  templateId?: string;
}

model AeroCreateGroupRequest {
  name: string;
  templateId?: string;
}

// ---- SFTP ----

model SftpJailInfo {
  id: string;
  name: string;
  folder: string;
  writable: boolean;
}

model SftpNodeConnection {
  nodeId: string;
  nodeName: string;
  host: string;
  port: int32;
  username: string;
  listening: boolean;
  fingerprint?: string;
  servers: SftpJailInfo[];
}

model SftpAccountInfo {
  enabled: boolean;
  nodes: SftpNodeConnection[];
}

model SftpAccountCredentialResult {
  enabled: boolean;
  password: string;
  nodes: SftpNodeConnection[];
}

model SftpConnectionInfo {
  enabled: boolean;
  host: string;
  port: int32;
  username?: string;
  listening: boolean;
  fingerprint?: string;
  folder?: string;
  writable?: boolean;
  nodeName?: string;
}

// ---- Plugins ----

model PluginPrefetchRequest {
  version?: string;
}

model PluginPinRequest {
  /** Target version string (empty string unpins to track latest). */
  version: string;
}

model PluginPinResult {
  packageId: string;
  pinnedVersion: string;
  tracking: string;
}

model PluginScope {
  mode: "all" | "include" | "exclude";
  groupIds?: string[];
  tagIds?: string[];
  serverIds?: string[];
}

model PluginScopeResult {
  packageId: string;
  scope: PluginScope;
}

model PluginRollbackRequest {
  targetVersion?: string;
  rolloutAffectedGroups?: boolean;
}

model PluginRollbackGroupAction {
  groupId: string;
  groupName?: string;
  action: "gradual_rollout" | "synced" | "skipped" | "failed";
  error?: string;
}

model PluginRollbackResult {
  id: string;
  kind: "builtin" | "custom";
  previousVersion?: string;
  targetVersion: string;
  pinnedVersion: string;
  affectedGroups: PluginRollbackGroupAction[];
}

model PluginUpdateCheckRequest {
  autoPrefetch?: boolean;
}

model PluginUpdateRecord {
  id: string;
  kind: "builtin" | "custom";
  currentVersion?: string;
  pinnedVersion?: string;
  latestRemoteVersion?: string;
  updateAvailable: boolean;
  prefetched?: boolean;
  lastCheckedAt: string;
  error?: string;
}

model PluginUpdateCheckSummary {
  checkedAt: string;
  updatesAvailable: int32;
  packages: PluginUpdateRecord[];
  customSources: PluginUpdateRecord[];
}

model InventoryPluginEntry {
  filename: string;
  name?: string;
  version?: string;
  sha256: string;
  sizeBytes: int64;
  expectedVersion?: string;
  drifted: boolean;
}

model ServerPluginInventory {
  serverId: string;
  serverName: string;
  nodeId: string;
  plugins: InventoryPluginEntry[];
}

model FleetPluginInventory {
  servers: ServerPluginInventory[];
}

model CustomPluginSyncGroupResult {
  sourceId: string;
  groupId: string;
  installed: int32;
  skipped: int32;
  failed: int32;
  results?: Record<unknown>[];
}

// ---- Module lists ----

model ModuleEntry {
  id: string;
  /** The readiness check of the server fails without this module. */
  required?: boolean;
  /** Overrides the approved version. */
  version?: string;
}

model ModuleList {
  /** null removes the list, so the plugin scopes decide again. */
  modules: ModuleEntry[] | null;
}

model ModuleOverrides {
  add: ModuleEntry[];
  remove: string[];
}

model GroupModulesRequest {
  /** null makes the group follow its template. */
  overrides: ModuleOverrides | null;
}

model GroupModuleServer {
  id: string;
  name: string;
  /** The server gets a different set with its next start. */
  pending: boolean;
  error: string;
  /** Names of modules that are not running as they should. */
  problems: string[];
}

model GroupModules {
  managed: boolean;
  templateId: string | null;
  templateName: string | null;
  templateModules: ModuleEntry[] | null;
  overrides: ModuleOverrides | null;
  /** What the group has without its own differences. */
  base: ModuleEntry[];
  servers: GroupModuleServer[];
}

model ServerModule {
  id: string;
  name: string;
  required: boolean;
  version: string;
  runningVersion: string;
  origin: "" | "template" | "group" | "server" | "scope" | "local";
  status:
    | "loaded"
    | "installed"
    | "delivered"
    | "pending"
    | "removing"
    | "unavailable"
    | "missing"
    | "hash_mismatch"
    | "skipped"
    | "failed";
  reason: string;
}

model ReportedModule {
  id: string;
  version: string;
  state: "loaded" | "missing" | "hash_mismatch" | "skipped" | "failed";
  reason?: string;
}

model ModuleReport {
  aeroVersion: string;
  moduleApi: int32;
  modules: ReportedModule[];
  error?: string;
  reportedAt: string;
}

model ServerModules {
  /** false: no list is set, the plugin scopes decide. */
  managed: boolean;
  groupId: string | null;
  templateId: string | null;
  templateName: string | null;
  /** The server's own list. Servers in a group don't have one. */
  list: ModuleEntry[] | null;
  modules: ServerModule[];
  pending: boolean;
  syncedAt: string;
  error: string;
  report: ModuleReport | null;
}

model ModuleOption {
  id: string;
  name: string;
  description: string;
  custom: boolean;
  softwares: string[];
  approvedVersion: string;
  latestVersion: string;
  updateAvailable: boolean;
}

model ModuleOptions {
  modules: ModuleOption[];
}

model ModuleVersionResult {
  id: string;
  approvedVersion: string;
}

// ---- Graceful Server Drain ----

model GracefulDrainRequest {
  gracefulDrain?: boolean;
  countdownSeconds?: int32;
  transferGroupId?: string;
  message?: string;
}

// ---- Notifications ----

model NotificationChannel {
  id: string;
  name: string;
  type: "discord" | "slack" | "webhook";
  urlDisplay: string;
  hasSecret: boolean;
  events: string[];
  enabled: boolean;
  minSeverity: "info" | "warning" | "critical";
  cooldownSec: int32;
  createdAt: string;
  updatedAt: string;
}

model CreateNotificationChannelRequest {
  name: string;
  type: "discord" | "slack" | "webhook";
  url: string;
  secret?: string;
  events: string[];
  enabled?: boolean;
  minSeverity?: "info" | "warning" | "critical";
  cooldownSec?: int32;
}

model UpdateNotificationChannelRequest {
  name?: string;
  type?: "discord" | "slack" | "webhook";
  url?: string;
  secret?: string | null;
  clearSecret?: boolean;
  events?: string[];
  enabled?: boolean;
  minSeverity?: "info" | "warning" | "critical";
  cooldownSec?: int32;
}

model NotificationTestResult {
  delivered: boolean;
  statusCode: int32;
  error?: string;
}

model NotificationDelivery {
  id: string;
  channelId?: string;
  channelName: string;
  eventType: string;
  severity: string;
  resourceId?: string;
  payloadSummary: string;
  status: string;
  httpStatus?: int32;
  attempts: int32;
  error?: string;
  deliveredAt: string;
}

// ---- Historical Metrics ----

alias MetricsRange = "1h" | "24h" | "7d" | "30d";

model ServerMetricPoint {
  timestamp: string;
  cpuPercent: float64;
  memoryBytes: int64;
  players: int32;
  tps?: float64;
  mspt?: float64;
}

model ServerMetricsResponse {
  range: MetricsRange;
  resolution: "1m" | "1h";
  points: ServerMetricPoint[];
}

model NodeMetricPoint {
  timestamp: string;
  cpuPercent: float64;
  memoryUsedMb: int32;
  memoryTotalMb: int32;
  diskUsedMb: int64;
  diskTotalMb: int64;
  serverCount: int32;
  playerCount: int32;
}

model NodeMetricsResponse {
  range: MetricsRange;
  resolution: "1m" | "1h";
  points: NodeMetricPoint[];
}

model FleetMetricPoint {
  timestamp: string;
  totalPlayers: int32;
  runningServers: int32;
  totalCpuPercent: float64;
  avgCpuPercent: float64;
  totalMemoryBytes: int64;
  totalMemoryCapacityBytes: int64;
  avgTps?: float64;
  avgMspt?: float64;
}

model FleetMetricsResponse {
  range: MetricsRange;
  resolution: "1m" | "1h";
  points: FleetMetricPoint[];
}

// ---- Scheduled Tasks ----

model ScheduledTask {
  id: string;
  name: string;
  cronExpr: string;
  timezone: string;
  targetType: "server" | "group" | "tag" | "fleet";
  targetId?: string;
  action: "graceful_restart" | "console_command" | "snapshot" | "template_rollout" | "plugin_update_check";
  payload: Record<unknown>;
  enabled: boolean;
  nextRunAt?: string;
  lastRunAt?: string;
  lastStatus?: string;
  lastError?: string;
  createdAt: string;
  updatedAt: string;
}

model CreateScheduleRequest {
  name: string;
  cronExpr: string;
  timezone?: string;
  targetType: "server" | "group" | "tag" | "fleet";
  targetId?: string;
  action: "graceful_restart" | "console_command" | "snapshot" | "template_rollout" | "plugin_update_check";
  payload?: Record<unknown>;
  enabled?: boolean;
}

model UpdateScheduleRequest {
  name?: string;
  cronExpr?: string;
  timezone?: string;
  targetType?: "server" | "group" | "tag" | "fleet";
  targetId?: string | null;
  action?: "graceful_restart" | "console_command" | "snapshot" | "template_rollout" | "plugin_update_check";
  payload?: Record<unknown> | null;
  enabled?: boolean;
}

model ScheduledTaskRun {
  id: string;
  taskId: string;
  startedAt: string;
  finishedAt?: string;
  status: string;
  targetsTotal: int32;
  targetsSucceeded: int32;
  targetsFailed: int32;
  output?: string;
  error?: string;
  triggeredBy: string;
}

// ---- System Health, HA & Fleet Updates ----

alias UpdateChannel = "stable" | "rc" | "nightly";

model HaLeaderStatus {
  enabled: boolean;
  instanceId: string;
  activeLocks: string[];
}

model SystemHealthData {
  status: string;
  version: string;
  uptime?: int64;
  connectedNodes?: int32;
  totalNodes?: int32;
  totalServers?: int32;
  database?: Record<unknown>;
  statusIssues?: Record<unknown>[];
  networkInterfaces?: Record<unknown>[];
  ha: HaLeaderStatus;
}

model NodeUpdateStatus {
  nodeId: string;
  nodeName: string;
  connected: boolean;
  daemonVersion?: string;
  updateAvailable: boolean;
  outdated?: boolean;
}

model FleetUpdateStatus {
  currentVersion: string;
  latestVersion?: string;
  channel: UpdateChannel;
  updateAvailable: boolean;
  releaseUrl?: string;
  checkedAt: string;
  nodes?: NodeUpdateStatus[];
}

model PanelUpdateRequest {
  channel?: UpdateChannel;
  targetVersion?: string;
  dryRun?: boolean;
}

model PanelUpdateResult {
  currentVersion: string;
  targetVersion: string;
  channel: string;
  updateAvailable: boolean;
  releaseUrl?: string;
  archiveName?: string;
  verifiedSignature: boolean;
  verifiedChecksum: boolean;
  dryRun: boolean;
  applied: boolean;
  restartScheduled: boolean;
  status: string;
}

// ---- Node Cordon, Drain & Update ----

model NodeCordonRequest {
  reason?: string;
}

model NodeDrainRequest {
  reason?: string;
  stopStandalone?: boolean;
  graceTimeoutSeconds?: int32;
}

model BlockingStandaloneServer {
  id: string;
  name: string;
  status: string;
  players: int32;
}

model NodeDrainStatus {
  nodeId: string;
  nodeName: string;
  isDraining: boolean;
  phase: string;
  remainingServers: int32;
  /** Stopped standalone servers that stay on the node. */
  stoppedServers?: int32;
  remainingPlayers: int32;
  blockingStandalone: BlockingStandaloneServer[];
  drainStartedAt?: unknown;
  drainReason?: unknown;
  error?: string;
}

model TriggerNodeUpdateRequest {
  channel?: UpdateChannel;
  targetVersion?: string;
  drainFirst?: boolean;
  dryRun?: boolean;
}

model TriggerNodeUpdateResult {
  nodeId: string;
  nodeName: string;
  channel: string;
  targetVersion: string;
  applied: boolean;
  dryRun: boolean;
  autoUndrainPending: boolean;
  status: string;
}

// ---- Live Players Directory & Server Broadcast ----

model LivePlayerEntry {
  uuid: string;
  username: string;
  serverId: string;
  serverName: string;
  groupId?: string;
  groupName?: string;
  proxyServerId?: string;
  proxyServerName?: string;
  pingMs?: int64;
  protocolVersion?: int32;
  connectedAt?: string;
}

model LivePlayersResponse {
  total: int32;
  players: LivePlayerEntry[];
}

model PlayerTransferRequest {
  targetServerId?: string;
  targetGroupId?: string;
}

model PlayerTransferResponse {
  transferred: boolean;
  target: string;
}

model PlayerKickRequest {
  reason?: string;
}

model PlayerKickResponse {
  kicked: boolean;
}

union ServerBroadcastType {
  "chat",
  "title",
  "actionbar",
}

model ServerBroadcastRequest {
  type?: ServerBroadcastType;
  message: string;
  subtitle?: string;
  fadeInMs?: int32;
  stayMs?: int32;
  fadeOutMs?: int32;
  targetPlayers?: string[];
}

model ServerBroadcastResponse {
  delivered: boolean;
  method: string;
  type: ServerBroadcastType;
}

// ---- Template Fleet Drift & 1-Click Stale Rollout ----

model TemplateDriftServer {
  serverId: string;
  serverName: string;
  revision: int32;
  isStale: boolean;
  status: string;
}

model TemplateDriftGroup {
  groupId: string;
  groupName: string;
  currentRevision: int32;
  latestRevision: int32;
  isStale: boolean;
  rolloutActive: boolean;
  totalServers: int32;
  staleServerCount: int32;
  servers: TemplateDriftServer[];
}

model TemplateDriftResponse {
  templateId: string;
  templateName: string;
  latestRevision: int32;
  totalGroups: int32;
  staleGroups: int32;
  staleServers: int32;
  groups: TemplateDriftGroup[];
}

union RolloutMode {
  "gradual",
  "full",
}

model RolloutStaleRequest {
  mode?: RolloutMode;
}

model RolloutStaleGroupResult {
  groupId: string;
  groupName: string;
  mode?: string;
  needsSync?: boolean;
  syncJobId?: string;
  jobId?: string;
  reason?: string;
}

model RolloutStaleResponse {
  triggeredGroups: RolloutStaleGroupResult[];
  skippedGroups: RolloutStaleGroupResult[];
}
