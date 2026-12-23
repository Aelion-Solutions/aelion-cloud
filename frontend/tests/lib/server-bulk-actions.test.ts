import { describe, expect, it } from 'vitest'
import { normalizeServerFromApi } from '@/lib/server-normalize'
import {
  MULTI_CONSOLE_MAX_SERVERS,
  bulkActionDisabledReason,
  canBulkConsole,
  canBulkDelete,
  canBulkRestart,
  canBulkStart,
  canBulkStop,
  capMultiConsoleIds,
  classifyBulkTargets,
  formatBulkSummaryToast,
  pruneSelectedIds,
  bulkSummaryToastLevel,
} from '@/lib/server-bulk-actions'

function server(overrides: Record<string, unknown> = {}) {
  return normalizeServerFromApi({
    id: 'srv-1',
    name: 'Lobby',
    status: 'stopped',
    managementType: 'standalone',
    ...overrides,
  })
}

describe('server-bulk-actions eligibility', () => {
  it('allows standalone start when stopped/crashed/error', () => {
    expect(canBulkStart(server({ status: 'stopped' }))).toBe(true)
    expect(canBulkStart(server({ status: 'crashed' }))).toBe(true)
    expect(canBulkStart(server({ status: 'error' }))).toBe(true)
    expect(canBulkStart(server({ status: 'running' }))).toBe(false)
  })

  it('allows group start only when crashed/error', () => {
    expect(canBulkStart(server({ managementType: 'group', status: 'stopped' }))).toBe(false)
    expect(canBulkStart(server({ managementType: 'group', status: 'crashed' }))).toBe(true)
    expect(canBulkStart(server({ managementType: 'group', status: 'error' }))).toBe(true)
  })

  it('blocks stop for group-managed servers', () => {
    expect(canBulkStop(server({ status: 'running' }))).toBe(true)
    expect(canBulkStop(server({ managementType: 'group', status: 'running' }))).toBe(false)
    expect(canBulkStop(server({ status: 'stopped' }))).toBe(false)
  })

  it('allows restart for running standalone and group servers', () => {
    expect(canBulkRestart(server({ status: 'running' }))).toBe(true)
    expect(canBulkRestart(server({ managementType: 'group', status: 'running' }))).toBe(true)
    expect(canBulkRestart(server({ status: 'stopped' }))).toBe(false)
  })

  it('blocks delete for group-managed servers', () => {
    expect(canBulkDelete(server({ status: 'stopped' }))).toBe(true)
    expect(canBulkDelete(server({ managementType: 'group', status: 'running' }))).toBe(false)
  })

  it('allows console only when running', () => {
    expect(canBulkConsole(server({ status: 'running' }))).toBe(true)
    expect(canBulkConsole(server({ managementType: 'group', status: 'running' }))).toBe(true)
    expect(canBulkConsole(server({ status: 'stopped' }))).toBe(false)
  })

  it('blocks all actions while provisioning', () => {
    const provisioning = server({ status: 'provisioning' })
    expect(canBulkStart(provisioning)).toBe(false)
    expect(canBulkStop(provisioning)).toBe(false)
    expect(canBulkRestart(provisioning)).toBe(false)
    expect(canBulkDelete(provisioning)).toBe(false)
    expect(canBulkConsole(provisioning)).toBe(false)
  })

  it('classifies mixed stop selection with group-managed skips', () => {
    const targets = [
      server({ id: 'a', name: 'A', status: 'running', managementType: 'standalone' }),
      server({ id: 'b', name: 'B', status: 'running', managementType: 'group' }),
      server({ id: 'c', name: 'C', status: 'stopped', managementType: 'standalone' }),
    ]
    const { eligible, skipped } = classifyBulkTargets(targets, 'stop')
    expect(eligible.map((s) => s.id)).toEqual(['a'])
    expect(skipped).toHaveLength(2)
    expect(skipped.find((s) => s.server.id === 'b')?.reason).toBe('group-managed')
    expect(skipped.find((s) => s.server.id === 'c')?.reason).toBe('wrong-status')
  })

  it('formats summary toasts with skip reasons', () => {
    const message = formatBulkSummaryToast({
      action: 'restart',
      succeeded: 3,
      failed: 1,
      skipped: [
        { server: server({ id: 'g', managementType: 'group' }), reason: 'group-managed' },
        { server: server({ id: 's' }), reason: 'wrong-status' },
      ],
    })
    expect(message).toBe('Restarted 3 · failed 1 · skipped 2 (1 group-managed, 1 wrong status)')
  })

  it('explains disabled bulk buttons', () => {
    const classification = classifyBulkTargets(
      [server({ managementType: 'group', status: 'running' })],
      'stop',
    )
    expect(bulkActionDisabledReason('stop', classification)).toBe('All selected are group-managed')
  })

  it('prunes disappeared selection ids', () => {
    const next = pruneSelectedIds(new Set(['a', 'b', 'c']), ['a', 'c'])
    expect([...next].sort()).toEqual(['a', 'c'])
  })

  it('caps multi-console ids', () => {
    const ids = Array.from({ length: MULTI_CONSOLE_MAX_SERVERS + 5 }, (_, i) => `s${i}`)
    const capped = capMultiConsoleIds(ids)
    expect(capped.ids).toHaveLength(MULTI_CONSOLE_MAX_SERVERS)
    expect(capped.truncated).toBe(5)
  })

  it('picks toast severity from bulk outcome', () => {
    expect(bulkSummaryToastLevel({ succeeded: 2, failed: 0 })).toBe('success')
    expect(bulkSummaryToastLevel({ succeeded: 1, failed: 2 })).toBe('message')
    expect(bulkSummaryToastLevel({ succeeded: 0, failed: 3 })).toBe('error')
    expect(bulkSummaryToastLevel({ succeeded: 0, failed: 0 })).toBe('message')
  })
})
