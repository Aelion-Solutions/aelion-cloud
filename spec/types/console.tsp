import "@typespec/protobuf";
import "../lib/aelion.tsp";

using TypeSpec.Protobuf;
using Aelion;

@package({ name: "aelion.cloud.v2" })
namespace Console {

alias Extern_Error = Extern<"aelion/cloud/v2/types/common.proto", "aelion.cloud.v2.Error">;

enum ConsoleLineType {
  @Aelion.rest("stdout")
  @Aelion.db("CONSOLE_LINE_STDOUT")
  CONSOLE_LINE_UNSPECIFIED: 0,
  @Aelion.rest("stdout")
  @Aelion.db("CONSOLE_LINE_STDOUT")
  CONSOLE_LINE_STDOUT: 1,
  @Aelion.rest("stderr")
  @Aelion.db("CONSOLE_LINE_STDERR")
  CONSOLE_LINE_STDERR: 2,
  @Aelion.rest("system")
  @Aelion.db("CONSOLE_LINE_SYSTEM")
  CONSOLE_LINE_SYSTEM: 3,
  @Aelion.rest("command")
  @Aelion.db("CONSOLE_LINE_COMMAND")
  CONSOLE_LINE_COMMAND: 4,
}
model ConsoleLine {
  @field(1)
  server_id: string;
  @field(2)
  timestamp: Protobuf.WellKnown.Timestamp;
  @field(3)
  "type": ConsoleLineType;
  @field(4)
  content: string;
}
model ConsoleCommand {
  @field(1)
  server_id: string;
  @field(2)
  command: string;
  @field(3)
  user_id?: string;
}
model ConsoleOpenRequest {
  @field(1)
  server_id: string;
}
model ConsoleHistory {
  @field(1)
  lines: ConsoleLine[];
}
model ConsoleEvent {
  @field(1)
  @Aelion.oneof("event")
  line?: ConsoleLine;
  @field(2)
  @Aelion.oneof("event")
  history?: ConsoleHistory;
  @field(3)
  @Aelion.oneof("event")
  "error"?: Extern_Error;
}
}
