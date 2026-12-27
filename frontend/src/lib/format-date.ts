/**
 * Explicit-locale date, time, and duration formatters for Aelion Vantage.
 * Always pins a deterministic locale (matching the active i18n locale, defaulting to `en-US`)
 * so browser OS locales never leak into the UI unexpectedly.
 */

import { useLocaleStore } from '@/lib/i18n/store'
import { getIntlLocale } from '@/lib/i18n/types'

export const DEFAULT_LOCALE = 'en-US'

function getActiveDateLocale(): string {
  return getIntlLocale(useLocaleStore.getState().locale)
}

function resolveDateLocale(explicitLocale?: string): string {
  return explicitLocale ?? getActiveDateLocale()
}

export type DateInput = Date | string | number | null | undefined
export type TelemetryRange = '1h' | '24h' | '7d' | '30d'

export interface FormatDateOptions {
  locale?: string
  timeZone?: string
  includeYear?: boolean
}

export interface FormatTimeOptions {
  locale?: string
  timeZone?: string
  includeSeconds?: boolean
}

export interface FormatRelativeOptions {
  now?: Date | number
  locale?: string
  timeZone?: string
}

/**
 * Coerce a Date, ISO string, or Unix ms timestamp into a valid Date, or null.
 */
export function toValidDate(input: DateInput): Date | null {
  if (input === null || input === undefined || input === '') return null
  const date = input instanceof Date ? new Date(input.getTime()) : new Date(input)
  return Number.isNaN(date.getTime()) ? null : date
}

const MAX_FORMATTER_CACHE_SIZE = 128
const formatterCache = new Map<string, Intl.DateTimeFormat>()

function buildFormatter(
  locale: string,
  options: Intl.DateTimeFormatOptions,
  timeZone?: string,
): Intl.DateTimeFormat {
  const cacheKey = `${locale}|${timeZone ?? ''}|${options.month ?? ''}|${options.day ?? ''}|${options.year ?? ''}|${options.hour ?? ''}|${options.minute ?? ''}|${options.second ?? ''}|${options.hour12 ? '1' : '0'}`
  const cached = formatterCache.get(cacheKey)
  if (cached) return cached

  let formatter: Intl.DateTimeFormat
  try {
    formatter = new Intl.DateTimeFormat(locale, timeZone ? { ...options, timeZone } : options)
  } catch {
    formatter = new Intl.DateTimeFormat(DEFAULT_LOCALE, options)
  }

  if (formatterCache.size >= MAX_FORMATTER_CACHE_SIZE) {
    const oldestKey = formatterCache.keys().next().value
    if (oldestKey !== undefined) {
      formatterCache.delete(oldestKey)
    }
  }
  formatterCache.set(cacheKey, formatter)
  return formatter
}

/**
 * Format a calendar date: `Dec 20, 2026` (or `Dec 20` when includeYear is false).
 */
export function formatDate(input: DateInput, options?: FormatDateOptions): string {
  const date = toValidDate(input)
  if (!date) return '—'
  const locale = resolveDateLocale(options?.locale)
  const includeYear = options?.includeYear ?? true
  return buildFormatter(
    locale,
    {
      month: 'short',
      day: 'numeric',
      ...(includeYear ? { year: 'numeric' } : {}),
    },
    options?.timeZone,
  ).format(date)
}

/**
 * Format a 24-hour clock timestamp: `14:30` or `14:30:05`.
 */
export function formatTime(input: DateInput, options?: FormatTimeOptions): string {
  const date = toValidDate(input)
  if (!date) return '—'
  const locale = resolveDateLocale(options?.locale)
  const includeSeconds = options?.includeSeconds ?? false
  return buildFormatter(
    locale,
    {
      hour: '2-digit',
      minute: '2-digit',
      ...(includeSeconds ? { second: '2-digit' } : {}),
      hour12: false,
    },
    options?.timeZone,
  ).format(date)
}

/**
 * Format date and 24-hour time: `Dec 20, 2026, 14:30`.
 */
export function formatDateTime(input: DateInput, options?: FormatTimeOptions): string {
  const date = toValidDate(input)
  if (!date) return '—'
  const locale = resolveDateLocale(options?.locale)
  const includeSeconds = options?.includeSeconds ?? false
  return buildFormatter(
    locale,
    {
      month: 'short',
      day: 'numeric',
      year: 'numeric',
      hour: '2-digit',
      minute: '2-digit',
      ...(includeSeconds ? { second: '2-digit' } : {}),
      hour12: false,
    },
    options?.timeZone,
  ).format(date)
}

