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
} from '@/components/docs'
import { Tag } from '@/ui'
import { Metadata } from 'next'
import {
  Code,
  Contrast,
  Image as ImageIcon,
  Palette,
  RotateCcw,
  Sun,
  Terminal,
} from 'lucide-react'

export const metadata: Metadata = {
  title: 'Customization - Aelion Cloud',
  description: 'Configure Aelion Vantage themes, Light-mode dark console toggle, WCAG-checked brand colors, and custom CSS.',
}

const themeModes = [
  {
    name: 'Light',
    tag: 'Chalk-Slate',
    description:
      'High-legibility light surfaces (#F4F5F8 canvas, #FFFFFF cards) paired with a harmonized Chalk-Slate console and Aelion Iris (#5835C4) accent.',
  },
  {
    name: 'Dark',
    tag: 'Obsidian',
    description:
      'Low-glare dark surfaces (#111318 canvas, #181B22 cards) paired with an Obsidian console (#0D0E12) and bright Iris (#A98FFF) accent.',
  },
  {
    name: 'System',
    tag: 'Automatic',
    description:
      'Follows your operating system appearance preference and switches automatically when the OS theme changes.',
  },
  {
    name: 'High-Contrast',
    tag: 'OS prefers-contrast',
    description:
      'Activates automatically when your OS or browser enables increased contrast (prefers-contrast: more), sharpening borders, ink, and status colors across Light and Dark modes.',
  },
] as const

const brandingFields = [
  ['siteName', 'Instance name shown in the top bar, login screen, and browser tab title.'],
  ['siteDescription', 'Short deployment label displayed on the login page and metadata.'],
  ['logoUrl', 'Custom logo image URL rendered in panel chrome.'],
  ['faviconUrl', 'Custom browser favicon URL.'],
  ['primaryColor', 'Primary action button surface. Defaults to Vantage neutral ink (#181A20 light / #EDEFF4 dark).'],
  ['accentColor', 'Active indicator, focus ring, and chart trace. Defaults to Aelion Iris (#5835C4 light / #A98FFF dark).'],
  ['successColor', 'Live / healthy operational status token (default #157347).'],
  ['warningColor', 'Draining / degraded warning token (default #945600).'],
  ['dangerColor', 'Fault and destructive confirmation token (default #C22930).'],
  ['customCss', 'Sanitized CSS overrides injected immediately after save.'],
] as const

