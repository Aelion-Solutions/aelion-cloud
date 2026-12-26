import "./models.tsp";

using TypeSpec.Http;
using TypeSpec.OpenAPI;

namespace AelionCloud.Api;

@tag("System")
@route("/system")
interface SystemRoutes {
  @get
  @route("/health")
  @useAuth(BearerAuth)
  @summary("System health summary including multi-panel HA leader lock state")
  systemStatusHealth(): ApiSuccess<SystemHealthData> | ApiError;

  @get
  @route("/update-status")
  @useAuth(BearerAuth)
  @summary("Check panel and daemon fleet update availability")
  getUpdateStatus(@query channel?: UpdateChannel): ApiSuccess<FleetUpdateStatus> | ApiError;

  @post
  @route("/update")
  @useAuth(BearerAuth)
  @summary("Trigger a verified panel self-upgrade (requires system.update permission)")
  triggerPanelUpdate(@body body?: PanelUpdateRequest): ApiSuccess<PanelUpdateResult> | ApiError;
}
