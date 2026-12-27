import {
  DocsAlert,
  DocsAlertDescription,
  DocsAlertTitle,
  DocsCard,
  DocsCardContent,
  DocsCardDescription,
  DocsCardHeader,
  DocsCardTitle,
  DocsCode,
  DocsTable,
  DocsTableBody,
  DocsTableCell,
  DocsTableHead,
  DocsTableHeader,
  DocsTableRow,
  DocsUrl,
} from '@/components/docs'
import { ActionButton, Tag } from '@/ui'
import { Metadata } from 'next'
import Link from 'next/link'
import {
  Activity,
  AlertTriangle,
  ArrowLeft,
  ArrowRight,
  CheckCircle2,
  Lightbulb,
  XCircle,
} from 'lucide-react'

export const metadata: Metadata = {
  title: 'Environment & Panel Readiness - Setup Guide - Aelion Cloud Documentation',
  description: 'Verify PostgreSQL and Redis connectivity in Step 1 of setup and resolve the Panel not ready screen.',
}

const preflightChecks = [
  {
    service: 'Database (PostgreSQL)',
    envVar: 'DATABASE_URL',
    required: true,
    detail: 'Must report Connected before Continue is enabled. Stores panel state and River job queues.',
  },
  {
    service: 'Redis',
    envVar: 'REDIS_URL',
    required: true,
    detail: 'Required for rate limiting, sessions, 2FA tokens, and HA locks. Verify REDIS_URL if marked Missing.',
  },
  {
    service: 'Daemon nodes',
    envVar: 'N/A during setup',
    required: false,
    detail: 'Not required during initial setup. Register your first AEmon node after signing in.',
  },
] as const

