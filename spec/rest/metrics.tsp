import "./models.tsp";

using TypeSpec.Http;
using TypeSpec.OpenAPI;

namespace AelionCloud.Api {
  @tag("Metrics")
  @route("/metrics")
  interface FleetMetricsRoutes {
    @get
    @route("/fleet")
    @useAuth(BearerAuth)
    @summary("Fleet-wide historical metrics rollup (1m resolution for 1h/24h, 1h resolution for 7d/30d)")
    getFleetMetrics(@query range?: MetricsRange): ApiSuccess<FleetMetricsResponse> | ApiError;
  }
}

namespace AelionCloud {
  @tag("Metrics")
  @route("/metrics")
  interface PrometheusRoutes {
    @get
    @useAuth(BearerAuth | ApiKeyAuth)
    @summary("Prometheus OpenMetrics exposition endpoint (requires METRICS_PROMETHEUS_ENABLED=true and METRICS_TOKEN or system.metrics.read)")
    prometheusMetrics(): {
      @header("Content-Type") contentType: "text/plain; version=0.0.4; charset=utf-8";
      @body body: string;
    } | ApiError;
  }
}
