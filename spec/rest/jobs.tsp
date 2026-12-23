import "./models.tsp";

using TypeSpec.Http;
using TypeSpec.OpenAPI;

namespace AelionCloud.Api;

@tag("Jobs")
@route("/jobs")
interface JobRoutes {
  @get
  @useAuth(BearerAuth)
  @summary("List jobs")
  listJobs(
    @query status?: string,
    @query type?: string,
    @query limit?: int32,
    @query offset?: int32,
  ): ApiSuccess<RestJob[]> | ApiError;

  @get
  @route("/stats")
  @useAuth(BearerAuth)
  @summary("Job statistics")
  jobStats(): ApiSuccess<Record<unknown>> | ApiError;

  @post
  @route("/maintenance")
  @useAuth(BearerAuth)
  @summary("Run maintenance action")
  jobMaintenance(@body body: JobMaintenanceRequest): ApiSuccess<Record<unknown>> | ApiError;

  @get
  @route("/{id}")
  @useAuth(BearerAuth)
  @summary("Get job by ID")
  getJob(@path id: string): ApiSuccess<RestJob> | ApiError;

  @post
  @useAuth(BearerAuth)
  @summary("Create job")
  createJob(
    @body body: CreateJobRequest,
    @header("Idempotency-Key") idempotencyKey?: string,
  ): ApiSuccess<RestJob> | ApiError;

  @delete
  @route("/{id}")
  @useAuth(BearerAuth)
  @summary("Cancel job")
  cancelJob(@path id: string): ApiSuccess<EmptyData> | ApiError;

  @post
  @route("/cleanup")
  @useAuth(BearerAuth)
  @summary("Cleanup old jobs")
  cleanupJobs(@query olderThanDays?: int32): ApiSuccess<Record<unknown>> | ApiError;
}
