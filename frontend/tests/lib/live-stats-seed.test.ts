import { describe, expect, it } from 'vitest'
import {
  liveStatsToPoint,
  preferNewerLiveStats,
  withBootDurationFromStatus,
} from '@/app/(dashboard)/servers/[id]/_lib/live-stats-seed'

describe('live-stats-seed helpers', () => {
  it('maps REST liveStats to RPC points and drops null tps', () => {
    expect(
      liveStatsToPoint({
        serverId: 'srv-1',
        cpu: 10,
        memory: 512,
        memoryMax: 2048,
        players: 2,
        uptime: 30,
        tps: null,
        timestamp: '2026-07-24T10:00:00.000Z',
      }),
    ).toEqual({
      serverId: 'srv-1',
      cpu: 10,
      memory: 512,
      memoryMax: 2048,
      players: 2,
      uptime: 30,
      tps: undefined,
      timestamp: '2026-07-24T10:00:00.000Z',
    })
  })

  it('prefers the newer timestamp when seeding', () => {
    const older = {
      serverId: 'srv-1',
      cpu: 1,
      memory: 1,
      memoryMax: 1,
      players: 0,
      uptime: 1,
      timestamp: '2026-07-24T10:00:00.000Z',
    }
    const newer = { ...older, cpu: 2, timestamp: '2026-07-24T10:01:00.000Z' }

    expect(preferNewerLiveStats(null, older)).toEqual(older)
    expect(preferNewerLiveStats(older, newer)).toEqual(newer)
    expect(preferNewerLiveStats(newer, older)).toEqual(newer)
  })

  it('patches boot duration only when finite', () => {
    const base = { id: 'srv-1', lastBootDurationMs: 1000 }
    expect(withBootDurationFromStatus(base, 2500).lastBootDurationMs).toBe(2500)
    expect(withBootDurationFromStatus(base, Number.NaN)).toEqual(base)
    expect(withBootDurationFromStatus(base, 'nope')).toEqual(base)
  })
})
