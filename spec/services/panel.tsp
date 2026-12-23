import "@typespec/protobuf";
import "../lib/aelion.tsp";

using TypeSpec.Protobuf;
using Aelion;

@package({ name: "aelion.cloud.v2" })
namespace Panel {
alias Extern_ActionResult = Extern<"aelion/cloud/v2/types/common.proto", "aelion.cloud.v2.ActionResult">;
alias Extern_Error = Extern<"aelion/cloud/v2/types/common.proto", "aelion.cloud.v2.Error">;
alias Extern_ConsoleOpenRequest = Extern<"aelion/cloud/v2/types/console.proto", "aelion.cloud.v2.ConsoleOpenRequest">;
alias Extern_ConsoleEvent = Extern<"aelion/cloud/v2/types/console.proto", "aelion.cloud.v2.ConsoleEvent">;
alias Extern_ConsoleCommand = Extern<"aelion/cloud/v2/types/console.proto", "aelion.cloud.v2.ConsoleCommand">;
alias Extern_ServerGroup = Extern<"aelion/cloud/v2/types/group.proto", "aelion.cloud.v2.ServerGroup">;
alias Extern_Job = Extern<"aelion/cloud/v2/types/job.proto", "aelion.cloud.v2.Job">;
alias Extern_SubscribeLogsRequest = Extern<"aelion/cloud/v2/types/log.proto", "aelion.cloud.v2.SubscribeLogsRequest">;
alias Extern_LogEntry = Extern<"aelion/cloud/v2/types/log.proto", "aelion.cloud.v2.LogEntry">;
alias Extern_Node = Extern<"aelion/cloud/v2/types/node.proto", "aelion.cloud.v2.Node">;
alias Extern_NodeHeartbeat = Extern<"aelion/cloud/v2/types/node.proto", "aelion.cloud.v2.NodeHeartbeat">;
alias Extern_DetectedHardware = Extern<"aelion/cloud/v2/types/node.proto", "aelion.cloud.v2.DetectedHardware">;
alias Extern_NodeStatusEvent = Extern<"aelion/cloud/v2/types/node.proto", "aelion.cloud.v2.NodeStatusEvent">;
alias Extern_NodeRegisteredEvent = Extern<"aelion/cloud/v2/types/node.proto", "aelion.cloud.v2.NodeRegisteredEvent">;
alias Extern_NodeLockedEvent = Extern<"aelion/cloud/v2/types/node.proto", "aelion.cloud.v2.NodeLockedEvent">;
alias Extern_Server = Extern<"aelion/cloud/v2/types/server.proto", "aelion.cloud.v2.Server">;
alias Extern_ServerStats = Extern<"aelion/cloud/v2/types/server.proto", "aelion.cloud.v2.ServerStats">;
alias Extern_ServerStatusEvent = Extern<"aelion/cloud/v2/types/server.proto", "aelion.cloud.v2.ServerStatusEvent">;
alias Extern_ProvisionProgress = Extern<"aelion/cloud/v2/types/server.proto", "aelion.cloud.v2.ProvisionProgress">;
alias Extern_TemplateSyncProgress = Extern<"aelion/cloud/v2/types/template.proto", "aelion.cloud.v2.TemplateSyncProgress">;
alias Extern_TemplateApplyProgress = Extern<"aelion/cloud/v2/types/template.proto", "aelion.cloud.v2.TemplateApplyProgress">;

model PanelSubscribeRequest {
  @field(1)
  server_ids: string[];
  @field(2)
  node_ids: string[];
  @field(3)
  include_jobs: boolean;
  @field(4)
  include_all_jobs: boolean;
}

model PanelEvent {
  @field(1)
  @Aelion.oneof("event")
  server_status_changed?: Extern_ServerStatusEvent;
  @field(2)
  @Aelion.oneof("event")
  server_stats?: Extern_ServerStats;
  @field(3)
  @Aelion.oneof("event")
  server_created?: Extern_Server;
  @field(4)
  @Aelion.oneof("event")
  server_updated?: Extern_Server;
  @field(5)
  @Aelion.oneof("event")
  server_deleted?: string;
  @field(6)
  @Aelion.oneof("event")
  job_updated?: Extern_Job;
  @field(7)
  @Aelion.oneof("event")
  node_status_changed?: Extern_NodeStatusEvent;
  @field(8)
  @Aelion.oneof("event")
  node_heartbeat?: Extern_NodeHeartbeat;
  @field(9)
  @Aelion.oneof("event")
  node_hardware?: Extern_DetectedHardware;
  @field(10)
  @Aelion.oneof("event")
  node_connected?: string;
  @field(11)
  @Aelion.oneof("event")
  node_disconnected?: string;
  @field(12)
  @Aelion.oneof("event")
  node_registered?: Extern_NodeRegisteredEvent;
  @field(13)
  @Aelion.oneof("event")
  node_locked?: Extern_NodeLockedEvent;
  @field(14)
  @Aelion.oneof("event")
  provision_progress?: Extern_ProvisionProgress;
  @field(15)
  @Aelion.oneof("event")
  template_sync_progress?: Extern_TemplateSyncProgress;
  @field(16)
  @Aelion.oneof("event")
  template_apply_progress?: Extern_TemplateApplyProgress;
  @field(17)
  @Aelion.oneof("event")
  "error"?: Extern_Error;
  @field(18)
  @Aelion.oneof("event")
  group_created?: Extern_ServerGroup;
  @field(19)
  @Aelion.oneof("event")
  group_updated?: Extern_ServerGroup;
  @field(20)
  @Aelion.oneof("event")
  group_deleted?: string;
  @field(21)
  @Aelion.oneof("event")
  node_updated?: Extern_Node;
}

@Protobuf.service
interface PanelService {
  /** Global dashboard event stream (servers, nodes, jobs). */
  @stream(StreamMode.Out)
  op Subscribe(...PanelSubscribeRequest): PanelEvent;

  /** Dedicated console stream with history on open. */
  @stream(StreamMode.Out)
  op OpenConsole(...Extern_ConsoleOpenRequest): Extern_ConsoleEvent;

  /** Send a console command (replaces socket console:command). */
  op SendConsoleCommand(...Extern_ConsoleCommand): Extern_ActionResult;

  /** Admin log stream (implements previously missing log:new). */
  @stream(StreamMode.Out)
  op SubscribeLogs(...Extern_SubscribeLogsRequest): Extern_LogEntry;
}
}
