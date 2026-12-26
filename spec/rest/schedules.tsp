import "./models.tsp";

using TypeSpec.Http;
using TypeSpec.OpenAPI;

namespace AelionCloud.Api;

@tag("Schedules")
@route("/schedules")
interface ScheduleRoutes {
  @get
  @useAuth(BearerAuth)
  @summary("List scheduled cron tasks")
  listSchedules(): ApiSuccess<ScheduledTask[]> | ApiError;

  @post
  @useAuth(BearerAuth)
  @summary("Create a scheduled cron task")
  createSchedule(@body body: CreateScheduleRequest): ApiSuccess<ScheduledTask> | ApiError;

  @patch
  @route("/{id}")
  @useAuth(BearerAuth)
  @summary("Update a scheduled cron task")
  updateSchedule(
    @path id: string,
    @body body: UpdateScheduleRequest,
  ): ApiSuccess<ScheduledTask> | ApiError;

  @delete
  @route("/{id}")
  @useAuth(BearerAuth)
  @summary("Delete a scheduled cron task")
  deleteSchedule(@path id: string): ApiSuccess<{ deleted: boolean }> | ApiError;

  @post
  @route("/{id}/run")
  @useAuth(BearerAuth)
  @summary("Trigger a scheduled task immediately")
  runScheduleNow(@path id: string): ApiSuccess<ScheduledTaskRun> | ApiError;

  @get
  @route("/{id}/runs")
  @useAuth(BearerAuth)
  @summary("List recent execution runs for a scheduled task")
  listScheduleRuns(@path id: string, @query limit?: int32): ApiSuccess<ScheduledTaskRun[]> | ApiError;
}
