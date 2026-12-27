'use client'

import { DocsCard, DocsCardContent, DocsCardDescription, DocsCardHeader, DocsCardTitle } from '@/components/docs'
import { ActionButton, Tag } from '@/ui'
import { LEGAL_INFO, CREDITS_INFO } from '@/lib/constants'
import { ScrollText, ArrowLeft, ExternalLink, Package } from 'lucide-react'
import Link from 'next/link'

// Third-party licenses used in the project
const licenses = [
  {
    name: 'Next.js',
    license: 'MIT',
    url: 'https://github.com/vercel/next.js/blob/canary/license.md',
    description: 'The React Framework for the Web',
  },
  {
    name: 'React',
    license: 'MIT',
    url: 'https://github.com/facebook/react/blob/main/LICENSE',
    description: 'A JavaScript library for building user interfaces',
  },
  {
    name: 'TypeScript',
    license: 'Apache-2.0',
    url: 'https://github.com/microsoft/TypeScript/blob/main/LICENSE.txt',
    description: 'TypeScript is a superset of JavaScript that compiles to clean JavaScript output',
  },
  {
    name: 'TailwindCSS',
    license: 'MIT',
    url: 'https://github.com/tailwindlabs/tailwindcss/blob/master/LICENSE',
    description: 'A utility-first CSS framework for rapid UI development',
  },
  {
    name: 'shadcn/ui',
    license: 'MIT',
    url: 'https://github.com/shadcn-ui/ui/blob/main/LICENSE.md',
    description: 'Beautifully designed components built with Radix UI and Tailwind CSS',
  },
  {
    name: 'Radix UI',
    license: 'MIT',
    url: 'https://github.com/radix-ui/primitives/blob/main/LICENSE',
    description: 'Unstyled, accessible components for building high-quality design systems',
  },
  {
    name: 'Lucide Icons',
    license: 'ISC',
    url: 'https://github.com/lucide-icons/lucide/blob/main/LICENSE',
    description: 'Beautiful & consistent icon toolkit',
  },
  {
    name: 'Connect RPC',
    license: 'Apache-2.0',
    url: 'https://github.com/connectrpc/connect-es/blob/main/LICENSE',
    description: 'Type-safe RPC for browser and Node.js (gRPC-compatible)',
  },
  {
    name: 'chi',
    license: 'MIT',
    url: 'https://github.com/go-chi/chi/blob/master/LICENSE',
    description: 'Lightweight HTTP router for the Go backend',
  },
  {
    name: 'sqlc',
    license: 'Apache-2.0',
    url: 'https://github.com/sqlc-dev/sqlc/blob/main/LICENSE',
    description: 'Compile SQL to type-safe Go for the backend data layer',
  },
  {
    name: 'Zustand',
    license: 'MIT',
    url: 'https://github.com/pmndrs/zustand/blob/main/LICENSE',
    description: 'A small, fast and scalable state management solution',
  },
  {
    name: 'Axios',
    license: 'MIT',
    url: 'https://github.com/axios/axios/blob/v1.x/LICENSE',
    description: 'Promise based HTTP client for the browser and Node.js',
  },
  {
    name: 'date-fns',
    license: 'MIT',
    url: 'https://github.com/date-fns/date-fns/blob/main/LICENSE.md',
    description: 'Modern JavaScript date utility library',
  },
  {
    name: 'Sonner',
    license: 'MIT',
    url: 'https://github.com/emilkowalski/sonner/blob/main/LICENSE',
    description: 'An opinionated toast component for React',
  },
]