/**
 * Format telemetry chart axis ticks consistently in `en-US`:
 * - `1h` / `24h`: `14:30`
 * - `7d`: `Dec 20 00:00`
 * - `30d`: `Dec 20`
 */
export function formatChartAxisTime(
  input: DateInput,
  range: TelemetryRange = '24h',
  options?: { locale?: string; timeZone?: string },
): string {
  const date = toValidDate(input)
  if (!date) return '—'
  const locale = resolveDateLocale(options?.locale)

  if (range === '1h' || range === '24h') {
    return formatTime(date, { locale, timeZone: options?.timeZone, includeSeconds: false })
  }
  if (range === '7d') {
    const day = formatDate(date, { locale, timeZone: options?.timeZone, includeYear: false })
    const clock = formatTime(date, { locale, timeZone: options?.timeZone, includeSeconds: false })
    return `${day} ${clock}`
  }
  return formatDate(date, { locale, timeZone: options?.timeZone, includeYear: false })
}

/**
 * Format concise operator-grade relative timestamps (`just now`, `42s ago`, `5m ago`, `3h ago`, `2d ago`).
 * Falls back to `formatDate` beyond 30 days.
 */
export function formatRelativeTime(input: DateInput, options?: FormatRelativeOptions): string {
  const date = toValidDate(input)
  if (!date) return '—'

  const nowMs =
    options?.now instanceof Date
      ? options.now.getTime()
      : typeof options?.now === 'number'
        ? options.now
        : Date.now()

  const diffSec = Math.round((nowMs - date.getTime()) / 1000)
  const absSec = Math.abs(diffSec)
  const isFuture = diffSec < 0

  const resolvedLocale = resolveDateLocale(options?.locale)
  const langPrefix = resolvedLocale.toLowerCase().slice(0, 2)

  if (absSec < 10) {
    if (langPrefix === 'de') return 'gerade eben'
    if (langPrefix === 'fr') return 'à l’instant'
    return 'just now'
  }

  const wrap = (unit: string) => {
    if (langPrefix === 'de') return isFuture ? `in ${unit}` : `vor ${unit}`
    if (langPrefix === 'fr') return isFuture ? `dans ${unit}` : `il y a ${unit}`
    return isFuture ? `in ${unit}` : `${unit} ago`
  }

  if (absSec < 60) return wrap(`${absSec}s`)
  const absMin = Math.floor(absSec / 60)
  if (absMin < 60) return wrap(`${absMin}m`)
  const absHours = Math.floor(absMin / 60)
  if (absHours < 24) return wrap(`${absHours}h`)
  const absDays = Math.floor(absHours / 24)
  const dayUnit = langPrefix === 'de' ? 'T' : langPrefix === 'fr' ? 'j' : 'd'
  if (absDays <= 30) return wrap(`${absDays}${dayUnit}`)

  return formatDate(date, { locale: resolvedLocale, timeZone: options?.timeZone })
}

/**
 * Format an elapsed duration in milliseconds into compact operator units (`45s`, `3m 12s`, `2h 15m`, `4d 6h`).
 */
export function formatDuration(ms: number | null | undefined): string {
  if (ms === null || ms === undefined || !Number.isFinite(ms) || ms < 0) return '—'
  const totalSeconds = Math.floor(ms / 1000)
  if (totalSeconds < 60) return `${totalSeconds}s`

  const totalMinutes = Math.floor(totalSeconds / 60)
  const seconds = totalSeconds % 60
  if (totalMinutes < 60) {
    return seconds > 0 ? `${totalMinutes}m ${seconds}s` : `${totalMinutes}m`
  }

  const totalHours = Math.floor(totalMinutes / 60)
  const minutes = totalMinutes % 60
  if (totalHours < 24) {
    return minutes > 0 ? `${totalHours}h ${minutes}m` : `${totalHours}h`
  }

  const days = Math.floor(totalHours / 24)
  const hours = totalHours % 24
  return hours > 0 ? `${days}d ${hours}h` : `${days}d`
}
