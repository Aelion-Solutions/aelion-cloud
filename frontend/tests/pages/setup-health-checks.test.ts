import { describe, expect, it } from 'vitest'
import {
  areHealthChecksReady,
  buildHealthMessage,
  extractHealthChecks,
  getHealthGuidance,
  getHealthLabel,
  getHealthStatusKind,
  getHealthStatusLabel,
  omitDaemonHealthChecks,
} from '@/app/setup/_components/health-checks'

describe('setup health-checks', () => {
  it('extracts checks from top-level, data, and error.details envelopes and rejects invalid shapes', () => {
    const sample = { database: { ok: true }, redis: { ok: false, detail: 'timeout' } }

    expect(extractHealthChecks(null)).toBeNull()
    expect(extractHealthChecks({})).toBeNull()
    expect(extractHealthChecks({ checks: {} })).toBeNull()
    expect(extractHealthChecks({ checks: { database: { ok: 'yes' } } })).toBeNull()

    expect(extractHealthChecks({ checks: sample })).toEqual(sample)
    expect(extractHealthChecks({ data: { checks: sample } })).toEqual(sample)
    expect(extractHealthChecks({ error: { details: { checks: sample } } })).toEqual(sample)
  })

  it('classifies status kinds, labels, guidance, and overall health messages', () => {
    expect(getHealthStatusKind('database', { ok: true })).toBe('ok')
    expect(getHealthStatusKind('database', { ok: false })).toBe('missing')
    expect(getHealthStatusKind('redis', { ok: true, detail: 'Not configured' })).toBe('not_configured')
    expect(getHealthStatusKind('redis', { ok: true, detail: 'disabled' })).toBe('not_configured')
    expect(getHealthStatusKind('daemonConnections', { ok: true, detail: 'no nodes registered' })).toBe('deferred')

    expect(getHealthStatusLabel('ok')).toBe('Connected')
    expect(getHealthStatusLabel('missing')).toBe('Not reachable')
    expect(getHealthStatusLabel('not_configured')).toBe('Not configured')
    expect(getHealthStatusLabel('deferred')).toBe('Available')

    expect(getHealthLabel('database')).toBe('Database')
    expect(getHealthLabel('redis')).toBe('Redis')
    expect(getHealthLabel('daemonConnections')).toBe('Daemon')
    expect(getHealthLabel('objectStorage')).toBe('object Storage')

    expect(getHealthGuidance('database', { ok: true })).toBeNull()
    expect(getHealthGuidance('database', { ok: false })).toContain('Start PostgreSQL')
    expect(getHealthGuidance('database', { ok: false, detail: 'refused' })).toContain('refused')

    expect(getHealthGuidance('redis', { ok: true })).toBeNull()
    expect(getHealthGuidance('redis', { ok: true, detail: 'disabled' })).toContain('required for production')
    expect(getHealthGuidance('redis', { ok: false })).toContain('check REDIS_URL')
    expect(getHealthGuidance('redis', { ok: false, detail: 'auth err' })).toContain('auth err')
    expect(getHealthGuidance('redis', { ok: false, detail: 'Redis unavailable' })).toBe(
      'Start Redis and check REDIS_URL',
    )

    expect(getHealthGuidance('daemonConnections', { ok: true, detail: 'no nodes' })).toContain('after setup')
    expect(getHealthGuidance('daemonConnections', { ok: false })).toContain('Registered nodes are offline')
    expect(getHealthGuidance('daemonConnections', { ok: false, detail: '0/2 online' })).toContain('0/2 online')
    expect(getHealthGuidance('daemonConnections', { ok: true })).toBeNull()

    expect(getHealthGuidance('customService', { ok: false })).toBe('Unavailable')
    expect(getHealthGuidance('customService', { ok: true, detail: 'disabled' })).toBe('Not configured')
    expect(getHealthGuidance('customService', { ok: true })).toBeNull()

    expect(buildHealthMessage({ database: { ok: true }, redis: { ok: true } })).toBeNull()
    expect(
      buildHealthMessage({
        database: { ok: false, detail: 'down' },
        redis: { ok: false },
      }),
    ).toBe('Start PostgreSQL and check DATABASE_URL (down) · Start Redis and check REDIS_URL')
  })

  it('omits daemon checks for setup readiness evaluation', () => {
    const checks = {
      database: { ok: true },
      redis: { ok: true },
      daemonConnections: { ok: false },
    }
    const filtered = omitDaemonHealthChecks(checks)
    expect(filtered).toEqual({ database: { ok: true }, redis: { ok: true } })
    expect(areHealthChecksReady(checks)).toBe(false)
    expect(areHealthChecksReady(filtered)).toBe(true)
  })
})
