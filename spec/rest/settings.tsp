import "./models.tsp";

using TypeSpec.Http;
using TypeSpec.OpenAPI;

namespace AelionCloud.Api;

@tag("Settings")
@route("/settings")
interface SettingsRoutes {
  @get
  @route("/public")
  @summary("Public settings (unauthenticated)")
  publicSettings(): ApiSuccess<Record<unknown>>;

  @get
  @useAuth(BearerAuth)
  @summary("All settings")
  listSettings(): ApiSuccess<Record<unknown>[]> | ApiError;

  @get
  @route("/history")
  @useAuth(BearerAuth)
  @summary("Settings change history")
  settingsHistory(): ApiSuccess<Record<unknown>[]> | ApiError;

  @get
  @route("/category/{category}")
  @useAuth(BearerAuth)
  @summary("Settings by category")
  settingsByCategory(@path category: string): ApiSuccess<Record<unknown>[]> | ApiError;

  @get
  @route("/roles")
  @useAuth(BearerAuth)
  @summary("Role permission settings")
  roleSettings(): ApiSuccess<Record<unknown>> | ApiError;

  @put
  @route("/roles")
  @useAuth(BearerAuth)
  @summary("Update role permission settings")
  updateRoleSettings(@body body: UpdateRoleSettingsRequest): ApiSuccess<Record<unknown>> | ApiError;

  @post
  @route("/test-email")
  @useAuth(BearerAuth)
  @summary("Send test email")
  testEmail(@body body: TestEmailRequest): ApiSuccess<EmptyData> | ApiError;

  @get
  @route("/database/info")
  @useAuth(BearerAuth)
  @summary("Database type and entity counts")
  databaseInfo(): ApiSuccess<Record<unknown>> | ApiError;

  @put
  @route("/category/{category}")
  @useAuth(BearerAuth)
  @summary("Bulk update category settings")
  updateCategorySettings(
    @path category: string,
    @body body: UpdateCategorySettingsRequest,
  ): ApiSuccess<Record<unknown>[]> | ApiError;

  @put
  @route("/{key}")
  @useAuth(BearerAuth)
  @summary("Update single setting by key")
  updateSetting(@path key: string, @body body: UpdateSettingRequest): ApiSuccess<Record<unknown>> | ApiError;
}
