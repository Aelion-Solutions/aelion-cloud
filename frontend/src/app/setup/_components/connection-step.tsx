import Link from 'next/link'
import { Button } from '@/components/ui/button'
import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert'
import { AppLoader } from '@/components/app-loader'
import { RefreshCw, CheckCircle2, AlertTriangle } from 'lucide-react'
import { SetupDocsLink } from './setup-docs'

interface ConnectionStepProps {
  checkBackendConnection: () => Promise<boolean>
  isRetrying: boolean
  setIsRetrying: (retrying: boolean) => void
  connectionError: string | null
  backendOffline: boolean
}

export function ConnectionStep(props: ConnectionStepProps) {
  const {
    checkBackendConnection,
    isRetrying,
    setIsRetrying,
    connectionError,
    backendOffline,
  } = props
  return (
    <div className="space-y-4">
      <div className="space-y-1">
        <h2 className="text-lg font-semibold tracking-tight text-foreground">Panel not ready</h2>
        <p className="text-sm text-muted-foreground">
          The panel is not ready. Start it and its dependencies, then retry.
        </p>
        <SetupDocsLink step="connection" />
      </div>

      <Alert className="border-border/80 bg-muted/20 py-2.5">
        <AlertTriangle className="h-3.5 w-3.5 text-muted-foreground" />
        <AlertDescription className="text-[11px] text-muted-foreground">
          If nothing answers, install and start the panel first (
          <Link
            href="/docs/quick-start"
            target="_blank"
            rel="noopener noreferrer"
            className="text-foreground underline-offset-2 hover:underline"
          >
            Quick Start
          </Link>
          {' '}or{' '}
          <Link
            href="/docs/deployment/docker"
            target="_blank"
            rel="noopener noreferrer"
            className="text-foreground underline-offset-2 hover:underline"
          >
            Docker
          </Link>
          ), then return to <code className="rounded-sm bg-muted/50 px-1">/setup</code>.
        </AlertDescription>
      </Alert>

      {connectionError && (
        <Alert className="border-destructive/20 bg-destructive/10 py-2.5">
          <AlertTriangle className="h-3.5 w-3.5 text-destructive" />
          <AlertDescription className="text-[11px] text-destructive/90">
            {connectionError}
          </AlertDescription>
        </Alert>
      )}

      {!backendOffline && (
        <Alert className="border-success/20 bg-success/10 py-2.5">
          <CheckCircle2 className="h-3.5 w-3.5 text-success" />
          <AlertTitle className="text-sm text-success">Ready</AlertTitle>
          <AlertDescription className="text-[11px] text-success/90">
            The panel is reachable. Continue to start configuration.
          </AlertDescription>
        </Alert>
      )}

      <Button
        variant="ghost"
        size="sm"
        onClick={async () => {
          setIsRetrying(true)
          await checkBackendConnection()
          setIsRetrying(false)
        }}
        disabled={isRetrying}
        className="h-8 w-full text-muted-foreground hover:text-foreground"
      >
        {isRetrying ? (
          <>
            <AppLoader size="sm" className="mr-1.5" />
            Checking…
          </>
        ) : (
          <>
            <RefreshCw className="mr-1.5 h-3.5 w-3.5" />
            Retry
          </>
        )}
      </Button>
    </div>
  )
}
