import { describe, expect, it } from 'vitest'
import { ServerStatus } from '@aelion/shared'
import {
  buildWorkloadHealthIssues,
  countErrorGroups,
  countProblemServers,
  isGroupErrorStatus,
} from '@/lib/workload-health'

describe('workload-health', () => {
  it('detects group error status strings', () => {
    expect(isGroupErrorStatus('error')).toBe(true)
    expect(isGroupErrorStatus('ERROR')).toBe(true)
    expect(isGroupErrorStatus('active')).toBe(false)
  })

  it('counts crashed/error servers', () => {
    const count = countProblemServers([
      {
        status: ServerStatus.CRASHED,
        statusRaw: 'crashed',
        liveStatus: ServerStatus.CRASHED,
        liveStatusRaw: 'crashed',
      },
      {
        status: ServerStatus.RUNNING,
        statusRaw: 'running',
        liveStatus: ServerStatus.RUNNING,
        liveStatusRaw: 'running',
      },
      {
        status: ServerStatus.ERROR,
        statusRaw: 'error',
      },
    ])
    expect(count).toBe(2)
  })

  it('counts error groups', () => {
    expect(
      countErrorGroups([
        { id: 'g1', name: 'a', status: 'error' },
        { id: 'g2', name: 'b', status: 'active' },
      ] as never),
    ).toBe(1)
  })

  it('builds critical workload issues with hrefs', () => {
    const issues = buildWorkloadHealthIssues({
      servers: [
        {
          id: 'srv-1',
          name: 'lobby-1',
          status: ServerStatus.CRASHED,
          statusRaw: 'crashed',
          liveStatus: ServerStatus.CRASHED,
          liveStatusRaw: 'crashed',
        } as never,
      ],
      groups: [{ id: 'g1', name: 'lobbies', status: 'error' } as never],
    })

    expect(issues).toHaveLength(2)
    expect(issues[0]).toMatchObject({
      id: 'servers-problem',
      type: 'critical',
      href: '/servers/srv-1',
    })
    expect(issues[1]).toMatchObject({
      id: 'groups-error',
      type: 'critical',
      href: '/groups',
      description: 'lobbies',
    })
  })

  it('flags autoscaled groups with all members unhealthy as critical', () => {
    const issues = buildWorkloadHealthIssues({
      servers: [
        {
          id: 'srv-1',
          groupId: 'g1',
          name: 'lobby-1',
          status: ServerStatus.STOPPED,
          statusRaw: 'stopped',
          liveStatus: ServerStatus.STOPPED,
          liveStatusRaw: 'stopped',
        } as never,
      ],
      groups: [
        {
          id: 'g1',
          name: 'lobbies',
          status: 'active',
          mode: 'autoscaled',
          scaling: { enabled: true },
        } as never,
      ],
    })

    expect(issues).toHaveLength(1)
    expect(issues[0]).toMatchObject({
      id: 'groups-error',
      type: 'critical',
      href: '/groups',
    })
  })

  it('builds warning issues for active groups with unhealthy leftovers', () => {
    const issues = buildWorkloadHealthIssues({
      servers: [
        {
          id: 'srv-1',
          groupId: 'g1',
          name: 'lobby-1',
          status: ServerStatus.RUNNING,
          statusRaw: 'running',
          liveStatus: ServerStatus.RUNNING,
          liveStatusRaw: 'running',
        } as never,
        {
          id: 'srv-2',
          groupId: 'g1',
          name: 'lobby-2',
          status: ServerStatus.STOPPED,
          statusRaw: 'stopped',
          liveStatus: ServerStatus.STOPPED,
          liveStatusRaw: 'stopped',
        } as never,
      ],
      groups: [
        {
          id: 'g1',
          name: 'lobbies',
          status: 'active',
          mode: 'autoscaled',
          scaling: { enabled: true },
        } as never,
      ],
    })

    expect(issues).toHaveLength(1)
    expect(issues[0]).toMatchObject({
      id: 'groups-warning',
      type: 'warning',
      href: '/groups',
    })
  })

  it('builds warning issues from lastScaleEvent warning action', () => {
    const issues = buildWorkloadHealthIssues({
      groups: [
        {
          id: 'g1',
          name: 'bedwars',
          status: 'active',
          scaling: {
            enabled: true,
            lastScaleEvent: {
              action: 'warning',
              message: '2 stopped group server(s) pending cleanup',
            },
          },
        } as never,
      ],
    })

    expect(issues).toHaveLength(1)
    expect(issues[0]).toMatchObject({
      id: 'groups-warning',
      type: 'warning',
      description: '2 stopped group server(s) pending cleanup',
    })
  })
})
