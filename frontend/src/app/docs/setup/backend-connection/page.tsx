import { DocsAlert, DocsAlertDescription, DocsAlertTitle, DocsUrl } from '@/components/docs'
import { ActionButton } from '@/ui'
import { Metadata } from 'next'
import Link from 'next/link'
import {
  Globe,
  AlertTriangle,
  Lightbulb,
  ArrowLeft,
  ArrowRight,
  CheckCircle2,
  XCircle,
} from 'lucide-react'

export const metadata: Metadata = {
  title: 'Panel Not Ready - Setup Guide - Aelion Cloud Documentation',
  description: 'What to do when the setup wizard cannot reach the panel',
}

export default function BackendConnectionPage() {
  return (
    <div className="flex flex-col gap-8">
      <nav className="flex flex-wrap items-center gap-2 text-[0.8125rem] text-[var(--ae-text-muted)] [&_a]:transition-[color] [&_a]:hover:text-[var(--ae-text-primary)] [&_[aria-current='page']]:font-medium [&_[aria-current='page']]:text-[var(--ae-text-primary)]" aria-label="Breadcrumb">
        <Link href="/docs/setup">Setup Guide</Link>
        <span>/</span>
        <span aria-current="page">Panel Not Ready</span>
      </nav>

      <header className="flex items-center gap-3">
        <div className="flex h-11 w-11 shrink-0 items-center justify-center rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-elevated)] text-[var(--ae-text-secondary)]" aria-hidden>
          <Globe strokeWidth={1.5} className="text-[var(--ae-text-secondary)]" />
        </div>
        <div className="flex min-w-0 flex-col gap-1 [&_h1]:text-[1.5rem] [&_h1]:font-medium [&_h1]:leading-tight [&_h1]:tracking-[-0.015em] [&_h1]:text-[var(--ae-text-primary)] [&_p]:text-[0.875rem] [&_p]:text-[var(--ae-text-secondary)]">
          <h1>Panel not ready</h1>
          <p>Start the panel and its dependencies, then retry</p>
        </div>
      </header>

      <p className="text-[1rem] leading-relaxed text-[var(--ae-text-secondary)]">
        The setup wizard talks to the same origin it is served from. There is no separate API URL
        to configure. If this overlay appears, the panel process or its dependencies are not ready.
      </p>

      <div className="flex flex-col gap-6">
        <DocsAlert className="bg-[var(--ae-bg-elevated)] border-[var(--ae-border-subtle)] mb-6">
          <AlertTriangle strokeWidth={1.5} className="h-4 w-4 text-[var(--ae-status-warn)]" />
          <DocsAlertTitle className="text-[var(--ae-status-warn)]">Panel not installed yet?</DocsAlertTitle>
          <DocsAlertDescription className="text-[var(--ae-text-secondary)]">
            <p>
              Install and start the stack first (
              <Link href="/docs/quick-start" className="text-[var(--ae-text-primary)] underline-offset-2 hover:text-[var(--ae-text-primary)] hover:underline">
                Quick Start
              </Link>
              {' '}or{' '}
              <Link href="/docs/deployment/docker" className="text-[var(--ae-text-primary)] underline-offset-2 hover:text-[var(--ae-text-primary)] hover:underline">
                Docker deployment
              </Link>
              ), then open <code className="bg-[var(--ae-bg-elevated)] text-[var(--ae-text-primary)] px-1 rounded">/setup</code> again.
            </p>
          </DocsAlertDescription>
        </DocsAlert>

        <h2 className="text-[1.125rem] font-medium leading-tight text-[var(--ae-text-primary)]">When This Overlay Appears</h2>
        <p className="text-[var(--ae-text-primary)]">
          The wizard shows this screen when <code className="bg-[var(--ae-bg-elevated)] text-[var(--ae-text-primary)] px-2 py-0.5 rounded">/api/setup/status</code> does not answer:
        </p>
        <ul className="text-[var(--ae-text-primary)] space-y-2">
          <li>• The panel process is not running</li>
          <li>• PostgreSQL or Redis is not reachable</li>
          <li>• Local dashboard HMR is open on <code className="bg-[var(--ae-bg-elevated)] text-[var(--ae-text-primary)] px-2 py-0.5 rounded">:3000</code> before <code className="bg-[var(--ae-bg-elevated)] text-[var(--ae-text-primary)] px-2 py-0.5 rounded">yarn dev:backend</code> is up</li>
        </ul>

        <h2 className="text-[1.125rem] font-medium leading-tight text-[var(--ae-text-primary)]">Status</h2>

        <div className="space-y-3">
          <div className="flex items-center gap-3 p-3 rounded-lg bg-[var(--ae-bg-elevated)] border border-[var(--ae-border-subtle)]">
            <CheckCircle2 strokeWidth={1.5} className="h-5 w-5 text-[var(--ae-status-live)]" />
            <div>
              <p className="font-medium text-[var(--ae-status-live)]">Ready</p>
              <p className="text-sm text-[var(--ae-text-secondary)]">The panel answered. Continue with setup.</p>
            </div>
          </div>

          <div className="flex items-center gap-3 p-3 rounded-lg bg-[var(--ae-bg-elevated)] border border-[var(--ae-border-subtle)]">
            <XCircle strokeWidth={1.5} className="h-5 w-5 text-[var(--ae-status-fault)]" />
            <div>
              <p className="font-medium text-[var(--ae-status-fault)]">Not ready</p>
              <p className="text-sm text-[var(--ae-text-secondary)]">Start the panel and its dependencies, then retry.</p>
            </div>
          </div>
        </div>

        <DocsAlert className="bg-[var(--ae-bg-elevated)] border-[var(--ae-border-subtle)] mt-6">
          <AlertTriangle strokeWidth={1.5} className="h-4 w-4 text-[var(--ae-status-warn)]" />
          <DocsAlertTitle className="text-[var(--ae-status-warn)]">Troubleshooting</DocsAlertTitle>
          <DocsAlertDescription className="text-[var(--ae-text-secondary)]">
            <ul className="mt-2 space-y-1">
              <li>• Confirm the panel (and PostgreSQL) were started</li>
              <li>• Check that the port is not blocked by a firewall</li>
              <li>• For HTTPS, ensure TLS certificates are valid</li>
              <li>• During local HMR, start <code className="bg-[var(--ae-bg-elevated)] text-[var(--ae-text-primary)] px-1 rounded">yarn dev:backend</code> on :8080</li>
            </ul>
          </DocsAlertDescription>
        </DocsAlert>

        <DocsAlert className="bg-[var(--ae-bg-elevated)] border-[var(--ae-border-subtle)]">
          <Lightbulb strokeWidth={1.5} className="h-4 w-4 text-[var(--ae-text-primary)]" />
          <DocsAlertTitle className="text-[var(--ae-text-primary)]">Tip</DocsAlertTitle>
          <DocsAlertDescription className="text-[var(--ae-text-secondary)]">
            You can test readiness by visiting <DocsUrl variant="inline">/api/health/ready</DocsUrl>
            {' '}in your browser. A healthy panel returns JSON with status information.
          </DocsAlertDescription>
        </DocsAlert>
      </div>

      <div className="flex flex-col gap-8r">
        <Link href="/docs/setup">
          <ActionButton variant="ghost" className="text-[var(--ae-text-secondary)] hover:text-[var(--ae-text-primary)]">
            <ArrowLeft strokeWidth={1.5} className="h-4 w-4 mr-2" />
            Setup Overview
          </ActionButton>
        </Link>
        <Link href="/docs/setup/admin-account">
          <ActionButton variant="ghost" className="text-[var(--ae-text-secondary)] hover:text-[var(--ae-text-primary)]">
            Admin Account
            <ArrowRight strokeWidth={1.5} className="h-4 w-4 ml-2" />
          </ActionButton>
        </Link>
      </div>
    </div>
  )
}
