'use client'

import { RefreshCw } from 'lucide-react'
import { cn } from '@/lib/utils'
import { ActionButton, InlineNotice } from '@/ui'

interface BackendOfflineNoticeProps {
  onRetry?: () => void
  isRetrying?: boolean
  className?: string
}

export function BackendOfflineNotice({
  onRetry,
  isRetrying = false,
  className,
}: BackendOfflineNoticeProps) {
  return (
    <InlineNotice
      tone="fault"
      title="Server unavailable"
      description="Unable to connect to the control plane — settings cannot be loaded or saved until the connection is restored"
      className={className}
      action={
        onRetry ? (
          <ActionButton
            variant="outline"
            size="sm"
            onClick={onRetry}
            disabled={isRetrying}
            leadingIcon={
              <RefreshCw
                size={14}
                strokeWidth={1.5}
                className={cn(isRetrying ? 'animate-spin' : undefined)}
              />
            }
          >
            Retry
          </ActionButton>
        ) : undefined
      }
    />
  )
}
