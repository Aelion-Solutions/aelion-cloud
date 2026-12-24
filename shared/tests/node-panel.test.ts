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

  it('maps storage, network interfaces, java installations, statuses, and null/optional fields', () => {
    expect(mapRestHardwareToProto(null)).toBeUndefined();
    expect(mapProtoHardwareToRest(undefined)).toBeUndefined();

    const fullProto = mapRestNodeToProto({
      id: 'node-2',
      name: 'EU-West',
      hostname: 'eu-west.example.test',
      status: 'maintenance',
      liveStatus: 'online',
      resources: { cpu: 16, memory: 65536, disk: 1000000 },
      allocatedResources: { cpu: 4, memory: 8192, disk: 50000 },
      location: 'Frankfurt',
      tags: ['eu', 'nvme'],
      lastHeartbeat: new Date('2026-06-27T10:00:00.000Z'),
      createdAt: '2026-06-01T00:00:00.000Z',
      updatedAt: '2026-06-27T10:00:00.000Z',
      maxAllocatableRam: 60000,
      maxAllocatableDisk: 900000,
      maxAllocatableCores: 14,
      reservedRam: 2048,
      reservedDisk: 10240,
      reservedCores: 2,
      portRangeStart: 25565,
      portRangeEnd: 25700,
      reservedPorts: [25565, 25577],
      isRegistered: true,
      lastAuthAt: '2026-06-27T09:00:00.000Z',
      authFailures: 1,
      isLocked: false,
      isConnected: true,
      hardwareUpdatedAt: '2026-06-27T09:30:00.000Z',
      hardware: {
        cpu: { model: 'EPYC', cores: 16, threads: 32, speed: 3500 },
        memory: { total: 65536, available: 48000, type: 'DDR5', speed: 4800 },
        storage: { total: 1000000, available: 800000, type: 'NVMe', path: '/srv' },
        system: { os: 'Linux', hostname: 'eu-west', uptime: 99999 },
        network: {
          interfaces: [
            { name: 'eth0', ip: ['198', '51', '100', '10'].join('.'), mac: '00:11:22:33:44:55', isInternal: false },
            { name: 'lo', ip: 'localhost', isInternal: true },
          ],
        },
        java: [
          { version: '21.0.3', vendor: 'Temurin', path: '/opt/java21/bin/java', isDefault: true },
          { version: 'unknown', vendor: 'Custom', path: '/opt/custom/java', isDefault: false },
        ],
        detectedAt: '2026-06-27T09:30:00.000Z',
      },
    });

    expect(fullProto.hardware?.java[0]?.majorVersion).toBe(21);
    expect(fullProto.hardware?.java[1]?.majorVersion).toBe(0);

    const rest = mapProtoNodeToRest(fullProto);
    expect(rest.status).toBe('maintenance');
    expect(rest.liveStatus).toBe('online');
    expect(rest.lastHeartbeat).toBe('2026-06-27T10:00:00.000Z');
    expect(rest.lastAuthAt).toBe('2026-06-27T09:00:00.000Z');
    expect(rest.hardwareUpdatedAt).toBe('2026-06-27T09:30:00.000Z');
    expect(rest.hardware?.memory?.type).toBe('DDR5');
    expect(rest.hardware?.storage?.path).toBe('/srv');
    expect(rest.hardware?.network?.interfaces).toHaveLength(2);
    expect(rest.hardware?.java).toHaveLength(2);
  });
});
