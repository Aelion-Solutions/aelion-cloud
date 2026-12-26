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
  onlinePlayers?: int32;
  maxPlayers?: int32;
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
