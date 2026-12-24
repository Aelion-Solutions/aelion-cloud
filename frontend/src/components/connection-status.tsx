'use client'

import { useEffect, useRef, useCallback, useState } from 'react'
import { usePathname } from 'next/navigation'
import { useConnectionStore } from '@/stores/connection'
import { WifiOff, Wifi, AlertTriangle, RefreshCw, X, ChevronDown, ChevronUp } from 'lucide-react'
import { cn } from '@/lib/utils'
import { Button } from '@/components/ui/button'
import { config } from '@/config'
import { buildApiUrl } from '@/lib/api-url'
import { mergeDebugHeaders } from '@/lib/debug-request-source'

// Pages where we don't show the connection toast (they handle offline state themselves)
const HIDDEN_ON_PAGES = ['/login', '/setup', '/error']
const HEALTH_CHECK_EVENT_COOLDOWN_MS = 5000

function getConnectionErrorMessage(error: unknown): string {
  if (error instanceof Error) {
    return error.message
  }

  return 'Connection error'
}

export function ConnectionMonitor() {
  const { status, retryTrigger, recordFailure, recordSuccess, setStatus, setRetrying } = useConnectionStore()
  const checkTimeoutRef = useRef<NodeJS.Timeout | null>(null)
  const isCheckingRef = useRef(false)
  const lastCheckStartedAtRef = useRef(0)
  
  const checkConnection = useCallback(async (isManualRetry = false) => {
    if (isCheckingRef.current && !isManualRetry) return
    if (!config.connection.autoRetryEnabled && !isManualRetry) return

    const now = Date.now()
    if (!isManualRetry && (now - lastCheckStartedAtRef.current) < HEALTH_CHECK_EVENT_COOLDOWN_MS) {
      return
    }
    
    isCheckingRef.current = true
    lastCheckStartedAtRef.current = now
    
    try {
      const controller = new AbortController()
      const timeoutId = setTimeout(() => controller.abort(), config.connection.healthCheckTimeout)
      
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
      } else if (error instanceof Error && (error.message.includes('Failed to fetch') || error.message.includes('NetworkError'))) {
        setStatus('disconnected', 'Unable to reach server')
      } else {
        setStatus('error', getConnectionErrorMessage(error))
      }
      recordFailure()
    } finally {
      isCheckingRef.current = false
      setRetrying(false)
    }
  }, [recordFailure, recordSuccess, setStatus, setRetrying])
  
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

    // Pause polling while the tab is hidden; visibilitychange resumes it.
    if (typeof document !== 'undefined' && document.hidden) {
      return
    }
    
    const interval = 
      status === 'connected' ? config.connection.healthCheckIntervalConnected :
      status === 'error' ? config.connection.healthCheckIntervalError :
      config.connection.healthCheckIntervalDisconnected
    
    checkTimeoutRef.current = setTimeout(() => {
      void checkConnection().then(() => scheduleNextCheckRef.current())
    }, interval)
  }, [status, checkConnection, clearScheduledCheck])

  useEffect(() => {
    scheduleNextCheckRef.current = scheduleNextCheck
  }, [scheduleNextCheck])
  
  // Respond to manual retry trigger
  useEffect(() => {
    if (retryTrigger > 0) {
      clearScheduledCheck()
      void checkConnection(true).then(scheduleNextCheck)
    }
  }, [retryTrigger, checkConnection, scheduleNextCheck, clearScheduledCheck])
  
  // Initial check and setup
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
  const { status, errorMessage, consecutiveFailures, isRetrying, triggerRetry } = useConnectionStore()
  const [isDismissed, setIsDismissed] = useState(false)
  const [isExpanded, setIsExpanded] = useState(false)
  const isActiveDismissed = status === 'connected' ? false : isDismissed
  const isActiveExpanded = status === 'connected' ? false : isExpanded
  
  // Don't show on specific pages that handle offline state themselves
  const shouldHideOnPage = HIDDEN_ON_PAGES.some(page => pathname?.startsWith(page))
  
  // Don't show when connected, initial connecting, dismissed, or on excluded pages
  if (status === 'connected' || (status === 'connecting' && consecutiveFailures === 0) || isActiveDismissed || shouldHideOnPage) {
    return null
  }
  
  const isError = status === 'error'
  const isDisconnected = status === 'disconnected'
  
  return (
    <div 
      className={cn(
        'fixed bottom-16 right-4 z-50 animate-in slide-in-from-bottom-2 fade-in duration-300',
        className
      )}
    >
      <div
      className={cn(
        'rounded-lg border border-border/70 bg-card overflow-hidden',
        'min-w-[260px] max-w-[320px]',
        isError && 'border-destructive/30',
        isDisconnected && 'border-warning/30',
      )}>
        {/* Header */}
        <div className="flex items-center gap-2.5 px-3 py-2.5">
          {/* Status Icon */}
          <div className={cn(
            'flex h-7 w-7 shrink-0 items-center justify-center rounded-md',
            isError && 'bg-destructive/10',
            isDisconnected && 'bg-warning/10',
            status === 'connecting' && 'bg-primary/10',
          )}>
            {isDisconnected && <WifiOff className="h-3.5 w-3.5 text-warning" />}
            {isError && <AlertTriangle className="h-3.5 w-3.5 text-destructive" />}
            {status === 'connecting' && <RefreshCw className="h-3.5 w-3.5 animate-spin text-primary" />}
          </div>
          
          {/* Text */}
          <div className="flex-1 min-w-0">
            <p className="text-sm font-medium">
              {isError && 'Server Unreachable'}
              {isDisconnected && 'Connection Lost'}
              {status === 'connecting' && 'Reconnecting...'}
            </p>
            <p className="text-xs text-muted-foreground truncate">
              {isRetrying ? 'Checking connection...' : (
                isError ? 'Multiple connection attempts failed' :
                isDisconnected ? 'Attempting to reconnect' :
                'Please wait'
              )}
            </p>
          </div>
          
          {/* Actions */}
          <div className="flex items-center gap-1 shrink-0">
            <Button
              variant="ghost"
              size="icon"
              className="h-7 w-7"
              onClick={() => setIsExpanded(!isActiveExpanded)}
            >
              {isActiveExpanded ? (
                <ChevronDown className="h-4 w-4" />
              ) : (
                <ChevronUp className="h-4 w-4" />
              )}
            </Button>
            <Button
              variant="ghost"
              size="icon"
              className="h-7 w-7 text-muted-foreground hover:text-foreground"
              onClick={() => setIsDismissed(true)}
            >
              <X className="h-4 w-4" />
            </Button>
          </div>
        </div>
        
        {/* Expanded Content */}
        {isActiveExpanded && (
          <div className="px-4 pb-3 pt-0 border-t border-border/50">
            <div className="pt-3 space-y-3">
              {errorMessage && (
                <p className="text-xs text-muted-foreground">
                  {errorMessage}
                </p>
              )}
              
              <div className="flex items-center gap-2">
                <Button
                  size="sm"
                  variant={isError ? 'destructive' : 'default'}
                  onClick={() => triggerRetry()}
                  disabled={isRetrying}
                  className="flex-1"
                >
                  <RefreshCw className={cn('h-3.5 w-3.5 mr-1.5', isRetrying && 'animate-spin')} />
                  {isRetrying ? 'Retrying...' : 'Retry Now'}
                </Button>
              </div>
              
              <p className="text-[10px] text-muted-foreground text-center">
                Auto-retry in {isError ? '10' : '5'}s • {consecutiveFailures} failed attempt{consecutiveFailures !== 1 ? 's' : ''}
              </p>
            </div>
          </div>
        )}
        
        {/* Progress indicator */}
        {!isActiveExpanded && (isRetrying || status === 'connecting') && (
          <div className="h-0.5 bg-muted overflow-hidden">
            <div className="h-full bg-primary/50 animate-pulse" style={{ width: '100%' }} />
          </div>
        )}
      </div>
    </div>
  )
}

// Compact inline status indicator
export function ConnectionStatusIndicator({ className }: { className?: string }) {
  const { status } = useConnectionStore()
  
  // Only show when not connected
  if (status === 'connected') return null
  
  const config = {
    connecting: { icon: RefreshCw, color: 'text-primary', bg: 'bg-primary/10' },
    disconnected: { icon: WifiOff, color: 'text-warning', bg: 'bg-warning/10' },
    error: { icon: AlertTriangle, color: 'text-destructive', bg: 'bg-destructive/10' },
  }[status] || { icon: Wifi, color: 'text-muted-foreground', bg: 'bg-muted' }
  
  const Icon = config.icon
  
  return (
    <div 
      className={cn(
        'inline-flex items-center gap-1.5 px-2 py-1 rounded-full text-xs font-medium',
        config.bg,
        config.color,
        className
      )}
    >
      <Icon className={cn('h-3 w-3', status === 'connecting' && 'animate-spin')} />
      <span className="sr-only sm:not-sr-only">
        {status === 'connecting' && 'Connecting'}
        {status === 'disconnected' && 'Offline'}
        {status === 'error' && 'Error'}
      </span>
    </div>
  )
}

// Legacy export for backwards compatibility
export const ConnectionStatusBanner = ConnectionToast
