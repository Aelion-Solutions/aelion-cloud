import "./models.tsp";

using TypeSpec.Http;
using TypeSpec.OpenAPI;

namespace AelionCloud.Api;

@tag("Nodes")
@route("/nodes")
interface NodeRoutes {
  @post
  @route("/register")
  @summary("Daemon registration (token + public key exchange)")
  registerNode(@body body: NodeRegisterRequest): ApiSuccess<NodeRegisterData> | ApiError;

  @get
  @route("/daemon-settings")
  @summary("Public daemon settings (polled by daemons)")
  daemonSettings(): ApiSuccess<Record<unknown>>;

  @get
  @useAuth(BearerAuth)
  @summary("List nodes")
  listNodes(@query limit?: int32, @query offset?: int32): ApiSuccess<RestNode[]> | ApiError;

  @get
  @route("/connections/status")
  @useAuth(BearerAuth)
  @summary("Daemon connection status")
  connectionStatus(): ApiSuccess<Record<unknown>> | ApiError;

  @get
  @route("/{id}")
  @useAuth(BearerAuth)
  @summary("Get node by ID")
  getNode(@path id: string): ApiSuccess<RestNode> | ApiError;

  @post
  @useAuth(BearerAuth)
  @summary("Create node")
  createNode(@body body: CreateNodeRequest): ApiSuccess<RestNode> | ApiError;

  @put
  @route("/{id}")
  @useAuth(BearerAuth)
  @summary("Update node")
  updateNode(@path id: string, @body body: UpdateNodeRequest): ApiSuccess<RestNode> | ApiError;

  @delete
  @route("/{id}")
  @useAuth(BearerAuth)
  @summary("Delete node")
  deleteNode(@path id: string): ApiSuccess<EmptyData> | ApiError;

  @post
  @route("/{id}/cordon")
  @useAuth(BearerAuth)
  @summary("Cordon node (block new placements without evacuating running servers)")
  cordonNode(@path id: string, @body body?: NodeCordonRequest): ApiSuccess<RestNode> | ApiError;

  @post
  @route("/{id}/drain")
  @useAuth(BearerAuth)
  @summary("Cordon node and actively evacuate group servers and players")
  drainNode(@path id: string, @body body?: NodeDrainRequest): ApiSuccess<NodeDrainStatus> | ApiError;

  @get
  @route("/{id}/drain-status")
  @useAuth(BearerAuth)
  @summary("Get live node drain progress and blocking standalone servers")
  getDrainStatus(@path id: string): ApiSuccess<NodeDrainStatus> | ApiError;

  @post
  @route("/{id}/drain/start")
  @useAuth(BearerAuth)
  @summary("Start node drain (legacy alias)")
  startDrain(@path id: string, @body body?: NodeCordonRequest): ApiSuccess<RestNode> | ApiError;

  @post
  @route("/{id}/drain/stop")
  @useAuth(BearerAuth)
  @summary("Uncordon / stop node drain")
  stopDrain(@path id: string): ApiSuccess<RestNode> | ApiError;

  @post
  @route("/{id}/update")
  @useAuth(BearerAuth)
  @summary("Trigger a remote daemon self-update (requires system.update permission)")
  triggerNodeUpdate(
    @path id: string,
    @body body?: TriggerNodeUpdateRequest,
  ): ApiSuccess<TriggerNodeUpdateResult> | ApiError;

  @get
  @route("/{id}/metrics")
  @useAuth(BearerAuth)
  @summary("Get historical resource metrics for a node")
  getNodeMetrics(@path id: string, @query range?: MetricsRange): ApiSuccess<NodeMetricsResponse> | ApiError;

  @post
  @route("/{id}/registration-token")
  @useAuth(BearerAuth)
  @summary("Generate registration token")
  registrationToken(@path id: string): ApiSuccess<RegistrationTokenData> | ApiError;

  @post
  @route("/{id}/daemon-health")
  @summary("Report daemon health (daemon channel)")
  daemonHealth(@path id: string, @body body: Record<unknown>): ApiSuccess<EmptyData> | ApiError;

  @post
  @route("/{id}/rotate-keys")
  @useAuth(BearerAuth)
  @summary("Rotate daemon keys")
  rotateKeys(@path id: string): ApiSuccess<Record<unknown>> | ApiError;

  @post
  @route("/{id}/revoke")
  @useAuth(BearerAuth)
  @summary("Revoke node")
  revokeNode(@path id: string): ApiSuccess<EmptyData> | ApiError;

  @get
  @route("/{id}/auth-status")
  @useAuth(BearerAuth)
  @summary("Node authentication status")
  authStatus(@path id: string): ApiSuccess<Record<unknown>> | ApiError;

  @get
  @route("/{id}/remote-config")
  @useAuth(BearerAuth)
  @summary("Get remote config")
  getRemoteConfig(@path id: string): ApiSuccess<RemoteConfigData> | ApiError;

  @put
  @route("/{id}/remote-config")
  @useAuth(BearerAuth)
  @summary("Update remote config")
  updateRemoteConfig(
    @path id: string,
    @body body: UpdateRemoteConfigRequest,
  ): ApiSuccess<RemoteConfigData> | ApiError;

  @post
  @route("/{id}/remote-config/push")
  @useAuth(BearerAuth)
  @summary("Push remote config to daemon")
  pushRemoteConfig(@path id: string): ApiSuccess<EmptyData> | ApiError;

  @post
  @route("/{id}/migrate")
  @useAuth(BearerAuth)
  @summary("Machine migration")
  migrateNode(@path id: string, @body body: Record<unknown>): ApiSuccess<Record<unknown>> | ApiError;

  @get
  @route("/{id}/daemon-settings")
  @useAuth(BearerAuth)
  @summary("Per-node daemon settings")
  nodeDaemonSettings(@path id: string): ApiSuccess<Record<unknown>> | ApiError;

  @get
  @route("/{id}/inventory")
  @useAuth(BearerAuth)
  @summary("Heartbeat-backed running server list")
  nodeInventory(@path id: string): ApiSuccess<Record<unknown>[]> | ApiError;
}
