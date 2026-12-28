import "./models.tsp";

using TypeSpec.Http;
using TypeSpec.OpenAPI;

namespace AelionCloud.Api;

@tag("Servers")
@route("/servers")
interface ServerRoutes {
  @get
  @useAuth(BearerAuth)
  @summary("List servers (filtered by ACL)")
  listServers(@query limit?: int32, @query offset?: int32): ApiSuccess<RestServer[]> | ApiError;

  @get
  @route("/defaults")
  @useAuth(BearerAuth)
  @summary("Default server creation values")
  serverDefaults(): ApiSuccess<Record<unknown>> | ApiError;

  @post
  @route("/validate-resources")
  @useAuth(BearerAuth)
  @summary("Validate resource allocation on a node")
  validateResources(@body body: ValidateResourcesRequest): ApiSuccess<Record<unknown>> | ApiError;

  @post
  @useAuth(BearerAuth)
  @summary("Create server")
  createServer(@body body: CreateServerRequest): ApiSuccess<RestServer> | ApiError;

  @get
  @route("/{id}")
  @useAuth(BearerAuth)
  @summary("Get server by ID")
  getServer(@path id: string): ApiSuccess<RestServer> | ApiError;

  @put
  @route("/{id}")
  @useAuth(BearerAuth)
  @summary("Update server")
  updateServer(@path id: string, @body body: UpdateServerRequest): ApiSuccess<RestServer> | ApiError;

  @delete
  @route("/{id}")
  @useAuth(BearerAuth)
  @summary("Delete server")
  deleteServer(@path id: string, @query force?: boolean): ApiSuccess<EmptyData> | ApiError;

  @get
  @route("/{id}/members")
  @useAuth(BearerAuth)
  @summary("List server ACL members")
  listServerMembers(@path id: string): ApiSuccess<Record<unknown>[]> | ApiError;

  @put
  @route("/{id}/members/{userId}")
  @useAuth(BearerAuth)
  @summary("Add or update server member ACL level")
  upsertServerMember(
    @path id: string,
    @path userId: string,
    @body body: ServerMemberRequest,
  ): ApiSuccess<Record<unknown>> | ApiError;

  @delete
  @route("/{id}/members/{userId}")
  @useAuth(BearerAuth)
  @summary("Remove server member")
  removeServerMember(@path id: string, @path userId: string): ApiSuccess<EmptyData> | ApiError;

  @get
  @route("/{id}/modules")
  @useAuth(BearerAuth)
  @summary("Get the modules of a server")
  getServerModules(@path id: string): ApiSuccess<ServerModules> | ApiError;

  @put
  @route("/{id}/modules")
  @useAuth(BearerAuth)
  @summary("Set the modules of a server")
  setServerModules(@path id: string, @body body: ModuleList): ApiSuccess<ServerModules> | ApiError;

  @get
  @route("/{id}/tags")
  @useAuth(BearerAuth)
  @summary("List tags on a server")
  listServerTags(@path id: string): ApiSuccess<RestTag[]> | ApiError;

  @put
  @route("/{id}/tags")
  @useAuth(BearerAuth)
  @summary("Replace tags on a server")
  setServerTags(@path id: string, @body body: SetResourceTagsRequest): ApiSuccess<RestTag[]> | ApiError;

  @post
  @route("/orphans/cleanup")
  @useAuth(BearerAuth)
  @summary("Clean up orphan server directories on daemons")
  cleanupOrphans(): ApiSuccess<Record<unknown>> | ApiError;

  @get
  @route("/proxy-relations")
  @useAuth(BearerAuth)
  @summary("List all proxy parent/child relations")
  listProxyRelations(): ApiSuccess<Record<unknown>[]> | ApiError;

  @get
  @route("/{id}/proxy-children")
  @useAuth(BearerAuth)
  @summary("List proxy children")
  listProxyChildren(@path id: string): ApiSuccess<Record<unknown>[]> | ApiError;

