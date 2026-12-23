// Project Constants (Single Source of Truth for version, name, legal info)

export * from './project.js';
export * from './project-helpers.js';



// Shared Utilities (runtime functions - not proto material)

export * from './utils.js';

export * from './utils/setup-utils.js';



// Configuration Types & Utils (app-internal config, not wire types)

export * from './config/index.js';



// v2 Proto-generated types (canonical wire + REST contract)

export * from './generated/v2-index.js';

// REST JSON + DB enum mappers (generated from TypeSpec)

export * from './generated/mappers.js';

// UI labels, option lists, and domain guards

export * from './enum-ui.js';



// Plain TypeScript contracts (not protobuf)

export type { DaemonActionResult } from './types/api.js';

export type { JobData, CreateJobOptions, JobFilterInput, JobStatsResult, JobProgressUpdate, JobCompletionResult, DaemonTemplateApplyPayload, RestApplyTemplateRequest, RestApplyTemplateResult } from './types/jobs.js';

export type { TemplateManifestFile, BuiltTemplateManifest, CachedTemplateFile, CachedTemplateManifest } from './domain/template-manifest.js';

export type { StoredConsoleMessage } from './types/console.js';

export {
  SERVER_PROFILE_METADATA,
  getServerProfileMetadata,
  getPrimaryConfigFile,
  type ServerProfileMetadata,
} from './domain/server-profiles/index.js';

export type {

  RestScalingSchedule,

  RestGroupScaling,

  RestGroupScaleEvent,

  RestCapacityDrain,

  RestGroupTemplateDrift,

  RestGroupTemplateSync,

  RestGroupTemplateSyncNode,

  RestGroupTemplateRolloutRequest,

  RestGroupTemplateRolloutResult,

  RestGroupServerConfig,

  RestCreateGroupRequest,

  RestUpdateGroupRequest,

  RestServerGroup,

  StaticTemplatePolicy,

  GroupMode,

  RestProxyRelationRole,

} from './types/rest/groups.js';

export type {
  RestTag,
  RestCreateTagRequest,
  RestUpdateTagRequest,
  RestSetResourceTagsRequest,
} from './types/rest/tags.js';

export type {

  RestTemplateConfig,

  RestCreateTemplateRequest,

  RestUpdateTemplateRequest,

} from './types/rest/templates.js';

export type {

  MailSettings,

  StatusIssue,

  SystemHealth,

  SystemMemoryUsage,

  MemoryUsageMetric,

  SystemServerInfo,

} from './types/settings.js';

export { protoMessageToJson, protoMessageFromJson, type ProtoJsonOptions } from './rest-json.js';
export {
  mapRestServerGroupToProto,
  mapProtoServerGroupToRest,
} from './group-panel.js';
export {
  mapRestNodeToProto,
  mapProtoNodeToRest,
  mapRestHardwareToProto,
  mapProtoHardwareToRest,
  type RestNodePanelSnapshot,
  type RestNodeHardwareSnapshot,
} from './node-panel.js';
export {
  mapRestServerToProto,
  mapProtoServerToRest,
  type RestServerPanelSnapshot,
} from './server-panel.js';
