import { describe, expect, it, vi, afterEach } from 'vitest'
import { formatNodeSessionUptime, getNodeSessionUptimeSeconds } from '@/lib/node-session'

describe('getNodeSessionUptimeSeconds', () => {
  afterEach(() => {
    vi.useRealTimers()
  })

  it('returns null when the RPC session is down', () => {
    expect(getNodeSessionUptimeSeconds({ isConnected: false })).toBeNull()
    expect(getNodeSessionUptimeSeconds({ isConnected: true })).toBeNull()
  })

  it('derives live uptime from sessionConnectedAt', () => {
    vi.useFakeTimers()
    vi.setSystemTime(new Date('2026-06-24T12:00:30Z'))

    expect(
      getNodeSessionUptimeSeconds({
        isConnected: true,
        sessionConnectedAt: '2026-06-24T12:00:00Z',
      }),
    ).toBe(30)
  })

  it('prefers sessionConnectedAt over stale sessionUptimeSeconds snapshots', () => {
    vi.useFakeTimers()
    vi.setSystemTime(new Date('2026-06-24T12:02:00Z'))

    expect(
      getNodeSessionUptimeSeconds({
        isConnected: true,
        sessionConnectedAt: '2026-06-24T12:00:00Z',
        sessionUptimeSeconds: 30,
      }),
    ).toBe(120)
  })

  it('falls back to backend-provided uptime when connectedAt is missing', () => {
    expect(
      getNodeSessionUptimeSeconds({
        isConnected: true,
        sessionUptimeSeconds: 120,
      }),
    ).toBe(120)
  })

  it('clamps negative backend values to zero', () => {
    expect(
      getNodeSessionUptimeSeconds({
        isConnected: true,
        sessionUptimeSeconds: -5,
      }),
    ).toBe(0)
  })
})

describe('formatNodeSessionUptime', () => {
  afterEach(() => {
    vi.useRealTimers()
  })

  it('returns null when disconnected', () => {
    expect(formatNodeSessionUptime({ isConnected: false })).toBeNull()
  })

  it('formats the live RPC session duration shown on node cards', () => {
    vi.useFakeTimers()
    vi.setSystemTime(new Date('2026-06-24T12:01:05Z'))

    expect(
      formatNodeSessionUptime({
        isConnected: true,
        sessionConnectedAt: '2026-06-24T12:00:00Z',
      }),
    ).toBe('1m')
  })
})