export default function BackendConnectionPage() {
  return (
    <div className="flex flex-col gap-8">
      <nav
        className="flex flex-wrap items-center gap-2 text-[0.8125rem] text-[var(--ae-text-muted)] [&_a]:transition-[color] [&_a]:hover:text-[var(--ae-text-primary)]"
        aria-label="Breadcrumb"
      >
        <Link href="/docs/setup">Setup Guide</Link>
        <span aria-hidden="true">/</span>
        <span aria-current="page" className="font-medium text-[var(--ae-text-primary)]">
          Environment &amp; Panel Readiness
        </span>
      </nav>

      <header className="flex items-start gap-3">
        <div
          className="flex h-11 w-11 shrink-0 items-center justify-center rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-elevated)] text-[var(--ae-text-secondary)]"
          aria-hidden="true"
        >
          <Activity size={20} strokeWidth={1.5} />
        </div>
        <div className="flex min-w-0 flex-col gap-1">
          <h1 className="text-[1.5rem] font-medium leading-tight tracking-[-0.015em] text-[var(--ae-text-primary)]">
            Environment &amp; Panel Readiness
          </h1>
          <p className="text-[0.875rem] leading-relaxed text-[var(--ae-text-secondary)]">
            Step 1 of the setup wizard checks that the panel can reach PostgreSQL and Redis. The wizard talks to the same origin it is served from, so there is no separate API URL to enter.
          </p>
        </div>
      </header>

      <DocsCard>
        <DocsCardHeader>
          <DocsCardTitle>Preflight Dependency Checks</DocsCardTitle>
          <DocsCardDescription>
            What Step 1 inspects via <code className="font-mono text-[var(--ae-text-primary)]">/api/health/ready</code>.
          </DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent>
          <DocsTable>
            <DocsTableHeader>
              <DocsTableRow>
                <DocsTableHead>Dependency</DocsTableHead>
                <DocsTableHead>Environment Variable</DocsTableHead>
                <DocsTableHead>Requirement</DocsTableHead>
                <DocsTableHead>Expected Behavior</DocsTableHead>
              </DocsTableRow>
            </DocsTableHeader>
            <DocsTableBody>
              {preflightChecks.map((item) => (
                <DocsTableRow key={item.service}>
                  <DocsTableCell className="font-medium text-[var(--ae-text-primary)]">
                    {item.service}
                  </DocsTableCell>
                  <DocsTableCell className="font-mono text-[var(--ae-text-primary)]">
                    {item.envVar}
                  </DocsTableCell>
                  <DocsTableCell>
                    <Tag tone={item.required ? 'live' : 'neutral'}>
                      {item.required ? 'Required' : 'After setup'}
                    </Tag>
                  </DocsTableCell>
                  <DocsTableCell>{item.detail}</DocsTableCell>
                </DocsTableRow>
              ))}
            </DocsTableBody>
          </DocsTable>
        </DocsCardContent>
      </DocsCard>

      <DocsCard>
        <DocsCardHeader>
          <DocsCardTitle>When &ldquo;Panel not ready&rdquo; Appears</DocsCardTitle>
          <DocsCardDescription>
            Shown when <code className="font-mono text-[var(--ae-text-primary)]">/api/setup/status</code> fails or times out.
          </DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent className="space-y-4">
          <div className="grid gap-3 md:grid-cols-2">
            <div className="flex items-start gap-2.5 rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-elevated)] p-3.5">
              <CheckCircle2
                size={16}
                strokeWidth={1.5}
                aria-hidden="true"
                className="mt-0.5 shrink-0 text-[var(--ae-status-live)]"
              />
              <div>
                <p className="text-[0.875rem] font-medium text-[var(--ae-status-live)]">Ready</p>
                <p className="mt-0.5 text-[0.8125rem] text-[var(--ae-text-secondary)]">
                  The panel answered and dependencies are reachable. Click Continue.
                </p>
              </div>
            </div>
            <div className="flex items-start gap-2.5 rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-elevated)] p-3.5">
              <XCircle
                size={16}
                strokeWidth={1.5}
                aria-hidden="true"
                className="mt-0.5 shrink-0 text-[var(--ae-status-fault)]"
              />
              <div>
                <p className="text-[0.875rem] font-medium text-[var(--ae-status-fault)]">Not ready</p>
                <p className="mt-0.5 text-[0.8125rem] text-[var(--ae-text-secondary)]">
                  Start the panel and PostgreSQL/Redis, then click Retry.
                </p>
              </div>
            </div>
          </div>

          <ul className="space-y-1.5 text-[0.875rem] text-[var(--ae-text-secondary)]">
            <li>• <code className="font-mono text-[var(--ae-text-primary)]">aelion-panel</code> is not running yet (or exited due to missing env vars).</li>
            <li>• PostgreSQL (<code className="font-mono text-[var(--ae-text-primary)]">DATABASE_URL</code>) or Redis (<code className="font-mono text-[var(--ae-text-primary)]">REDIS_URL</code>) is unreachable or refused auth.</li>
            <li>• Local Next.js HMR (<code className="font-mono text-[var(--ae-text-primary)]">:3000</code>) is open while <code className="font-mono text-[var(--ae-text-primary)]">yarn dev:panel</code> (<code className="font-mono text-[var(--ae-text-primary)]">:8080</code>) is stopped.</li>
            <li>• A reverse proxy is forwarding to the wrong backend port or blocking <code className="font-mono text-[var(--ae-text-primary)]">/api</code>.</li>
          </ul>
        </DocsCardContent>
      </DocsCard>

      <DocsCard>
        <DocsCardHeader>
          <DocsCardTitle>Quick Diagnostics</DocsCardTitle>
          <DocsCardDescription>Verify service state and health JSON directly on the host.</DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent className="space-y-3">
          <DocsCode
            lang="bash"
            code={`# Bare-metal systemd host
sudo systemctl status aelion-panel --no-pager
sudo journalctl -u aelion-panel -n 50 --no-pager
curl -fsS http://127.0.0.1/api/health/ready

# Docker Compose stack
docker compose -f examples/docker/docker-compose.full.yml ps
docker compose -f examples/docker/docker-compose.full.yml logs -n 50 panel`}
          />
          <DocsAlert>
            <Lightbulb size={16} strokeWidth={1.5} aria-hidden="true" />
            <DocsAlertTitle>Direct readiness check</DocsAlertTitle>
            <DocsAlertDescription>
              Open <DocsUrl variant="inline">/api/health/ready</DocsUrl> in your browser to view the raw JSON status for <code className="font-mono text-[var(--ae-text-primary)]">database</code> and <code className="font-mono text-[var(--ae-text-primary)]">redis</code>.
            </DocsAlertDescription>
          </DocsAlert>
        </DocsCardContent>
      </DocsCard>

      <DocsAlert tone="warn">
        <AlertTriangle size={16} strokeWidth={1.5} aria-hidden="true" />
        <DocsAlertTitle>Not installed yet?</DocsAlertTitle>
        <DocsAlertDescription>
          Start the stack using{' '}
          <Link href="/docs/quick-start" className="text-[var(--ae-text-primary)] underline underline-offset-2">
            Quick Start
          </Link>{' '}
          or{' '}
          <Link href="/docs/deployment/docker" className="text-[var(--ae-text-primary)] underline underline-offset-2">
            Docker deployment
          </Link>
          , then reload <code className="font-mono text-[var(--ae-text-primary)]">/setup</code>.
        </DocsAlertDescription>
      </DocsAlert>

      <div className="flex items-center justify-between gap-4 border-t border-[var(--ae-border-subtle)] pt-4">
        <ActionButton variant="ghost" asChild>
          <Link href="/docs/setup">
            <ArrowLeft size={15} strokeWidth={1.5} aria-hidden="true" />
            <span>Setup Overview</span>
          </Link>
        </ActionButton>
        <ActionButton variant="ghost" asChild>
          <Link href="/docs/setup/admin-account">
            <span>Setup Token &amp; Admin Account</span>
            <ArrowRight size={15} strokeWidth={1.5} aria-hidden="true" />
          </Link>
        </ActionButton>
      </div>
    </div>
  )
}
