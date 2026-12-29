
export type StaticTemplatePolicy = 'none' | 'on_assign' | 'enforce';

export type GroupMode = 'static' | 'autoscaled';

/** REST / form wire string for proxy parent↔child relation roles. */
export type RestProxyRelationRole = 'backend' | 'lobby' | 'try';

export interface RestScalingSchedule {
  time: string;
  instances: number;
}

export interface RestCapacityDrain {
  startedAt: string;
  kickMessage?: string;
}

export interface RestGroupScaling {
  enabled?: boolean;
  minInstances: number;
  maxInstances: number;
  minNonEmpty?: number;
  targetPlayersPerServer?: number;
  scalingMetric?: string;
  scaleUpThreshold?: number;
  scaleDownThreshold?: number;
  evaluationPeriod?: number;
  cooldownPeriod: number;
  scaleUpIncrement?: number;
  scaleDownIncrement?: number;
  schedule?: RestScalingSchedule[];
  lastScaleEvent?: RestGroupScaleEvent;
  /** Present while ephemeral GROUP capacity is draining (paused groups only). */
  capacityDrain?: RestCapacityDrain;
  /** Automatic replacement is stopped until someone resets the group. */
  healCircuitOpen?: boolean;
}

export interface RestGroupScaleEvent {
  at: string;
  action: 'scale_up' | 'scale_down' | 'hold' | 'cooldown' | 'error';
  message: string;
  utilization?: number;
  currentInstances?: number;
  desiredInstances?: number;
}

export interface RestGroupTemplateSyncNode {
  nodeId: string;
  nodeName: string;
  status: string;
  progress?: number;
  error?: string | null;
}

export interface RestGroupTemplateSync {
  ready: boolean;
  requiredNodeIds: string[];
  nodes: RestGroupTemplateSyncNode[];
}

export interface RestGroupTemplateDrift {
  detected: boolean;
  reason?: 'revision' | 'template_switch';
  currentTemplateId: string;
  currentRevision: number;
  deployedTemplateId: string;
  deployedRevision: number;
  staleServerCount: number;
  rolloutActive: boolean;
  rolloutMode?: 'gradual' | 'full';
  templateFileCount: number;
  templateEmpty: boolean;
}

export interface RestGroupTemplatePendingRollout {
  mode: 'gradual' | 'full';
  targetTemplateId: string;
  targetRevision: number;
  requestedAt: string;
}

export interface RestGroupTemplateDeploy {
  templateId: string;
  revision: number;
  rollout?: {
    mode: 'gradual' | 'full';
    targetTemplateId: string;
    targetRevision: number;
    startedAt: string;
  };
  pendingRollout?: RestGroupTemplatePendingRollout;
}

export interface RestGroupTemplateRolloutRequest {
  mode: 'gradual' | 'full';
}

export interface RestGroupTemplateRolloutResult {
  group?: unknown;
  jobId?: string;
  needsSync?: boolean;
  syncJobId?: string;
}

export interface RestGroupServerConfig {
  memory: number;
  maxPlayers: number;
  /** Overrides template / instance default Minecraft version when set. */
  version?: string;
  /** Overrides template / instance default server software when set. */
  software?: string;
  disk?: number;
  cores?: number;
  customJarUrl?: string;
  proxyMode?: boolean;
  /** Proxy server id that should auto-register group members as backends. */
  proxyServerId?: string;
  /** Relation role when registering under proxyServerId: backend | lobby | try. */
  proxyRole?: RestProxyRelationRole;
  javaPath?: string;
  jvmArgs?: string[];
  serverArgs?: string[];
  environment?: Record<string, string>;
  autoStart?: boolean;
  restartOnCrash?: boolean;
  maxRestarts?: number;
}

export interface RestCreateGroupRequest {
  name: string;
  description?: string;
  type: string;
  templateId: string;
  scaling: RestGroupScaling;
  serverConfig: RestGroupServerConfig;
  nodeSelector?: Record<string, unknown>;
  playerDistribution?: string;
  staticTemplatePolicy?: StaticTemplatePolicy;
}

export interface RestUpdateGroupRequest {
  name?: string;
  description?: string;
  type?: string;
  templateId?: string;
  scaling?: RestGroupScaling;
  serverConfig?: RestGroupServerConfig;
  nodeSelector?: Record<string, unknown>;
  playerDistribution?: string;
  status?: string;
  staticTemplatePolicy?: StaticTemplatePolicy;
}

/** Group list/detail JSON includes proto fields plus REST-only metadata. */
export interface RestServerGroup {
  id: string;
  name: string;
  description?: string;
  type: string;
  templateId: string;
  scaling?: RestGroupScaling;
  serverConfig?: RestGroupServerConfig;
  nodeSelector?: Record<string, unknown>;
  playerDistribution?: string;
  status?: string;
  servers?: string[];
  createdAt?: string;
  updatedAt?: string;
  mode?: GroupMode;
  staticMemberCount?: number;
  staticTemplatePolicy?: StaticTemplatePolicy;
  template?: {
    id?: string;
    name: string;
    revision?: number;
    fileCount?: number;
  } | null;
  templateDeploy?: RestGroupTemplateDeploy;
  templateDrift?: RestGroupTemplateDrift;
  templateSync?: RestGroupTemplateSync;
}
