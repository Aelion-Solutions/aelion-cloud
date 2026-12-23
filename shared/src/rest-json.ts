/**
 * Standard protobuf JSON serialization for REST/RPC boundaries.
 * Use alongside proto-helpers *ToJSON/*FromJSON for DB-aligned enum strings.
 */
import {
  fromJson,
  toJson,
  type DescMessage,
  type JsonValue,
  type MessageShape,
  type JsonWriteOptions,
  type JsonReadOptions,
} from '@bufbuild/protobuf';

export type ProtoJsonOptions = JsonWriteOptions & JsonReadOptions;

/** Serialize a proto message using protobuf JSON mapping. */
export function protoMessageToJson<M extends DescMessage>(
  schema: M,
  message: MessageShape<M>,
  options?: ProtoJsonOptions,
): JsonValue {
  return toJson(schema, message, options);
}

/** Parse protobuf JSON into a proto message. */
export function protoMessageFromJson<M extends DescMessage>(
  schema: M,
  json: JsonValue,
  options?: ProtoJsonOptions,
): MessageShape<M> {
  return fromJson(schema, json, options);
}
