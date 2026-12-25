'use client'

import { ShieldX, ArrowLeft, Home, Copy, Check } from 'lucide-react'
import { Button } from '@/components/ui/button'
import { PanelBody, PanelFooter, PanelShell } from '@/components/shell'
import { useRouter } from 'next/navigation'
import { useState } from 'react'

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
  title = 'Access Denied',
  description = "You don't have permission to access this resource.",
  showBackButton = true,
  showDashboardButton = true,
  compact = false,
  timestamp = new Date(),
}: ForbiddenStateProps) {
  const router = useRouter()
  const [copied, setCopied] = useState(false)

  const handleCopyRef = () => {
    const refText = requestId || `ERR-${timestamp.getTime()}`
    void navigator.clipboard.writeText(refText)
    setCopied(true)
    setTimeout(() => setCopied(false), 2000)
  }

  // Generate a reference code if no requestId provided
  const referenceCode = requestId || `ERR-${timestamp.getTime().toString(36).toUpperCase()}`

  if (compact) {
    return (
      <PanelShell className="border-destructive/50 bg-destructive/5">
        <PanelBody className="flex items-center gap-3 py-3">
          <div className="flex h-9 w-9 shrink-0 items-center justify-center rounded-full bg-destructive/10">
            <ShieldX className="h-4 w-4 text-destructive" />
          </div>
          <div className="min-w-0 flex-1">
            <h3 className="text-sm font-semibold text-destructive">{title}</h3>
            <p className="text-xs text-muted-foreground">{description}</p>
            <div className="mt-1.5 flex items-center gap-2">
              <span className="text-xs text-muted-foreground">
                Ref: <code className="rounded bg-muted px-1.5 py-0.5 font-mono">{referenceCode}</code>
              </span>
              <Button
                variant="ghost"
                size="icon"
                className="h-5 w-5"
                onClick={handleCopyRef}
              >
                {copied ? (
                  <Check className="h-3 w-3 text-success" />
                ) : (
                  <Copy className="h-3 w-3 text-muted-foreground" />
                )}
              </Button>
            </div>
          </div>
          {showBackButton && (
            <Button variant="outline" size="sm" className="h-8" onClick={() => router.back()}>
              <ArrowLeft className="mr-1 h-3.5 w-3.5" />
              Back
            </Button>
          )}
        </PanelBody>
      </PanelShell>
    )
  }

  return (
    <PanelShell className="mx-auto max-w-md text-center">
      <PanelBody className="space-y-3 py-6">
        <div className="mb-1 flex justify-center">
          <div className="flex h-12 w-12 items-center justify-center rounded-full bg-destructive/10">
            <ShieldX className="h-6 w-6 text-destructive" />
          </div>
        </div>
        <div>
          <h2 className="text-lg font-semibold">{title}</h2>
          <p className="mt-1 text-xs text-muted-foreground">{description}</p>
        </div>
        {resource && (
          <p className="text-xs text-muted-foreground">
            Attempted to access: <span className="font-medium text-foreground">{resource}</span>
          </p>
        )}

        <div className="mx-auto inline-flex items-center gap-2 rounded-md bg-muted/50 px-3 py-2">
          <span className="text-xs text-muted-foreground">Reference:</span>
          <code className="font-mono text-sm">{referenceCode}</code>
          <Button
            variant="ghost"
            size="icon"
            className="h-6 w-6"
            onClick={handleCopyRef}
          >
            {copied ? (
              <Check className="h-3.5 w-3.5 text-success" />
            ) : (
              <Copy className="h-3.5 w-3.5 text-muted-foreground" />
            )}
          </Button>
        </div>

        <p className="text-xs text-muted-foreground">
          If you believe this is an error, contact your administrator with the reference code above.
        </p>
      </PanelBody>
      <PanelFooter className="justify-center gap-2">
        {showBackButton && (
          <Button variant="outline" size="sm" className="h-8" onClick={() => router.back()}>
            <ArrowLeft className="mr-1.5 h-3.5 w-3.5" />
            Go Back
          </Button>
        )}
        {showDashboardButton && (
          <Button size="sm" className="h-8" onClick={() => router.push('/dashboard')}>
            <Home className="mr-1.5 h-3.5 w-3.5" />
            Dashboard
          </Button>
        )}
      </PanelFooter>
    </PanelShell>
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
