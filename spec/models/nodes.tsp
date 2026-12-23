import "../lib/aelion.tsp";
import "./enums.tsp";

using Aelion;

@Aelion.section("NODES")
@Aelion.table("nodes")
@Aelion.index("nodes_is_draining_idx", "is_draining")
model Nodes {
  @Aelion.pk
  @Aelion.pgType("text")
  id: string;

  @Aelion.pgType("text")
  @Aelion.notNull
  @Aelion.unique
  name: string;

  @Aelion.pgType("text")
  @Aelion.notNull
  hostname: string;

  @Aelion.pgType("persisted_node_status")
  status?: PersistedNodeStatusPg;

  @Aelion.pgType("boolean")
  @Aelion.notNull
  @Aelion.default("false")
  is_draining: boolean;

  @Aelion.pgType("timestamptz")
  drain_started_at?: string;

  @Aelion.pgType("text")
  drain_reason?: string;

  @Aelion.pgType("text")
  location?: string;

  @Aelion.pgType("jsonb")
  @Aelion.notNull
  @Aelion.default("'[]'")
  tags: string;

  @Aelion.pgType("timestamptz")
  last_heartbeat?: string;

  @Aelion.pgType("timestamptz")
  @Aelion.notNull
  @Aelion.default("now()")
  created_at: string;

  @Aelion.pgType("timestamptz")
  @Aelion.notNull
  @Aelion.default("now()")
  @Aelion.updatedAt
  updated_at: string;
}

@Aelion.table("node_resources")
model NodeResources {
  @Aelion.pk
  @Aelion.pgType("text")
  id: string;

  @Aelion.pgType("text")
  @Aelion.notNull
  @Aelion.unique
  @Aelion.fk("nodes", "id", "CASCADE")
  node_id: string;

  @Aelion.pgType("double precision")
  @Aelion.notNull
  total_cpu_cores: float64;

  @Aelion.pgType("integer")
  @Aelion.notNull
  total_memory_mb: int32;

  @Aelion.pgType("bigint")
  @Aelion.notNull
  total_disk_mb: int64;

  @Aelion.pgType("double precision")
  @Aelion.notNull
  @Aelion.default("0")
  allocated_cpu_cores: float64;

  @Aelion.pgType("integer")
  @Aelion.notNull
  @Aelion.default("0")
  allocated_memory_mb: int32;

  @Aelion.pgType("bigint")
  @Aelion.notNull
  @Aelion.default("0")
  allocated_disk_mb: int64;

  @Aelion.pgType("double precision")
  max_allocatable_cpu_cores?: float64;

  @Aelion.pgType("integer")
  max_allocatable_memory_mb?: int32;

  @Aelion.pgType("bigint")
  max_allocatable_disk_mb?: int64;

  @Aelion.pgType("double precision")
  @Aelion.notNull
  @Aelion.default("1")
  reserved_cpu_cores: float64;

  @Aelion.pgType("integer")
  @Aelion.notNull
  @Aelion.default("1024")
  reserved_memory_mb: int32;

  @Aelion.pgType("bigint")
  @Aelion.notNull
  @Aelion.default("10240")
  reserved_disk_mb: int64;

  @Aelion.pgType("boolean")
  @Aelion.notNull
  @Aelion.default("true")
  allow_cpu_overallocation: boolean;

  @Aelion.pgType("boolean")
  @Aelion.notNull
  @Aelion.default("false")
  allow_memory_overallocation: boolean;

  @Aelion.pgType("integer")
  @Aelion.notNull
  @Aelion.default("80")
  cpu_warning_threshold: int32;

  @Aelion.pgType("integer")
  @Aelion.notNull
  @Aelion.default("85")
  memory_warning_threshold: int32;

  @Aelion.pgType("integer")
  @Aelion.notNull
  @Aelion.default("90")
  disk_warning_threshold: int32;

  @Aelion.pgType("integer")
  @Aelion.notNull
  @Aelion.default("25565")
  port_range_start: int32;

  @Aelion.pgType("integer")
  @Aelion.notNull
  @Aelion.default("25665")
  port_range_end: int32;

  @Aelion.pgType("jsonb")
  @Aelion.notNull
  @Aelion.default("'[]'")
  reserved_ports: string;

  @Aelion.pgType("timestamptz")
  @Aelion.notNull
  @Aelion.default("now()")
  @Aelion.updatedAt
  updated_at: string;
}

