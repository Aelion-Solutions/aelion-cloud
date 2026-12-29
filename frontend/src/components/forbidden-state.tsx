'use client'

import { useEffect, useRef, useState } from 'react'
import { useRouter } from 'next/navigation'
import { ShieldX, ArrowLeft, Home, Copy, Check } from 'lucide-react'
import { ActionButton, EmptyView, Tag } from '@/ui'
import { copyText } from '@/lib/clipboard'

interface ForbiddenStateProps {
  /** The resource being accessed */
  resource?: string
  /** Request ID for support reference */
  requestId?: string
  /** Custom title */
  title?: string
  /** Custom description */
  description?: string
  /** Show back button */
  showBackButton?: boolean
  /** Show dashboard button */
  showDashboardButton?: boolean
  /** Compact mode for embedding in pages */
  compact?: boolean
  /** Timestamp of the error */
  timestamp?: Date
}

export function ForbiddenState({
  resource,
  requestId,
  title = 'Access denied',
  description = 'You do not have permission to access this resource',
  showBackButton = true,
  showDashboardButton = true,
  compact = false,
  timestamp,
}: ForbiddenStateProps) {
  const router = useRouter()
  const [copied, setCopied] = useState(false)
  const [fallbackTimestamp, setFallbackTimestamp] = useState<Date | null>(null)
  const copyTimerRef = useRef<ReturnType<typeof setTimeout> | null>(null)

  useEffect(() => {
    if (timestamp) return
    // eslint-disable-next-line react-hooks/set-state-in-effect -- Defer non-deterministic timestamp until client mount to prevent hydration mismatch
    setFallbackTimestamp((prev) => prev ?? new Date())
  }, [timestamp])

  useEffect(() => {
    return () => {
      if (copyTimerRef.current) {
        clearTimeout(copyTimerRef.current)
      }
    }
  }, [])

  const effectiveTimestamp = timestamp ?? fallbackTimestamp
  // Generate a stable base-36 reference code if no requestId provided
  const referenceCode =
    requestId ||
    (effectiveTimestamp ? `ERR-${effectiveTimestamp.getTime().toString(36).toUpperCase()}` : 'ERR-PENDING')

  const handleCopyRef = () => {
    void copyText(referenceCode).then((ok) => {
      if (!ok) return
      setCopied(true)
      if (copyTimerRef.current) {
        clearTimeout(copyTimerRef.current)
      }
      copyTimerRef.current = setTimeout(() => setCopied(false), 2000)
    })
  }

  if (compact) {
    return (
      <div
        role="alert"
        data-slot="forbidden-state-compact"
        className="flex flex-wrap items-center gap-3 rounded-[var(--ae-radius-md)] border border-[var(--ae-status-fault)] bg-[var(--ae-status-fault-soft)] px-4 py-3"
      >
        <div className="flex h-9 w-9 shrink-0 items-center justify-center rounded-[var(--ae-radius-sm)] bg-[var(--ae-bg-surface)] text-[var(--ae-status-fault)]">
          <ShieldX size={16} strokeWidth={1.5} aria-hidden="true" />
        </div>
        <div className="min-w-0 flex-1">
          <h3 className="text-[0.875rem] font-medium leading-5 text-[var(--ae-status-fault-soft-fg)]">
            {title}
          </h3>
          <p className="text-[0.75rem] leading-4 text-[var(--ae-text-secondary)]">{description}</p>
          <div className="mt-1.5 flex items-center gap-1.5">
            <span className="text-[0.75rem] text-[var(--ae-text-muted)]">Ref</span>
            <Tag tone="mono">{referenceCode}</Tag>
            <ActionButton
              variant="ghost"
              size="icon"
              aria-label="Copy reference code"
              className="h-6 w-6"
              onClick={handleCopyRef}
            >
              {copied ? (
                <Check
                  size={13}
                  strokeWidth={1.5}
                  className="text-[var(--ae-status-live)]"
                  aria-hidden="true"
                />
              ) : (
                <Copy
                  size={13}
                  strokeWidth={1.5}
                  className="text-[var(--ae-text-muted)]"
                  aria-hidden="true"
                />
              )}
            </ActionButton>
          </div>
        </div>
        {showBackButton ? (
          <ActionButton
            variant="outline"
            size="sm"
            leadingIcon={<ArrowLeft size={14} strokeWidth={1.5} />}
            onClick={() => router.back()}
          >
            Back
          </ActionButton>
        ) : null}
      </div>
    )
  }

  return (
    <div className="mx-auto w-full max-w-md">
      <EmptyView
        icon={ShieldX}
        title={title}
        description={description}
        className="border-solid border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)] px-6 py-8"
        action={
          <div className="flex w-full flex-col items-center gap-4">
            {resource ? (
              <p className="text-[0.8125rem] text-[var(--ae-text-secondary)]">
                Attempted to access{' '}
                <span className="font-medium text-[var(--ae-text-primary)]">{resource}</span>
              </p>
            ) : null}

            <div className="inline-flex items-center gap-2 rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-recessed)] px-3 py-1.5">
              <span className="text-[0.75rem] text-[var(--ae-text-muted)]">Reference</span>
              <code className="font-mono text-[0.8125rem] tabular-nums text-[var(--ae-text-primary)]">
                {referenceCode}
              </code>
              <ActionButton
                variant="ghost"
                size="icon"
                aria-label="Copy reference code"
                className="h-6 w-6"
                onClick={handleCopyRef}
              >
                {copied ? (
                  <Check
                    size={13}
                    strokeWidth={1.5}
                    className="text-[var(--ae-status-live)]"
                    aria-hidden="true"
                  />
                ) : (
                  <Copy
                    size={13}
                    strokeWidth={1.5}
                    className="text-[var(--ae-text-muted)]"
                    aria-hidden="true"
                  />
                )}
              </ActionButton>
            </div>

            <p className="max-w-xs text-[0.75rem] leading-4 text-[var(--ae-text-muted)]">
              Contact an administrator with the reference code above if you require access
            </p>

            {showBackButton || showDashboardButton ? (
              <div className="flex w-full items-center justify-center gap-2 pt-1">
                {showBackButton ? (
                  <ActionButton
                    variant="outline"
                    size="sm"
                    leadingIcon={<ArrowLeft size={14} strokeWidth={1.5} />}
                    onClick={() => router.back()}
                  >
                    Go back
                  </ActionButton>
                ) : null}
                {showDashboardButton ? (
                  <ActionButton
                    variant="primary"
                    size="sm"
                    leadingIcon={<Home size={14} strokeWidth={1.5} />}
                    onClick={() => router.push('/dashboard')}
                  >
                    Dashboard
                  </ActionButton>
                ) : null}
              </div>
            ) : null}
          </div>
        }
      />
    </div>
  )
}

/**
 * Check if an error is an HTTP status error (Axios or generic).
 */
function isHttpStatusError(error: unknown, status: number): boolean {
  if (!error || typeof error !== 'object') return false

  if ('response' in error) {
    const axiosError = error as { response?: { status?: number } }
    return axiosError.response?.status === status
  }

  if ('status' in error) {
    return (error as { status: number }).status === status
  }

  return false
}

/**
 * Check if an error is a 403 Forbidden error
 */
export function isForbiddenError(error: unknown): boolean {
  return isHttpStatusError(error, 403)
}

/**
 * Check if an error is a 404 Not Found error
 */
export function isNotFoundError(error: unknown): boolean {
  return isHttpStatusError(error, 404)
}

/**
 * Get request ID from a 403 error response
 */
export function getRequestIdFromError(error: unknown): string | undefined {
  if (!error || typeof error !== 'object') return undefined

  const axiosError = error as { response?: { data?: { error?: { requestId?: string } } } }
  return axiosError.response?.data?.error?.requestId
}
