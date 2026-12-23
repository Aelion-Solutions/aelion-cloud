import "./models.tsp";

using TypeSpec.Http;
using TypeSpec.OpenAPI;

namespace AelionCloud.Api;

@tag("Backup")
@route("/backup")
interface BackupRoutes {
  @get
  @route("/full")
  @useAuth(BearerAuth)
  @summary("Export full panel backup")
  exportFullBackup(): unknown;

  @post
  @route("/restore")
  @useAuth(BearerAuth)
  @summary("Restore from backup")
  restoreBackup(@body body: BackupRestoreRequest): ApiSuccess<Record<unknown>> | ApiError;

  @post
  @route("/validate")
  @useAuth(BearerAuth)
  @summary("Validate backup file format")
  validateBackup(@body body: BackupValidateRequest): ApiSuccess<Record<unknown>> | ApiError;
}

@tag("Software Versions")
@route("/software-versions")
interface SoftwareVersionRoutes {
  @get
  @route("/{software}")
  @useAuth(BearerAuth)
  @summary("List available versions for software type")
  listSoftwareVersions(@path software: string): ApiSuccess<string[]> | ApiError;
}