export default function CustomizationPage() {
  return (
    <div className="flex flex-col gap-8">
      <header className="flex items-start gap-3">
        <div
          className="flex h-11 w-11 shrink-0 items-center justify-center rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-elevated)] text-[var(--ae-text-secondary)]"
          aria-hidden="true"
        >
          <Palette size={20} strokeWidth={1.5} />
        </div>
        <div className="flex min-w-0 flex-col gap-1">
          <div className="flex flex-wrap items-center gap-2">
            <h1 className="text-[1.5rem] font-medium leading-tight tracking-[-0.015em] text-[var(--ae-text-primary)]">
              Customization &amp; Aelion Vantage
            </h1>
            <Tag tone="accent">Aelion Vantage</Tag>
          </div>
          <p className="text-[0.875rem] leading-relaxed text-[var(--ae-text-secondary)]">
            Tune operator themes, console contrast, instance identity, WCAG-checked brand colors, and sanitized custom CSS.
          </p>
        </div>
      </header>

      {/* Themes */}
      <DocsCard>
        <DocsCardHeader>
          <div className="flex items-center gap-2">
            <Sun size={18} strokeWidth={1.5} aria-hidden="true" className="text-[var(--ae-status-warn)]" />
            <DocsCardTitle>Theme Modes &amp; Accessibility</DocsCardTitle>
          </div>
          <DocsCardDescription>
            Per-user appearance settings available from the top bar theme toggle and OS preferences.
          </DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent className="space-y-4">
          <div className="grid gap-3 md:grid-cols-2">
            {themeModes.map((mode) => (
              <div
                key={mode.name}
                className="rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-elevated)] p-4"
              >
                <div className="mb-1.5 flex items-center justify-between gap-2">
                  <h3 className="text-[0.9375rem] font-medium text-[var(--ae-text-primary)]">
                    {mode.name}
                  </h3>
                  <Tag tone="neutral">{mode.tag}</Tag>
                </div>
                <p className="text-[0.8125rem] leading-relaxed text-[var(--ae-text-secondary)]">
                  {mode.description}
                </p>
              </div>
            ))}
          </div>

          <p className="text-[0.8125rem] text-[var(--ae-text-secondary)]">
            Aelion Vantage pairs <strong className="font-medium text-[var(--ae-text-primary)]">Barlow</strong> for interface copy with{' '}
            <strong className="font-medium text-[var(--ae-text-primary)]">IBM Plex Mono</strong> for consoles, metrics, and code blocks, and respects{' '}
            <code className="font-mono text-[var(--ae-text-primary)]">prefers-reduced-transparency</code> automatically.
          </p>
        </DocsCardContent>
      </DocsCard>

      {/* Light-mode Dark Console Toggle */}
      <DocsCard>
        <DocsCardHeader>
          <div className="flex items-center gap-2">
            <Terminal size={18} strokeWidth={1.5} aria-hidden="true" className="text-[var(--ae-text-secondary)]" />
            <DocsCardTitle>Light-Mode Dark Console Toggle</DocsCardTitle>
          </div>
          <DocsCardDescription>
            Keep the dashboard in Light mode while viewing server logs on a dark Obsidian terminal.
          </DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent className="space-y-3 text-[0.875rem] leading-relaxed text-[var(--ae-text-secondary)]">
          <p>
            In Light mode, the live server console defaults to a harmonized Chalk-Slate surface so switching between tables and logs causes minimal eye strain. If you prefer a traditional dark terminal viewport, flip the{' '}
            <strong className="font-medium text-[var(--ae-text-primary)]">Dark console</strong> switch in the console toolbar (under the overflow menu on small screens).
          </p>
          <p className="text-[0.8125rem]">
            The toggle sets <code className="rounded-[var(--ae-radius-xs)] bg-[var(--ae-bg-elevated)] px-1.5 py-0.5 font-mono text-[var(--ae-text-primary)]">data-console-theme=&quot;dark&quot;</code> on the console instrument without changing the rest of the dashboard theme.
          </p>
        </DocsCardContent>
      </DocsCard>

      {/* Instance Branding & WCAG Contrast Guard */}
      <DocsCard>
        <DocsCardHeader>
          <div className="flex items-center gap-2">
            <ImageIcon size={18} strokeWidth={1.5} aria-hidden="true" className="text-[var(--ae-text-secondary)]" />
            <DocsCardTitle>Instance Branding &amp; WCAG Contrast Guard</DocsCardTitle>
          </div>
          <DocsCardDescription>
            Configured globally by administrators under <strong className="font-medium text-[var(--ae-text-primary)]">Admin → Branding</strong>.
          </DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent className="space-y-4">
          <DocsTable>
            <DocsTableHeader>
              <DocsTableRow>
                <DocsTableHead>Field</DocsTableHead>
                <DocsTableHead>Purpose</DocsTableHead>
              </DocsTableRow>
            </DocsTableHeader>
            <DocsTableBody>
              {brandingFields.map(([field, desc]) => (
                <DocsTableRow key={field}>
                  <DocsTableCell className="font-mono text-[var(--ae-text-primary)]">
                    {field}
                  </DocsTableCell>
                  <DocsTableCell>{desc}</DocsTableCell>
                </DocsTableRow>
              ))}
            </DocsTableBody>
          </DocsTable>

          <div className="grid gap-3 md:grid-cols-2">
            <div className="rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-elevated)] p-4">
              <div className="mb-1.5 flex items-center gap-2">
                <Contrast size={16} strokeWidth={1.5} aria-hidden="true" className="text-[var(--ae-accent)]" />
                <h3 className="text-[0.875rem] font-medium text-[var(--ae-text-primary)]">
                  Automatic WCAG 2.1 contrast solver
                </h3>
              </div>
              <p className="text-[0.8125rem] leading-relaxed text-[var(--ae-text-secondary)]">
                Any custom hex color is automatically adjusted into separate Light and Dark tokens that meet at least a <strong className="font-medium text-[var(--ae-text-primary)]">4.5:1</strong> contrast ratio against Vantage surfaces, with paired high-contrast foreground text.
              </p>
            </div>

            <div className="rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-elevated)] p-4">
              <div className="mb-1.5 flex items-center gap-2">
                <RotateCcw size={16} strokeWidth={1.5} aria-hidden="true" className="text-[var(--ae-text-secondary)]" />
                <h3 className="text-[0.875rem] font-medium text-[var(--ae-text-primary)]">
                  Reset to Vantage defaults
                </h3>
              </div>
              <p className="text-[0.8125rem] leading-relaxed text-[var(--ae-text-secondary)]">
                Whenever any palette override is active, click <strong className="font-medium text-[var(--ae-text-primary)]">Reset to Vantage defaults</strong> in the Colors card header and save to restore Aelion Iris and the default neutral action palette.
              </p>
            </div>
          </div>
        </DocsCardContent>
      </DocsCard>

      {/* Custom CSS */}
      <DocsCard>
        <DocsCardHeader>
          <div className="flex items-center gap-2">
            <Code size={18} strokeWidth={1.5} aria-hidden="true" className="text-[var(--ae-text-secondary)]" />
            <DocsCardTitle>Custom CSS Overrides</DocsCardTitle>
          </div>
          <DocsCardDescription>
            Target canonical <code className="font-mono text-[var(--ae-text-primary)]">--ae-*</code> design tokens rather than generated utility classes.
          </DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent className="space-y-3">
          <DocsCode
            lang="text"
            code={`/* Example: adjust sidebar and card corner radius */
:root {
  --ae-radius-md: 8px;
  --ae-radius-sm: 4px;
}`}
          />
          <DocsAlert>
            <Palette size={16} strokeWidth={1.5} aria-hidden="true" />
            <DocsAlertTitle>Sanitized on render</DocsAlertTitle>
            <DocsAlertDescription>
              Custom CSS is sanitized before injection so unsafe imports or script URLs are stripped. Deeper structural changes belong in the Next.js frontend source rather than instance CSS.
            </DocsAlertDescription>
          </DocsAlert>
        </DocsCardContent>
      </DocsCard>
    </div>
  )
}
