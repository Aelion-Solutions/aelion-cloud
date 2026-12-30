import "@typespec/protobuf";
import "../lib/aelion.tsp";

using TypeSpec.Protobuf;
using Aelion;

@package({ name: "aelion.cloud.v2" })
namespace Node {
enum PersistedNodeStatus {
  @Aelion.rest("none")
  PERSISTED_NODE_STATUS_UNSPECIFIED: 0,
  @Aelion.rest("maintenance")
  @Aelion.db("MAINTENANCE")
  PERSISTED_NODE_STATUS_MAINTENANCE: 1,
  @Aelion.rest("error")
  @Aelion.db("ERROR")
  PERSISTED_NODE_STATUS_ERROR: 2,
}
enum NodeLiveStatus {
  @Aelion.rest("offline")
  @Aelion.db("OFFLINE")
  NODE_LIVE_STATUS_UNSPECIFIED: 0,
  @Aelion.rest("online")
  @Aelion.db("ONLINE")
  NODE_LIVE_STATUS_ONLINE: 1,
  @Aelion.rest("offline")
  @Aelion.db("OFFLINE")
  NODE_LIVE_STATUS_OFFLINE: 2,
  @Aelion.rest("maintenance")
  @Aelion.db("MAINTENANCE")
  NODE_LIVE_STATUS_MAINTENANCE: 3,
  @Aelion.rest("error")
  @Aelion.db("ERROR")
  NODE_LIVE_STATUS_ERROR: 4,
}
model NodeResources {
  @field(1)
  cpu: float64;
  @field(2)
  memory: int32;
  @field(3)
  disk: int32;
}
@reserve(4, "port")
model Node {
  @field(1)
  id: string;
  @field(2)
  name: string;
  @field(3)
  hostname: string;
  @field(5)
  status?: PersistedNodeStatus;
  @field(6)
  live_status?: NodeLiveStatus;
  @field(7)
  resources: NodeResources;
  @field(8)
  allocated_resources: NodeResources;
  @field(9)
  location?: string;
  @field(10)
  tags: string[];
  @field(11)
  last_heartbeat?: Protobuf.WellKnown.Timestamp;
  @field(12)
  created_at: Protobuf.WellKnown.Timestamp;
  @field(13)
  updated_at: Protobuf.WellKnown.Timestamp;
  @field(14)
  max_allocatable_ram?: int32;
  @field(15)
  max_allocatable_disk?: int32;
  @field(16)
  max_allocatable_cores?: float64;
  @field(17)
  reserved_ram: int32;
  @field(18)
  reserved_disk: int32;
  @field(19)
  reserved_cores: float64;
  @field(20)
  port_range_start: int32;
  @field(21)
  port_range_end: int32;
  @field(22)
  reserved_ports: int32[];
  @field(23)
  is_registered?: boolean;
  @field(24)
  last_auth_at?: Protobuf.WellKnown.Timestamp;
  @field(25)
  auth_failures?: int32;
  @field(26)
  is_locked?: boolean;
  @field(27)
  is_connected?: boolean;
  @field(28)
  hardware?: DetectedHardware;
  @field(29)
  hardware_updated_at?: Protobuf.WellKnown.Timestamp;
}
model NetworkInterface {
  @field(1)
  name: string;
  @field(2)
  ip: string;
  @field(3)
  mac?: string;
  @field(4)
  speed?: int32;
  @field(5)
  is_internal: boolean;
}
model CpuInfo {
  @field(1)
  "model": string;
  @field(2)
  cores: int32;
  @field(3)
  threads: int32;
  @field(4)
  speed: int32;
  @field(5)
  max_speed?: int32;
  @field(6)
  architecture: string;
}
model MemoryInfo {
  @field(1)
  total: int32;
  @field(2)
  available: int32;
  @field(3)
  "type"?: string;
  @field(4)
  speed?: int32;
}
model StorageInfo {
  @field(1)
  total: int32;
  @field(2)
  available: int32;
  @field(3)
  "type"?: string;
  @field(4)
  path: string;
}
model NetworkInfo {
  @field(1)
  interfaces: NetworkInterface[];
}
model SystemInfo {
  @field(1)
  os: string;
  @field(2)
  kernel: string;
  @field(3)
  hostname: string;
  @field(4)
  uptime: int32;
}
model JavaInstallation {
  @field(1)
  version: string;
  @field(2)
  vendor: string;
  @field(3)
  path: string;
  @field(4)
  is_default: boolean;
  @field(5)
  major_version: int32;
}
model DetectedHardware {
  @field(1)
  cpu: CpuInfo;
  @field(2)
  memory: MemoryInfo;
  @field(3)
  storage: StorageInfo;
  @field(4)
  network: NetworkInfo;
  @field(5)
  system: SystemInfo;
  @field(6)
  java: JavaInstallation[];
  @field(7)
  detected_at: string;
}
model NodeHeartbeat {
  @field(1)
  node_id: string;
  @field(2)
  status: NodeLiveStatus;
  @field(3)
  resources: NodeResources;
  @field(4)
  allocated_resources: NodeResources;
  @field(5)
  running_servers: string[];
  @field(6)
  timestamp: Protobuf.WellKnown.Timestamp;
  @field(7)
  hardware?: DetectedHardware;
  /** Public IP/DNS from AELION_PUBLIC_IP when set. */
  @field(8)
  public_ip?: string;
  @field(9)
  sftp?: SftpListenerStatus;
  /** Subset of running_servers whose process has not reported ready yet. */
  @field(10)
  starting_servers: string[];
  /** Set when this daemon process was already connected to the panel before. */
  @field(11)
  reconnected: boolean;
}
model SftpListenerStatus {
  @field(1)
  enabled: boolean;
  @field(2)
  listening: boolean;
  @field(3)
  port: int32;
  @field(4)
  host_key_fingerprint?: string;
}
@reserve(3, "port")
model CreateNodeRequest {
  @field(1)
  name: string;
  @field(2)
  hostname: string;
  @field(4)
  resources: NodeResources;
  @field(5)
  location?: string;
  @field(6)
  tags: string[];
  @field(7)
  max_allocatable_ram?: int32;
  @field(8)
  max_allocatable_disk?: int32;
  @field(9)
  max_allocatable_cores?: float64;
  @field(10)
  reserved_ram?: int32;
  @field(11)
  reserved_disk?: int32;
  @field(12)
  reserved_cores?: float64;
  @field(13)
  port_range_start?: int32;
  @field(14)
  port_range_end?: int32;
  @field(15)
  reserved_ports: int32[];
}
@reserve(3, "port")
model UpdateNodeRequest {
  @field(1)
  name?: string;
  @field(2)
  hostname?: string;
  @field(4)
  resources?: NodeResources;
  @field(5)
  location?: string;
  @field(6)
  tags: string[];
  @field(7)
  status?: PersistedNodeStatus;
  @field(8)
  max_allocatable_ram?: int32;
  @field(9)
  max_allocatable_disk?: int32;
  @field(10)
  max_allocatable_cores?: float64;
  @field(11)
  reserved_ram?: int32;
  @field(12)
  reserved_disk?: int32;
  @field(13)
  reserved_cores?: float64;
  @field(14)
  port_range_start?: int32;
  @field(15)
  port_range_end?: int32;
  @field(16)
  reserved_ports: int32[];
}
model NodeResourceLimits {
  @field(1)
  cpu_cores?: float64;
  @field(2)
  memory?: int32;
  @field(3)
  disk?: int32;
  @field(4)
  cpu_warning_threshold?: int32;
  @field(5)
  memory_warning_threshold?: int32;
  @field(6)
  disk_warning_threshold?: int32;
}
model NodeJavaConfig {
  @field(1)
  default_path?: string;
  @field(2)
  auto_detect?: boolean;
  @field(3)
  preferred_version?: int32;
}
model NodeHeartbeatConfig {
  @field(1)
  interval?: int32;
  @field(2)
  timeout?: int32;
}
model NodeBackupConfig {
  @field(1)
  auto_backup?: boolean;
  @field(2)
  interval?: int32;
  @field(3)
  max_backups?: int32;
  @field(4)
  compress?: boolean;
}
model NodeConsoleConfig {
  @field(1)
  buffer_size?: int32;
  @field(2)
  flush_interval?: int32;
}
model NodeFeatureFlags {
  @field(1)
  auto_update?: boolean;
  @field(2)
  metrics_collection?: boolean;
  @field(3)
  debug_mode?: boolean;
}
model NodeRemoteConfig {
  @field(1)
  resources?: NodeResourceLimits;
  @field(2)
  java?: NodeJavaConfig;
  @field(3)
  heartbeat?: NodeHeartbeatConfig;
  @field(4)
  backups?: NodeBackupConfig;
  @field(5)
  console?: NodeConsoleConfig;
  @field(6)
  features?: NodeFeatureFlags;
  @field(7)
  environment: Protobuf.Map<string, string>;
  @field(8)
  version: int32;
  @field(9)
  updated_at?: string;
}
model NodeStatusEvent {
  @field(1)
  node_id: string;
  @field(2)
  status: NodeLiveStatus;
}
model NodeLockedEvent {
  @field(1)
  node_id: string;
  @field(2)
  reason: string;
  @field(3)
  locked_until?: Protobuf.WellKnown.Timestamp;
}
model NodeRegisteredEvent {
  @field(1)
  node_id: string;
  @field(2)
  hostname: string;
}
}
