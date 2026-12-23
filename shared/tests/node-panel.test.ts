import { describe, expect, it } from 'vitest';
import { create } from '@bufbuild/protobuf';
import {
  CpuInfoSchema,
  DetectedHardwareSchema,
  MemoryInfoSchema,
  SystemInfoSchema,
} from '../src/generated/aelion/cloud/v2/types/node_pb.js';
import {
  mapProtoHardwareToRest,
  mapProtoNodeToRest,
  mapRestHardwareToProto,
  mapRestNodeToProto,
} from '../src/node-panel.js';

describe('node-panel mappers', () => {
  it('round-trips hardware through proto', () => {
    const rest = {
      cpu: {
        model: 'AMD Ryzen 9',
        cores: 16,
        threads: 32,
        speed: 4200,
        architecture: 'x64',
      },
      memory: {
        total: 32768,
        available: 16384,
      },
      system: {
        os: 'Windows 11',
        kernel: '10.0.26200',
        hostname: 'node-01',
        uptime: 3600,
      },
      detectedAt: '2026-06-27T00:00:00.000Z',
    };

    const proto = mapRestHardwareToProto(rest);
    expect(proto).toBeDefined();
    expect(mapProtoHardwareToRest(proto)).toEqual(rest);
  });

  it('includes hardware on nodeUpdated payloads', () => {
    const hardware = create(DetectedHardwareSchema, {
      cpu: create(CpuInfoSchema, {
        model: 'Intel Xeon',
        cores: 8,
        threads: 16,
        speed: 3200,
        architecture: 'x64',
      }),
      memory: create(MemoryInfoSchema, {
        total: 16384,
        available: 8192,
      }),
      system: create(SystemInfoSchema, {
        os: 'linux',
        kernel: '6.8.0',
        hostname: 'edge',
        uptime: 120,
      }),
      detectedAt: '2026-06-27T01:00:00.000Z',
    });

    const protoNode = mapRestNodeToProto({
      id: 'node-1',
      name: 'Edge',
      hostname: 'edge.local',
      resources: { cpu: 8, memory: 16384, disk: 512000 },
      hardware: mapProtoHardwareToRest(hardware),
    });

    const roundTrip = mapProtoNodeToRest(protoNode);
    expect(roundTrip.resources?.cpu).toBe(8);
    expect(roundTrip.hardware?.cpu?.model).toBe('Intel Xeon');
    expect(roundTrip.hardware?.memory?.available).toBe(8192);
  });
});
