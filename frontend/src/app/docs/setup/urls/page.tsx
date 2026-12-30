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
import { ActionButton } from '@/ui'
import { Metadata } from 'next'
import Link from 'next/link'
import {
  AlertTriangle,
  ArrowLeft,
  ArrowRight,
  Globe,
  Lock,
} from 'lucide-react'

export const metadata: Metadata = {
  title: 'Public Panel URL - Setup Guide - Aelion Cloud Documentation',
  description: 'Set the public origin advertised to daemons, plugins, and links, plus CORS and reverse proxy configuration.',
}

const environments = [
  {
    scenario: 'Local development',
    url: 'http://localhost:8080',
    notes: 'Opening setup on Next.js HMR (:3000) automatically prefills :8080 so daemons reach aelion-panel instead of the dev server.',
  },
  {
    scenario: 'LAN / private network',
    url: 'https://panel.home.arpa',
    notes: 'Use an internal DNS name or LAN address. Cookie login also allows HTTP on localhost and RFC 1918 private networks.',
  },
  {
    scenario: 'Production (HTTPS)',
    url: 'https://panel.example.com',
    notes: 'One HTTPS origin serves the Vantage UI, REST /api, and ConnectRPC /rpc (including daemon sessions).',
  },
] as const

export default function UrlsPage() {
  return (
    <div className="flex flex-col gap-8">
      <nav
        className="flex flex-wrap items-center gap-2 text-[0.8125rem] text-[var(--ae-text-muted)] [&_a]:transition-[color] [&_a]:hover:text-[var(--ae-text-primary)]"
        aria-label="Breadcrumb"
      >
        <Link href="/docs/setup">Setup Guide</Link>
        <span aria-hidden="true">/</span>
        <span aria-current="page" className="font-medium text-[var(--ae-text-primary)]">
          Public Panel URL
        </span>
      </nav>

      <header className="flex items-start gap-3">
        <div
          className="flex h-11 w-11 shrink-0 items-center justify-center rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-elevated)] text-[var(--ae-text-secondary)]"
          aria-hidden="true"
        >
          <Globe size={20} strokeWidth={1.5} />
        </div>
        <div className="flex min-w-0 flex-col gap-1">
          <h1 className="text-[1.5rem] font-medium leading-tight tracking-[-0.015em] text-[var(--ae-text-primary)]">
            Public Panel URL
          </h1>
          <p className="text-[0.875rem] leading-relaxed text-[var(--ae-text-secondary)]">
            The address in the last setup step is the single public origin advertised to daemon registration commands, AelionAero configs, and panel links.
          </p>
        </div>
      </header>

      <DocsCard>
        <DocsCardHeader>
          <DocsCardTitle>One Shared Origin</DocsCardTitle>
          <DocsCardDescription>
            Dashboard UI, REST <code className="font-mono text-[var(--ae-text-primary)]">/api</code>, and ConnectRPC{' '}
            <code className="font-mono text-[var(--ae-text-primary)]">/rpc</code> share the same origin.
          </DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent>
          <DocsTable>
            <DocsTableHeader>
              <DocsTableRow>
                <DocsTableHead>Environment</DocsTableHead>
                <DocsTableHead>Example Public URL</DocsTableHead>
                <DocsTableHead>Notes</DocsTableHead>
              </DocsTableRow>
            </DocsTableHeader>
            <DocsTableBody>
              {environments.map((env) => (
                <DocsTableRow key={env.scenario}>
                  <DocsTableCell className="font-medium text-[var(--ae-text-primary)]">
                    {env.scenario}
                  </DocsTableCell>
                  <DocsTableCell>
                    <DocsUrl variant="inline">{env.url}</DocsUrl>
                  </DocsTableCell>
                  <DocsTableCell>{env.notes}</DocsTableCell>
                </DocsTableRow>
              ))}
            </DocsTableBody>
          </DocsTable>
        </DocsCardContent>
      </DocsCard>

      <DocsCard>
        <DocsCardHeader>
          <DocsCardTitle>Reverse Proxy &amp; CORS Environment Settings</DocsCardTitle>
          <DocsCardDescription>
            Set these in <code className="font-mono text-[var(--ae-text-primary)]">/etc/aelion/panel.env</code> or your Docker <code className="font-mono text-[var(--ae-text-primary)]">.env</code> when terminating TLS at Caddy, Nginx, or Traefik.
          </DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent className="space-y-4">
          <DocsCode
            lang="env"
            code={`# Public origin advertised by the panel
AELION_PUBLIC_URL=https://panel.example.com

# Required when a TLS reverse proxy forwards HTTP/h2c to aelion-panel
TRUST_PROXY=true

# Optional: only needed if external browser origins call /api directly
# Never use '*' when CORS_CREDENTIALS=true
CORS_ORIGINS=https://panel.example.com`}
          />
          <p className="text-[0.8125rem] text-[var(--ae-text-secondary)]">
            For full Caddy and Nginx reverse-proxy templates (including HTTP/2 h2c support for ConnectRPC streams), see{' '}
            <Link
              href="/docs/deployment/expose"
              className="text-[var(--ae-text-primary)] underline underline-offset-2"
            >
              Exposing to Internet
            </Link>
            .
          </p>
        </DocsCardContent>
      </DocsCard>

      <DocsAlert tone="warn">
        <Lock size={16} strokeWidth={1.5} aria-hidden="true" />
        <DocsAlertTitle>HTTPS required on public hostnames</DocsAlertTitle>
        <DocsAlertDescription>
          Cookie-authenticated routes require HTTPS on any public domain or public IP. Setup warns automatically if you leave <code className="font-mono text-[var(--ae-text-primary)]">localhost</code> on a remote host or enter <code className="font-mono text-[var(--ae-text-primary)]">http://</code> for a public hostname.
        </DocsAlertDescription>
      </DocsAlert>

      <DocsAlert>
        <AlertTriangle size={16} strokeWidth={1.5} aria-hidden="true" />
        <DocsAlertTitle>Changing the URL later</DocsAlertTitle>
        <DocsAlertDescription>
          If your domain changes later, update the public URL under{' '}
          <strong className="font-medium text-[var(--ae-text-primary)]">Admin → Settings</strong> and{' '}
          <code className="font-mono text-[var(--ae-text-primary)]">AELION_PUBLIC_URL</code>, then re-register or update each daemon&apos;s panel URL.
        </DocsAlertDescription>
      </DocsAlert>

      <div className="flex items-center justify-between gap-4 border-t border-[var(--ae-border-subtle)] pt-4">
        <ActionButton variant="ghost" asChild>
          <Link href="/docs/setup/branding">
            <ArrowLeft size={15} strokeWidth={1.5} aria-hidden="true" />
            <span>Branding</span>
          </Link>
        </ActionButton>
        <ActionButton variant="ghost" asChild>
          <Link href="/docs/setup/security">
            <span>Security Settings</span>
            <ArrowRight size={15} strokeWidth={1.5} aria-hidden="true" />
          </Link>
        </ActionButton>
      </div>
    </div>
  )
}
