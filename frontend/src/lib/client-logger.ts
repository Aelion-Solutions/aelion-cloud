import { api } from './api'
import { randomUuid } from './random-uuid'

type LogLevel = 'warn' | 'error' | 'fatal'

interface ClientLogOptions {
  level: LogLevel
  message: string
  context?: Record<string, unknown>
  stackTrace?: string
  sessionId?: string
}

// Client-side logger that sends errors to the backend
export const clientLogger = {
  warn(message: string, context?: Record<string, unknown>) {
    console.warn(message, context)
    void sendLog({ level: 'warn', message, context })
  },

  error(message: string, context?: Record<string, unknown>, error?: Error) {
    console.error(message, context, error)
    void sendLog({
      level: 'error',
      message,
      context,
      stackTrace: error?.stack,
    })
  },

  fatal(message: string, context?: Record<string, unknown>, error?: Error) {
    console.error('[FATAL]', message, context, error)
    void sendLog({
      level: 'fatal',
      message,
      context,
      stackTrace: error?.stack,
    })
  },
}

async function sendLog(options: ClientLogOptions) {
  try {
    await api.post('/api/logs/client', {
      level: options.level,
      message: options.message,
      context: {
        ...options.context,
        url: typeof window !== 'undefined' ? window.location.href : undefined,
        userAgent: typeof navigator !== 'undefined' ? navigator.userAgent : undefined,
      },
      stackTrace: options.stackTrace,
      sessionId: getSessionId(),
    })
  } catch (err) {
    // Silently fail to avoid infinite loops
    console.error('Failed to send client log:', err)
  }
}

function getSessionId(): string {
  if (typeof window === 'undefined') return ''
  
  let sessionId = sessionStorage.getItem('aelion_session_id')
  if (!sessionId) {
    sessionId = randomUuid()
    sessionStorage.setItem('aelion_session_id', sessionId)
  }
  return sessionId
}

// Check if an error should be logged (filter out expected errors)
function shouldLogError(error: unknown): boolean {
  // Check for Axios errors with expected status codes
  if (error && typeof error === 'object') {
    const axiosError = error as { response?: { status?: number }; code?: string; message?: string }
    
    // Network errors when backend is offline - expected
    if (axiosError.code === 'ERR_NETWORK' || axiosError.code === 'ECONNREFUSED') {
      return false
    }
    
    // Auth errors - handled by interceptor
    if (axiosError.response?.status === 401) {
      return false
    }
    
    // Rate limiting - already shows toast
    if (axiosError.response?.status === 429) {
      return false
    }
    
    // Cancelled requests
    if (axiosError.code === 'ERR_CANCELED') {
      return false
    }

    // Chunk load failures - handled by error boundary
    if (axiosError.message?.includes('Loading chunk') || axiosError.message?.includes('ChunkLoadError')) {
      return false
    }
  }
  
  return true
}

// Global error handler
export function setupGlobalErrorHandler() {
  if (typeof window === 'undefined') return

  // Unhandled errors
  window.addEventListener('error', (event) => {
    // Skip chunk loading errors - they're handled by error boundary
    if (event.message?.includes('Loading chunk') || event.message?.includes('ChunkLoadError')) {
      return
    }
    
    if (!shouldLogError(event.error)) {
      return
    }
    
    clientLogger.error(
      `Unhandled error: ${event.message}`,
      {
        filename: event.filename,
        lineno: event.lineno,
        colno: event.colno,
      },
      event.error
    )
  })

  // Unhandled promise rejections
  window.addEventListener('unhandledrejection', (event) => {
    if (!shouldLogError(event.reason)) {
      return
    }
    
    const error = event.reason instanceof Error ? event.reason : new Error(String(event.reason))
    clientLogger.error(
      `Unhandled promise rejection: ${error.message}`,
      { reason: String(event.reason) },
      error
    )
  })
}
