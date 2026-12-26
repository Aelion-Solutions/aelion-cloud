'use client'

import { useEffect, useRef, useCallback, useState } from 'react'
import { usePathname } from 'next/navigation'
import { useConnectionStore } from '@/stores/connection'
import { WifiOff, Wifi, AlertTriangle, RefreshCw, X, ChevronDown, ChevronUp } from 'lucide-react'
import { cn } from '@/lib/utils'
import { ActionButton, StatusMark } from '@/ui'
import { config } from '@/config'
import { buildApiUrl } from '@/lib/api-url'
import { mergeDebugHeaders } from '@/lib/debug-request-source'

const HIDDEN_ON_PAGES = ['/login', '/setup', '/error']
const HEALTH_CHECK_EVENT_COOLDOWN_MS = 5000

function getConnectionErrorMessage(error: unknown): string {
  if (error instanceof Error) {
    return error.message
  }

  return 'Connection error'
}

export function ConnectionMonitor() {
  const { status, retryTrigger, recordFailure, recordSuccess, setStatus, setRetrying } =
    useConnectionStore()
  const checkTimeoutRef = useRef<NodeJS.Timeout | null>(null)
  const isCheckingRef = useRef(false)
  const lastCheckStartedAtRef = useRef(0)

  const checkConnection = useCallback(
    async (isManualRetry = false) => {
      if (isCheckingRef.current && !isManualRetry) return
      if (!config.connection.autoRetryEnabled && !isManualRetry) return

      const now = Date.now()
      if (!isManualRetry && now - lastCheckStartedAtRef.current < HEALTH_CHECK_EVENT_COOLDOWN_MS) {
        return
      }

      isCheckingRef.current = true
      lastCheckStartedAtRef.current = now

      try {
        const controller = new AbortController()
        const timeoutId = setTimeout(
          () => controller.abort(),
          config.connection.healthCheckTimeout,
        )

        const response = await fetch(buildApiUrl('/api/health/live'), {
          method: 'GET',
          signal: controller.signal,
          cache: 'no-store',
          headers: mergeDebugHeaders(undefined, 'connection-monitor'),
        })

        clearTimeout(timeoutId)

        if (response.ok) {
          recordSuccess()
        } else {
          recordFailure()
        }
      } catch (error: unknown) {
        if (document.hidden) {
          return
        }
        if (error instanceof Error && error.name === 'AbortError') {
          setStatus('disconnected', 'Connection timeout')
        } else if (
          error instanceof Error &&
          (error.message.includes('Failed to fetch') || error.message.includes('NetworkError'))
        ) {
          setStatus('disconnected', 'Unable to reach server')
        } else {
          setStatus('error', getConnectionErrorMessage(error))
        }
        recordFailure()
      } finally {
        isCheckingRef.current = false
        setRetrying(false)
      }
    },
    [recordFailure, recordSuccess, setStatus, setRetrying],
  )

  const clearScheduledCheck = useCallback(() => {
    if (checkTimeoutRef.current) {
      clearTimeout(checkTimeoutRef.current)
      checkTimeoutRef.current = null
    }
  }, [])

  const scheduleNextCheckRef = useRef<() => void>(() => {})

  const scheduleNextCheck = useCallback(() => {
    clearScheduledCheck()

    if (!config.connection.autoRetryEnabled) return

    if (typeof document !== 'undefined' && document.hidden) {
      return
    }

    const interval =
      status === 'connected'
        ? config.connection.healthCheckIntervalConnected
        : status === 'error'
          ? config.connection.healthCheckIntervalError
          : config.connection.healthCheckIntervalDisconnected

    checkTimeoutRef.current = setTimeout(() => {
      void checkConnection().then(() => scheduleNextCheckRef.current())
    }, interval)
  }, [status, checkConnection, clearScheduledCheck])

  useEffect(() => {
    scheduleNextCheckRef.current = scheduleNextCheck
  }, [scheduleNextCheck])

  useEffect(() => {
    if (retryTrigger > 0) {
      clearScheduledCheck()
      void checkConnection(true).then(scheduleNextCheck)
    }
  }, [retryTrigger, checkConnection, scheduleNextCheck, clearScheduledCheck])

  useEffect(() => {
    void checkConnection().then(scheduleNextCheck)

    const handleFocus = () => {
      if (!document.hidden) {
        void checkConnection()
      }
    }
    const handleOnline = () => {
      void checkConnection().then(scheduleNextCheck)
    }
    const handleVisibility = () => {
      if (document.hidden) {
        clearScheduledCheck()
        return
      }
      void checkConnection().then(scheduleNextCheck)
    }

    window.addEventListener('focus', handleFocus)
    window.addEventListener('online', handleOnline)
    document.addEventListener('visibilitychange', handleVisibility)

    return () => {
      clearScheduledCheck()
      window.removeEventListener('focus', handleFocus)
      window.removeEventListener('online', handleOnline)
      document.removeEventListener('visibilitychange', handleVisibility)
    }
  }, [checkConnection, scheduleNextCheck, clearScheduledCheck])

  return null
}

interface ConnectionToastProps {
  className?: string
}

