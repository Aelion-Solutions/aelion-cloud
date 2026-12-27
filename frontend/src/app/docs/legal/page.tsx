'use client'

import {
  DocsCard,
  DocsCardContent,
  DocsCardDescription,
  DocsCardHeader,
  DocsCardTitle,
} from '@/components/docs'
import { Tag } from '@/ui'
import { LEGAL_INFO, VERSION_INFO } from '@/lib/constants'
import { ArrowRight, FileText, Scale, ScrollText, Shield } from 'lucide-react'
import Link from 'next/link'

const legalPages = [
  {
    title: 'Terms of Service',
    description: 'Licensing terms, software usage boundaries, and warranty disclaimers.',
    href: '/docs/legal/terms',
    icon: FileText,
  },
  {
    title: 'Privacy Policy',
    description: 'What data the self-hosted software stores locally and who acts as data controller.',
    href: '/docs/legal/privacy',
    icon: Shield,
  },
  {
    title: 'Licenses',
    description: 'GNU AGPL-3.0-only licensing and third-party open-source attributions.',
    href: '/docs/legal/licenses',
    icon: ScrollText,
  },
] as const

export default function LegalPage() {
  return (
    <div className="space-y-8">
      <div>
        <div className="mb-2 flex items-center gap-3">
          <Scale strokeWidth={1.5} aria-hidden="true" className="h-8 w-8 text-[var(--ae-text-secondary)]" />
          <h1 className="text-3xl font-medium text-[var(--ae-text-primary)]">Legal Information</h1>
        </div>
        <p className="text-[var(--ae-text-secondary)]">
          Licensing, terms of service, and privacy notices for {LEGAL_INFO.productName}.
        </p>
      </div>

      <DocsCard>
        <DocsCardHeader>
          <DocsCardTitle>Software vendor vs. instance operator</DocsCardTitle>
          <DocsCardDescription>Who is responsible for the software and your deployment</DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent className="space-y-4">
          <div className="grid gap-4 md:grid-cols-2">
            <div className="rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-elevated)] p-4">
              <h3 className="mb-1.5 font-medium text-[var(--ae-text-primary)]">Software vendor</h3>
              <p className="mb-2 text-sm text-[var(--ae-text-secondary)]">
                <strong className="font-medium text-[var(--ae-text-primary)]">{LEGAL_INFO.company.name}</strong>{' '}
                develops and distributes {LEGAL_INFO.productName}.
              </p>
              <p className="text-xs text-[var(--ae-text-muted)]">
                Covers software licensing, intellectual property, and open-source compliance.
              </p>
            </div>
            <div className="rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-elevated)] p-4">
              <h3 className="mb-1.5 font-medium text-[var(--ae-text-primary)]">Instance operator</h3>
              <p className="mb-2 text-sm text-[var(--ae-text-secondary)]">
                The person or organization hosting and administering this installation.
              </p>
              <p className="text-xs text-[var(--ae-text-muted)]">
                Covers user data handling, backups, server security, local legal compliance, and deployment-specific terms.
              </p>
            </div>
          </div>
          <p className="text-sm text-[var(--ae-text-secondary)]">
            The documents below apply to the software itself. Your instance operator may publish additional
            policies that govern this specific deployment.
          </p>
        </DocsCardContent>
      </DocsCard>

      <DocsCard>
        <DocsCardHeader>
          <DocsCardTitle>Distribution details</DocsCardTitle>
          <DocsCardDescription>License and project information for {LEGAL_INFO.productNameShort}</DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent className="space-y-3">
          <div className="flex flex-wrap items-center gap-2">
            <Tag tone="neutral">{LEGAL_INFO.license.spdx}</Tag>
            <Tag tone="mono">v{VERSION_INFO.version}</Tag>
          </div>
          <p className="text-sm text-[var(--ae-text-primary)]">{LEGAL_INFO.disclaimer}</p>
          <p className="text-sm text-[var(--ae-text-secondary)]">{LEGAL_INFO.trademarkNotice}</p>
          <div className="space-y-1 border-t border-[var(--ae-border-subtle)] pt-3 text-sm text-[var(--ae-text-secondary)]">
            <p>
              <strong className="font-medium text-[var(--ae-text-primary)]">Author:</strong>{' '}
              {LEGAL_INFO.company.name}
            </p>
            <p>
              <strong className="font-medium text-[var(--ae-text-primary)]">Country:</strong>{' '}
              {LEGAL_INFO.company.country}
            </p>
            <p>
              <strong className="font-medium text-[var(--ae-text-primary)]">Repository:</strong>{' '}
              <a
                href={LEGAL_INFO.company.website}
                target="_blank"
                rel="noopener noreferrer"
                className="text-[var(--ae-text-primary)] underline underline-offset-2"
              >
                {LEGAL_INFO.company.website}
              </a>
            </p>
          </div>
        </DocsCardContent>
      </DocsCard>

      <div className="grid gap-4 md:grid-cols-3">
        {legalPages.map((page) => (
          <Link key={page.href} href={page.href}>
            <DocsCard className="group h-full cursor-pointer transition-[color,background-color,border-color] duration-[var(--ae-duration-fast)] ease-[var(--ae-ease)] hover:bg-[var(--ae-bg-hover)]">
              <DocsCardHeader>
                <div className="flex items-center justify-between">
                  <page.icon
                    strokeWidth={1.5}
                    aria-hidden="true"
                    className="h-5 w-5 text-[var(--ae-text-secondary)]"
                  />
                  <ArrowRight
                    strokeWidth={1.5}
                    aria-hidden="true"
                    className="h-4 w-4 text-[var(--ae-text-secondary)] group-hover:text-[var(--ae-text-primary)]"
                  />
                </div>
                <DocsCardTitle>{page.title}</DocsCardTitle>
              </DocsCardHeader>
              <DocsCardContent>
                <DocsCardDescription>{page.description}</DocsCardDescription>
              </DocsCardContent>
            </DocsCard>
          </Link>
        ))}
      </div>

      <div className="border-t border-[var(--ae-border-subtle)] pt-6 text-center">
        <p className="text-sm text-[var(--ae-text-muted)]">{LEGAL_INFO.getCopyrightNotice()}</p>
      </div>
    </div>
  )
}
