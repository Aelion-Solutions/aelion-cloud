import "./models.tsp";

using TypeSpec.Http;
using TypeSpec.OpenAPI;

namespace AelionCloud.Api;

@tag("Tags")
@route("/tags")
interface TagRoutes {
  @get
  @useAuth(BearerAuth)
  @summary("List organization tags")
  listTags(): ApiSuccess<RestTag[]> | ApiError;

  @post
  @useAuth(BearerAuth)
  @summary("Create an organization tag")
  createTag(@body body: CreateTagRequest): ApiSuccess<RestTag> | ApiError;

  @get
  @route("/{id}")
  @useAuth(BearerAuth)
  @summary("Get a tag by id")
  getTag(@path id: string): ApiSuccess<RestTag> | ApiError;

  @put
  @route("/{id}")
  @useAuth(BearerAuth)
  @summary("Update a tag")
  updateTag(@path id: string, @body body: UpdateTagRequest): ApiSuccess<RestTag> | ApiError;

  @delete
  @route("/{id}")
  @useAuth(BearerAuth)
  @summary("Delete a tag")
  deleteTag(@path id: string): ApiSuccess<EmptyData> | ApiError;
}
