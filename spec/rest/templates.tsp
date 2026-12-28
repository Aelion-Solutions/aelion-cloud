import "./models.tsp";

using TypeSpec.Http;
using TypeSpec.OpenAPI;

namespace AelionCloud.Api;

@tag("Templates")
@route("/templates")
interface TemplateRoutes {
  @get
  @useAuth(BearerAuth)
  @summary("List templates")
  listTemplates(@query limit?: int32, @query offset?: int32): ApiSuccess<RestTemplate[]> | ApiError;

  @get
  @route("/{id}")
  @useAuth(BearerAuth)
  @summary("Get template")
  getTemplate(@path id: string): ApiSuccess<RestTemplate> | ApiError;

  @post
  @useAuth(BearerAuth)
  @summary("Create template")
  createTemplate(@body body: CreateTemplateRequest): ApiSuccess<RestTemplate> | ApiError;

  @put
  @route("/{id}")
  @useAuth(BearerAuth)
  @summary("Update template")
  updateTemplate(@path id: string, @body body: UpdateTemplateRequest): ApiSuccess<RestTemplate> | ApiError;

  @get
  @route("/{id}/modules")
  @useAuth(BearerAuth)
  @summary("Get the module list of a template")
  getTemplateModules(@path id: string): ApiSuccess<ModuleList> | ApiError;

  @put
  @route("/{id}/modules")
  @useAuth(BearerAuth)
  @summary("Set the module list of a template")
  setTemplateModules(@path id: string, @body body: ModuleList): ApiSuccess<ModuleList> | ApiError;

  @put
  @route("/{id}/entrypoint")
  @useAuth(BearerAuth)
  @summary("Set entry point JAR")
  setEntrypoint(@path id: string, @body body: TemplateEntrypointRequest): ApiSuccess<RestTemplate> | ApiError;

  @delete
  @route("/{id}")
  @useAuth(BearerAuth)
  @summary("Delete template")
  deleteTemplate(@path id: string): ApiSuccess<EmptyData> | ApiError;

  @post
  @route("/{id}/files")
  @useAuth(BearerAuth)
  @summary("Upload template files")
  uploadTemplateFiles(@path id: string): ApiSuccess<Record<unknown>> | ApiError;

  @post
  @route("/{id}/files/extract-zip")
  @useAuth(BearerAuth)
  @summary("Extract ZIP into template")
  extractZip(@path id: string): ApiSuccess<Record<unknown>> | ApiError;

  @get
  @route("/{id}/files")
  @useAuth(BearerAuth)
  @summary("List template files")
  listTemplateFiles(@path id: string): ApiSuccess<Record<unknown>[]> | ApiError;

  @get
  @route("/{id}/files/{path}")
  @useAuth(BearerAuth)
  @summary("Download template file")
  downloadTemplateFile(@path id: string, @path path: string): unknown;

  @get
  @route("/{id}/files/{path}/content")
  @useAuth(BearerAuth)
  @summary("Read template file content")
  readTemplateFileContent(
    @path id: string,
    @path path: string,
  ): ApiSuccess<{ content: string }> | ApiError;

  @put
  @route("/{id}/files/{path}/content")
  @useAuth(BearerAuth)
  @summary("Write template file content")
  writeTemplateFileContent(
    @path id: string,
    @path path: string,
    @body body: TemplateFileContentRequest,
  ): ApiSuccess<EmptyData> | ApiError;

  @delete
  @route("/{id}/files/{path}")
  @useAuth(BearerAuth)
  @summary("Delete template file")
  deleteTemplateFile(@path id: string, @path path: string): ApiSuccess<EmptyData> | ApiError;

  @post
  @route("/{id}/files/move")
  @useAuth(BearerAuth)
  @summary("Move template file")
  moveTemplateFile(@path id: string, @body body: TemplateMoveRequest): ApiSuccess<EmptyData> | ApiError;

  @post
  @route("/{id}/files/copy")
  @useAuth(BearerAuth)
  @summary("Copy template file or folder")
  copyTemplateFile(@path id: string, @body body: FileMoveRequest): ApiSuccess<EmptyData> | ApiError;

  @post
  @route("/{id}/files/download-zip")
  @useAuth(BearerAuth)
  @summary("Download template paths as ZIP")
  downloadTemplateZip(@path id: string, @body body: FileZipDownloadRequest): unknown;

  @post
  @route("/{id}/files/folder")
  @useAuth(BearerAuth)
  @summary("Create template folder")
  createTemplateFolder(@path id: string, @body body: TemplateFolderRequest): ApiSuccess<EmptyData> | ApiError;

  @get
  @route("/{id}/manifest")
  @useAuth(BearerAuth)
  @summary("Get template manifest")
  getManifest(@path id: string): ApiSuccess<Record<unknown>> | ApiError;

  @get
  @route("/{id}/sync-status")
  @useAuth(BearerAuth)
  @summary("Get node sync status")
  syncStatus(@path id: string): ApiSuccess<Record<unknown>[]> | ApiError;

  @post
  @route("/{id}/sync")
  @useAuth(BearerAuth)
  @summary("Queue template sync job")
  syncTemplate(@path id: string): ApiSuccess<RestJob> | ApiError;

  @get
  @route("/{id}/drift")
  @useAuth(BearerAuth)
  @summary("Get fleet drift across all groups and servers using this template")
  getTemplateDrift(@path id: string): ApiSuccess<TemplateDriftResponse> | ApiError;

