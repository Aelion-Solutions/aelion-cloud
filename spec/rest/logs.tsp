import "./models.tsp";

using TypeSpec.Http;
using TypeSpec.OpenAPI;

namespace AelionCloud.Api;

@tag("Logs")
@route("/logs")
interface LogRoutes {
  @get
  @route("/audit")
  @useAuth(BearerAuth)
  @summary("List audit logs")
  listAuditLogs(
    @query limit?: int32,
    @query offset?: int32,
    @query userId?: string,
    @query action?: string,
  ): ApiSuccess<Record<unknown>[]> | ApiError;

  @get
  @route("/audit/stats")
  @useAuth(BearerAuth)
  @summary("Audit log statistics")
  auditStats(): ApiSuccess<Record<unknown>> | ApiError;

  @get
  @route("/system")
  @useAuth(BearerAuth)
  @summary("List system logs")
  listSystemLogs(
    @query limit?: int32,
    @query offset?: int32,
    @query level?: string,
  ): ApiSuccess<Record<unknown>[]> | ApiError;

  @get
  @route("/system/stats")
  @useAuth(BearerAuth)
  @summary("System log statistics")
  systemStats(): ApiSuccess<Record<unknown>> | ApiError;

  @post
  @route("/system")
  @useAuth(BearerAuth)
  @summary("Create system log entry")
  createSystemLog(@body body: CreateSystemLogRequest): ApiSuccess<Record<unknown>> | ApiError;

  @delete
  @route("/audit")
  @useAuth(BearerAuth)
  @summary("Delete old audit logs")
  cleanupAuditLogs(@body body: LogCleanupRequest): ApiSuccess<Record<unknown>> | ApiError;

  @delete
  @route("/system")
  @useAuth(BearerAuth)
  @summary("Delete old system logs")
  cleanupSystemLogs(@body body: LogCleanupRequest): ApiSuccess<Record<unknown>> | ApiError;

  @post
  @route("/export")
  @useAuth(BearerAuth)
  @summary("Export logs (JSON or CSV)")
  exportLogs(@body body: LogExportRequest): unknown;
}