  @post
  @route("/{id}/proxy-children")
  @useAuth(BearerAuth)
  @summary("Add proxy child")
  addProxyChild(@path id: string, @body body: ProxyChildRequest): ApiSuccess<Record<unknown>> | ApiError;

  @patch
  @route("/{id}/proxy-children/{childId}")
  @useAuth(BearerAuth)
  @summary("Update proxy child")
  updateProxyChild(
    @path id: string,
    @path childId: string,
    @body body: ProxyChildRequest,
  ): ApiSuccess<Record<unknown>> | ApiError;

  @delete
  @route("/{id}/proxy-children/{childId}")
  @useAuth(BearerAuth)
  @summary("Remove proxy child")
  removeProxyChild(@path id: string, @path childId: string): ApiSuccess<EmptyData> | ApiError;

  @get
  @route("/{id}/proxy-parents")
  @useAuth(BearerAuth)
  @summary("List proxy parents")
  listProxyParents(@path id: string): ApiSuccess<Record<unknown>[]> | ApiError;

  @post
  @route("/{id}/proxy-resync")
  @useAuth(BearerAuth)
  @summary("Resync proxy configuration")
  proxyResync(@path id: string): ApiSuccess<EmptyData> | ApiError;

  @get
  @route("/{id}/ports")
  @useAuth(BearerAuth)
  @summary("List port allocations")
  listPorts(@path id: string): ApiSuccess<Record<unknown>[]> | ApiError;

  @post
  @route("/{id}/ports")
  @useAuth(BearerAuth)
  @summary("Allocate port")
  allocatePort(@path id: string, @body body: PortAllocationRequest): ApiSuccess<Record<unknown>> | ApiError;

  @delete
  @route("/{id}/ports/{allocationId}")
  @useAuth(BearerAuth)
  @summary("Release port allocation")
  releasePort(@path id: string, @path allocationId: string): ApiSuccess<EmptyData> | ApiError;

  @post
  @route("/{id}/change-version")
  @useAuth(BearerAuth)
  @summary("Change server software version")
  changeVersion(
    @path id: string,
    @body body: ChangeVersionRequest,
    @header("Idempotency-Key") idempotencyKey?: string,
  ): ApiSuccess<Record<unknown>> | ApiError;

  @post
  @route("/{id}/start")
  @useAuth(BearerAuth)
  @summary("Start server")
  startServer(@path id: string, @header("Idempotency-Key") idempotencyKey?: string): ApiSuccess<Record<unknown>> | ApiError;

  @post
  @route("/{id}/stop")
  @useAuth(BearerAuth)
  @summary("Stop server (optionally with player-aware graceful drain)")
  stopServer(
    @path id: string,
    @header("Idempotency-Key") idempotencyKey?: string,
    @body body?: GracefulDrainRequest,
  ): ApiSuccess<Record<unknown>> | ApiError;

  @post
  @route("/{id}/restart")
  @useAuth(BearerAuth)
  @summary("Restart server (optionally with player-aware graceful drain)")
  restartServer(
    @path id: string,
    @header("Idempotency-Key") idempotencyKey?: string,
    @body body?: GracefulDrainRequest,
  ): ApiSuccess<Record<unknown>> | ApiError;

  @get
  @route("/{id}/metrics")
  @useAuth(BearerAuth)
  @summary("Get historical resource and TPS/MSPT metrics for a server")
  getServerMetrics(@path id: string, @query range?: MetricsRange): ApiSuccess<ServerMetricsResponse> | ApiError;

  @post
  @route("/{id}/kill")
  @useAuth(BearerAuth)
  @summary("Kill server process")
  killServer(@path id: string, @header("Idempotency-Key") idempotencyKey?: string): ApiSuccess<Record<unknown>> | ApiError;

  @post
  @route("/{id}/broadcast")
  @useAuth(BearerAuth)
  @summary("Broadcast a chat, title, or actionbar message to players on a server (Aero /v1/broadcast with console fallback)")
  broadcastServer(
    @path id: string,
    @body body: ServerBroadcastRequest,
  ): ApiSuccess<ServerBroadcastResponse> | ApiError;

