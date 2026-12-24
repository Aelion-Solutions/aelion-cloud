import { describe, it, expect } from 'vitest'
import { create } from '@bufbuild/protobuf'
import {
  ServerManagementType,
  ServerSchema,
  ServerSoftware,
  ServerStatus,
  ServerType,
} from '../src/generated/aelion/cloud/v2/types/server_pb.js'
import {
  mapProtoServerToRest,
  mapRestServerToProto,
  type RestServerPanelSnapshot,
} from '../src/server-panel.js'

describe('server-panel mappers', () => {
  it('round-trips a fully populated server snapshot through proto', () => {
    const input: RestServerPanelSnapshot = {
      id: 'srv-1',
      name: 'Survival-01',
      groupId: 'grp-1',
      nodeId: 'node-1',
      type: 'java',
      software: 'paper',
      version: '1.21.1',
      proxyMode: true,
      status: 'running',
      managementType: 'group',
      port: 25565,
      memory: 4096,
      disk: 20480,
      cores: 4,
      maxPlayers: 100,
      currentPlayers: 12,
      templateId: 'tpl-1',
      javaPath: '/usr/lib/jvm/java-21/bin/java',
      jvmArgs: ['-XX:+UseG1GC'],
      serverArgs: ['--nogui'],
      environment: { EULA: 'true' },
      autoStart: false,
      restartOnCrash: false,
      maxRestarts: 5,
      createdAt: new Date('2026-06-01T00:00:00.000Z'),
      updatedAt: '2026-06-02T00:00:00.000Z',
      startedAt: '2026-06-02T01:00:00.000Z',
      stoppedAt: '2026-06-02T02:00:00.000Z',
    }

    const proto = mapRestServerToProto(input)
    expect(proto.type).toBe(ServerType.JAVA)
    expect(proto.software).toBe(ServerSoftware.PAPER)
    expect(proto.status).toBe(ServerStatus.RUNNING)
    expect(proto.managementType).toBe(ServerManagementType.GROUP)

    const rest = mapProtoServerToRest(proto)
    expect(rest).toMatchObject({
      id: 'srv-1',
      name: 'Survival-01',
      groupId: 'grp-1',
      nodeId: 'node-1',
      type: 'java',
      software: 'paper',
      version: '1.21.1',
      proxyMode: true,
      status: 'running',
      liveStatus: 'running',
      managementType: 'group',
      port: 25565,
      memory: 4096,
      disk: 20480,
      cores: 4,
      maxPlayers: 100,
      currentPlayers: 12,
      templateId: 'tpl-1',
      javaPath: '/usr/lib/jvm/java-21/bin/java',
      jvmArgs: ['-XX:+UseG1GC'],
      serverArgs: ['--nogui'],
      environment: { EULA: 'true' },
      autoStart: false,
      restartOnCrash: false,
      maxRestarts: 5,
      createdAt: '2026-06-01T00:00:00.000Z',
      updatedAt: '2026-06-02T00:00:00.000Z',
      startedAt: '2026-06-02T01:00:00.000Z',
      stoppedAt: '2026-06-02T02:00:00.000Z',
    })
  })

  it('applies defaults for minimal REST input and handles unset proto timestamps/software', () => {
    const proto = mapRestServerToProto({
      id: 'srv-min',
      name: 'Minimal',
      type: 'proxy',
      status: 'stopped',
      memory: 512,
    })

    expect(proto.nodeId).toBe('')
    expect(proto.managementType).toBe(ServerManagementType.STANDALONE)
    expect(proto.autoStart).toBe(true)
    expect(proto.restartOnCrash).toBe(true)
    expect(proto.maxRestarts).toBe(3)
    expect(proto.startedAt).toBeUndefined()
    expect(proto.stoppedAt).toBeUndefined()

    const bareProto = create(ServerSchema, {
      id: 'srv-bare',
      name: 'Bare',
      type: ServerType.JAVA,
      status: ServerStatus.STOPPED,
      memory: 1024,
    })
    const rest = mapProtoServerToRest(bareProto)
    expect(rest.createdAt).toBeUndefined()
    expect(rest.updatedAt).toBeUndefined()
    expect(rest.startedAt).toBeNull()
    expect(rest.stoppedAt).toBeNull()
    expect(rest.software).toBe('paper')
  })
})
