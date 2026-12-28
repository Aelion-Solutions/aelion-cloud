import "../lib/aelion.tsp";
import "./enums.tsp";

using Aelion;

@Aelion.section("GROUPS")
@Aelion.table("server_groups")
@Aelion.index("server_groups_owner_idx", "owner_id")
model ServerGroups {
  @Aelion.pk
  @Aelion.pgType("text")
  id: string;

  @Aelion.pgType("text")
  @Aelion.notNull
  @Aelion.unique
  name: string;

  @Aelion.pgType("text")
  description?: string;

  @Aelion.pgType("server_type")
  @Aelion.notNull
  type: ServerTypePg;

  @Aelion.pgType("text")
  @Aelion.notNull
  @Aelion.fk("templates", "id", "RESTRICT")
  template_id: string;

  @Aelion.pgType("jsonb")
  @Aelion.notNull
  @Aelion.default("'{}'")
  template_deploy: string;

  @Aelion.pgType("jsonb")
  @Aelion.notNull
  @Aelion.default("'{}'")
  scaling: string;

  @Aelion.pgType("jsonb")
  @Aelion.notNull
  @Aelion.default("'{}'")
  server_config: string;

  @Aelion.pgType("jsonb")
  node_selector?: string;

  @Aelion.pgType("player_distribution_strategy")
  @Aelion.notNull
  @Aelion.default("'BALANCE'")
  player_distribution: PlayerDistributionStrategyPg;

  @Aelion.pgType("static_template_policy")
  @Aelion.notNull
  @Aelion.default("'NONE'")
  static_template_policy: StaticTemplatePolicyPg;

  @Aelion.pgType("group_status")
  @Aelion.notNull
  @Aelion.default("'PAUSED'")
  status: GroupStatusPg;

  @Aelion.pgType("text")
  @Aelion.fk("users", "id", "SET NULL")
  owner_id?: string;

  @Aelion.pgType("jsonb")
  module_overrides?: string;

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