  @get
  @route("/{id}/files")
  @useAuth(BearerAuth)
  @summary("List files")
  listFiles(@path id: string, @query path?: string): ApiSuccess<Record<unknown>[]> | ApiError;

  @get
  @route("/{id}/files/content")
  @useAuth(BearerAuth)
  @summary("Read file content")
  readFile(@path id: string, @query path: string): ApiSuccess<{ content: string }> | ApiError;

  @put
  @route("/{id}/files/content")
  @useAuth(BearerAuth)
  @summary("Write file content")
  writeFile(
    @path id: string,
    @query path: string,
    @body body: FileContentRequest,
  ): ApiSuccess<EmptyData> | ApiError;

  @post
  @route("/{id}/files/directories")
  @useAuth(BearerAuth)
  @summary("Create directory")
  createDirectory(@path id: string, @body body: FilePathRequest): ApiSuccess<EmptyData> | ApiError;

  @post
  @route("/{id}/files/move")
  @useAuth(BearerAuth)
  @summary("Move file/directory")
  moveFile(@path id: string, @body body: FileMoveRequest): ApiSuccess<EmptyData> | ApiError;

  @post
  @route("/{id}/files/copy")
  @useAuth(BearerAuth)
  @summary("Copy file/directory")
  copyFile(@path id: string, @body body: FileMoveRequest): ApiSuccess<EmptyData> | ApiError;

  @delete
  @route("/{id}/files")
  @useAuth(BearerAuth)
  @summary("Delete file/directory")
  deleteFile(@path id: string, @query path: string): ApiSuccess<EmptyData> | ApiError;

  @post
  @route("/{id}/files")
  @useAuth(BearerAuth)
  @summary("Upload server files")
  uploadFiles(@path id: string): ApiSuccess<Record<unknown>> | ApiError;

  @post
  @route("/{id}/files/extract-zip")
  @useAuth(BearerAuth)
  @summary("Extract ZIP into server files")
  extractZip(@path id: string): ApiSuccess<Record<unknown>> | ApiError;

  @get
  @route("/{id}/files/download")
  @useAuth(BearerAuth)
  @summary("Download a server file")
  downloadFile(@path id: string, @query path: string): unknown;

  @post
  @route("/{id}/files/download-zip")
  @useAuth(BearerAuth)
  @summary("Download server paths as ZIP")
  downloadZip(@path id: string, @body body: FileZipDownloadRequest): unknown;

  @delete
  @route("/{id}/console")
  @useAuth(BearerAuth)
  @summary("Clear persisted console history")
  clearConsole(@path id: string): ApiSuccess<EmptyData> | ApiError;

  @get
  @route("/{id}/backups")
  @useAuth(BearerAuth)
  @summary("List server backups")
  listBackups(@path id: string): ApiSuccess<Record<unknown>[]> | ApiError;

  @get
  @route("/{id}/backups/stats")
  @useAuth(BearerAuth)
  @summary("Backup statistics")
  backupStats(@path id: string): ApiSuccess<Record<unknown>> | ApiError;

  @get
  @route("/{id}/backups/settings")
  @useAuth(BearerAuth)
  @summary("Get backup schedule settings")
  getBackupSettings(@path id: string): ApiSuccess<Record<unknown>> | ApiError;

  @put
  @route("/{id}/backups/settings")
  @useAuth(BearerAuth)
  @summary("Update backup schedule settings")
  updateBackupSettings(
    @path id: string,
    @body body: BackupSettingsRequest,
  ): ApiSuccess<Record<unknown>> | ApiError;

  @post
  @route("/{id}/backups")
  @useAuth(BearerAuth)
  @summary("Create backup")
  createBackup(@path id: string, @body body: CreateBackupRequest): ApiSuccess<Record<unknown>> | ApiError;

  @post
  @route("/{id}/backups/{snapshotId}/restore")
  @useAuth(BearerAuth)
  @summary("Restore from backup")
  restoreBackup(@path id: string, @path snapshotId: string): ApiSuccess<Record<unknown>> | ApiError;

