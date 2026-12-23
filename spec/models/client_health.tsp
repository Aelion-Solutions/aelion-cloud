import "../lib/aelion.tsp";

using Aelion;

@Aelion.section("CLIENT HEALTH")
@Aelion.table("client_health_events")
@Aelion.index("client_health_events_type_idx", "event_type")
@Aelion.index("client_health_events_status_idx", "status_code")
@Aelion.index("client_health_events_endpoint_idx", "endpoint")
@Aelion.index("client_health_events_timestamp_idx", "timestamp")
@Aelion.index("client_health_events_client_idx", "client_id")
@Aelion.index("client_health_events_user_idx", "user_id")
model ClientHealthEvents {
  @Aelion.pk
  @Aelion.pgType("text")
  id: string;

  @Aelion.pgType("text")
  @Aelion.notNull
  event_type: string;

  @Aelion.pgType("integer")
  status_code?: int32;

  @Aelion.pgType("text")
  endpoint?: string;

  @Aelion.pgType("text")
  error_code?: string;

  @Aelion.pgType("text")
  error_message?: string;

  @Aelion.pgType("text")
  user_agent?: string;

  @Aelion.pgType("text")
  client_id?: string;

  @Aelion.pgType("text")
  @Aelion.fk("users", "id", "SET NULL")
  user_id?: string;

  @Aelion.pgType("text")
  session_id?: string;

  @Aelion.pgType("text")
  page_url?: string;

  @Aelion.pgType("integer")
  duration?: int32;

  @Aelion.pgType("text")
  ip_address?: string;

  @Aelion.pgType("timestamptz")
  @Aelion.notNull
  @Aelion.default("now()")
  timestamp: string;
}
