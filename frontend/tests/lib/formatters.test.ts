import { describe, expect, it } from 'vitest'
import {
  DEFAULT_LOCALE,
  formatChartAxisTime,
  formatDate,
  formatDateTime,
  formatDuration,
  formatRelativeTime,
  formatTime,
  toValidDate,
} from '@/lib/format-date'
import {
  formatBytes,
  formatBytesRatio,
  formatMemoryMiB,
  formatMemoryRatio,
  formatPercent,
} from '@/lib/format-memory'
import { formatError } from '@/lib/format-error'

describe('format-date', () => {
  const sampleIso = '2026-12-20T14:30:05Z'

  it('pins explicit en-US locale so German month/clock formatting never leaks', () => {
    expect(DEFAULT_LOCALE).toBe('en-US')
    expect(formatDate(sampleIso, { timeZone: 'UTC' })).toBe('Dec 20, 2026')
    expect(formatDate(sampleIso, { timeZone: 'UTC', includeYear: false })).toBe('Dec 20')
    expect(formatTime(sampleIso, { timeZone: 'UTC' })).toBe('14:30')
    expect(formatTime(sampleIso, { timeZone: 'UTC', includeSeconds: true })).toBe('14:30:05')
    expect(formatDateTime(sampleIso, { timeZone: 'UTC' })).toBe('Dec 20, 2026, 14:30')
    expect(formatDateTime(sampleIso, { timeZone: 'UTC', includeSeconds: true })).toBe(
      'Dec 20, 2026, 14:30:05',
    )
    expect(formatDate(sampleIso, { timeZone: 'UTC' })).not.toMatch(/Dez|Uhr/)
  })

  it('formats telemetry chart axes across 1h, 24h, 7d, and 30d ranges', () => {
    expect(formatChartAxisTime(sampleIso, '1h', { timeZone: 'UTC' })).toBe('14:30')
    expect(formatChartAxisTime(sampleIso, '24h', { timeZone: 'UTC' })).toBe('14:30')
    expect(formatChartAxisTime(sampleIso, '7d', { timeZone: 'UTC' })).toBe('Dec 20 14:30')
    expect(formatChartAxisTime(sampleIso, '30d', { timeZone: 'UTC' })).toBe('Dec 20')
  })

  it('formats relative times (past, future, and >30d fallback) and durations cleanly', () => {
    const now = new Date('2026-12-20T14:30:00Z')
    expect(formatRelativeTime(new Date('2026-12-20T14:29:55Z'), { now })).toBe('just now')
    expect(formatRelativeTime(new Date('2026-12-20T14:29:18Z'), { now })).toBe('42s ago')
    expect(formatRelativeTime(new Date('2026-12-20T14:25:00Z'), { now })).toBe('5m ago')
    expect(formatRelativeTime(new Date('2026-12-20T11:30:00Z'), { now })).toBe('3h ago')
    expect(formatRelativeTime(new Date('2026-12-18T14:30:00Z'), { now })).toBe('2d ago')
    expect(formatRelativeTime(new Date('2026-12-20T14:35:00Z'), { now })).toBe('in 5m')
    expect(
      formatRelativeTime(new Date('2026-10-01T14:30:00Z'), { now, timeZone: 'UTC' }),
    ).toBe('Oct 1, 2026')

    expect(formatDuration(0)).toBe('0s')
    expect(formatDuration(45_000)).toBe('45s')
    expect(formatDuration(192_000)).toBe('3m 12s')
    expect(formatDuration(180_000)).toBe('3m')
    expect(formatDuration(8_100_000)).toBe('2h 15m')
    expect(formatDuration(7_200_000)).toBe('2h')
    expect(formatDuration(367_200_000)).toBe('4d 6h')
    expect(formatDuration(86_400_000)).toBe('1d')
    expect(formatDuration(-10)).toBe('—')
  })

  it('returns em-dash fallback for invalid dates and handles invalid timeZone gracefully', () => {
    expect(toValidDate(null)).toBeNull()
    expect(toValidDate('')).toBeNull()
    expect(toValidDate('not-a-date')).toBeNull()
    expect(formatDate(undefined)).toBe('—')
    expect(formatTime('invalid')).toBe('—')
    expect(formatDateTime(null)).toBe('—')
    expect(formatChartAxisTime(null, '24h')).toBe('—')
    expect(formatRelativeTime(undefined)).toBe('—')
    expect(formatDate(sampleIso, { timeZone: 'Invalid/Zone' })).toMatch(/Dec 20, 2026/)
  })
})

