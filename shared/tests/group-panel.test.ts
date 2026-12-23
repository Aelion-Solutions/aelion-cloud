import { describe, expect, it } from 'vitest';
import { create } from '@bufbuild/protobuf';
import { timestampFromDate } from '@bufbuild/protobuf/wkt';
import {
  GroupScaleAction,
  GroupScaleEventSchema,
  GroupStatus,
  GroupTemplateDeploySchema,
  GroupTemplateDriftSchema,
  GroupTemplateSummarySchema,
  GroupTemplateSyncNodeSchema,
  GroupTemplateSyncSchema,
  GroupMode,
  PlayerDistributionStrategy,
  ScalingMetric,
  ServerGroupSchema,
  StaticTemplatePolicy,
  TemplateRolloutMode,
} from '../src/generated/aelion/cloud/v2/types/group_pb.js';
import { mapProtoServerGroupToRest, mapRestServerGroupToProto } from '../src/group-panel.js';
import type { RestServerGroup } from '../src/types/rest/groups.js';

const sampleRestGroup: RestServerGroup = {
  id: 'group-1',
  name: 'Lobby Pool',
  description: 'Autoscale lobby',
  type: 'lobby',
  templateId: 'tmpl-1',
  scaling: {
    enabled: true,
    minInstances: 1,
    maxInstances: 4,
    cooldownPeriod: 300,
    lastScaleEvent: {
      at: '2026-06-27T12:00:00.000Z',
      action: 'scale_up',
      message: 'Added instance',
      utilization: 82,
      currentInstances: 2,
      desiredInstances: 3,
    },
    capacityDrain: {
      startedAt: '2026-06-27T11:30:00.000Z',
      kickMessage: 'This lobby is closing. Please rejoin shortly.',
    },
  },
  serverConfig: {
    memory: 1024,
    maxPlayers: 40,
    autoStart: true,
    restartOnCrash: true,
    maxRestarts: 3,
  },
  nodeSelector: { tags: ['edge'], excludeNodes: [], preferredNodes: ['node-a'] },
  playerDistribution: 'balance',
  status: 'active',
  servers: ['srv-1', 'srv-2'],
  mode: 'autoscaled',
  staticMemberCount: 0,
  staticTemplatePolicy: 'on_assign',
  template: { id: 'tmpl-1', name: 'Lobby Template', revision: 3, fileCount: 12 },
  templateDeploy: {
    templateId: 'tmpl-1',
    revision: 3,
    rollout: {
      mode: 'gradual',
      targetTemplateId: 'tmpl-1',
      targetRevision: 3,
      startedAt: '2026-06-27T10:00:00.000Z',
    },
  },
  templateDrift: {
    detected: true,
    reason: 'revision',
    currentTemplateId: 'tmpl-1',
    currentRevision: 3,
    deployedTemplateId: 'tmpl-1',
    deployedRevision: 2,
    staleServerCount: 1,
    rolloutActive: true,
    rolloutMode: 'gradual',
    templateFileCount: 12,
    templateEmpty: false,
  },
  templateSync: {
    ready: false,
    requiredNodeIds: ['node-a'],
    nodes: [{ nodeId: 'node-a', nodeName: 'Node A', status: 'syncing', progress: 40 }],
  },
  createdAt: '2026-06-27T08:00:00.000Z',
  updatedAt: '2026-06-27T12:30:00.000Z',
};

describe('group-panel mappers', () => {
  it('round-trips RestServerGroup through proto', () => {
    const proto = mapRestServerGroupToProto(sampleRestGroup);
    const rest = mapProtoServerGroupToRest(proto);

    expect(rest.id).toBe(sampleRestGroup.id);
    expect(rest.name).toBe(sampleRestGroup.name);
    expect(rest.type).toBe(sampleRestGroup.type);
    expect(rest.mode).toBe(sampleRestGroup.mode);
    expect(rest.staticTemplatePolicy).toBe(sampleRestGroup.staticTemplatePolicy);
    expect(rest.servers).toEqual(sampleRestGroup.servers);
    expect(rest.scaling?.lastScaleEvent?.action).toBe('scale_up');
    expect(rest.scaling?.capacityDrain?.startedAt).toBe('2026-06-27T11:30:00.000Z');
    expect(rest.scaling?.capacityDrain?.kickMessage).toBe(
      'This lobby is closing. Please rejoin shortly.',
    );
    expect(rest.templateDrift?.rolloutMode).toBe('gradual');
    expect(rest.templateSync?.nodes[0]?.status).toBe('syncing');
  });

  it('maps proto ServerGroup to REST with nested fields', () => {
    const proto = create(ServerGroupSchema, {
      id: 'group-2',
      name: 'Static',
      type: 3,
      templateId: 'tmpl-2',
      scaling: {
        enabled: false,
        minInstances: 2,
        maxInstances: 2,
        minNonEmpty: 0,
        scalingMetric: ScalingMetric.UTILIZATION,
        scaleUpThreshold: 75,
        scaleDownThreshold: 25,
        evaluationPeriod: 120,
        cooldownPeriod: 300,
        scaleUpIncrement: 1,
        scaleDownIncrement: 1,
        schedule: [],
        lastScaleEvent: create(GroupScaleEventSchema, {
          action: GroupScaleAction.HOLD,
          message: 'At capacity',
          timestamp: timestampFromDate(new Date('2026-06-27T11:00:00.000Z')),
        }),
      },
      serverConfig: { memory: 512, maxPlayers: 20, jvmArgs: [], serverArgs: [], environment: {}, autoStart: true, restartOnCrash: true, maxRestarts: 3 },
      playerDistribution: PlayerDistributionStrategy.FILL_FIRST,
      status: GroupStatus.PAUSED,
      servers: [],
      createdAt: timestampFromDate(new Date('2026-06-27T08:00:00.000Z')),
      updatedAt: timestampFromDate(new Date('2026-06-27T09:00:00.000Z')),
      staticTemplatePolicy: StaticTemplatePolicy.ENFORCE,
      groupMode: GroupMode.STATIC,
      staticMemberCount: 2,
      template: create(GroupTemplateSummarySchema, { id: 'tmpl-2', name: 'Static Template', revision: 1, fileCount: 4 }),
      templateDeploy: create(GroupTemplateDeploySchema, { templateId: 'tmpl-2', revision: 1 }),
      templateDrift: create(GroupTemplateDriftSchema, {
        detected: false,
        currentTemplateId: 'tmpl-2',
        currentRevision: 1,
        deployedTemplateId: 'tmpl-2',
        deployedRevision: 1,
        staleServerCount: 0,
        rolloutActive: false,
        templateFileCount: 4,
        templateEmpty: false,
        rolloutMode: TemplateRolloutMode.GRADUAL,
      }),
      templateSync: create(GroupTemplateSyncSchema, {
        ready: true,
        requiredNodeIds: [],
        nodes: [create(GroupTemplateSyncNodeSchema, { nodeId: 'n1', nodeName: 'N1', status: 'synced' })],
      }),
    });

    const rest = mapProtoServerGroupToRest(proto);
    expect(rest.status).toBe('paused');
    expect(rest.mode).toBe('static');
    expect(rest.staticTemplatePolicy).toBe('enforce');
    expect(rest.scaling?.lastScaleEvent?.action).toBe('hold');
    expect(rest.templateSync?.ready).toBe(true);
  });
});
