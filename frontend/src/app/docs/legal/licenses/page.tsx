'use client'

import {
  DocsCard,
  DocsCardContent,
  DocsCardDescription,
  DocsCardHeader,
  DocsCardTitle,
  DocsTable,
  DocsTableBody,
  DocsTableCell,
  DocsTableHead,
  DocsTableHeader,
  DocsTableRow,
} from '@/components/docs'
import { ActionButton, Tag } from '@/ui'
import { CREDITS_INFO, LEGAL_INFO } from '@/lib/constants'
import { ArrowLeft, ExternalLink, Package, ScrollText } from 'lucide-react'
import Link from 'next/link'

const THIRD_PARTY_LICENSES = [
  {
    name: 'Next.js',
    license: 'MIT',
    url: 'https://github.com/vercel/next.js/blob/canary/license.md',
    description: 'React application framework used to build the static panel UI.',
  },
  {
    name: 'React',
    license: 'MIT',
    url: 'https://github.com/facebook/react/blob/main/LICENSE',
    description: 'Component library for the web user interface.',
  },
  {
    name: 'TypeScript',
    license: 'Apache-2.0',
    url: 'https://github.com/microsoft/TypeScript/blob/main/LICENSE.txt',
    description: 'Typed superset of JavaScript used across shared packages and frontend.',
  },
  {
    name: 'Tailwind CSS',
    license: 'MIT',
    url: 'https://github.com/tailwindlabs/tailwindcss/blob/main/LICENSE',
    description: 'Utility-first CSS framework powering Vantage design tokens.',
  },
  {
    name: 'Radix UI',
    license: 'MIT',
    url: 'https://github.com/radix-ui/primitives/blob/main/LICENSE',
    description: 'Accessible headless UI primitives for dialogs, menus, and controls.',
  },
  {
    name: 'Lucide Icons',
    license: 'ISC',
    url: 'https://github.com/lucide-icons/lucide/blob/main/LICENSE',
    description: 'Open-source icon set.',
  },
  {
    name: 'Monaco Editor',
    license: 'MIT',
    url: 'https://github.com/microsoft/monaco-editor/blob/main/LICENSE.txt',
    description: 'Code editor embedded offline in the File Manager.',
  },
  {
    name: 'Scalar API Reference',
    license: 'MIT',
    url: 'https://github.com/scalar/scalar/blob/main/LICENSE',
    description: 'Interactive OpenAPI viewer embedded in the API documentation.',
  },
  {
    name: 'Shiki',
    license: 'MIT',
    url: 'https://github.com/shikijs/shiki/blob/main/LICENSE',
    description: 'Syntax highlighter for documentation code blocks.',
  },
  {
    name: 'Recharts',
    license: 'MIT',
    url: 'https://github.com/recharts/recharts/blob/master/LICENSE',
    description: 'Charting library for historical fleet, server, and node telemetry.',
  },
  {
    name: 'Connect-RPC',
    license: 'Apache-2.0',
    url: 'https://github.com/connectrpc/connect-es/blob/main/LICENSE',
    description: 'Type-safe RPC transport for live streams and daemon communication.',
  },
  {
    name: 'chi',
    license: 'MIT',
    url: 'https://github.com/go-chi/chi/blob/master/LICENSE',
    description: 'HTTP router for the Go control plane backend.',
  },
  {
    name: 'sqlc',
    license: 'MIT',
    url: 'https://github.com/sqlc-dev/sqlc/blob/main/LICENSE',
    description: 'Generates type-safe Go queries for the PostgreSQL store.',
  },
  {
    name: 'TanStack Query & Zustand',
    license: 'MIT',
    url: 'https://github.com/TanStack/query/blob/main/LICENSE',
    description: 'Server-state caching and lightweight client state management.',
  },
  {
    name: 'Axios, date-fns & Sonner',
    license: 'MIT',
    url: 'https://github.com/axios/axios/blob/v1.x/LICENSE',
    description: 'HTTP client, date formatting utilities, and toast notifications.',
  },
] as const

