import Link from 'next/link'
import { Loader2 } from 'lucide-react'
import { StatusMark, type StatusTone } from '@/ui'
import {
  getHealthGuidance,
  getHealthLabel,
  getHealthStatusKind,
  getHealthStatusLabel,
  type HealthChecks,
  type HealthStatusKind,
} from './health-checks'

function statusToneForKind(kind: HealthStatusKind): StatusTone {
  switch (kind) {
    case 'ok':
      return 'live'
    case 'missing':
      return 'fault'
    case 'not_configured':
    case 'deferred':
      return 'neutral'
  }
}

interface WelcomeHealthStatusProps {
  checks: HealthChecks | null
  healthLoading: boolean
  healthError: string | null
}

export function WelcomeHealthStatus({
  checks,
  healthLoading,
  healthError,
}: WelcomeHealthStatusProps) {
  return (
    <section className="rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-recessed)]">
      <div className="flex items-center justify-between border-b border-[var(--ae-border-subtle)] px-3.5 py-2">
        <h3 className="text-[0.8125rem] font-medium text-[var(--ae-text-secondary)]">
          Service status
        </h3>
        {healthLoading ? (
          <span className="flex items-center gap-1.5 text-[0.75rem] text-[var(--ae-text-muted)]">
            <Loader2 size={13} strokeWidth={1.5} className="animate-spin" aria-hidden="true" />
            <span>Checking</span>
          </span>
        ) : null}
      </div>

      <div className="p-2.5">
        {healthLoading && !checks ? (
          <p className="px-1.5 py-2 text-[0.8125rem] text-[var(--ae-text-muted)]">
            Probing database and dependencies
          </p>
        ) : checks ? (
          <ul className="grid gap-1.5 sm:grid-cols-2">
            {Object.entries(checks).map(([key, check]) => {
              const kind = getHealthStatusKind(key, check)
              const guidance = getHealthGuidance(key, check)
              const tone = statusToneForKind(kind)
              return (
                <li
                  key={key}
                  className="flex flex-col gap-1 rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)] px-3 py-2"
                >
                  <div className="flex items-center justify-between gap-2">
                    <span className="min-w-0 flex-1 truncate text-[0.8125rem] font-medium text-[var(--ae-text-primary)]">
                      {getHealthLabel(key)}
                    </span>
                    <StatusMark
                      tone={tone}
                      variant="tag"
                      label={getHealthStatusLabel(kind)}
                      className="shrink-0"
                    />
                  </div>
                  {guidance ? (
                    <p className="text-[0.75rem] leading-4 text-[var(--ae-text-muted)]">
                      {guidance}
                    </p>
                  ) : null}
                </li>
              )
            })}
          </ul>
        ) : (
          <p className="px-1.5 py-2 text-[0.8125rem] text-[var(--ae-text-muted)]">
            Could not fetch service status
          </p>
        )}

        {healthError && !healthLoading ? (
          <div className="mt-2 space-y-1.5 border-t border-[var(--ae-border-subtle)] px-1.5 pt-2">
            <p className="text-[0.75rem] leading-4 text-[var(--ae-status-fault)]">{healthError}</p>
            {!checks ? (
              <p className="text-[0.75rem] leading-4 text-[var(--ae-text-muted)]">
                If nothing is listening yet, install and start the panel (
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
                ), then reload this page
              </p>
            ) : null}
          </div>
        ) : null}
      </div>
    </section>
  )
}
