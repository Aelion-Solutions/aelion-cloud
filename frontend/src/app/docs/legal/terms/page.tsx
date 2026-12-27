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
import { ActionButton, Tag } from '@/ui'
import { LEGAL_INFO } from '@/lib/constants'
import { ArrowLeft, FileText, Info } from 'lucide-react'
import Link from 'next/link'

export default function TermsOfServicePage() {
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
          <FileText strokeWidth={1.5} aria-hidden="true" className="h-8 w-8 text-[var(--ae-text-secondary)]" />
          <h1 className="text-3xl font-medium text-[var(--ae-text-primary)]">Terms of Service</h1>
        </div>
        <p className="text-[var(--ae-text-secondary)]">
          Software usage terms for {LEGAL_INFO.productName}.
        </p>
      </div>

      <DocsAlert tone="neutral">
        <Info strokeWidth={1.5} aria-hidden="true" className="h-4 w-4" />
        <DocsAlertTitle>Software terms vs. deployment terms</DocsAlertTitle>
        <DocsAlertDescription>
          These terms cover the {LEGAL_INFO.productName} software distributed by {LEGAL_INFO.company.name}.
          The operator hosting this specific installation may enforce additional terms for their users.
        </DocsAlertDescription>
      </DocsAlert>

      <DocsCard>
        <DocsCardHeader>
          <DocsCardTitle className="flex flex-wrap items-center gap-2">
            <span>1. Licensing ({LEGAL_INFO.license.spdx})</span>
            <Tag tone="neutral">{LEGAL_INFO.license.type}</Tag>
          </DocsCardTitle>
        </DocsCardHeader>
        <DocsCardContent className="space-y-3">
          <p>{LEGAL_INFO.distributionNotice}</p>
          <ul className="list-disc space-y-1.5 pl-5">
            {LEGAL_INFO.license.eulaHighlights.map((highlight) => (
              <li key={highlight}>{highlight}</li>
            ))}
          </ul>
          <p className="text-xs text-[var(--ae-text-muted)]">
            If anything on this page conflicts with the repository{' '}
            <code className="rounded bg-[var(--ae-bg-elevated)] px-1 text-[var(--ae-text-primary)]">LICENSE</code>{' '}
            file or a signed commercial license agreement, the license agreement governs.
          </p>
        </DocsCardContent>
      </DocsCard>

      <DocsCard>
        <DocsCardHeader>
          <DocsCardTitle>2. Trademarks &amp; attribution</DocsCardTitle>
        </DocsCardHeader>
        <DocsCardContent className="space-y-3">
          <p>{LEGAL_INFO.trademarkNotice}</p>
          <p>
            Open-source licensing grants rights to the source code under {LEGAL_INFO.license.spdx}, not a
            trademark license to represent modified builds as official {LEGAL_INFO.productNameShort} releases.
          </p>
        </DocsCardContent>
      </DocsCard>

      <DocsCard>
        <DocsCardHeader>
          <DocsCardTitle>3. Operator &amp; user responsibilities</DocsCardTitle>
        </DocsCardHeader>
        <DocsCardContent>
          <ul className="list-disc space-y-1.5 pl-5">
            <li>Keep account passwords, 2FA secrets, API keys, and recovery keys confidential.</li>
            <li>Maintain backups, TLS certificates, firewall rules, and OS patches on self-hosted servers and daemon nodes.</li>
            <li>Comply with Minecraft&apos;s EULA and all applicable local laws when operating game servers.</li>
            <li>Do not use the software to conduct unauthorized network access or abuse third-party services.</li>
          </ul>
        </DocsCardContent>
      </DocsCard>

      <DocsCard>
        <DocsCardHeader>
          <DocsCardTitle>4. Warranty disclaimer &amp; liability</DocsCardTitle>
        </DocsCardHeader>
        <DocsCardContent className="space-y-3">
          <p>
            {LEGAL_INFO.productName} is provided &ldquo;as is&rdquo; and &ldquo;as available&rdquo;, without
            express or implied warranties of merchantability, fitness for a particular purpose, or
            non-infringement.
          </p>
          <p>
            To the maximum extent permitted by applicable law, {LEGAL_INFO.company.name} and contributors are not
            liable for indirect, incidental, special, or consequential damages — including lost profits, server
            downtime, or data loss — arising from running or being unable to run the software.
          </p>
        </DocsCardContent>
      </DocsCard>

      <DocsCard>
        <DocsCardHeader>
          <DocsCardTitle>5. Governing law &amp; contact</DocsCardTitle>
        </DocsCardHeader>
        <DocsCardContent className="space-y-2">
          <p>
            These terms are governed by the laws of {LEGAL_INFO.company.country}, without regard to conflict of
            law principles.
          </p>
          <p>
            Project repository and contact:{' '}
            <a
              href={LEGAL_INFO.company.website}
              target="_blank"
              rel="noopener noreferrer"
              className="text-[var(--ae-text-primary)] underline underline-offset-2"
            >
              {LEGAL_INFO.company.website}
            </a>
          </p>
        </DocsCardContent>
      </DocsCard>

      <div className="border-t border-[var(--ae-border-subtle)] pt-4 text-center">
        <p className="text-sm text-[var(--ae-text-muted)]">{LEGAL_INFO.getCopyrightNotice()}</p>
      </div>
    </div>
  )
}
