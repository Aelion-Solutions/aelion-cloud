import "./models.tsp";

using TypeSpec.Http;
using TypeSpec.OpenAPI;

namespace AelionCloud.Api;

@tag("Health")
@route("/health")
interface HealthRoutes {
  @get
  @summary("Bare public health summary")
  health(): ApiSuccess<HealthStatusData>;

  @get
  @route("/live")
  @summary("Liveness probe with uptime")
  liveness(): ApiSuccess<LivenessData>;

  @get
  @route("/ready")
  @summary("Readiness probe (dependency checks)")
  readiness(): ApiSuccess<Record<unknown>>;

  @get
  @route("/nodes")
  @useAuth(BearerAuth)
  @summary("Node health status")
  nodeHealth(): ApiSuccess<Record<unknown>[]> | ApiError;

  @get
  @route("/system")
  @useAuth(BearerAuth)
  @summary("System health summary")
  systemHealth(): ApiSuccess<Record<unknown>> | ApiError;

  @get
  @route("/detailed")
  @useAuth(BearerAuth)
  @summary("Detailed system health")
  detailedHealth(): ApiSuccess<Record<unknown>> | ApiError;

  @get
  @route("/cache")
  @useAuth(BearerAuth)
  @summary("Health cache statistics")
  healthCache(): ApiSuccess<Record<unknown>> | ApiError;

  @post
  @route("/cache/clear")
  @useAuth(BearerAuth)
  @summary("Clear health cache")
  clearHealthCache(): ApiSuccess<EmptyData> | ApiError;
}

@tag("Client Health")
@route("/client-health")
interface ClientHealthRoutes {
  @post
  @route("/event")
  @summary("Record single client health event")
  clientHealthEvent(@body body: ClientHealthEvent): ApiSuccess<EmptyData>;

  @post
  @route("/batch")
  @summary("Record batch of client health events")
  clientHealthBatch(@body body: ClientHealthBatchRequest): ApiSuccess<EmptyData>;

  @get
  @route("/stats")
  @useAuth(BearerAuth)
  @summary("Client health statistics")
  clientHealthStats(): ApiSuccess<Record<unknown>> | ApiError;

  @delete
  @route("/cleanup")
  @useAuth(BearerAuth)
  @summary("Cleanup old health events")
  clientHealthCleanup(@query olderThanDays?: int32): ApiSuccess<Record<unknown>> | ApiError;
}
