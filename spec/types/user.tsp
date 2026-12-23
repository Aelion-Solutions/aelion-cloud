import "@typespec/protobuf";
import "../lib/aelion.tsp";

using TypeSpec.Protobuf;
using Aelion;

@package({ name: "aelion.cloud.v2" })
namespace User {
enum PermissionResource {
  PERMISSION_RESOURCE_UNSPECIFIED: 0,
  PERMISSION_RESOURCE_SERVERS: 1,
  PERMISSION_RESOURCE_SERVER_GROUPS: 2,
  PERMISSION_RESOURCE_NODES: 3,
  PERMISSION_RESOURCE_USERS: 4,
  PERMISSION_RESOURCE_TEMPLATES: 5,
  PERMISSION_RESOURCE_CONSOLE: 6,
  PERMISSION_RESOURCE_FILES: 7,
  PERMISSION_RESOURCE_SETTINGS: 8,
}
enum PermissionAction {
  PERMISSION_ACTION_UNSPECIFIED: 0,
  PERMISSION_ACTION_CREATE: 1,
  PERMISSION_ACTION_READ: 2,
  PERMISSION_ACTION_UPDATE: 3,
  PERMISSION_ACTION_DELETE: 4,
  PERMISSION_ACTION_EXECUTE: 5,
}
model TokenPayload {
  @field(1)
  user_id: string;
  @field(2)
  username: string;
  @field(3)
  role: string;
  @field(4)
  session_id?: string;
}
model User {
  @field(1)
  id: string;
  @field(2)
  username: string;
  @field(3)
  email: string;
  @field(4)
  first_name?: string;
  @field(5)
  last_name?: string;
  @field(6)
  avatar_url?: string;
  @field(7)
  role: string;
  @field(8)
  permissions: string[];
  @field(9)
  created_at: Protobuf.WellKnown.Timestamp;
  @field(10)
  updated_at: Protobuf.WellKnown.Timestamp;
  @field(11)
  last_login?: Protobuf.WellKnown.Timestamp;
  @field(12)
  is_active: boolean;
  @field(13)
  two_factor_enabled: boolean;
}
model LoginRequest {
  @field(1)
  username: string;
  @field(2)
  password: string;
  @field(3)
  totp_code?: string;
}
model LoginResponse {
  @field(1)
  user: User;
  @field(2)
  access_token: string;
  @field(3)
  refresh_token: string;
  @field(4)
  expires_in: int32;
  @field(5)
  expires_at?: string;
  @field(6)
  refresh_expires_at?: string;
  @field(7)
  session_id?: string;
  @field(8)
  requires_two_factor?: boolean;
  @field(9)
  two_factor_token?: string;
  @field(10)
  requires_two_factor_setup?: boolean;
  @field(11)
  recovery_key?: string;
}
model UserRoleDetails {
  @field(1)
  id: string;
  @field(2)
  slug: string;
  @field(3)
  name: string;
  @field(4)
  color?: string;
  @field(5)
  hierarchy?: int32;
}
model Role {
  @field(1)
  id: string;
  @field(2)
  name: string;
  @field(3)
  slug: string;
  @field(4)
  description?: string;
  @field(5)
  color: string;
  @field(6)
  permissions: string[];
  @field(7)
  hierarchy: int32;
  @field(8)
  is_system: boolean;
  @field(9)
  is_default: boolean;
  @field(10)
  user_count?: int32;
}
model Permission {
  @field(1)
  resource: PermissionResource;
  @field(2)
  actions: PermissionAction[];
  @field(3)
  resource_id?: string;
}
model TwoFactorSetupResponse {
  @field(1)
  secret: string;
  @field(2)
  qr_code_url: string;
  @field(3)
  recovery_codes: string[];
}
model TwoFactorVerifyRequest {
  @field(1)
  code: string;
}
model TwoFactorStatusResponse {
  @field(1)
  enabled: boolean;
  @field(2)
  verified_at?: Protobuf.WellKnown.Timestamp;
  @field(3)
  recovery_codes_remaining: int32;
}
model UserSession {
  @field(1)
  id: string;
  @field(2)
  user_id: string;
  @field(3)
  ip_address?: string;
  @field(4)
  user_agent?: string;
  @field(5)
  created_at: Protobuf.WellKnown.Timestamp;
  @field(6)
  expires_at: Protobuf.WellKnown.Timestamp;
  @field(7)
  last_activity?: Protobuf.WellKnown.Timestamp;
  @field(8)
  is_current: boolean;
}
model CreateUserRequest {
  @field(1)
  username: string;
  @field(2)
  email: string;
  @field(3)
  password: string;
  @field(4)
  first_name?: string;
  @field(5)
  last_name?: string;
  @field(6)
  role_id?: string;
  @field(7)
  is_active?: boolean;
}
model UpdateUserRequest {
  @field(1)
  username?: string;
  @field(2)
  email?: string;
  @field(3)
  password?: string;
  @field(4)
  first_name?: string;
  @field(5)
  last_name?: string;
  @field(6)
  role_id?: string;
  @field(7)
  is_active?: boolean;
}
}
