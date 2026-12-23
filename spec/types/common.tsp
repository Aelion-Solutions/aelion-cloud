import "@typespec/protobuf";
import "../lib/aelion.tsp";

using TypeSpec.Protobuf;
using Aelion;

@package({ name: "aelion.cloud.v2" })
namespace Common {
model PaginationParams {
  @field(1)
  limit: int32;
  @field(2)
  offset: int32;
}
model PaginationMeta {
  @field(1)
  total: int32;
  @field(2)
  limit: int32;
  @field(3)
  offset: int32;
}
model Error {
  @field(1)
  code: string;
  @field(2)
  "message": string;
  @field(3)
  details: Protobuf.Map<string, string>;
}
model ActionResult {
  @field(1)
  success: boolean;
  @field(2)
  "error"?: string;
}
model IdRequest {
  @field(1)
  id: string;
}
}
