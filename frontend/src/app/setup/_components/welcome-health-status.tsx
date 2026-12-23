import Link from 'next/link'
import { CheckCircle2, XCircle, Loader2, MinusCircle, Circle } from 'lucide-react'
import {
  getHealthGuidance,
  getHealthLabel,
  getHealthStatusKind,
  getHealthStatusLabel,
  type HealthChecks,
  type HealthStatusKind,
} from './health-checks'
import { cn } from '@/lib/utils'

function StatusIcon({ kind }: { kind: HealthStatusKind }) {
  switch (kind) {
    case 'ok':
      return <CheckCircle2 className="h-3.5 w-3.5 shrink-0 text-success" />
    case 'missing':
      return <XCircle className="h-3.5 w-3.5 shrink-0 text-destructive" />
    case 'not_configured':
      return <MinusCircle className="h-3.5 w-3.5 shrink-0 text-muted-foreground" />
    case 'deferred':
      return <Circle className="h-3.5 w-3.5 shrink-0 text-muted-foreground" />
  }
}

function statusChipClass(kind: HealthStatusKind): string {
  switch (kind) {
    case 'ok':
      return 'bg-success/10 text-success border-success/20'
    case 'missing':
      return 'bg-destructive/10 text-destructive border-destructive/20'
    case 'not_configured':
    case 'deferred':
      return 'bg-muted text-muted-foreground border-border'
  }
}

interface WelcomeHealthStatusProps {
  checks: HealthChecks | null
  healthLoading: boolean
  healthError: string | null
}

export function WelcomeHealthStatus({ checks, healthLoading, healthError }: WelcomeHealthStatusProps) {
  return (
    <section className="rounded-sm border border-border/80 bg-muted/15">
      <div className="flex items-center justify-between border-b border-border/60 px-3 py-2">
        <h3 className="text-xs font-medium uppercase tracking-wide text-muted-foreground">
          Service status
        </h3>
        {healthLoading && (
          <span className="flex items-center gap-1.5 text-[11px] text-muted-foreground">
            <Loader2 className="h-3 w-3 animate-spin" />
            Checking…
          </span>
        )}
      </div>

      <div className="p-2">
        {healthLoading && !checks ? (
          <p className="px-1 py-2 text-xs text-muted-foreground">Probing database and dependencies…</p>
        ) : checks ? (
          <ul className="grid gap-1 sm:grid-cols-2">
            {Object.entries(checks).map(([key, check]) => {
              const kind = getHealthStatusKind(key, check)
              const guidance = getHealthGuidance(key, check)
              return (
                <li
                  key={key}
                  className="flex flex-col gap-1 rounded-sm border border-transparent px-2 py-1.5 hover:border-border/50 hover:bg-background/40"
                >
                  <div className="flex items-center gap-2">
                    <StatusIcon kind={kind} />
                    <span className="min-w-0 flex-1 truncate text-xs font-medium text-foreground">
                      {getHealthLabel(key)}
                    </span>
                    <span
                      className={cn(
                        'shrink-0 rounded-sm border px-1.5 py-0.5 text-[10px] font-medium leading-none',
                        statusChipClass(kind),
                      )}
                    >
                      {getHealthStatusLabel(kind)}
                    </span>
                  </div>
                  {guidance && (
                    <p className="pl-5 text-[11px] leading-snug text-muted-foreground">{guidance}</p>
                  )}
                </li>
              )
            })}
          </ul>
        ) : (
          <p className="px-1 py-2 text-xs text-muted-foreground">Could not fetch service status.</p>
        )}

        {healthError && !healthLoading && (
          <div className="mt-1 space-y-1.5 border-t border-border/50 px-1 pt-2">
            <p className="text-[11px] leading-snug text-destructive">{healthError}</p>
            {!checks && (
              <p className="text-[11px] leading-snug text-muted-foreground">
                If nothing is listening yet, install and start the panel (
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
                ), then reload this page.
              </p>
            )}
          </div>
        )}
      </div>
    </section>
  )
}
