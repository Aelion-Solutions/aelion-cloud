'use client'

import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { WifiOff, RefreshCw } from 'lucide-react'

interface BackendOfflineNoticeProps {
  onRetry?: () => void
  isRetrying?: boolean
  className?: string
}

export function BackendOfflineNotice({ onRetry, isRetrying, className }: BackendOfflineNoticeProps) {
  return (
    <Alert variant="destructive" className={className}>
      <WifiOff className="h-4 w-4" />
      <AlertTitle>Server Unavailable</AlertTitle>
      <AlertDescription className="flex items-center justify-between">
        <span>
          Unable to connect to the server. Settings cannot be loaded or saved until the connection is restored.
        </span>
        {onRetry && (
          <Button 
            variant="outline" 
            size="sm" 
            onClick={onRetry}
            disabled={isRetrying}
            className="ml-4 shrink-0"
          >
            <RefreshCw className={`mr-2 h-4 w-4 ${isRetrying ? 'animate-spin' : ''}`} />
            Retry
          </Button>
        )}
      </AlertDescription>
    </Alert>
  )
}
