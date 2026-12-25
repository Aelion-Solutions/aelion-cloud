const DEBUG_SOURCE_HEADER = 'X-Debug-Source'

type MutableHeadersLike = Headers | Record<string, string> | Record<string, unknown> | undefined

function isDebugSourceEnabled(): boolean {
  return process.env.NODE_ENV !== 'production'
}

function trimEdgeDashes(value: string): string {
  let start = 0
  let end = value.length
  while (start < end && value.charCodeAt(start) === 45) {
    start++
  }
  while (end > start && value.charCodeAt(end - 1) === 45) {
    end--
  }
  return value.slice(start, end)
}

function sanitizeToken(value: string): string {
  const collapsed = value
    .toLowerCase()
    .replace(/[^a-z0-9]+/g, '-')
  return trimEdgeDashes(collapsed).slice(0, 64)
}

function normalizePathSegment(segment: string): string {
  if (!segment) return ''

  if (/^[0-9]+$/.test(segment)) {
    return 'detail'
  }

  if (/^[a-z0-9]{8,}$/i.test(segment) && /\d/.test(segment)) {
    return 'detail'
  }

  return sanitizeToken(segment)
}

export function deriveDebugSourceFromPath(pathname?: string): string {
  if (!pathname || pathname === '/') {
    return 'home-page'
  }

  const normalized = pathname
    .split('?')[0]
    .split('#')[0]
    .split('/')
    .filter(Boolean)
    .slice(0, 3)
    .map(normalizePathSegment)
    .filter(Boolean)

  if (normalized.length === 0) {
    return 'home-page'
  }

  return sanitizeToken(`${normalized.join('-')}-page`)
}

export function getDebugSourceValue(explicitSource?: string): string | undefined {
  if (!isDebugSourceEnabled()) {
    return undefined
  }

  if (explicitSource) {
    const explicit = sanitizeToken(explicitSource)
    return explicit || undefined
  }

  if (typeof window === 'undefined') {
    return undefined
  }

  return deriveDebugSourceFromPath(window.location.pathname)
}

export function createDebugHeaders(explicitSource?: string): Record<string, string> {
  const value = getDebugSourceValue(explicitSource)
  return value ? { [DEBUG_SOURCE_HEADER]: value } : {}
}

export function applyDebugSourceHeader(headers: MutableHeadersLike, explicitSource?: string): void {
  const value = getDebugSourceValue(explicitSource)
  if (!value || !headers) {
    return
  }

  if (headers instanceof Headers) {
    if (!headers.has(DEBUG_SOURCE_HEADER)) {
      headers.set(DEBUG_SOURCE_HEADER, value)
    }
    return
  }

  const existing = headers[DEBUG_SOURCE_HEADER]
  if (typeof existing === 'string' && existing.length > 0) {
    return
  }

  headers[DEBUG_SOURCE_HEADER] = value
}

export function mergeDebugHeaders(headers: HeadersInit | undefined, explicitSource?: string): Headers {
  const merged = new Headers(headers)
  applyDebugSourceHeader(merged, explicitSource)
  return merged
}

export { DEBUG_SOURCE_HEADER }