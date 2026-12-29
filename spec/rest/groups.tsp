import "./models.tsp";

using TypeSpec.Http;
using TypeSpec.OpenAPI;

namespace AelionCloud.Api;

@tag("Groups")
@route("/groups")
interface GroupRoutes {
  @get
  @useAuth(BearerAuth)
  @summary("List server groups")
  listGroups(@query limit?: int32, @query offset?: int32): ApiSuccess<RestGroup[]> | ApiError;

  @get
  @route("/{id}")
  @useAuth(BearerAuth)
  @summary("Get group by ID")
  getGroup(@path id: string): ApiSuccess<RestGroup> | ApiError;

  @post
  @useAuth(BearerAuth)
  @summary("Create group")
  createGroup(@body body: CreateGroupRequest): ApiSuccess<RestGroup> | ApiError;

  @put
  @route("/{id}")
  @useAuth(BearerAuth)
  @summary("Update group")
  updateGroup(@path id: string, @body body: UpdateGroupRequest): ApiSuccess<RestGroup> | ApiError;

  @delete
  @route("/{id}")
  @useAuth(BearerAuth)
  @summary("Delete group")
  deleteGroup(@path id: string): ApiSuccess<EmptyData> | ApiError;

  @get
  @route("/{id}/modules")
  @useAuth(BearerAuth)
  @summary("Get the module differences of a group")
  getGroupModules(@path id: string): ApiSuccess<GroupModules> | ApiError;

  @put
  @route("/{id}/modules")
  @useAuth(BearerAuth)
  @summary("Set the module differences of a group")
  setGroupModules(@path id: string, @body body: GroupModulesRequest): ApiSuccess<GroupModules> | ApiError;

  @get
  @route("/{id}/members")
  @useAuth(BearerAuth)
  @summary("List group ACL members")
  listGroupMembers(@path id: string): ApiSuccess<Record<unknown>[]> | ApiError;

  @put
  @route("/{id}/members/{userId}")
  @useAuth(BearerAuth)
  @summary("Add or update group member ACL")
  upsertGroupMember(
    @path id: string,
    @path userId: string,
    @body body: GroupMemberRequest,
  ): ApiSuccess<Record<unknown>> | ApiError;

  @delete
  @route("/{id}/members/{userId}")
  @useAuth(BearerAuth)
  @summary("Remove group member")
  removeGroupMember(@path id: string, @path userId: string): ApiSuccess<EmptyData> | ApiError;

  @post
  @route("/{id}/release-servers")
  @useAuth(BearerAuth)
  @summary("Release group-managed servers")
  releaseServers(@path id: string): ApiSuccess<Record<unknown>> | ApiError;

  @get
  @route("/{id}/tags")
  @useAuth(BearerAuth)
  @summary("List tags on a group")
  listGroupTags(@path id: string): ApiSuccess<RestTag[]> | ApiError;

  @put
  @route("/{id}/tags")
  @useAuth(BearerAuth)
  @summary("Replace tags on a group")
  setGroupTags(@path id: string, @body body: SetResourceTagsRequest): ApiSuccess<RestTag[]> | ApiError;

  @post
  @route("/{id}/drain-capacity")
  @useAuth(BearerAuth)
  @summary("Start capacity drain")
  drainCapacity(@path id: string): ApiSuccess<Record<unknown>> | ApiError;

  @post
  @route("/{id}/drain-capacity/cancel")
  @useAuth(BearerAuth)
  @summary("Cancel capacity drain")
  cancelDrainCapacity(@path id: string): ApiSuccess<EmptyData> | ApiError;

  @post
  @route("/{id}/template-rollout")
  @useAuth(BearerAuth)
  @summary("Template rollout (gradual or full)")
  templateRollout(@path id: string, @body body: TemplateRolloutRequest): ApiSuccess<Record<unknown>> | ApiError;

  @post
  @route("/{id}/template-rollout/cancel")
  @useAuth(BearerAuth)
  @summary("Cancel an active gradual or full template rollout")
  cancelTemplateRollout(@path id: string): ApiSuccess<RestGroup> | ApiError;

  @post
  @route("/{id}/heal-circuit/reset")
  @useAuth(BearerAuth)
  @summary("Reset the auto-heal circuit breaker for a server group")
  resetHealCircuit(@path id: string): ApiSuccess<RestGroup> | ApiError;
}