export function ConnectionToast({ className }: ConnectionToastProps) {
  const pathname = usePathname()
  const { status, errorMessage, consecutiveFailures, isRetrying, triggerRetry } =
    useConnectionStore()
  const [isDismissed, setIsDismissed] = useState(false)
  const [isExpanded, setIsExpanded] = useState(false)
  const isActiveDismissed = status === 'connected' ? false : isDismissed
  const isActiveExpanded = status === 'connected' ? false : isExpanded

  const shouldHideOnPage = HIDDEN_ON_PAGES.some((page) => pathname?.startsWith(page))

  if (
    status === 'connected' ||
    (status === 'connecting' && consecutiveFailures === 0) ||
    isActiveDismissed ||
    shouldHideOnPage
  ) {
    return null
  }

  const isError = status === 'error'
  const isDisconnected = status === 'disconnected'

  return (
    <div
      role="status"
      data-slot="connection-toast"
      className={cn('fixed bottom-16 right-4 z-50', className)}
    >
      <div
        className={cn(
          'min-w-[260px] max-w-[320px] overflow-hidden rounded-[var(--ae-radius-md)] border bg-[var(--ae-bg-overlay)] text-[var(--ae-text-primary)] shadow-lg',
          isError
            ? 'border-[var(--ae-status-fault)]'
            : isDisconnected
              ? 'border-[var(--ae-status-warn)]'
              : 'border-[var(--ae-border-control)]',
        )}
      >
        <div className="flex items-center gap-2.5 px-3 py-2.5">
          <div
            className={cn(
              'flex h-7 w-7 shrink-0 items-center justify-center rounded-[var(--ae-radius-sm)]',
              isError && 'bg-[var(--ae-status-fault-soft)] text-[var(--ae-status-fault)]',
              isDisconnected && 'bg-[var(--ae-status-warn-soft)] text-[var(--ae-status-warn)]',
              status === 'connecting' &&
                'bg-[var(--ae-status-active-soft)] text-[var(--ae-status-active)]',
            )}
          >
            {isDisconnected ? <WifiOff size={15} strokeWidth={1.5} aria-hidden="true" /> : null}
            {isError ? <AlertTriangle size={15} strokeWidth={1.5} aria-hidden="true" /> : null}
            {status === 'connecting' ? (
              <RefreshCw size={15} strokeWidth={1.5} className="animate-spin" aria-hidden="true" />
            ) : null}
          </div>

          <div className="min-w-0 flex-1">
            <p className="text-[0.875rem] font-medium text-[var(--ae-text-primary)]">
              {isError && 'Server Unreachable'}
              {isDisconnected && 'Connection Lost'}
              {status === 'connecting' && 'Reconnecting'}
            </p>
            <p className="truncate text-[0.75rem] text-[var(--ae-text-secondary)]">
              {isRetrying
                ? 'Checking connection'
                : isError
                  ? 'Multiple connection attempts failed'
                  : isDisconnected
                    ? 'Attempting to reconnect'
                    : 'Please wait'}
            </p>
          </div>

          <div className="flex shrink-0 items-center gap-1">
            <ActionButton
              variant="ghost"
              size="icon"
              className="h-7 w-7"
              aria-label={isActiveExpanded ? 'Collapse connection details' : 'Expand connection details'}
              onClick={() => setIsExpanded(!isActiveExpanded)}
            >
              {isActiveExpanded ? (
                <ChevronDown size={15} strokeWidth={1.5} aria-hidden="true" />
              ) : (
                <ChevronUp size={15} strokeWidth={1.5} aria-hidden="true" />
              )}
            </ActionButton>
            <ActionButton
              variant="ghost"
              size="icon"
              className="h-7 w-7"
              aria-label="Dismiss connection notice"
              onClick={() => setIsDismissed(true)}
            >
              <X size={15} strokeWidth={1.5} aria-hidden="true" />
            </ActionButton>
          </div>
        </div>

        {isActiveExpanded ? (
          <div className="border-t border-[var(--ae-border-subtle)] px-4 pb-3 pt-3">
            <div className="space-y-3">
              {errorMessage ? (
                <p className="text-[0.75rem] text-[var(--ae-text-secondary)]">{errorMessage}</p>
              ) : null}

              <ActionButton
                size="sm"
                variant={isError ? 'danger-outline' : 'primary'}
                onClick={() => triggerRetry()}
                disabled={isRetrying}
                leadingIcon={
                  <RefreshCw
                    size={14}
                    strokeWidth={1.5}
                    className={cn(isRetrying && 'animate-spin')}
                  />
                }
                className="w-full"
              >
                {isRetrying ? 'Retrying' : 'Retry Now'}
              </ActionButton>

              <p className="text-center font-mono text-[0.75rem] tabular-nums text-[var(--ae-text-muted)]">
                Auto-retry in {isError ? '10' : '5'}s · {consecutiveFailures} failed attempt
                {consecutiveFailures !== 1 ? 's' : ''}
              </p>
            </div>
          </div>
        ) : null}

        {!isActiveExpanded && (isRetrying || status === 'connecting') ? (
          <div className="h-0.5 overflow-hidden bg-[var(--ae-bg-recessed)]">
            <div className="h-full w-full animate-pulse bg-[var(--ae-accent)]" />
          </div>
        ) : null}
      </div>
    </div>
  )
}

export function ConnectionStatusIndicator({ className }: { className?: string }) {
  const { status } = useConnectionStore()

  if (status === 'connected') return null

  if (status === 'connecting') {
    return <StatusMark tone="active" variant="tag" label="Connecting" className={className} />
  }
  if (status === 'disconnected') {
    return <StatusMark tone="warn" variant="tag" label="Offline" className={className} />
  }
  if (status === 'error') {
    return <StatusMark tone="fault" variant="tag" label="Error" className={className} />
  }

  return (
    <span className={cn('inline-flex items-center gap-1.5 text-[0.75rem] text-[var(--ae-text-muted)]', className)}>
      <Wifi size={12} strokeWidth={1.5} aria-hidden="true" />
    </span>
  )
}
