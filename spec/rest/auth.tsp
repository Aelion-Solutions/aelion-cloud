import "./models.tsp";

using TypeSpec.Http;
using TypeSpec.OpenAPI;

namespace AelionCloud.Api;

@tag("Auth")
@route("/auth")
interface AuthRoutes {
  @get
  @route("/csrf-token")
  @summary("Get CSRF token for cookie-based requests")
  getCsrfToken(): ApiSuccess<CsrfTokenData>;

  @post
  @route("/cli/login")
  @summary("CLI login (returns tokens in body)")
  cliLogin(@body body: LoginRequest): ApiSuccess<LoginSuccessData> | ApiError;

  @post
  @route("/login")
  @summary("Browser login (sets refresh cookie)")
  login(@body body: LoginRequest): ApiSuccess<LoginSuccessData | TwoFactorChallenge> | ApiError;

  @post
  @route("/refresh")
  @summary("Refresh access token using refresh cookie")
  refresh(): ApiSuccess<RefreshTokenData> | ApiError;

  @post
  @route("/logout")
  @useAuth(BearerAuth)
  @summary("Revoke refresh token and clear cookies")
  logout(): ApiSuccess<EmptyData> | ApiError;

  @get
  @route("/me")
  @useAuth(BearerAuth)
  @summary("Get authenticated user profile with effective permissions")
  authMe(): ApiSuccess<RestUser> | ApiError;
}

@tag("Setup")
@route("/setup")
interface SetupRoutes {
  @get
  @route("/status")
  @summary("Check whether initial setup is required")
  setupStatus(): ApiSuccess<SetupStatusData>;

  @get
  @route("/verify-token")
  @summary("Verify bootstrap setup token without mutating state")
  setupVerifyToken(
    @header("X-Setup-Token") setupToken?: string,
  ): ApiSuccess<SetupVerifyTokenData> | ApiError;

  @get
  @route("/initial-password")
  @summary("Generate one-time initial admin password")
  setupInitialPassword(): ApiSuccess<{ password: string }>;

  @post
  @route("/complete")
  @summary("Complete first-run setup")
  setupComplete(@body body: SetupCompleteRequest): ApiSuccess<LoginSuccessData> | ApiError;

  @get
  @route("/public-settings")
  @summary("Public branding/settings for setup wizard")
  setupPublicSettings(): ApiSuccess<Record<unknown>>;
}

@tag("Two-Factor Auth")
@route("/2fa")
interface TwoFactorRoutes {
  @get
  @route("/status")
  @useAuth(BearerAuth)
  @summary("Get 2FA enabled/enforced status")
  twoFactorStatus(): ApiSuccess<TwoFactorStatusData> | ApiError;

  @post
  @route("/setup")
  @useAuth(BearerAuth)
  @summary("Initiate 2FA setup")
  twoFactorSetup(): ApiSuccess<TwoFactorSetupData> | ApiError;

  @post
  @route("/verify")
  @useAuth(BearerAuth)
  @summary("Verify TOTP code and enable 2FA")
  twoFactorVerify(@body body: TwoFactorVerifyRequest): ApiSuccess<EmptyData> | ApiError;

  @post
  @route("/disable")
  @useAuth(BearerAuth)
  @summary("Disable 2FA")
  twoFactorDisable(@body body: TwoFactorDisableRequest): ApiSuccess<EmptyData> | ApiError;

  @post
  @route("/regenerate-backup")
  @useAuth(BearerAuth)
  @summary("Regenerate backup codes")
  twoFactorRegenerateBackup(): ApiSuccess<{ backupCodes: string[] }> | ApiError;

  @post
  @route("/validate")
  @summary("Validate 2FA challenge during login")
  twoFactorValidate(@body body: TwoFactorValidateRequest): ApiSuccess<LoginSuccessData> | ApiError;
}
