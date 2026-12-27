import {
  DocsAlert,
  DocsAlertDescription,
  DocsAlertTitle,
  DocsCard,
  DocsCardContent,
  DocsCardDescription,
  DocsCardHeader,
  DocsCardTitle,
} from '@/components/docs'
import { ActionButton } from '@/ui'
import { Metadata } from 'next'
import Link from 'next/link'
import {
  ArrowLeft,
  ArrowRight,
  FileText,
  Lightbulb,
  Palette,
  Sparkles,
  Type,
} from 'lucide-react'

export const metadata: Metadata = {
  title: 'Branding - Setup Guide - Aelion Cloud Documentation',
  description: 'Set instance identity in Step 4 of setup and review Aelion Vantage visual defaults.',
}

export default function BrandingPage() {
  return (
    <div className="flex flex-col gap-8">
      <nav
        className="flex flex-wrap items-center gap-2 text-[0.8125rem] text-[var(--ae-text-muted)] [&_a]:transition-[color] [&_a]:hover:text-[var(--ae-text-primary)]"
        aria-label="Breadcrumb"
      >
        <Link href="/docs/setup">Setup Guide</Link>
        <span aria-hidden="true">/</span>
        <span aria-current="page" className="font-medium text-[var(--ae-text-primary)]">
          Branding
        </span>
      </nav>

      <header className="flex items-start gap-3">
        <div
          className="flex h-11 w-11 shrink-0 items-center justify-center rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-elevated)] text-[var(--ae-text-secondary)]"
          aria-hidden="true"
        >
          <Palette size={20} strokeWidth={1.5} />
        </div>
        <div className="flex min-w-0 flex-col gap-1">
          <h1 className="text-[1.5rem] font-medium leading-tight tracking-[-0.015em] text-[var(--ae-text-primary)]">
            Branding
          </h1>
          <p className="text-[0.875rem] leading-relaxed text-[var(--ae-text-secondary)]">
            Step 4 names your panel instance. Logos, custom accent colors, and CSS overrides live under Admin → Branding after setup finishes.
          </p>
        </div>
      </header>

      <DocsCard>
        <DocsCardHeader>
          <DocsCardTitle>Wizard Fields</DocsCardTitle>
          <DocsCardDescription>
            Stored in panel settings and applied immediately across the dashboard.
          </DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent className="grid gap-3 md:grid-cols-2">
          <div className="rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-elevated)] p-4">
            <div className="mb-1.5 flex items-center gap-2">
              <Type size={16} strokeWidth={1.5} aria-hidden="true" className="text-[var(--ae-text-secondary)]" />
              <h3 className="text-[0.875rem] font-medium text-[var(--ae-text-primary)]">Site name</h3>
            </div>
            <p className="text-[0.8125rem] leading-relaxed text-[var(--ae-text-secondary)]">
              Shown in the top navigation bar, login page, and browser tab title. Defaults to{' '}
              <code className="font-mono text-[var(--ae-text-primary)]">Aelion Cloud</code>.
            </p>
          </div>

          <div className="rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-elevated)] p-4">
            <div className="mb-1.5 flex items-center gap-2">
              <FileText size={16} strokeWidth={1.5} aria-hidden="true" className="text-[var(--ae-text-secondary)]" />
              <h3 className="text-[0.875rem] font-medium text-[var(--ae-text-primary)]">Description</h3>
            </div>
            <p className="text-[0.8125rem] leading-relaxed text-[var(--ae-text-secondary)]">
              Short label for this deployment shown on the login screen and page metadata. Keep it to one line.
            </p>
          </div>
        </DocsCardContent>
      </DocsCard>

      <DocsCard>
        <DocsCardHeader>
          <div className="flex items-center gap-2">
            <Sparkles size={18} strokeWidth={1.5} aria-hidden="true" className="text-[var(--ae-accent)]" />
            <DocsCardTitle>Aelion Vantage Defaults</DocsCardTitle>
          </div>
          <DocsCardDescription>
            Active automatically on every fresh installation.
          </DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent className="space-y-3 text-[0.875rem] leading-relaxed text-[var(--ae-text-secondary)]">
          <ul className="space-y-2">
            <li>
              <strong className="font-medium text-[var(--ae-text-primary)]">Typography:</strong>{' '}
              Barlow for interface copy and headings; IBM Plex Mono for live consoles, logs, and code blocks.
            </li>
            <li>
              <strong className="font-medium text-[var(--ae-text-primary)]">Accent palette:</strong>{' '}
              Aelion Iris (<code className="font-mono text-[var(--ae-text-primary)]">#5835C4</code> in Light mode,{' '}
              <code className="font-mono text-[var(--ae-text-primary)]">#A98FFF</code> in Dark mode) with neutral ink primary actions.
            </li>
            <li>
              <strong className="font-medium text-[var(--ae-text-primary)]">WCAG contrast guard:</strong>{' '}
              When you customize brand colors later in <strong className="font-medium text-[var(--ae-text-primary)]">Admin → Branding</strong>, the panel solves accessible Light and Dark variants automatically to maintain at least 4.5:1 WCAG 2.1 contrast.
            </li>
          </ul>
        </DocsCardContent>
      </DocsCard>

      <DocsAlert>
        <Lightbulb size={16} strokeWidth={1.5} aria-hidden="true" />
        <DocsAlertTitle>Full customization after setup</DocsAlertTitle>
        <DocsAlertDescription>
          Upload custom logo and favicon URLs, adjust brand colors with live Light/Dark previews, reset back to Vantage defaults, or inject sanitized custom CSS in{' '}
          <Link href="/docs/customization" className="text-[var(--ae-text-primary)] underline underline-offset-2">
            Customization
          </Link>
          .
        </DocsAlertDescription>
      </DocsAlert>

      <div className="flex items-center justify-between gap-4 border-t border-[var(--ae-border-subtle)] pt-4">
        <ActionButton variant="ghost" asChild>
          <Link href="/docs/setup/admin-account">
            <ArrowLeft size={15} strokeWidth={1.5} aria-hidden="true" />
            <span>Setup Token &amp; Admin</span>
          </Link>
        </ActionButton>
        <ActionButton variant="ghost" asChild>
          <Link href="/docs/setup/urls">
            <span>Public Panel URL</span>
            <ArrowRight size={15} strokeWidth={1.5} aria-hidden="true" />
          </Link>
        </ActionButton>
      </div>
    </div>
  )
}