export default function LicensesPage() {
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
          <ScrollText strokeWidth={1.5} aria-hidden="true" className="h-8 w-8 text-[var(--ae-text-secondary)]" />
          <h1 className="text-3xl font-medium text-[var(--ae-text-primary)]">Open Source Licenses</h1>
        </div>
        <p className="text-[var(--ae-text-secondary)]">
          License details for {LEGAL_INFO.productName} and major third-party open-source dependencies.
        </p>
      </div>

      <DocsCard>
        <DocsCardHeader>
          <DocsCardTitle>{LEGAL_INFO.productName} license</DocsCardTitle>
        </DocsCardHeader>
        <DocsCardContent className="space-y-3">
          <div className="flex flex-wrap items-center gap-2">
            <Tag tone="warn">{LEGAL_INFO.license.spdx}</Tag>
            <span className="text-sm text-[var(--ae-text-secondary)]">{LEGAL_INFO.license.fullText}</span>
          </div>
          <p className="text-sm text-[var(--ae-text-primary)]">{LEGAL_INFO.disclaimer}</p>
          <p className="text-sm text-[var(--ae-text-secondary)]">{LEGAL_INFO.trademarkNotice}</p>
        </DocsCardContent>
      </DocsCard>

      <DocsCard>
        <DocsCardHeader>
          <DocsCardTitle className="flex items-center gap-2">
            <Package strokeWidth={1.5} aria-hidden="true" className="h-5 w-5 text-[var(--ae-text-secondary)]" />
            Core technology stack
          </DocsCardTitle>
        </DocsCardHeader>
        <DocsCardContent>
          <div className="flex flex-wrap gap-2">
            {CREDITS_INFO.technologies.map((tech) => (
              <Tag key={tech} tone="neutral">
                {tech}
              </Tag>
            ))}
          </div>
        </DocsCardContent>
      </DocsCard>

      <DocsCard>
        <DocsCardHeader>
          <DocsCardTitle>Third-party attributions</DocsCardTitle>
          <DocsCardDescription>Major open-source libraries included in the panel and backend</DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent>
          <DocsTable>
            <DocsTableHeader>
              <DocsTableRow>
                <DocsTableHead className="w-44">Library</DocsTableHead>
                <DocsTableHead className="w-28">License</DocsTableHead>
                <DocsTableHead>Role</DocsTableHead>
                <DocsTableHead className="w-16 text-right">Text</DocsTableHead>
              </DocsTableRow>
            </DocsTableHeader>
            <DocsTableBody>
              {THIRD_PARTY_LICENSES.map((lib) => (
                <DocsTableRow key={lib.name}>
                  <DocsTableCell className="font-medium text-[var(--ae-text-primary)]">
                    {lib.name}
                  </DocsTableCell>
                  <DocsTableCell>
                    <Tag tone="mono">{lib.license}</Tag>
                  </DocsTableCell>
                  <DocsTableCell>{lib.description}</DocsTableCell>
                  <DocsTableCell className="text-right">
                    <a
                      href={lib.url}
                      target="_blank"
                      rel="noopener noreferrer"
                      aria-label={`View ${lib.name} license`}
                      className="inline-flex text-[var(--ae-text-secondary)] transition-[color] duration-[var(--ae-duration-fast)] ease-[var(--ae-ease)] hover:text-[var(--ae-text-primary)]"
                    >
                      <ExternalLink strokeWidth={1.5} aria-hidden="true" className="h-4 w-4" />
                    </a>
                  </DocsTableCell>
                </DocsTableRow>
              ))}
            </DocsTableBody>
          </DocsTable>
        </DocsCardContent>
      </DocsCard>

      <DocsCard>
        <DocsCardHeader>
          <DocsCardTitle>License questions</DocsCardTitle>
        </DocsCardHeader>
        <DocsCardContent>
          <p>
            For questions about third-party attributions or commercial licensing, visit{' '}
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
