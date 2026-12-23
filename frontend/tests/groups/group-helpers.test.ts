import { describe, expect, it } from 'vitest'
import { ServerStatus } from '@aelion/shared'
import {
  countUnhealthyGroupMembers,
  isGroupCapacityDraining,
  isGroupMemberDisplayUnhealthy,
  unhealthyMembersLabel,
  type GroupListItem,
} from '@/app/(dashboard)/groups/_components/group-helpers'

describe('group unhealthy member helpers', () => {
  it('detects crashed and stopped display statuses as unhealthy', () => {
    expect(
      isGroupMemberDisplayUnhealthy({
        status: ServerStatus.CRASHED,
        statusRaw: 'crashed',
        liveStatus: ServerStatus.CRASHED,
        liveStatusRaw: 'crashed',
      }),
    ).toBe(true)
    expect(
      isGroupMemberDisplayUnhealthy({
        status: ServerStatus.STOPPED,
        statusRaw: 'stopped',
        liveStatusRaw: 'stopped',
      }),
    ).toBe(true)
    expect(
      isGroupMemberDisplayUnhealthy({
        status: ServerStatus.RUNNING,
        statusRaw: 'running',
        liveStatus: ServerStatus.RUNNING,
        liveStatusRaw: 'running',
      }),
    ).toBe(false)
  })

  it('does not treat mid-restart live STOPPED as unhealthy', () => {
    expect(
      isGroupMemberDisplayUnhealthy({
        status: ServerStatus.RESTARTING,
        statusRaw: 'restarting',
        liveStatus: ServerStatus.STOPPED,
        liveStatusRaw: 'stopped',
      }),
    ).toBe(false)
    expect(
      isGroupMemberDisplayUnhealthy({
        status: ServerStatus.STARTING,
        statusRaw: 'starting',
        liveStatus: ServerStatus.STOPPED,
        liveStatusRaw: 'stopped',
      }),
    ).toBe(false)
  })

  it('counts unhealthy members for a group', () => {
    const count = countUnhealthyGroupMembers(
      [
        {
          groupId: 'g1',
          statusRaw: 'crashed',
          liveStatusRaw: 'crashed',
        },
        {
          groupId: 'g1',
          statusRaw: 'running',
          liveStatusRaw: 'running',
        },
        {
          groupId: 'g2',
          statusRaw: 'stopped',
          liveStatusRaw: 'stopped',
        },
      ],
      'g1',
    )
    expect(count).toBe(1)
  })

  it('formats unhealthy label', () => {
    expect(unhealthyMembersLabel(0)).toBe('')
    expect(unhealthyMembersLabel(1)).toBe('1 unhealthy')
    expect(unhealthyMembersLabel(3)).toBe('3 unhealthy')
  })
})

describe('isGroupCapacityDraining', () => {
  it('detects capacityDrain on group scaling', () => {
    expect(
      isGroupCapacityDraining({
        id: 'g1',
        name: 'lobby',
        type: 'java',
        templateId: 'tpl',
        scaling: { minInstances: 0, maxInstances: 2, cooldownPeriod: 60 },
      } as GroupListItem),
    ).toBe(false)
    expect(
      isGroupCapacityDraining({
        id: 'g1',
        name: 'lobby',
        type: 'java',
        templateId: 'tpl',
        scaling: {
          minInstances: 0,
          maxInstances: 2,
          cooldownPeriod: 60,
          capacityDrain: { startedAt: '2026-01-01T00:00:00.000Z' },
        },
      } as GroupListItem),
    ).toBe(true)
  })

  it('treats active drain lastScaleEvent as draining when capacityDrain is missing', () => {
    expect(
      isGroupCapacityDraining({
        id: 'g1',
        name: 'lobby',
        type: 'java',
        templateId: 'tpl',
        scaling: {
          minInstances: 0,
          maxInstances: 2,
          cooldownPeriod: 60,
          lastScaleEvent: {
            at: '2026-07-27T19:09:15.000Z',
            action: 'hold',
            message: 'Capacity drain: waiting for 1 server(s) with players to drain',
          },
        },
      } as GroupListItem),
    ).toBe(true)
    expect(
      isGroupCapacityDraining({
        id: 'g1',
        name: 'lobby',
        type: 'java',
        templateId: 'tpl',
        scaling: {
          minInstances: 0,
          maxInstances: 2,
          cooldownPeriod: 60,
          lastScaleEvent: {
            at: '2026-07-27T19:10:00.000Z',
            action: 'scale_down',
            message: 'Capacity drain complete - all ephemeral group servers removed',
          },
        },
      } as GroupListItem),
    ).toBe(false)
  })
})
