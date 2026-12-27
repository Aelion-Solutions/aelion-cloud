'use client'

import {
  DocsAlert,
  DocsAlertDescription,
  DocsAlertTitle,
  DocsCard,
  DocsCardContent,
  DocsCardHeader,
  DocsCardTitle,
} from '@/components/docs'
import { ActionButton } from '@/ui'
import { LEGAL_INFO } from '@/lib/constants'
import { ArrowLeft, Info, Shield } from 'lucide-react'
import Link from 'next/link'

export default function PrivacyPolicyPage() {
  return (
    <div className="space-y-8">
      <div>
        <ActionButton variant="ghost" size="sm" className="-ml-2 mb-4" asChild>
          <Link href="/docs/legal">
            <ArrowLeft strokeWidth={1.5} aria-hidden="true" className="mr-1 h-4 w-4" />
            Back to Legal
          </Link>
        </ActionButton>
        <div className="mb-2 flex items-center gap-3">
          <Shield strokeWidth={1.5} aria-hidden="true" className="h-8 w-8 text-[var(--ae-text-secondary)]" />
          <h1 className="text-3xl font-medium text-[var(--ae-text-primary)]">Privacy Policy</h1>
        </div>
        <p className="text-[var(--ae-text-secondary)]">
          How self-hosted {LEGAL_INFO.productName} stores and processes data on your infrastructure.
        </p>
      </div>

      <DocsAlert tone="neutral">
        <Info strokeWidth={1.5} aria-hidden="true" className="h-4 w-4" />
        <DocsAlertTitle>Self-hosted data controller</DocsAlertTitle>
        <DocsAlertDescription>
          {LEGAL_INFO.productName} runs on the instance operator&apos;s own servers. {LEGAL_INFO.company.name} does
          not collect telemetry or user account data from self-hosted deployments. Contact your instance
          administrator for deployment-specific privacy requests.
        </DocsAlertDescription>
      </DocsAlert>

      <DocsCard>
        <DocsCardHeader>
          <DocsCardTitle>1. Data stored by the software</DocsCardTitle>
        </DocsCardHeader>
        <DocsCardContent className="space-y-4">
          <div className="space-y-1.5">
            <h3 className="font-medium text-[var(--ae-text-primary)]">Account data</h3>
            <ul className="list-disc space-y-1 pl-5">
              <li>Username, display name, email address, and assigned role.</li>
              <li>One-way hashed password, hashed API keys, and optional TOTP 2FA configuration.</li>
              <li>UI preferences (such as theme and saved tab selection).</li>
            </ul>
          </div>

          <div className="space-y-1.5">
            <h3 className="font-medium text-[var(--ae-text-primary)]">Session &amp; audit records</h3>
            <ul className="list-disc space-y-1 pl-5">
              <li>Active session metadata (device label, IP address, user agent, and last-used timestamp).</li>
              <li>Audit trail entries recording operator actions, target resource IDs, and client IP addresses.</li>
              <li>Optional browser client health events (HTTP status codes and failing endpoint paths).</li>
            </ul>
          </div>

          <div className="space-y-1.5">
            <h3 className="font-medium text-[var(--ae-text-primary)]">Managed server data</h3>
            <ul className="list-disc space-y-1 pl-5">
              <li>Server configurations, console output history, snapshots, and resource metrics (CPU, RAM, players, TPS/MSPT).</li>
              <li>Minecraft player UUIDs and usernames displayed in live presence lists or proxied for 2D player head avatars.</li>
            </ul>
          </div>
        </DocsCardContent>
      </DocsCard>

      <DocsCard>
        <DocsCardHeader>
          <DocsCardTitle>2. Cookies &amp; browser storage</DocsCardTitle>
        </DocsCardHeader>
        <DocsCardContent className="space-y-2.5">
          <p>
            The web interface uses only essential cookies and local browser storage needed to run the panel:
          </p>
          <ul className="list-disc space-y-1 pl-5">
            <li><strong className="font-medium text-[var(--ae-text-primary)]">Authentication &amp; security:</strong> <code className="rounded bg-[var(--ae-bg-elevated)] px-1 text-[var(--ae-text-primary)]">httpOnly</code> refresh cookies and CSRF tokens.</li>
            <li><strong className="font-medium text-[var(--ae-text-primary)]">Interface preferences:</strong> theme mode, recently opened servers, and per-tab console command history (stored in browser session storage).</li>
          </ul>
          <p className="text-sm text-[var(--ae-text-secondary)]">
            No third-party advertising or analytics trackers are bundled into {LEGAL_INFO.productNameShort}.
          </p>
        </DocsCardContent>
      </DocsCard>

      <DocsCard>
        <DocsCardHeader>
          <DocsCardTitle>3. Outbound network calls</DocsCardTitle>
        </DocsCardHeader>
        <DocsCardContent>
          <p className="mb-2">
            Depending on which features an administrator enables, the panel backend may contact external
            endpoints solely to fulfill requested operations:
          </p>
          <ul className="list-disc space-y-1 pl-5">
            <li>Mojang APIs to render cached 2D Minecraft player heads.</li>
            <li>Configured plugin release providers (GitHub, Forgejo/Gitea, or Maven/Reposilite) and Minecraft software download mirrors.</li>
            <li>Configured notification webhooks (Discord, Slack, or custom HTTP endpoints), SMTP mail servers, and S3/MinIO snapshot buckets.</li>
          </ul>
        </DocsCardContent>
      </DocsCard>

      <DocsCard>
        <DocsCardHeader>
          <DocsCardTitle>4. Retention, security &amp; user rights</DocsCardTitle>
        </DocsCardHeader>
        <DocsCardContent className="space-y-2.5">
          <p>
            Data retention, backups, export requests, and account deletion are controlled by your instance
            operator. Administrators can clean up system logs, audit logs, and client health records directly
            from <strong className="font-medium text-[var(--ae-text-primary)]">Administration</strong>.
          </p>
          <p>
            For questions about how the open-source software handles data, visit{' '}
            <a
              href={LEGAL_INFO.company.website}
              target="_blank"
              rel="noopener noreferrer"
              className="text-[var(--ae-text-primary)] underline underline-offset-2"
            >
              {LEGAL_INFO.company.website}
            </a>
            .
          </p>
        </DocsCardContent>
      </DocsCard>

      <div className="border-t border-[var(--ae-border-subtle)] pt-4 text-center">
        <p className="text-sm text-[var(--ae-text-muted)]">{LEGAL_INFO.getCopyrightNotice()}</p>
      </div>
    </div>
  )
}
