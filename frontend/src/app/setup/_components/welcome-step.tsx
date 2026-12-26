import Link from 'next/link'
import { AelionLogo } from '@/components/aelion-logo'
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
      <div className="space-y-3">
        <div className="md:hidden">
          <AelionLogo size="md" variant="full" />
        </div>
        <div>
          <h2 className="text-lg font-semibold tracking-tight text-foreground">Welcome</h2>
          <p className="mt-1.5 max-w-prose text-sm leading-relaxed text-muted-foreground">
            Configure this control plane: admin access, panel branding, public origin, and security defaults.
          </p>
          <div className="mt-2 hidden md:block">
            <SetupDocsLink step="welcome" />
          </div>
        </div>
      </div>

      <WelcomeHealthStatus checks={checks} healthLoading={healthLoading} healthError={healthError} />

      <section className="rounded-sm border border-border/80 px-3 py-2.5">
        <h3 className="text-xs font-medium text-foreground">Before you continue</h3>
        <ul className="mt-2 space-y-1.5 text-[11px] leading-snug text-muted-foreground">
          <li className="flex gap-2">
            <span className="text-muted-foreground/60">·</span>
            <span>PostgreSQL must be reachable (shown above as Database).</span>
          </li>
          <li className="flex gap-2">
            <span className="text-muted-foreground/60">·</span>
            <span>Have an admin email ready; password can be auto-generated.</span>
          </li>
          <li className="flex gap-2">
            <span className="text-muted-foreground/60">·</span>
            <span>Know the public panel URL this instance will use.</span>
          </li>
          <li className="flex gap-2">
            <span className="text-muted-foreground/60">·</span>
            <span>
              Need detail? Open the{' '}
              <Link
                href="/docs/setup"
                target="_blank"
                rel="noopener noreferrer"
                className="text-foreground underline-offset-2 hover:underline"
              >
                setup guide
              </Link>
              .
            </span>
          </li>
        </ul>
      </section>
    </div>
  )
}
