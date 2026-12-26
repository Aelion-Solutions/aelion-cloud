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

  @get
  @route("/{uuid}/avatar")
  @summary("Get a crisp 2D Minecraft player head PNG via same-origin Mojang proxy with deterministic offline fallback")
  getPlayerAvatar(
    @path uuid: string,
    @query size?: 8 | 16 | 24 | 32 | 64,
    @header("If-None-Match") ifNoneMatch?: string,
  ): {
    @statusCode statusCode: 200;
    @header("Content-Type") contentType: "image/png";
    @header("Cache-Control") cacheControl: string;
    @header("ETag") etag: string;
    @header("X-Content-Type-Options") contentTypeOptions: "nosniff";
    @header("X-Avatar-Source") avatarSource: "mojang" | "fallback";
    @body body: bytes;
  } | {
    @statusCode statusCode: 304;
    @header("ETag") etag: string;
    @header("Cache-Control") cacheControl: string;
    @header("X-Content-Type-Options") contentTypeOptions: "nosniff";
    @header("X-Avatar-Source") avatarSource: "mojang" | "fallback";
  } | {
    @statusCode statusCode: 400;
    @body body: ApiError;
  } | {
    @statusCode statusCode: 429;
    @header("Retry-After") retryAfter: string;
    @body body: ApiError;
  };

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
