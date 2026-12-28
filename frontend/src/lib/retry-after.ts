function parsePositiveSeconds(value: unknown): number | null {
  if (typeof value === 'number' && Number.isFinite(value) && value > 0) {
    return Math.ceil(value)
  }
  if (typeof value === 'string') {
    const trimmed = value.trim()
    if (!trimmed) return null
    const asNumber = Number(trimmed)
    if (Number.isFinite(asNumber) && asNumber > 0) {
      return Math.ceil(asNumber)
    }
    const asDateMs = Date.parse(trimmed)
    if (!Number.isNaN(asDateMs)) {
      const diffSec = Math.ceil((asDateMs - Date.now()) / 1000)
      if (diffSec > 0) return diffSec
    }
  }
  return null
}

function readRetryAfterHeader(headers: unknown): unknown {
  if (!headers || typeof headers !== 'object') return undefined
  if ('get' in headers && typeof (headers as { get?: unknown }).get === 'function') {
    return (headers as { get: (name: string) => unknown }).get('retry-after')
  }
  for (const [key, value] of Object.entries(headers as Record<string, unknown>)) {
    if (key.toLowerCase() === 'retry-after') {
      return value
    }
  }
  return undefined
}

export function hasRetryAfter(headers: unknown): boolean {
  return Boolean(readRetryAfterHeader(headers))
}

/** Seconds to wait before retrying, from the Retry-After header or the error payload. */
export function getRetryAfterSeconds(headers: unknown, errorPayload?: unknown): number {
  const payload = errorPayload as { retryAfter?: unknown; details?: unknown } | undefined
  const details = payload?.details as { retryAfter?: unknown } | null | undefined

  return parsePositiveSeconds(readRetryAfterHeader(headers))
    ?? parsePositiveSeconds(payload?.retryAfter)
    ?? parsePositiveSeconds(details?.retryAfter)
    ?? 60
}