  @post
  @route("/{id}/rollout-stale")
  @useAuth(BearerAuth)
  @summary("Trigger template rollout across all stale groups not already rolling out")
  rolloutStaleTemplateGroups(
    @path id: string,
    @body body?: RolloutStaleRequest,
  ): ApiSuccess<RolloutStaleResponse> | ApiError;
}

@tag("Daemon Templates")
@route("/daemon/templates")
interface DaemonTemplateRoutes {
  @get
  @route("/{id}/files")
  @summary("Download template file (daemon auth)")
  daemonTemplateFile(@path id: string, @query path: string): unknown;

  @get
  @route("/{id}/archive")
  @summary("Download template archive (daemon auth)")
  daemonTemplateArchive(@path id: string): unknown;
}

@tag("Plugins")
@route("/plugins")
interface PluginRoutes {
  @get
  @route("/aelion")
  @useAuth(BearerAuth)
  @summary("List Aelion plugin packages and cache status")
  listPlugins(): ApiSuccess<Record<unknown>[]> | ApiError;

  @post
  @route("/aelion/{packageId}/prefetch")
  @useAuth(BearerAuth)
  @summary("Queue plugin prefetch job")
  prefetchPlugin(@path packageId: string, @body body: PluginPrefetchRequest): ApiSuccess<RestJob> | ApiError;

  @delete
  @route("/aelion/{packageId}/cache/{version}")
  @useAuth(BearerAuth)
  @summary("Delete cached plugin version")
  deletePluginCache(@path packageId: string, @path version: string): ApiSuccess<EmptyData> | ApiError;

  @delete
  @route("/aelion/{packageId}/cache")
  @useAuth(BearerAuth)
  @summary("Clear plugin cache")
  clearPluginCache(@path packageId: string, @query mode?: string): ApiSuccess<EmptyData> | ApiError;

  @put
  @route("/aelion/{packageId}/pin")
  @useAuth(BearerAuth)
  @summary("Pin or unpin an Aelion plugin package version")
  pinPluginPackage(
    @path packageId: string,
    @body body: PluginPinRequest,
  ): ApiSuccess<PluginPinResult> | ApiError;

  @put
  @route("/aelion/{packageId}/scope")
  @useAuth(BearerAuth)
  @summary("Configure deployment scope for an Aelion plugin package")
  setPluginScope(
    @path packageId: string,
    @body body: PluginScope,
  ): ApiSuccess<PluginScopeResult> | ApiError;

  @get
  @route("/modules")
  @useAuth(BearerAuth)
  @summary("List modules and plugins that can be ticked in a module list")
  listModuleOptions(): ApiSuccess<ModuleOptions> | ApiError;

  @put
  @route("/modules/{moduleId}/version")
  @useAuth(BearerAuth)
  @summary("Approve the version that servers with a module list get at their next start")
  approveModuleVersion(
    @path moduleId: string,
    @body body: PluginPinRequest,
  ): ApiSuccess<ModuleVersionResult> | ApiError;

  @post
  @route("/check-updates")
  @useAuth(BearerAuth)
  @summary("Check built-in and custom plugin sources for newer remote versions")
  checkPluginUpdates(@body body?: PluginUpdateCheckRequest): ApiSuccess<PluginUpdateCheckSummary> | ApiError;

  @get
  @route("/inventory")
  @useAuth(BearerAuth)
  @summary("Inspect installed plugins and version drift across servers")
  getPluginInventory(
    @query nodeId?: string,
    @query serverId?: string,
  ): ApiSuccess<FleetPluginInventory> | ApiError;

  @post
  @route("/{id}/rollback")
  @useAuth(BearerAuth)
  @summary("Roll back a built-in or custom plugin to a previous cached version")
  rollbackPlugin(
    @path id: string,
    @body body?: PluginRollbackRequest,
  ): ApiSuccess<PluginRollbackResult> | ApiError;

  @get
  @route("/custom")
  @useAuth(BearerAuth)
  @summary("List custom plugin sources (secrets redacted)")
  listCustomPlugins(): ApiSuccess<{ sources: Record<unknown>[] }> | ApiError;

  @post
  @route("/custom")
  @useAuth(BearerAuth)
  @summary("Create custom plugin source")
  createCustomPlugin(@body body: Record<unknown>): ApiSuccess<{ source: Record<unknown> }> | ApiError;

  @put
  @route("/custom/{sourceId}")
  @useAuth(BearerAuth)
  @summary("Update custom plugin source")
  updateCustomPlugin(@path sourceId: string, @body body: Record<unknown>): ApiSuccess<{ source: Record<unknown> }> | ApiError;

  @delete
  @route("/custom/{sourceId}")
  @useAuth(BearerAuth)
  @summary("Delete custom plugin source")
  deleteCustomPlugin(@path sourceId: string): ApiSuccess<EmptyData> | ApiError;

  @post
  @route("/custom/{sourceId}/prefetch")
  @useAuth(BearerAuth)
  @summary("Prefetch custom plugin source")
  prefetchCustomPlugin(@path sourceId: string): ApiSuccess<Record<unknown>> | ApiError;

  @post
  @route("/custom/{sourceId}/install/{serverId}")
  @useAuth(BearerAuth)
  @summary("Install custom plugin JAR onto a server")
  installCustomPlugin(@path sourceId: string, @path serverId: string): ApiSuccess<Record<unknown>> | ApiError;

  @post
  @route("/custom/{sourceId}/sync-group/{groupId}")
  @useAuth(BearerAuth)
  @summary("Sync a custom plugin source across all servers in a group")
  syncCustomPluginToGroup(
    @path sourceId: string,
    @path groupId: string,
  ): ApiSuccess<CustomPluginSyncGroupResult> | ApiError;
}
