import "./models.tsp";

using TypeSpec.Http;
using TypeSpec.OpenAPI;

namespace AelionCloud.Api;

@tag("Users")
@route("/users")
interface UserRoutes {
  @get
  @route("/me")
  @useAuth(BearerAuth)
  @summary("Get current user profile")
  getMe(): ApiSuccess<RestUser> | ApiError;

  @post
  @route("/me/avatar")
  @useAuth(BearerAuth)
  @summary("Upload avatar image")
  uploadAvatar(): ApiSuccess<{ avatarUrl: string }> | ApiError;

  @delete
  @route("/me/avatar")
  @useAuth(BearerAuth)
  @summary("Delete avatar")
  deleteAvatar(): ApiSuccess<EmptyData> | ApiError;

  @put
  @route("/me")
  @useAuth(BearerAuth)
  @summary("Update current user profile")
  updateMe(@body body: UpdateMeRequest): ApiSuccess<RestUser> | ApiError;

  @put
  @route("/me/password")
  @useAuth(BearerAuth)
  @summary("Change password")
  changePassword(@body body: ChangePasswordRequest): ApiSuccess<EmptyData> | ApiError;

  @get
  @route("/me/sessions")
  @useAuth(BearerAuth)
  @summary("List active sessions")
  listMySessions(): ApiSuccess<RestSession[]> | ApiError;

  @delete
  @route("/me/sessions/{id}")
  @useAuth(BearerAuth)
  @summary("Revoke a specific session")
  revokeSession(@path id: string): ApiSuccess<EmptyData> | ApiError;

  @delete
  @route("/me/sessions")
  @useAuth(BearerAuth)
  @summary("Revoke all sessions")
  revokeAllSessions(): ApiSuccess<EmptyData> | ApiError;

  @get
  @route("/me/api-keys")
  @useAuth(BearerAuth)
  @summary("List own API keys")
  listMyApiKeys(): ApiSuccess<RestApiKey[]> | ApiError;

  @get
  @route("/me/api-key-permissions")
  @useAuth(BearerAuth)
  @summary("Grantable permissions for API keys")
  myApiKeyPermissions(): ApiSuccess<string[]> | ApiError;

  @post
  @route("/me/api-keys")
  @useAuth(BearerAuth)
  @summary("Create API key")
  createMyApiKey(@body body: CreateApiKeyRequest): ApiSuccess<CreateApiKeyData> | ApiError;

  @delete
  @route("/me/api-keys/{keyId}")
  @useAuth(BearerAuth)
  @summary("Delete own API key")
  deleteMyApiKey(@path keyId: string): ApiSuccess<EmptyData> | ApiError;

  @get
  @route("/me/sftp")
  @useAuth(BearerAuth)
  @summary("Get current user SFTP account (no password)")
  getMySftp(): ApiSuccess<SftpAccountInfo> | ApiError;

  @post
  @route("/me/sftp")
  @useAuth(BearerAuth)
  @summary("Enable SFTP and return credentials (password once)")
  enableMySftp(): ApiSuccess<SftpAccountCredentialResult> | ApiError;

  @post
  @route("/me/sftp/rotate")
  @useAuth(BearerAuth)
  @summary("Rotate SFTP password (password once)")
  rotateMySftp(): ApiSuccess<SftpAccountCredentialResult> | ApiError;

  @delete
  @route("/me/sftp")
  @useAuth(BearerAuth)
  @summary("Revoke SFTP access for the current user")
  revokeMySftp(): ApiSuccess<EmptyData> | ApiError;

  @get
  @route("/api-keys")
  @useAuth(BearerAuth)
  @summary("List all API keys (admin)")
  listAllApiKeys(): ApiSuccess<RestApiKey[]> | ApiError;

  @post
  @route("/api-keys")
  @useAuth(BearerAuth)
  @summary("Create API key for any user (admin)")
  createApiKey(@body body: CreateApiKeyRequest): ApiSuccess<CreateApiKeyData> | ApiError;

  @delete
  @route("/api-keys/{keyId}")
  @useAuth(BearerAuth)
  @summary("Delete any API key (admin)")
  deleteApiKey(@path keyId: string): ApiSuccess<EmptyData> | ApiError;

  @get
  @summary("List all users")
  @useAuth(BearerAuth)
  listUsers(@query limit?: int32, @query offset?: int32): ApiSuccess<RestUser[]> | ApiError;

  @get
  @route("/{id}")
  @useAuth(BearerAuth)
  @summary("Get user by ID")
  getUser(@path id: string): ApiSuccess<RestUser> | ApiError;

  @post
  @useAuth(BearerAuth)
  @summary("Create user")
  createUser(@body body: CreateUserRequest): ApiSuccess<RestUser> | ApiError;

  @put
  @route("/{id}")
  @useAuth(BearerAuth)
  @summary("Update user")
  updateUser(@path id: string, @body body: UpdateUserRequest): ApiSuccess<RestUser> | ApiError;

  @delete
  @route("/{id}")
  @useAuth(BearerAuth)
  @summary("Delete user")
  deleteUser(@path id: string): ApiSuccess<EmptyData> | ApiError;
}

@tag("Roles")
@route("/roles")
interface RoleRoutes {
  @get
  @useAuth(BearerAuth)
  @summary("List all roles")
  listRoles(): ApiSuccess<RestRole[]> | ApiError;

  @get
  @route("/permissions")
  @useAuth(BearerAuth)
  @summary("Available permissions (legacy format)")
  listPermissions(): ApiSuccess<Record<unknown>> | ApiError;

  @get
  @route("/permission-categories")
  @useAuth(BearerAuth)
  @summary("Permission categories with permissions")
  listPermissionCategories(): ApiSuccess<Record<unknown>[]> | ApiError;

  @get
  @route("/{idOrSlug}")
  @useAuth(BearerAuth)
  @summary("Get role by ID or slug")
  getRole(@path idOrSlug: string): ApiSuccess<RestRole> | ApiError;

  @post
  @useAuth(BearerAuth)
  @summary("Create role")
  createRole(@body body: CreateRoleRequest): ApiSuccess<RestRole> | ApiError;

  @put
  @route("/{id}")
  @useAuth(BearerAuth)
  @summary("Update role")
  updateRole(@path id: string, @body body: UpdateRoleRequest): ApiSuccess<RestRole> | ApiError;

  @delete
  @route("/{id}")
  @useAuth(BearerAuth)
  @summary("Delete role")
  deleteRole(@path id: string): ApiSuccess<EmptyData> | ApiError;

  @get
  @route("/{id}/users")
  @useAuth(BearerAuth)
  @summary("List users assigned to role")
  listRoleUsers(@path id: string): ApiSuccess<RestUser[]> | ApiError;

  @put
  @route("/{id}/users")
  @useAuth(BearerAuth)
  @summary("Bulk assign users to role")
  assignRoleUsers(@path id: string, @body body: RoleUsersRequest): ApiSuccess<EmptyData> | ApiError;

  @delete
  @route("/{id}/users")
  @useAuth(BearerAuth)
  @summary("Bulk remove users from role")
  removeRoleUsers(@path id: string, @body body: RoleUsersRequest): ApiSuccess<EmptyData> | ApiError;
}
