import "./models.tsp";

using TypeSpec.Http;
using TypeSpec.OpenAPI;

namespace AelionCloud.Api;

@tag("Players")
@route("/players")
interface PlayerRoutes {
  @get
  @useAuth(BearerAuth)
  @summary("List live online players aggregated across connected Aero proxies and servers")
  listPlayers(
    @query search?: string,
    @query serverId?: string,
    @query groupId?: string,
  ): ApiSuccess<LivePlayersResponse> | ApiError;

  @post
  @route("/{uuid}/transfer")
  @useAuth(BearerAuth)
  @summary("Transfer an online player to another server or group via Aero")
  transferPlayer(
    @path uuid: string,
    @body body: PlayerTransferRequest,
  ): ApiSuccess<PlayerTransferResponse> | ApiError;

  @post
  @route("/{uuid}/kick")
  @useAuth(BearerAuth)
  @summary("Kick an online player from the network via Aero")
  kickPlayer(
    @path uuid: string,
    @body body?: PlayerKickRequest,
  ): ApiSuccess<PlayerKickResponse> | ApiError;
}