  @delete
  @route("/{id}/backups/{snapshotId}")
  @useAuth(BearerAuth)
  @summary("Delete backup")
  deleteBackup(@path id: string, @path snapshotId: string): ApiSuccess<EmptyData> | ApiError;

  @get
  @route("/{id}/aero/players")
  @useAuth(BearerAuth)
  @summary("List online players via Aero")
  aeroPlayers(@path id: string): ApiSuccess<Record<unknown>[]> | ApiError;

  @post
  @route("/{id}/aero/players/kick")
  @useAuth(BearerAuth)
  @summary("Kick player via Aero")
  aeroKick(@path id: string, @body body: AeroKickRequest): ApiSuccess<EmptyData> | ApiError;

  @post
  @route("/{id}/aero/players/transfer")
  @useAuth(BearerAuth)
  @summary("Transfer player via Aero")
  aeroTransfer(@path id: string, @body body: AeroTransferRequest): ApiSuccess<EmptyData> | ApiError;

  @post
  @route("/{id}/aero/rotate-tokens")
  @useAuth(BearerAuth)
  @summary("Rotate Aero API tokens")
  aeroRotateTokens(@path id: string): ApiSuccess<Record<unknown>> | ApiError;

  @get
  @route("/{id}/sftp")
  @useAuth(BearerAuth)
  @summary("Get this user's SFTP connection info for a server's node")
  getServerSftp(@path id: string): ApiSuccess<SftpConnectionInfo> | ApiError;
}

@tag("Aero")
@route("/aero/v1")
interface AeroRoutes {
  @get
  @route("/health")
  @useAuth(BearerAuth)
  @summary("Aero health check (server token auth)")
  aeroHealth(): AeroHealthData;

  @post
  @route("/self/status")
  @useAuth(BearerAuth)
  @summary("Push live MOTD, player counts, TPS/MSPT, customState, and localJoinable")
  aeroSelfStatus(@body body: AeroStatusRequest): {
    ok: boolean;
  };

  @get
  @route("/servers")
  @useAuth(BearerAuth)
  @summary("Fleet list for same owner (supports ETag / If-None-Match 304)")
  aeroListServers(@header("If-None-Match") ifNoneMatch?: string): {
    @statusCode statusCode: 200;
    @header("ETag") etag: string;
    @body body: AeroServerInfo[];
  } | {
    @statusCode statusCode: 304;
    @header("ETag") etag: string;
  };

  @get
  @route("/servers/{id}")
  @useAuth(BearerAuth)
  @summary("Server info (token must match server; supports ETag / If-None-Match 304)")
  aeroGetServer(
    @path id: string,
    @header("If-None-Match") ifNoneMatch?: string,
  ): {
    @statusCode statusCode: 200;
    @header("ETag") etag: string;
    @body body: AeroServerInfo;
  } | {
    @statusCode statusCode: 304;
    @header("ETag") etag: string;
  };

  @post
  @route("/servers")
  @useAuth(BearerAuth)
  @summary("Create server from proxy Aero token")
  aeroCreateServer(@body body: AeroCreateServerRequest): {
    @statusCode statusCode: 201;
    @body body: AeroServerInfo;
  };

  @get
  @route("/groups")
  @useAuth(BearerAuth)
  @summary("Same-owner groups with live snapshots (supports ETag / If-None-Match 304)")
  aeroListGroups(@header("If-None-Match") ifNoneMatch?: string): {
    @statusCode statusCode: 200;
    @header("ETag") etag: string;
    @body body: AeroGroupInfo[];
  } | {
    @statusCode statusCode: 304;
    @header("ETag") etag: string;
  };

  @post
  @route("/groups")
  @useAuth(BearerAuth)
  @summary("Create group from Aero plugin")
  aeroCreateGroup(@body body: AeroCreateGroupRequest): {
    @statusCode statusCode: 201;
    @body body: AeroGroupInfo;
  };
}
