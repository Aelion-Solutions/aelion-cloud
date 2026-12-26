import "./models.tsp";

using TypeSpec.Http;
using TypeSpec.OpenAPI;

namespace AelionCloud.Api;

@tag("Notifications")
@route("/notifications")
interface NotificationRoutes {
  @get
  @route("/channels")
  @useAuth(BearerAuth)
  @summary("List configured notification channels (secrets redacted)")
  listNotificationChannels(): ApiSuccess<NotificationChannel[]> | ApiError;

  @post
  @route("/channels")
  @useAuth(BearerAuth)
  @summary("Create a notification webhook channel (Discord, Slack, or generic HMAC webhook)")
  createNotificationChannel(@body body: CreateNotificationChannelRequest): ApiSuccess<NotificationChannel> | ApiError;

  @patch
  @route("/channels/{id}")
  @useAuth(BearerAuth)
  @summary("Update a notification channel")
  updateNotificationChannel(
    @path id: string,
    @body body: UpdateNotificationChannelRequest,
  ): ApiSuccess<NotificationChannel> | ApiError;

  @delete
  @route("/channels/{id}")
  @useAuth(BearerAuth)
  @summary("Delete a notification channel")
  deleteNotificationChannel(@path id: string): ApiSuccess<{ deleted: boolean }> | ApiError;

  @post
  @route("/channels/{id}/test")
  @useAuth(BearerAuth)
  @summary("Send a test alert to a notification channel")
  testNotificationChannel(@path id: string): ApiSuccess<NotificationTestResult> | ApiError;

  @get
  @route("/deliveries")
  @useAuth(BearerAuth)
  @summary("List recent notification delivery attempts")
  listNotificationDeliveries(@query limit?: int32): ApiSuccess<NotificationDelivery[]> | ApiError;
}
