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

function cleanOperatorSentence(text: string): string {
  let cleaned = text.trim()
  // Remove leading apology / filler phrases
  cleaned = cleaned.replace(/^(?:sorry|oops|whoops|please note)[,:!\s]+/i, '')
  // Collapse whitespace
  cleaned = cleaned.replace(/\s+/g, ' ').trim()
  // Strip trailing punctuation (periods / exclamation marks) per Vantage copy discipline
  cleaned = cleaned.replace(/[.!]+$/, '').trim()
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

function parseConnectBracketPrefix(raw: string): { code: string; detail: string } | null {
  const match = /^\[([a-z_]+)\]\s*(.*)$/i.exec(raw.trim())
  if (!match) return null
  return {
    code: match[1].toLowerCase(),
    detail: match[2].trim(),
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
