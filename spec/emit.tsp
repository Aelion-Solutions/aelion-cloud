/**
 * TypeSpec entrypoint for OpenAPI emitter (Phase 2+).
 * Proto types are emitted per-file via spec/emit-proto.mjs because
 * @typespec/protobuf allows only one package namespace per compile unit.
 */
import "@typespec/protobuf";
import "@typespec/openapi3";
