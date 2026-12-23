import "../lib/aelion.tsp";
import "./enums.tsp";

using Aelion;

@Aelion.section("JOBS (user-facing history; execution runs on River)")
@Aelion.table("jobs")
@Aelion.index("jobs_status_created_idx", "status", "created_at")
@Aelion.sqlAfter("CREATE UNIQUE INDEX jobs_message_id_created_by_uidx ON jobs (message_id, created_by) WHERE message_id IS NOT NULL;")
@Aelion.index("jobs_type_status_idx", "type", "status")
@Aelion.index("jobs_created_by_idx", "created_by")
@Aelion.index("jobs_resource_idx", "resource_type", "resource_id")
@Aelion.index("jobs_river_idx", "river_job_id")
@Aelion.index("jobs_status_cancel_idx", "status", "cancel_requested_at")
model Jobs {
  @Aelion.pk
  @Aelion.pgType("text")
  id: string;

  @Aelion.pgType("job_type")
  @Aelion.notNull
  type: JobTypePg;

  @Aelion.pgType("job_status")
  @Aelion.notNull
  @Aelion.default("'PENDING'")
  status: JobStatusPg;

  @Aelion.pgType("integer")
  @Aelion.notNull
  @Aelion.default("0")
  priority: int32;

  @Aelion.pgType("integer")
  @Aelion.notNull
  @Aelion.default("0")
  version: int32;

  @Aelion.pgType("jsonb")
  @Aelion.notNull
  @Aelion.default("'{}'")
  payload: string;

  @Aelion.pgType("jsonb")
  result?: string;

  @Aelion.pgType("text")
  error?: string;

  @Aelion.pgType("text")
  resource_type?: string;

  @Aelion.pgType("text")
  resource_id?: string;

  @Aelion.pgType("integer")
  @Aelion.notNull
  @Aelion.default("0")
  progress: int32;

  @Aelion.pgType("timestamptz")
  @Aelion.notNull
  @Aelion.default("now()")
  created_at: string;

  @Aelion.pgType("timestamptz")
  started_at?: string;

  @Aelion.pgType("timestamptz")
  completed_at?: string;

  @Aelion.pgType("text")
  @Aelion.fk("users", "id", "SET NULL")
  created_by?: string;

  @Aelion.pgType("integer")
  @Aelion.notNull
  @Aelion.default("0")
  attempts: int32;

  @Aelion.pgType("integer")
  @Aelion.notNull
  @Aelion.default("3")
  max_attempts: int32;

  @Aelion.pgType("text")
  worker_id?: string;

  @Aelion.pgType("timestamptz")
  claimed_at?: string;

  @Aelion.pgType("bigint")
  river_job_id?: int64;

  @Aelion.pgType("timestamptz")
  cancel_requested_at?: string;

  @Aelion.pgType("text")
  cancel_requested_by?: string;

  @Aelion.pgType("text")
  message_id?: string;
}
