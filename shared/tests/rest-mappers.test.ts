import { describe, it, expect } from 'vitest';
import {
  restCreateGroupToServiceInput,
  restCreateTemplateToServiceInput,
  jobDataToProtoMessage,
  jobDataToRestJson,
} from '../src/rest/mappers.js';
import { JobType, JobStatus } from '../src/generated/aelion/cloud/v2/types/job_pb.js';
import { ScalingMetric } from '../src/generated/aelion/cloud/v2/types/group_pb.js';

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
  });
});
