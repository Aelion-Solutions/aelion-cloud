/**
 * Operator-readable error translator for Connect-RPC, Axios, and runtime errors.
 * Strips raw transport/protocol noise (`[internal] unsupported content type...`),
 * avoids apologies, and enforces zero trailing periods or exclamation marks.
 */

const CONNECT_CODE_LABELS: Record<string, string> = {
  unavailable: 'Control plane service unavailable',
  unauthenticated: 'Session expired — sign in again',
  permission_denied: 'Insufficient permissions for this action',
  not_found: 'Requested resource not found',
  deadline_exceeded: 'Request timed out before the server responded',
  resource_exhausted: 'Rate limit or capacity threshold reached',
  already_exists: 'Resource with that identifier already exists',
  failed_precondition: 'Action cannot run in the current resource state',
  aborted: 'Operation aborted due to a concurrent update',
  unimplemented: 'Operation is not supported by this daemon version',
  canceled: 'Request canceled',
  cancelled: 'Request canceled',
}

const HTTP_STATUS_LABELS: Record<number, string> = {
  400: 'Invalid request parameters',
  401: 'Session expired — sign in again',
  403: 'Insufficient permissions for this action',
  404: 'Requested resource not found',
  408: 'Request timed out before the server responded',
  409: 'Resource conflict — refresh and retry',
  413: 'Payload exceeds server upload limit',
  422: 'Validation failed for submitted fields',
  429: 'Rate limit exceeded — wait before retrying',
  500: 'Control plane encountered an internal error',
  502: 'Upstream daemon or proxy returned an invalid response',
  503: 'Control plane service temporarily unavailable',
  504: 'Upstream daemon timed out',
}

const DEFAULT_FALLBACK = 'Request failed'

interface ErrorLikeObject {
  message?: unknown
  rawMessage?: unknown
  code?: unknown
  status?: unknown
  response?: {
    status?: unknown
    data?: {
      error?: {
        message?: unknown
        code?: unknown
      }
      message?: unknown
    }
  }
}

const LEADING_FILLER_PREFIXES = ['sorry', 'oops', 'whoops', 'please note'] as const

function isFillerDelimiter(ch: string): boolean {
  return ch === ',' || ch === ':' || ch === '!' || ch.trim() === ''
}

function stripLeadingFiller(text: string): string {
  const lower = text.toLowerCase()
  for (const prefix of LEADING_FILLER_PREFIXES) {
    if (
      lower.startsWith(prefix) &&
      text.length > prefix.length &&
      isFillerDelimiter(text[prefix.length])
    ) {
      let idx = prefix.length
      while (idx < text.length && isFillerDelimiter(text[idx])) {
        idx++
      }
      return text.slice(idx)
    }
  }
  return text
}

function collapseWhitespace(text: string): string {
  let out = ''
  let pendingSpace = false
  for (let i = 0; i < text.length; i++) {
    const ch = text[i]
    if (ch.trim() === '') {
      if (out.length > 0) {
        pendingSpace = true
      }
    } else {
      if (pendingSpace) {
        out += ' '
        pendingSpace = false
      }
      out += ch
    }
  }
  return out
}

function cleanOperatorSentence(text: string): string {
  let cleaned = stripLeadingFiller(text.trim())
  cleaned = collapseWhitespace(cleaned)
  // Strip trailing periods / exclamation marks in strict O(n) time (no regex backtracking)
  let end = cleaned.length
  while (end > 0 && (cleaned[end - 1] === '.' || cleaned[end - 1] === '!')) {
    end--
  }
  cleaned = cleaned.slice(0, end).trim()
  if (!cleaned) return DEFAULT_FALLBACK
  // Capitalize first letter if lowercase
  return cleaned.charAt(0).toUpperCase() + cleaned.slice(1)
}

function translateTransportNoise(raw: string): string | null {
  const lower = raw.toLowerCase()

  if (lower.includes('unsupported content type') || lower.includes('unexpected content-type')) {
    return 'Unexpected response format from control plane'
  }
  if (lower.includes('failed to fetch') || lower.includes('network error') || lower.includes('load failed')) {
    return 'Control plane connection unavailable'
  }
  if (lower.includes('econnrefused') || lower.includes('connection refused')) {
    return 'Control plane refused the connection'
  }
  if (lower.includes('econnaborted') || lower.includes('timeout') || lower.includes('timed out')) {
    return 'Request timed out before the server responded'
  }
  if (lower.includes('unexpected token <') || lower.includes('is not valid json')) {
    return 'Control plane returned an invalid response'
  }
  if (lower.includes('cors') || lower.includes('cross-origin')) {
    return 'Request blocked by origin policy'
  }

  return null
}

