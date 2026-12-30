import Link from 'next/link'
import { RefreshCw } from 'lucide-react'
import { ActionButton, InlineNotice } from '@/ui'
import { StepHeading } from './step-heading'

interface OfflineStepProps {
  error: string
  isRetrying: boolean
  onRetry: () => void
}

const LINK_CLASS = 'font-medium text-[var(--ae-accent)] underline-offset-2 hover:underline'

export function OfflineStep({ error, isRetrying, onRetry }: OfflineStepProps) {
  return (
    <div className="space-y-5">
      <StepHeading
        title="Waiting for the panel"
        description="This page continues by itself as soon as the panel answers."
      />

      <InlineNotice tone="warn" title={error} />

      <p className="text-[0.8125rem] leading-5 text-[var(--ae-text-secondary)]">
        A fresh start can take up to a minute. If nothing happens, check that the panel is
        installed and running, with the{' '}
        <Link
          href="/docs/quick-start"
          target="_blank"
          rel="noopener noreferrer"
          className={LINK_CLASS}
        >
          Quick Start
        </Link>{' '}
        or{' '}
        <Link
          href="/docs/deployment/docker"
          target="_blank"
          rel="noopener noreferrer"
          className={LINK_CLASS}
        >
          Docker
        </Link>{' '}
        guide.
      </p>

      <ActionButton
        variant="secondary"
        loading={isRetrying}
        leadingIcon={<RefreshCw size={15} strokeWidth={1.5} />}
        onClick={onRetry}
        className="w-full"
      >
        Try again now
      </ActionButton>
    </div>
  )
}
