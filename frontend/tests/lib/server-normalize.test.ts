import { describe, expect, it } from 'vitest'
import {
  ServerSoftware,
  ServerStatus,
  ServerType,
} from '@aelion/shared'
import {
  getServerDisplayStatus,
  getServerDisplayStatusRaw,
  normalizeServerFromApi,
  normalizeServersFromApi,
  patchServerDesiredStatus,
} from '@/lib/server-normalize'

describe('normalizeServerFromApi', () => {
  it('converts REST strings to proto enums for RPC-aware UI', () => {
    const normalized = normalizeServerFromApi({
      id: 'srv-1',
      status: 'running',
      liveStatus: 'running',
      managementType: 'managed',
      type: 'java',
      software: 'paper',
    })

    expect(normalized.status).toBe(ServerStatus.RUNNING)
    expect(normalized.statusRaw).toBe('running')
    expect(normalized.liveStatusRaw).toBe('running')
    expect(normalized.liveStatus).toBe(ServerStatus.RUNNING)
    expect(getServerDisplayStatus(normalized)).toBe(ServerStatus.RUNNING)
    expect(normalized.type).toBe(ServerType.JAVA)
    expect(normalized.software).toBe(ServerSoftware.PAPER)
  })

  it('maps provisioning to dedicated proto PROVISIONING (not STARTING)', () => {
    const normalized = normalizeServerFromApi({
      status: 'provisioning',
    })

    expect(normalized.statusRaw).toBe('provisioning')
    expect(normalized.status).toBe(ServerStatus.PROVISIONING)
  })

  it('leaves already-normalized enum values untouched', () => {
    const normalized = normalizeServerFromApi({
      status: ServerStatus.STOPPED,
    })

    expect(normalized.status).toBe(ServerStatus.STOPPED)
    expect(normalized.statusRaw).toBe('stopped')
  })
})

describe('normalizeServersFromApi', () => {
  it('normalizes list payloads and tolerates empty API responses', () => {
    expect(normalizeServersFromApi(null)).toEqual([])
    expect(normalizeServersFromApi(undefined)).toEqual([])

    const [server] = normalizeServersFromApi<{ status: string | ServerStatus }>([
      { status: 'stopped' },
    ])
    expect(server.status).toBe(ServerStatus.STOPPED)
    expect(server.statusRaw).toBe('stopped')
  })
})

describe('patchServerDesiredStatus', () => {
  it('updates desired and live status fields together', () => {
    const server = normalizeServerFromApi({
      id: 'srv-1',
      nodeId: 'node-1',
      status: 'running',
      liveStatus: 'running',
    })

    const patched = patchServerDesiredStatus(server, ServerStatus.STOPPING)
    expect(patched.status).toBe(ServerStatus.STOPPING)
    expect(patched.statusRaw).toBe('stopping')
    expect(patched.liveStatus).toBe(ServerStatus.STOPPING)
    expect(patched.liveStatusRaw).toBe('stopping')
  })

  it('advances badges past provisioning when STARTING arrives mid-provision', () => {
    const server = normalizeServerFromApi({
      id: 'srv-1',
      status: 'provisioning',
      liveStatus: 'provisioning',
    })
    expect(getServerDisplayStatusRaw(server)).toBe('provisioning')

    const patched = patchServerDesiredStatus(server, ServerStatus.STARTING)
    expect(patched.statusRaw).toBe('starting')
    expect(patched.liveStatusRaw).toBe('starting')
    expect(getServerDisplayStatusRaw(patched)).toBe('starting')
    expect(getServerDisplayStatus(patched)).toBe(ServerStatus.STARTING)
  })
})

describe('getServerDisplayStatus', () => {
  it('prefers provisioning/error desired status over stale liveStatus', () => {
    const provisioning = normalizeServerFromApi({
      status: 'provisioning',
      liveStatus: 'starting',
    })
    expect(getServerDisplayStatus(provisioning)).toBe(ServerStatus.PROVISIONING)
    expect(getServerDisplayStatusRaw(provisioning)).toBe('provisioning')

    const errored = normalizeServerFromApi({
      status: 'error',
      liveStatus: 'stopped',
    })
    expect(getServerDisplayStatusRaw(errored)).toBe('error')
  })
})