function isAsciiAlphaOrUnderscore(code: number): boolean {
  return (
    (code >= 65 && code <= 90) ||
    (code >= 97 && code <= 122) ||
    code === 95
  )
}

function parseConnectBracketPrefix(raw: string): { code: string; detail: string } | null {
  const trimmed = raw.trim()
  if (!trimmed.startsWith('[')) return null
  const closeIdx = trimmed.indexOf(']')
  if (closeIdx <= 1) return null
  const codePart = trimmed.slice(1, closeIdx)
  for (let i = 0; i < codePart.length; i++) {
    if (!isAsciiAlphaOrUnderscore(codePart.charCodeAt(i))) {
      return null
    }
  }
  return {
    code: codePart.toLowerCase(),
    detail: trimmed.slice(closeIdx + 1).trim(),
  }
}

function extractRawString(error: unknown): {
  rawMessage: string | null
  httpStatus: number | null
  code: string | null
} {
  if (typeof error === 'string') {
    return { rawMessage: error, httpStatus: null, code: null }
  }

  if (error && typeof error === 'object') {
    const obj = error as ErrorLikeObject
    const httpStatus =
      typeof obj.response?.status === 'number'
        ? obj.response.status
        : typeof obj.status === 'number'
          ? obj.status
          : null

    const code =
      typeof obj.response?.data?.error?.code === 'string'
        ? obj.response.data.error.code
        : typeof obj.code === 'string'
          ? obj.code
          : null

    const apiMsg =
      typeof obj.response?.data?.error?.message === 'string'
        ? obj.response.data.error.message
        : typeof obj.response?.data?.message === 'string'
          ? obj.response.data.message
          : null

    if (apiMsg && apiMsg.trim()) {
      return { rawMessage: apiMsg, httpStatus, code }
    }

    if (typeof obj.rawMessage === 'string' && obj.rawMessage.trim()) {
      return { rawMessage: obj.rawMessage, httpStatus, code }
    }

    if (typeof obj.message === 'string' && obj.message.trim()) {
      return { rawMessage: obj.message, httpStatus, code }
    }

    return { rawMessage: null, httpStatus, code }
  }

  return { rawMessage: null, httpStatus: null, code: null }
}

/**
 * Translate any thrown error (Connect-RPC, Axios, Error, string, unknown)
 * into a concise, operator-readable sentence with zero trailing periods.
 */
export function formatError(error: unknown, fallback = DEFAULT_FALLBACK): string {
  const safeFallback = cleanOperatorSentence(fallback)
  const { rawMessage, httpStatus, code } = extractRawString(error)

  if (code === 'ECONNABORTED') {
    return 'Request timed out before the server responded'
  }
  if (code === 'ERR_NETWORK') {
    return 'Control plane connection unavailable'
  }

  if (rawMessage) {
    const noiseTranslation = translateTransportNoise(rawMessage)
    if (noiseTranslation) {
      return noiseTranslation
    }

    const connectParsed = parseConnectBracketPrefix(rawMessage)
    if (connectParsed) {
      const detailNoise = translateTransportNoise(connectParsed.detail)
      if (detailNoise) {
        return detailNoise
      }
      if (connectParsed.code === 'internal' || connectParsed.code === 'unknown') {
        if (!connectParsed.detail || /http\s+\d{3}|content[- ]type|eof|grpc/i.test(connectParsed.detail)) {
          return 'Control plane encountered an internal error'
        }
        return cleanOperatorSentence(connectParsed.detail)
      }
      if (connectParsed.detail && !/^http\s+\d{3}$/i.test(connectParsed.detail)) {
        return cleanOperatorSentence(connectParsed.detail)
      }
      if (CONNECT_CODE_LABELS[connectParsed.code]) {
        return CONNECT_CODE_LABELS[connectParsed.code]
      }
    }

    // Axios generic "Request failed with status code XXX"
    const axiosStatusMatch = /^request failed with status code (\d{3})$/i.exec(rawMessage.trim())
    if (axiosStatusMatch) {
      const status = Number.parseInt(axiosStatusMatch[1], 10)
      if (HTTP_STATUS_LABELS[status]) {
        return HTTP_STATUS_LABELS[status]
      }
    }

    return cleanOperatorSentence(rawMessage)
  }

  if (httpStatus && HTTP_STATUS_LABELS[httpStatus]) {
    return HTTP_STATUS_LABELS[httpStatus]
  }

  if (code && CONNECT_CODE_LABELS[code.toLowerCase()]) {
    return CONNECT_CODE_LABELS[code.toLowerCase()]
  }

  return safeFallback
}
