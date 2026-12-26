import Link from 'next/link'
import { RefreshCw, AlertTriangle } from 'lucide-react'
import { ActionButton, InlineNotice, StatusMark } from '@/ui'
import { SetupDocsLink } from './setup-docs'

interface ConnectionStepProps {
  checkBackendConnection: () => Promise<boolean>
  isRetrying: boolean
  setIsRetrying: (retrying: boolean) => void
  connectionError: string | null
  backendOffline: boolean
}

export function ConnectionStep({
  checkBackendConnection,
  isRetrying,
  setIsRetrying,
  connectionError,
  backendOffline,
}: ConnectionStepProps) {
  return (
    <div className="space-y-4">
      <div className="space-y-1.5">
        <h2 className="text-[1.125rem] font-medium leading-6 tracking-[-0.015em] text-[var(--ae-text-primary)]">
          Panel not ready
        </h2>
        <p className="text-[0.875rem] leading-5 text-[var(--ae-text-secondary)]">
          Start the panel and its dependencies, then retry
        </p>
        <SetupDocsLink step="connection" />
      </div>

      <div className="flex items-start gap-2.5 rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-recessed)] px-3.5 py-2.5 text-[0.75rem] leading-4 text-[var(--ae-text-secondary)]">
        <AlertTriangle
          size={15}
          strokeWidth={1.5}
          className="mt-0.5 shrink-0 text-[var(--ae-text-muted)]"
          aria-hidden="true"
        />
        <p>
          If nothing answers, install and start the panel first (
          <Link
            href="/docs/quick-start"
            target="_blank"
            rel="noopener noreferrer"
            className="font-medium text-[var(--ae-accent)] underline-offset-2 hover:underline"
          >
            Quick Start
          </Link>
          {' '}or{' '}
          <Link
            href="/docs/deployment/docker"
            target="_blank"
            rel="noopener noreferrer"
            className="font-medium text-[var(--ae-accent)] underline-offset-2 hover:underline"
          >
            Docker
          </Link>
          ), then return to{' '}
          <code className="rounded-[var(--ae-radius-xs)] bg-[var(--ae-bg-surface)] px-1 py-0.5 font-mono text-[var(--ae-text-primary)]">
            /setup
          </code>
        </p>
      </div>

      {connectionError ? <InlineNotice tone="fault" title={connectionError} /> : null}

      {!backendOffline ? (
        <div
          role="status"
          className="flex flex-col gap-1 rounded-[var(--ae-radius-sm)] border border-[var(--ae-status-live)] bg-[var(--ae-status-live-soft)] px-3.5 py-2.5"
        >
          <StatusMark tone="live" label="Ready" />
          <p className="text-[0.75rem] leading-4 text-[var(--ae-status-live-soft-fg)]">
            The panel is reachable — continue to start configuration
          </p>
        </div>
      ) : null}

      <ActionButton
        variant="outline"
        size="sm"
        loading={isRetrying}
        leadingIcon={<RefreshCw size={14} strokeWidth={1.5} />}
        onClick={async () => {
          setIsRetrying(true)
          await checkBackendConnection()
          setIsRetrying(false)
        }}
        className="w-full"
      >
        {isRetrying ? 'Checking' : 'Retry'}
      </ActionButton>
    </div>
  )
}
