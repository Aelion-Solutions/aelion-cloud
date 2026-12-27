import { DocsAlert, DocsAlertDescription, DocsAlertTitle, DocsCard, DocsCardContent, DocsUrl } from '@/components/docs'
import { ActionButton } from '@/ui'
import { Metadata } from 'next'
import Link from 'next/link'
import {
  Globe,
  AlertTriangle,
  Lightbulb,
  ArrowLeft,
  ArrowRight,
  Lock
} from 'lucide-react'

export const metadata: Metadata = {
  title: 'Public Panel URL - Setup Guide - Aelion Cloud Documentation',
  description: 'Set the public origin this panel instance will advertise',
}

export default function UrlsPage() {
  return (
    <div className="flex flex-col gap-8">
      <nav className="flex flex-wrap items-center gap-2 text-[0.8125rem] text-[var(--ae-text-muted)] [&_a]:transition-[color] [&_a]:hover:text-[var(--ae-text-primary)] [&_[aria-current='page']]:font-medium [&_[aria-current='page']]:text-[var(--ae-text-primary)]" aria-label="Breadcrumb">
        <Link href="/docs/setup">Setup Guide</Link>
        <span>/</span>
        <span aria-current="page">Public Panel URL</span>
      </nav>

      <header className="flex items-center gap-3">
        <div className="flex h-11 w-11 shrink-0 items-center justify-center rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-elevated)] text-[var(--ae-text-secondary)]" aria-hidden>
          <Globe strokeWidth={1.5} className="text-[var(--ae-text-secondary)]" />
        </div>
        <div className="flex min-w-0 flex-col gap-1 [&_h1]:text-[1.5rem] [&_h1]:font-medium [&_h1]:leading-tight [&_h1]:tracking-[-0.015em] [&_h1]:text-[var(--ae-text-primary)] [&_p]:text-[0.875rem] [&_p]:text-[var(--ae-text-secondary)]">
          <h1>Public panel URL</h1>
          <p>The origin daemons, plugins, and generated links should use</p>
        </div>
      </header>

      <p className="text-[1rem] leading-relaxed text-[var(--ae-text-secondary)]">
        The dashboard, REST <code className="bg-[var(--ae-bg-elevated)] text-[var(--ae-text-primary)] px-1 rounded">/api</code>, and Connect-RPC{' '}
        <code className="bg-[var(--ae-bg-elevated)] text-[var(--ae-text-primary)] px-1 rounded">/rpc</code> share one origin. Setup asks for that
        public URL so the panel can advertise it - not so the browser can find a separate API host.
      </p>

      <div className="flex flex-col gap-6">
        <h2 className="text-[1.125rem] font-medium leading-tight text-[var(--ae-text-primary)]">What to enter</h2>

        <DocsCard className="border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)]">
          <DocsCardContent className="p-4 space-y-4">
            <div>
              <h3 className="font-medium text-[var(--ae-text-primary)]">Public panel URL</h3>
              <p className="text-sm text-[var(--ae-text-secondary)] mt-1">
                Prefill comes from the address in your browser. Local dashboard HMR on{' '}
                <code className="bg-[var(--ae-bg-elevated)] text-[var(--ae-text-primary)] px-1 rounded">:3000</code> maps to the panel on{' '}
                <code className="bg-[var(--ae-bg-elevated)] text-[var(--ae-text-primary)] px-1 rounded">:8080</code> because daemons cannot reach
                the Next.js port.
              </p>
              <div className="mt-2 space-y-1">
                <DocsUrl>http://localhost:8080</DocsUrl>
                <DocsUrl>https://panel.example.com</DocsUrl>
              </div>
            </div>
          </DocsCardContent>
        </DocsCard>

        <h2 className="text-[1.125rem] font-medium leading-tight text-[var(--ae-text-primary)]">Common configurations</h2>

        <h3 className="text-lg font-medium text-[var(--ae-text-primary)] mt-4">Local development</h3>
        <DocsCard className="border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)]">
          <DocsCardContent className="p-4">
            <div className="grid gap-2 text-sm">
              <div className="flex justify-between">
                <span className="text-[var(--ae-text-secondary)]">Dashboard HMR:</span>
                <DocsUrl variant="inline">http://localhost:3000</DocsUrl>
              </div>
              <div className="flex justify-between">
                <span className="text-[var(--ae-text-secondary)]">Advertised panel:</span>
                <DocsUrl variant="inline">http://localhost:8080</DocsUrl>
              </div>
            </div>
            <p className="text-xs text-[var(--ae-text-secondary)] mt-3">
              Cookie login works over HTTP on localhost and private-network hosts (RFC1918). Use HTTPS when the panel is on a public hostname.
            </p>
          </DocsCardContent>
        </DocsCard>

        <h3 className="text-lg font-medium text-[var(--ae-text-primary)] mt-4">LAN / remote IP</h3>
        <DocsCard className="border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)]">
          <DocsCardContent className="p-4">
            <div className="grid gap-2 text-sm">
              <div className="flex justify-between gap-4">
                <span className="text-[var(--ae-text-secondary)] shrink-0">Panel:</span>
                <DocsUrl variant="inline">http://192.168.1.50:8080</DocsUrl>
              </div>
            </div>
            <p className="text-xs text-[var(--ae-text-secondary)] mt-3">
              Replace with your host IP. Do not leave <code className="bg-[var(--ae-bg-elevated)] text-[var(--ae-text-primary)] px-1 rounded">localhost</code> if you open the panel from another device.
            </p>
          </DocsCardContent>
        </DocsCard>

        <h3 className="text-lg font-medium text-[var(--ae-text-primary)] mt-4">Production</h3>
        <DocsCard className="border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)]">
          <DocsCardContent className="p-4">
            <div className="grid gap-2 text-sm">
              <div className="flex justify-between">
                <span className="text-[var(--ae-text-secondary)]">Panel:</span>
                <DocsUrl variant="inline">https://panel.example.com</DocsUrl>
              </div>
            </div>
            <p className="text-xs text-[var(--ae-text-secondary)] mt-2">
              One origin serves the dashboard, <code className="bg-[var(--ae-bg-elevated)] text-[var(--ae-text-primary)] px-1 rounded">/api</code>, and <code className="bg-[var(--ae-bg-elevated)] text-[var(--ae-text-primary)] px-1 rounded">/rpc</code>.
            </p>
          </DocsCardContent>
        </DocsCard>

        <DocsAlert className="bg-[var(--ae-bg-elevated)] border-[var(--ae-border-subtle)] mt-6">
          <Lock strokeWidth={1.5} className="h-4 w-4 text-[var(--ae-status-warn)]" />
          <DocsAlertTitle className="text-[var(--ae-status-warn)]">HTTPS on public hosts</DocsAlertTitle>
          <DocsAlertDescription className="text-[var(--ae-text-secondary)]">
            <p>
              Cookie-authenticated routes require HTTPS on public hostnames. Localhost and private-network
              HTTP are allowed. For production TLS and reverse proxy layout, see{' '}
              <Link href="/docs/deployment/expose" className="text-[var(--ae-text-primary)] underline-offset-2 hover:text-[var(--ae-text-primary)] hover:underline">
                Expose the panel
              </Link>
              . Free certificates are available from Let&apos;s Encrypt.
            </p>
          </DocsAlertDescription>
        </DocsAlert>

        <DocsAlert className="bg-[var(--ae-bg-elevated)] border-[var(--ae-border-subtle)]">
          <Lightbulb strokeWidth={1.5} className="h-4 w-4 text-[var(--ae-text-primary)]" />
          <DocsAlertTitle className="text-[var(--ae-text-primary)]">Tip</DocsAlertTitle>
          <DocsAlertDescription className="text-[var(--ae-text-secondary)]">
            The wizard auto-detects the origin from how you open the page. That is fine for localhost;
            on a VPS or LAN hostname, confirm the field matches the address clients will use.
          </DocsAlertDescription>
        </DocsAlert>

        <DocsAlert className="bg-[var(--ae-bg-elevated)] border-[var(--ae-border-subtle)] mt-6">
          <AlertTriangle strokeWidth={1.5} className="h-4 w-4 text-[var(--ae-status-warn)]" />
          <DocsAlertTitle className="text-[var(--ae-status-warn)]">Wrong value</DocsAlertTitle>
          <DocsAlertDescription className="text-[var(--ae-text-secondary)]">
            A localhost URL on a public host, or HTTP on a public hostname, breaks daemon registration
            and cookie login. Fix it here or later in System Configuration.
          </DocsAlertDescription>
        </DocsAlert>
      </div>

      <div className="flex flex-col gap-8r">
        <Link href="/docs/setup/branding">
          <ActionButton variant="ghost" className="text-[var(--ae-text-secondary)] hover:text-[var(--ae-text-primary)]">
            <ArrowLeft strokeWidth={1.5} className="h-4 w-4 mr-2" />
            Branding
          </ActionButton>
        </Link>
        <Link href="/docs/setup/security">
          <ActionButton variant="ghost" className="text-[var(--ae-text-secondary)] hover:text-[var(--ae-text-primary)]">
            Security Settings
            <ArrowRight strokeWidth={1.5} className="h-4 w-4 ml-2" />
          </ActionButton>
        </Link>
      </div>
    </div>
  )
}
