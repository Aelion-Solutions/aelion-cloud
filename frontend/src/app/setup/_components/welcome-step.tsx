import Link from 'next/link'
import { SetupDocsLink } from './setup-docs'
import { WelcomeHealthStatus } from './welcome-health-status'
import { useWelcomeHealth } from './use-welcome-health'

interface WelcomeStepProps {
  onHealthCheck: (ready: boolean) => void
  onHealthLoading: (loading: boolean) => void
}

export function WelcomeStep({ onHealthCheck, onHealthLoading }: WelcomeStepProps) {
  const { checks, healthLoading, healthError } = useWelcomeHealth({
    onHealthCheck,
    onHealthLoading,
  })

  return (
    <div className="space-y-5">
      <div className="space-y-1.5">
        <h2 className="text-[1.125rem] font-medium leading-6 tracking-[-0.015em] text-[var(--ae-text-primary)]">
          Environment check
        </h2>
        <p className="max-w-prose text-[0.875rem] leading-5 text-[var(--ae-text-secondary)]">
          Configure admin access, panel branding, public origin, and security defaults
        </p>
        <div className="hidden pt-0.5 md:block">
          <SetupDocsLink step="welcome" />
        </div>
      </div>

      <WelcomeHealthStatus
        checks={checks}
        healthLoading={healthLoading}
        healthError={healthError}
      />

      <section className="rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-recessed)] px-4 py-3">
        <h3 className="text-[0.8125rem] font-medium text-[var(--ae-text-primary)]">
          Before you continue
        </h3>
        <ul className="mt-2 space-y-1.5 text-[0.8125rem] leading-5 text-[var(--ae-text-secondary)]">
          <li className="flex gap-2">
            <span className="text-[var(--ae-text-muted)]" aria-hidden="true">
              ·
            </span>
            <span>PostgreSQL must be reachable (shown above as Database)</span>
          </li>
          <li className="flex gap-2">
            <span className="text-[var(--ae-text-muted)]" aria-hidden="true">
              ·
            </span>
            <span>Have an admin email ready; password can be auto-generated</span>
          </li>
          <li className="flex gap-2">
            <span className="text-[var(--ae-text-muted)]" aria-hidden="true">
              ·
            </span>
            <span>Know the public panel URL this instance will advertise</span>
          </li>
          <li className="flex gap-2">
            <span className="text-[var(--ae-text-muted)]" aria-hidden="true">
              ·
            </span>
            <span>
              Reference documentation:{' '}
              <Link
                href="/docs/setup"
                target="_blank"
                rel="noopener noreferrer"
                className="font-medium text-[var(--ae-accent)] underline-offset-2 hover:underline"
              >
                setup guide
              </Link>
            </span>
          </li>
        </ul>
      </section>
    </div>
  )
}
