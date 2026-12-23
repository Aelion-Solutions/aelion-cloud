import "@typespec/protobuf";
import "../lib/aelion.tsp";

using TypeSpec.Protobuf;
using Aelion;

@package({ name: "aelion.cloud.v2" })
namespace Audit {
enum AuditAction {
  AUDIT_ACTION_UNSPECIFIED: 0,
  AUDIT_ACTION_LOGIN: 1,
  AUDIT_ACTION_LOGOUT: 2,
  AUDIT_ACTION_CREATE: 3,
  AUDIT_ACTION_UPDATE: 4,
  AUDIT_ACTION_DELETE: 5,
  AUDIT_ACTION_START: 6,
  AUDIT_ACTION_STOP: 7,
  AUDIT_ACTION_RESTART: 8,
  AUDIT_ACTION_COMMAND: 9,
  AUDIT_ACTION_FILE_ACCESS: 10,
  AUDIT_ACTION_PERMISSION_CHANGE: 11,
}
model AuditLog {
  @field(1)
  id: string;
  @field(2)
  user_id: string;
  @field(3)
  username: string;
  @field(4)
  action: AuditAction;
  @field(5)
  resource: string;
  @field(6)
  resource_id?: string;
  @field(7)
  details?: string;
  @field(8)
  ip_address?: string;
  @field(9)
  user_agent?: string;
  @field(10)
  timestamp: Protobuf.WellKnown.Timestamp;
}
model CreateAuditLogRequest {
  @field(1)
  user_id: string;
  @field(2)
  username: string;
  @field(3)
  action: AuditAction;
  @field(4)
  resource: string;
  @field(5)
  resource_id?: string;
  @field(6)
  details?: string;
  @field(7)
  ip_address?: string;
  @field(8)
  user_agent?: string;
}
model AuditLogExtended {
  @field(1)
  id: string;
  @field(2)
  user_id: string;
  @field(3)
  username: string;
  @field(4)
  action: string;
  @field(5)
  resource: string;
  @field(6)
  resource_id?: string;
  @field(7)
  resource_name?: string;
  @field(8)
  details?: string;
  @field(9)
  old_value?: string;
  @field(10)
  new_value?: string;
  @field(11)
  ip_address?: string;
  @field(12)
  user_agent?: string;
  @field(13)
  duration?: int32;
  @field(14)
  status: string;
  @field(15)
  error_message?: string;
  @field(16)
  timestamp: Protobuf.WellKnown.Timestamp;
}
}
