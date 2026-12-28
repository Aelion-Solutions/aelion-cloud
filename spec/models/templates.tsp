import "../lib/aelion.tsp";
import "./enums.tsp";

using Aelion;

@Aelion.section("TEMPLATES")
@Aelion.comment("Legacy `type` / `version` columns dropped: REST mappers derive them from\nserver_software / minecraft_version.")
@Aelion.table("templates")
@Aelion.index("templates_owner_idx", "owner_id")
model Templates {
  @Aelion.pk
  @Aelion.pgType("text")
  id: string;

  @Aelion.pgType("text")
  @Aelion.notNull
  @Aelion.unique
  name: string;

  @Aelion.pgType("text")
  description?: string;

  @Aelion.pgType("text")
  @Aelion.fk("users", "id", "SET NULL")
  owner_id?: string;

  @Aelion.pgType("server_software")
  @Aelion.notNull
  @Aelion.default("'PAPER'")
  server_software: ServerSoftwarePg;

  @Aelion.pgType("text")
  @Aelion.notNull
  @Aelion.default("'1.21'")
  minecraft_version: string;

  @Aelion.pgType("template_category")
  @Aelion.notNull
  @Aelion.default("'GAME'")
  category: TemplateCategoryPg;

  @Aelion.pgType("jsonb")
  @Aelion.notNull
  @Aelion.default("'[]'")
  files: string;

  @Aelion.pgType("bigint")
  @Aelion.notNull
  @Aelion.default("0")
  total_size: int64;

  @Aelion.pgType("integer")
  @Aelion.notNull
  @Aelion.default("0")
  file_count: int32;

  @Aelion.pgType("text")
  checksum?: string;

  @Aelion.pgType("text")
  entry_point_jar?: string;

  @Aelion.pgType("integer")
  @Aelion.notNull
  @Aelion.default("1")
  revision: int32;

  @Aelion.pgType("jsonb")
  @Aelion.notNull
  @Aelion.default("'{}'")
  default_config: string;

  @Aelion.pgType("integer")
  @Aelion.notNull
  @Aelion.default("2048")
  default_ram: int32;

  @Aelion.pgType("integer")
  @Aelion.notNull
  @Aelion.default("512")
  min_ram: int32;

  @Aelion.pgType("integer")
  @Aelion.notNull
  @Aelion.default("16384")
  max_ram: int32;

  @Aelion.pgType("bigint")
  @Aelion.notNull
  @Aelion.default("10240")
  default_disk: int64;

  @Aelion.pgType("bigint")
  @Aelion.notNull
  @Aelion.default("1024")
  min_disk: int64;

  @Aelion.pgType("bigint")
  @Aelion.notNull
  @Aelion.default("102400")
  max_disk: int64;

  @Aelion.pgType("double precision")
  @Aelion.notNull
  @Aelion.default("2")
  default_cores: float64;

  @Aelion.pgType("double precision")
  @Aelion.notNull
  @Aelion.default("0.5")
  min_cores: float64;

  @Aelion.pgType("double precision")
  @Aelion.notNull
  @Aelion.default("8")
  max_cores: float64;

  @Aelion.pgType("jsonb")
  @Aelion.notNull
  @Aelion.default("'[]'")
  allowed_node_ids: string;

  @Aelion.pgType("jsonb")
  modules?: string;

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

@Aelion.table("template_node_sync")
@Aelion.index("template_node_sync_node_idx", "node_id")
@Aelion.tableUnique("template_id", "node_id")
model TemplateNodeSync {
  @Aelion.pk
  @Aelion.pgType("text")
  id: string;

  @Aelion.pgType("text")
  @Aelion.notNull
  @Aelion.fk("templates", "id", "CASCADE")
  template_id: string;

  @Aelion.pgType("text")
  @Aelion.notNull
  @Aelion.fk("nodes", "id", "CASCADE")
  node_id: string;

  @Aelion.pgType("template_sync_state")
  @Aelion.notNull
  @Aelion.default("'PENDING'")
  status: TemplateSyncStatePg;

  @Aelion.pgType("timestamptz")
  synced_at?: string;

  @Aelion.pgType("text")
  checksum?: string;

  @Aelion.pgType("text")
  error_message?: string;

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
