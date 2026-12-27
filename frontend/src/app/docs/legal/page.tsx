'use client'

import { DocsCard, DocsCardContent, DocsCardDescription, DocsCardHeader, DocsCardTitle } from '@/components/docs'
import { Tag } from '@/ui'
import { LEGAL_INFO, VERSION_INFO } from '@/lib/constants'
import { Scale, FileText, ScrollText, Shield } from 'lucide-react'
import Link from 'next/link'

const legalPages = [
  {
    title: 'Terms of Service',
    description: 'Terms and conditions for using Aelion Cloud System',
    href: '/docs/legal/terms',
    icon: FileText,
  },
  {
    title: 'Privacy Policy',
    description: 'How we collect, use, and protect your data',
    href: '/docs/legal/privacy',
    icon: Shield,
  },
  {
    title: 'Licenses',
    description: 'Open source licenses and third-party attributions',
    href: '/docs/legal/licenses',
    icon: ScrollText,
  },
]

export default function LegalPage() {
  return (
    <div className="space-y-8">
      {/* Header */}
      <div>
        <div className="flex items-center gap-3 mb-2">
          <Scale strokeWidth={1.5} className="h-8 w-8 text-[var(--ae-text-secondary)]" />
          <h1 className="text-3xl font-medium text-[var(--ae-text-primary)]">Legal Information</h1>
        </div>
        <p className="text-[var(--ae-text-secondary)]">
          Legal documents, terms of service, and licensing information for {LEGAL_INFO.productName}.
        </p>
      </div>

      {/* Important Distinction */}
      <DocsCard className="bg-[var(--ae-bg-elevated)] border-[var(--ae-border-subtle)]">
        <DocsCardHeader>
          <DocsCardTitle className="text-[var(--ae-text-primary)]">Software Vendor vs. Instance Operator</DocsCardTitle>
          <DocsCardDescription>Understanding who is responsible for what</DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent className="space-y-4 text-sm">
          <div className="grid gap-4 md:grid-cols-2">
            <div className="p-4 rounded-lg bg-[var(--ae-bg-surface)] border border-[var(--ae-border-subtle)]">
              <h4 className="font-medium text-[var(--ae-text-primary)] mb-2">Software Vendor</h4>
              <p className="text-[var(--ae-text-secondary)] mb-2">
                <strong className="text-[var(--ae-text-primary)]">{LEGAL_INFO.company.name}</strong> develops and distributes {LEGAL_INFO.productName}.
              </p>
              <p className="text-[var(--ae-text-secondary)] text-xs">
                Responsible for: Software licensing, intellectual property, open source compliance, software warranties.
              </p>
            </div>
            <div className="p-4 rounded-lg bg-[var(--ae-bg-surface)] border border-[var(--ae-border-subtle)]">
              <h4 className="font-medium text-[var(--ae-text-primary)] mb-2">Instance Operator</h4>
              <p className="text-[var(--ae-text-secondary)] mb-2">
                The organization or individual running this specific installation.
              </p>
              <p className="text-[var(--ae-text-secondary)] text-xs">
                Responsible for: Data handling, user management, server security, compliance with local laws, their own terms of service.
              </p>
            </div>
          </div>
          <p className="text-[var(--ae-text-secondary)]">
            The legal documents below pertain to the <strong className="text-[var(--ae-text-primary)]">software itself</strong>. 
            Your instance operator may have additional policies that apply to your use of this installation.
          </p>
        </DocsCardContent>
      </DocsCard>

      {/* Software Vendor Info */}
      <DocsCard className="border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)]">
        <DocsCardHeader>
          <DocsCardTitle className="text-[var(--ae-text-primary)]">Software Vendor Information</DocsCardTitle>
          <DocsCardDescription>About the company behind {LEGAL_INFO.productNameShort}</DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent className="space-y-4">
          <div className="flex items-center gap-2">
            <Tag tone="neutral">{LEGAL_INFO.license.type}</Tag>
            <Tag tone="neutral">v{VERSION_INFO.version} {VERSION_INFO.label}</Tag>
          </div>
          
          <p className="text-sm text-[var(--ae-text-primary)]">
            {LEGAL_INFO.disclaimer}
          </p>
          
          <p className="text-sm text-[var(--ae-text-secondary)] italic">
            {LEGAL_INFO.trademarkNotice}
          </p>
          
          <div className="pt-4 border-t border-[var(--ae-border-subtle)]">
            <p className="text-sm text-[var(--ae-text-secondary)]">
              <strong className="text-[var(--ae-text-primary)]">Company:</strong> {LEGAL_INFO.company.name}
            </p>
            <p className="text-sm text-[var(--ae-text-secondary)]">
              <strong className="text-[var(--ae-text-primary)]">Country:</strong> {LEGAL_INFO.company.country}
            </p>
            <p className="text-sm text-[var(--ae-text-secondary)]">
              <strong className="text-[var(--ae-text-primary)]">Website:</strong>{' '}
              <a 
                href={LEGAL_INFO.company.website} 
                target="_blank" 
                rel="noopener noreferrer"
                className="text-[var(--ae-text-primary)] underline-offset-2 hover:text-[var(--ae-text-primary)] hover:underline"
              >
                {LEGAL_INFO.company.website}
              </a>
            </p>
          </div>
        </DocsCardContent>
      </DocsCard>

      {/* Legal Pages Grid */}
      <div className="grid gap-4 md:grid-cols-3">
        {legalPages.map((page) => (
          <Link key={page.href} href={page.href}>
            <DocsCard className="border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)] hover:bg-[var(--ae-bg-hover)] transition-[color,background-color,border-color] duration-[var(--ae-duration-fast)] ease-[var(--ae-ease)] cursor-pointer h-full">
              <DocsCardHeader>
                <div className="flex items-center gap-3">
                  <div className="p-2 rounded-lg bg-[var(--ae-bg-elevated)]">
                    <page.icon className="h-5 w-5 text-[var(--ae-text-secondary)]" />
                  </div>
                  <DocsCardTitle className="text-[var(--ae-text-primary)] text-lg">{page.title}</DocsCardTitle>
                </div>
              </DocsCardHeader>
              <DocsCardContent>
                <p className="text-sm text-[var(--ae-text-secondary)]">{page.description}</p>
              </DocsCardContent>
            </DocsCard>
          </Link>
        ))}
      </div>

      {/* Copyright */}
      <div className="text-center pt-8 border-t border-[var(--ae-border-subtle)]">
        <p className="text-sm text-[var(--ae-text-secondary)]">
          {LEGAL_INFO.getCopyrightNotice()}
        </p>
      </div>
    </div>
  )
}
