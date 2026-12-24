import { describe, it, expect } from 'vitest';
import { create } from '@bufbuild/protobuf';
import {
  restCreateGroupToServiceInput,
  restUpdateGroupToServiceInput,
  restCreateTemplateToServiceInput,
  restUpdateTemplateToServiceInput,
  protoCreateGroupToServiceInput,
  protoCreateTemplateToServiceInput,
  jobDataToProtoMessage,
  jobDataToRestJson,
  jobDataToRestRecord,
  systemLogToRestRecord,
} from '../src/rest/mappers.js';
import { JobType, JobStatus } from '../src/generated/aelion/cloud/v2/types/job_pb.js';
import {
  CreateGroupRequestSchema,
  ScalingMetric,
} from '../src/generated/aelion/cloud/v2/types/group_pb.js';
import { CreateTemplateRequestSchema } from '../src/generated/aelion/cloud/v2/types/template_pb.js';
import { ServerType } from '../src/generated/aelion/cloud/v2/types/server_pb.js';

describe('rest mappers', () => {
  it('restCreateGroupToServiceInput maps enums to REST strings', () => {
    const input = restCreateGroupToServiceInput({
      name: 'lobby',
      type: 'java',
      templateId: 'tpl-1',
      scaling: {
        minInstances: 1,
        maxInstances: 3,
        cooldownPeriod: 300,
        scalingMetric: 'utilization',
      },
      serverConfig: { memory: 1024, maxPlayers: 20 },
      playerDistribution: 'balance',
    });

    expect(input.name).toBe('lobby');
    expect(input.type).toBe('java');
    expect(input.scaling.scalingMetric).toBe(ScalingMetric.UTILIZATION);
    expect(input.playerDistribution).toBe('balance');
  });

  it('restCreateTemplateToServiceInput maps software and category', () => {
    const input = restCreateTemplateToServiceInput({
      name: 'Paper Survival',
      serverSoftware: 'paper',
      category: 'survival',
      defaultConfig: { memory: 2048, maxPlayers: 50, jvmArgs: ['-Xms1G'] },
    });

    expect(input.serverSoftware).toBe('paper');
    expect(input.category).toBe('survival');
    expect(input.defaultConfig.memory).toBe(2048);
  });

  it('jobDataToProtoMessage round-trips through toJson', () => {
    const job = {
      id: 'job-1',
      type: JobType.SERVER_START,
      status: JobStatus.PENDING,
      priority: 5,
      payload: {},
      progress: 0,
      createdAt: '2026-01-01T00:00:00.000Z',
      attempts: 0,
      maxAttempts: 3,
      queueName: 'default',
    };

    const proto = jobDataToProtoMessage(job);
    expect(proto.id).toBe('job-1');
    expect(proto.type).toBe(JobType.SERVER_START);

    const json = jobDataToRestJson(job) as Record<string, unknown>;
    expect(json.id).toBe('job-1');
    expect(json.type).toBeDefined();

    const completedJob = {
      ...job,
      status: JobStatus.COMPLETED,
      startedAt: '2026-01-01T00:01:00.000Z',
      completedAt: '2026-01-01T00:02:00.000Z',
    };
    const protoCompleted = jobDataToProtoMessage(completedJob);
    expect(protoCompleted.startedAt).toBeDefined();
    expect(protoCompleted.completedAt).toBeDefined();

    const record = jobDataToRestRecord(completedJob);
    expect(record.type).toBe('server.start');
    expect(record.status).toBe('completed');
  });

  it('restCreateGroupToServiceInput preserves schedule, staticTemplatePolicy, and default scaling', () => {
    const schedule = [{ cron: '0 18 * * *', minInstances: 2, maxInstances: 6 }];
    const input = restCreateGroupToServiceInput({
      name: 'events',
      description: 'Event pool',
      type: 'game',
      templateId: 'tpl-2',
      scaling: {
        minInstances: 1,
        maxInstances: 5,
        cooldownPeriod: 120,
        schedule,
      },
      serverConfig: {
        memory: 2048,
        maxPlayers: 40,
        software: 'paper',
      },
      staticTemplatePolicy: 'enforce',
    });

    expect(input.scaling.scalingMetric).toBe(ScalingMetric.UTILIZATION);
    expect((input.scaling as { schedule: unknown }).schedule).toEqual(schedule);
    expect((input as { staticTemplatePolicy?: string }).staticTemplatePolicy).toBe('enforce');
    expect((input.serverConfig as Record<string, unknown>).software).toBe('paper');
  });

  it('restUpdateGroupToServiceInput maps full and partial group updates', () => {
    const emptyUpdate = restUpdateGroupToServiceInput({});
    expect(emptyUpdate).toEqual({});

    const schedule = [{ cron: '0 8 * * *', minInstances: 1, maxInstances: 3 }];
    const fullUpdate = restUpdateGroupToServiceInput({
      name: 'Lobby v2',
      description: 'Updated',
      type: 'lobby',
      templateId: 'tpl-9',
      scaling: {
        enabled: true,
        minInstances: 2,
        maxInstances: 8,
        minNonEmpty: 1,
        targetPlayersPerServer: 25,
        scalingMetric: 'player_count',
        scaleUpThreshold: 80,
        scaleDownThreshold: 20,
        evaluationPeriod: 90,
        cooldownPeriod: 180,
        scaleUpIncrement: 2,
        scaleDownIncrement: 1,
        schedule,
      },
      serverConfig: {
        memory: 3072,
        maxPlayers: 60,
        javaPath: '/usr/bin/java',
        jvmArgs: ['-Xms1G'],
        serverArgs: ['--nogui'],
        environment: { MODE: 'prod' },
        autoStart: false,
        restartOnCrash: false,
        maxRestarts: 5,
      },
      playerDistribution: 'fill_first',
      status: 'paused',
      staticTemplatePolicy: 'on_assign',
    });

    expect(fullUpdate.name).toBe('Lobby v2');
    expect(fullUpdate.type).toBe('lobby');
    expect(fullUpdate.playerDistribution).toBe('fill_first');
    expect(fullUpdate.status).toBe('paused');
    expect(fullUpdate.staticTemplatePolicy).toBe('on_assign');
    expect((fullUpdate.scaling as { schedule: unknown }).schedule).toEqual(schedule);
  });

  it('restUpdateTemplateToServiceInput maps partial and full template updates', () => {
    expect(restUpdateTemplateToServiceInput({})).toEqual({ allowedNodeIds: [] });

    const updated = restUpdateTemplateToServiceInput({
      name: 'Velocity Edge',
      description: 'Proxy template',
      serverSoftware: 'velocity',
      minecraftVersion: '3.4.0',
      category: 'proxy',
      type: 'proxy',
      version: '2.0.0',
      allowedNodeIds: ['node-1'],
      defaultConfig: {
        memory: 1024,
        maxPlayers: 200,
        javaVersion: '21',
        jvmArgs: ['-XX:+UseG1GC'],
        serverArgs: [],
        startCommand: 'java -jar velocity.jar',
        environment: { ENV: 'edge' },
      },
    });

    expect(updated.name).toBe('Velocity Edge');
    expect(updated.serverSoftware).toBe('velocity');
    expect(updated.category).toBe('proxy');
    expect(updated.type).toBe('proxy');
    expect(updated.allowedNodeIds).toEqual(['node-1']);
  });

  it('protoCreateGroupToServiceInput and protoCreateTemplateToServiceInput handle minimal protos', () => {
    const groupInput = protoCreateGroupToServiceInput(
      create(CreateGroupRequestSchema, {
        name: 'bare',
        type: ServerType.JAVA,
        templateId: 'tpl-1',
      }),
    );
    expect(groupInput.scaling.minInstances).toBe(1);
    expect(groupInput.serverConfig).toEqual({ memory: 512, maxPlayers: 20 });

    const templateInput = protoCreateTemplateToServiceInput(
      create(CreateTemplateRequestSchema, { name: 'Bare Template' }),
    );
    expect(templateInput.defaultConfig).toEqual({ memory: 512 });
    expect(templateInput.serverSoftware).toBeUndefined();
  });

  it('systemLogToRestRecord parses JSON context, handles invalid JSON, and normalizes socket source', () => {
    const parsed = systemLogToRestRecord({
      id: 'log-1',
      source: 'socket',
      level: 'ERROR',
      message: 'Disconnected',
      context: JSON.stringify({ code: 500 }),
      stackTrace: 'Error: boom\n  at line 1',
      nodeId: 'node-1',
      serverId: 'srv-1',
      userId: 'usr-1',
      sessionId: 'sess-1',
      timestamp: new Date('2026-06-24T12:00:00.000Z'),
    });

    expect(parsed.source).toBe('rpc');
    expect(parsed.level).toBe('error');
    expect(parsed.context).toEqual({ code: 500 });
    expect(parsed.stack).toContain('Error: boom');
    expect(parsed.timestamp).toBe('2026-06-24T12:00:00.000Z');

    const malformed = systemLogToRestRecord({
      id: 'log-2',
      source: 'panel',
      level: 'INFO',
      message: 'Raw context',
      context: '{not-json',
      stackTrace: null,
      nodeId: null,
      serverId: null,
      userId: null,
      sessionId: null,
      timestamp: new Date('2026-06-24T12:05:00.000Z'),
    });

    expect(malformed.context).toBe('{not-json');
    expect(malformed.stack).toBeUndefined();
  });
});
