import "../lib/aelion.tsp";

using Aelion;

@Aelion.section("SYSTEM SETTINGS")
@Aelion.table("system_settings")
model SystemSettings {
  @Aelion.pk
  @Aelion.pgType("text")
  id: string;

  @Aelion.pgType("text")
  @Aelion.notNull
  @Aelion.unique
  key: string;

  @Aelion.pgType("text")
  @Aelion.notNull
  value: string;

  @Aelion.pgType("text")
  @Aelion.notNull
  @Aelion.default("'string'")
  type: string;

  @Aelion.pgType("text")
  @Aelion.notNull
  @Aelion.default("'general'")
  category: string;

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

@Aelion.table("setup_state")
model SetupState {
  @Aelion.pk
  @Aelion.pgType("text")
  @Aelion.default("'setup'")
  id: string;

  @Aelion.pgType("boolean")
  @Aelion.notNull
  @Aelion.default("false")
  is_completed: boolean;

  @Aelion.pgType("timestamptz")
  completed_at?: string;

  @Aelion.pgType("text")
  completed_by?: string;

  @Aelion.pgType("text")
  initial_admin_id?: string;

  @Aelion.pgType("timestamptz")
  @Aelion.notNull
  @Aelion.default("now()")
  created_at: string;
}

@Aelion.table("drain_operations")
model DrainOperations {
  @Aelion.pk
  @Aelion.pgType("text")
  id: string;

  @Aelion.pgType("text")
  @Aelion.notNull
  target_type: string;

  @Aelion.pgType("text")
  @Aelion.notNull
  target_id: string;

  @Aelion.pgType("jsonb")
  @Aelion.notNull
  @Aelion.default("'{}'")
  options: string;

  /** Changes when an operation is started again, so that an older run notices it. */
  @Aelion.pgType("text")
  @Aelion.notNull
  @Aelion.default("''")
  run_id: string;

  @Aelion.pgType("timestamptz")
  @Aelion.notNull
  @Aelion.default("now()")
  started_at: string;

  /** Refreshed by the panel that runs the operation; another panel takes over once it is old. */
  @Aelion.pgType("timestamptz")
  @Aelion.notNull
  @Aelion.default("now()")
  heartbeat_at: string;
}