export default function LicensesPage() {
  return (
    <div className="space-y-8">
      {/* Header */}
      <div>
        <Link href="/docs/legal">
          <ActionButton variant="ghost" size="sm" className="text-[var(--ae-text-secondary)] hover:text-[var(--ae-text-primary)] mb-4 -ml-2">
            <ArrowLeft strokeWidth={1.5} className="h-4 w-4 mr-1" />
            Back to Legal
          </ActionButton>
        </Link>
        <div className="flex items-center gap-3 mb-2">
          <ScrollText strokeWidth={1.5} className="h-8 w-8 text-[var(--ae-status-warn)]" />
          <h1 className="text-3xl font-medium text-[var(--ae-text-primary)]">Open Source Licenses</h1>
        </div>
        <p className="text-[var(--ae-text-secondary)]">
          Third-party software and open source licenses used in {LEGAL_INFO.productName}.
        </p>
      </div>

      {/* Acknowledgment */}
      <DocsCard className="border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)]">
        <DocsCardHeader>
          <DocsCardTitle className="text-[var(--ae-text-primary)]">Acknowledgments</DocsCardTitle>
          <DocsCardDescription>
            {LEGAL_INFO.productName} is built upon the work of many talented open source developers and projects.
          </DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent>
          <p className="text-[var(--ae-text-primary)] text-sm">
            We are grateful to the open source community for providing the tools and libraries that make this software possible. Below is a list of the major third-party dependencies used in this project, along with their respective licenses.
          </p>
        </DocsCardContent>
      </DocsCard>

      {/* Technology Stack */}
      <DocsCard className="border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)]">
        <DocsCardHeader>
          <DocsCardTitle className="text-[var(--ae-text-primary)] flex items-center gap-2">
            <Package strokeWidth={1.5} className="h-5 w-5" />
            Technology Stack
          </DocsCardTitle>
        </DocsCardHeader>
        <DocsCardContent>
          <div className="flex flex-wrap gap-2">
            {CREDITS_INFO.technologies.map((tech) => (
              <Tag key={tech} tone="neutral" className="text-sm">
                {tech}
              </Tag>
            ))}
          </div>
        </DocsCardContent>
      </DocsCard>

      {/* Licenses List */}
      <div className="space-y-4">
        <h2 className="text-xl font-semibold text-[var(--ae-text-primary)]">Third-Party Licenses</h2>
        <div className="grid gap-3">
          {licenses.map((lib) => (
            <DocsCard key={lib.name} className="border-[var(--ae-border-subtle)] bg-[var(--ae-bg-elevated)]">
              <DocsCardContent className="py-4">
                <div className="flex items-start justify-between gap-4">
                  <div className="flex-1 min-w-0">
                    <div className="flex items-center gap-2 mb-1">
                      <h3 className="font-medium text-[var(--ae-text-primary)]">{lib.name}</h3>
                      <Tag tone="neutral" className="text-xs">
                        {lib.license}
                      </Tag>
                    </div>
                    <p className="text-sm text-[var(--ae-text-secondary)] truncate">{lib.description}</p>
                  </div>
                  <a
                    href={lib.url}
                    target="_blank"
                    rel="noopener noreferrer"
                    className="text-[var(--ae-text-secondary)] hover:text-[var(--ae-text-primary)] transition-[color,background-color,border-color] duration-[var(--ae-duration-fast)] ease-[var(--ae-ease)] shrink-0"
                    title="View license"
                  >
                    <ExternalLink strokeWidth={1.5} className="h-4 w-4" />
                  </a>
                </div>
              </DocsCardContent>
            </DocsCard>
          ))}
        </div>
      </div>

      {/* License Notice */}
      <DocsCard className="border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)]">
        <DocsCardHeader>
          <DocsCardTitle className="text-[var(--ae-text-primary)]">License Compliance</DocsCardTitle>
        </DocsCardHeader>
        <DocsCardContent className="space-y-4">
          <p className="text-[var(--ae-text-primary)] text-sm">
            All third-party software included in {LEGAL_INFO.productName} is used in compliance with their respective licenses. The licenses listed above (MIT, Apache-2.0, ISC) are permissive open source licenses that allow for commercial use, modification, and distribution.
          </p>
          <p className="text-[var(--ae-text-primary)] text-sm">
            If you believe any license terms have been violated or if you have questions about the use of any third-party software in this project, please contact us at{' '}
            <a href={LEGAL_INFO.company.website} target="_blank" rel="noopener noreferrer" className="text-[var(--ae-text-primary)] underline-offset-2 hover:text-[var(--ae-text-primary)] hover:underline">
              {LEGAL_INFO.company.website}
            </a>.
          </p>
        </DocsCardContent>
      </DocsCard>

      {/* Our License */}
      <DocsCard className="bg-[var(--ae-bg-elevated)] border-[var(--ae-border-subtle)]">
        <DocsCardHeader>
          <DocsCardTitle className="text-[var(--ae-text-primary)]">{LEGAL_INFO.productName} License</DocsCardTitle>
        </DocsCardHeader>
        <DocsCardContent className="space-y-4">
          <div className="flex items-center gap-2">
            <Tag className="bg-[var(--ae-bg-elevated)] text-[var(--ae-status-warn)] border-[var(--ae-border-subtle)]">
              {LEGAL_INFO.license.type}
            </Tag>
            <span className="text-[var(--ae-text-secondary)] text-sm">{LEGAL_INFO.license.fullText}</span>
          </div>
          <p className="text-[var(--ae-text-primary)] text-sm">
            {LEGAL_INFO.disclaimer}
          </p>
          <p className="text-[var(--ae-text-secondary)] text-sm italic">
            {LEGAL_INFO.trademarkNotice}
          </p>
        </DocsCardContent>
      </DocsCard>

      {/* Copyright */}
      <div className="text-center pt-4 border-t border-[var(--ae-border-subtle)]">
        <p className="text-sm text-[var(--ae-text-secondary)]">
          {LEGAL_INFO.getCopyrightNotice()}
        </p>
      </div>
    </div>
  )
}