@Aelion.table("node_security")
model NodeSecurity {
  @Aelion.pk
  @Aelion.pgType("text")
  id: string;

  @Aelion.pgType("text")
  @Aelion.notNull
  @Aelion.unique
  @Aelion.fk("nodes", "id", "CASCADE")
  node_id: string;

  @Aelion.pgType("text")
  public_key?: string;

  @Aelion.pgType("text")
  backend_public_key?: string;

  @Aelion.pgType("text")
  backend_private_key?: string;

  @Aelion.pgType("text")
  registration_token?: string;

  @Aelion.pgType("timestamptz")
  token_expires_at?: string;

  @Aelion.pgType("boolean")
  @Aelion.notNull
  @Aelion.default("false")
  is_registered: boolean;

  @Aelion.pgType("timestamptz")
  last_auth_at?: string;

  @Aelion.pgType("integer")
  @Aelion.notNull
  @Aelion.default("0")
  auth_failures: int32;

  @Aelion.pgType("timestamptz")
  locked_until?: string;

  @Aelion.pgType("text")
  key_fingerprint?: string;

  @Aelion.pgType("timestamptz")
  key_created_at?: string;

  @Aelion.pgType("timestamptz")
  key_rotation_due?: string;

  @Aelion.pgType("timestamptz")
  @Aelion.notNull
  @Aelion.default("now()")
  created_at: string;

  @Aelion.pgType("timestamptz")
  @Aelion.notNull
  @Aelion.default("now()")
  @Aelion.updatedAt
  updated_at: string;
}

@Aelion.table("node_hardware")
model NodeHardware {
  @Aelion.pk
  @Aelion.pgType("text")
  id: string;

  @Aelion.pgType("text")
  @Aelion.notNull
  @Aelion.unique
  @Aelion.fk("nodes", "id", "CASCADE")
  node_id: string;

  @Aelion.pgType("text")
  cpu_model?: string;

  @Aelion.pgType("integer")
  cpu_cores?: int32;

  @Aelion.pgType("integer")
  cpu_threads?: int32;

  @Aelion.pgType("integer")
  cpu_frequency_mhz?: int32;

  @Aelion.pgType("integer")
  total_memory_mb?: int32;

  @Aelion.pgType("integer")
  available_memory_mb?: int32;

  @Aelion.pgType("bigint")
  total_disk_mb?: int64;

  @Aelion.pgType("bigint")
  available_disk_mb?: int64;

  @Aelion.pgType("text")
  disk_type?: string;

  @Aelion.pgType("text")
  platform?: string;

  @Aelion.pgType("text")
  platform_version?: string;

  @Aelion.pgType("text")
  architecture?: string;

  @Aelion.pgType("text")
  hostname?: string;

  @Aelion.pgType("text")
  daemon_version?: string;

  @Aelion.pgType("timestamptz")
  @Aelion.notNull
  @Aelion.default("now()")
  detected_at: string;

  @Aelion.pgType("timestamptz")
  @Aelion.notNull
  @Aelion.default("now()")
  @Aelion.updatedAt
  updated_at: string;
}

@Aelion.table("node_config")
model NodeConfig {
  @Aelion.pk
  @Aelion.pgType("text")
  id: string;

  @Aelion.pgType("text")
  @Aelion.notNull
  @Aelion.unique
  @Aelion.fk("nodes", "id", "CASCADE")
  node_id: string;

  @Aelion.pgType("jsonb")
  @Aelion.notNull
  @Aelion.default("'{}'")
  config: string;

  @Aelion.pgType("integer")
  @Aelion.notNull
  @Aelion.default("0")
  config_version: int32;

  @Aelion.pgType("timestamptz")
  pushed_at?: string;

  @Aelion.pgType("timestamptz")
  @Aelion.notNull
  @Aelion.default("now()")
  created_at: string;

  @Aelion.pgType("timestamptz")
  @Aelion.notNull
  @Aelion.default("now()")
  @Aelion.updatedAt
  updated_at: string;
}