describe('format-memory', () => {
  it('formats bytes consistently in binary IEC units', () => {
    expect(formatBytes(0)).toBe('0 B')
    expect(formatBytes(512)).toBe('512 B')
    expect(formatBytes(1024)).toBe('1 KiB')
    expect(formatBytes(256 * 1024 * 1024)).toBe('256 MiB')
    expect(formatBytes(4 * 1024 * 1024 * 1024)).toBe('4.0 GiB')
    expect(formatBytes(1.5 * 1024 ** 4)).toBe('1.5 TiB')
    expect(formatBytes(-1)).toBe('—')
    expect(formatBytes(null)).toBe('—')
  })

  it('formats MiB values and used/total ratios with matching tabular units', () => {
    expect(formatMemoryMiB(512)).toBe('512 MiB')
    expect(formatMemoryMiB(2048)).toBe('2.0 GiB')
    expect(formatMemoryMiB(1536)).toBe('1.5 GiB')
    expect(formatMemoryMiB(2048, { forceUnit: 'MiB' })).toBe('2048 MiB')
    expect(formatMemoryMiB(512, { forceUnit: 'GiB' })).toBe('0.5 GiB')
    expect(formatMemoryMiB(undefined)).toBe('—')

    expect(formatMemoryRatio(1843, 4096)).toBe('1.8 / 4.0 GiB')
    expect(formatMemoryRatio(512, 768)).toBe('512 / 768 MiB')
    expect(formatMemoryRatio(-1, 4096)).toBe('—')

    expect(formatBytesRatio(0, 0)).toBe('0 / 0 B')
    expect(formatBytesRatio(512, 1000)).toBe('512 / 1000 B')
    expect(formatBytesRatio(256 * 1024 ** 2, 512 * 1024 ** 2)).toBe('256 / 512 MiB')
    expect(formatBytesRatio(36 * 1024 ** 3, 84 * 1024 ** 3)).toBe('36.0 / 84.0 GiB')
    expect(formatBytesRatio(null, 1024)).toBe('—')
  })

  it('formats clamped percentages cleanly', () => {
    expect(formatPercent(36, 84)).toBe('42.9%')
    expect(formatPercent(120, 100)).toBe('100.0%')
    expect(formatPercent(5, 0)).toBe('0.0%')
    expect(formatPercent(46.12)).toBe('46.1%')
    expect(formatPercent(undefined)).toBe('—')
  })
})

describe('format-error', () => {
  it('translates raw Connect-RPC and transport noise into calm operator copy without trailing periods', () => {
    expect(formatError(new Error('[internal] unsupported content type "text/plain"'))).toBe(
      'Unexpected response format from control plane',
    )
    expect(formatError(new Error('[unavailable] HTTP 503'))).toBe(
      'Control plane service unavailable',
    )
    expect(formatError(new Error('[permission_denied] missing servers.execute'))).toBe(
      'Missing servers.execute',
    )
    expect(formatError(new Error('[internal] HTTP 500'))).toBe(
      'Control plane encountered an internal error',
    )
    expect(formatError(new Error('[internal] node eu-central-01 offline.'))).toBe(
      'Node eu-central-01 offline',
    )
    expect(formatError(new Error('TypeError: Failed to fetch'))).toBe(
      'Control plane connection unavailable',
    )
    expect(formatError({ code: 'ECONNABORTED', message: 'timeout of 10000ms exceeded' })).toBe(
      'Request timed out before the server responded',
    )
    expect(formatError({ code: 'ERR_NETWORK' })).toBe('Control plane connection unavailable')
    expect(formatError(new Error('connect ECONNREFUSED 127.0.0.1:8080'))).toBe(
      'Control plane refused the connection',
    )
    expect(formatError(new Error('Unexpected token < in JSON at position 0'))).toBe(
      'Control plane returned an invalid response',
    )
  })

  it('translates Axios responses, status codes, apologies, and unknown inputs with zero trailing punctuation', () => {
    expect(
      formatError({
        response: { status: 403, data: { error: { message: 'Sorry, access denied!' } } },
      }),
    ).toBe('Access denied')

    expect(formatError({ message: 'Request failed with status code 502' })).toBe(
      'Upstream daemon or proxy returned an invalid response',
    )

    expect(formatError({ response: { status: 429 } })).toBe(
      'Rate limit exceeded — wait before retrying',
    )

    expect(formatError({ code: 'not_found' })).toBe('Requested resource not found')
    expect(formatError('server already draining.')).toBe('Server already draining')
    expect(formatError(null, 'Unable to load servers.')).toBe('Unable to load servers')
    // Linear O(n) edge cases (long trailing punctuation, malformed brackets, empty filler)
    expect(formatError(`bad input${'.!'.repeat(2000)}`)).toBe('Bad input')
    expect(formatError('Sorry!')).toBe('Request failed')
    expect(formatError('[] empty brackets')).toBe('[] empty brackets')
    expect(formatError('[not-valid-code] keep raw')).toBe('[not-valid-code] keep raw')
    expect(formatError('  multiple   spaces \t here  ')).toBe('Multiple spaces here')
  })
})
