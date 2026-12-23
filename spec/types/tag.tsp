import "@typespec/protobuf";
import "../lib/aelion.tsp";

using TypeSpec.Protobuf;
using Aelion;

/**
 * Panel organization tags (GitHub-style labels). Not node placement tags.
 */
@package({ name: "aelion.cloud.v2" })
namespace Tag {
model Tag {
  @field(1)
  id: string;
  @field(2)
  name: string;
  /** Hex color, e.g. #d73a4a */
  @field(3)
  color: string;
  @field(4)
  description?: string;
  @field(5)
  created_at: Protobuf.WellKnown.Timestamp;
  @field(6)
  updated_at: Protobuf.WellKnown.Timestamp;
}
model CreateTagRequest {
  @field(1)
  name: string;
  @field(2)
  color: string;
  @field(3)
  description?: string;
}
model UpdateTagRequest {
  @field(1)
  name?: string;
  @field(2)
  color?: string;
  @field(3)
  description?: string;
}
model SetResourceTagsRequest {
  /** Full replacement set of tag IDs for the resource. */
  @field(1)
  tag_ids: string[];
}
}
