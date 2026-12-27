import { DocsAlert, DocsAlertDescription, DocsAlertTitle, DocsCard, DocsCardContent } from '@/components/docs'
import { ActionButton } from '@/ui'
import { Metadata } from 'next'
import Link from 'next/link'
import { 
  Palette,
  Lightbulb,
  ArrowLeft,
  ArrowRight,
  Type,
  FileText,
  Image as ImageIcon
} from 'lucide-react'

export const metadata: Metadata = {
  title: 'Branding - Setup Guide - Aelion Cloud Documentation',
  description: 'Learn how to customize branding in Aelion Cloud',
}

export default function BrandingPage() {
  return (
    <div className="flex flex-col gap-8">
      <nav className="flex flex-wrap items-center gap-2 text-[0.8125rem] text-[var(--ae-text-muted)] [&_a]:transition-[color] [&_a]:hover:text-[var(--ae-text-primary)] [&_[aria-current='page']]:font-medium [&_[aria-current='page']]:text-[var(--ae-text-primary)]" aria-label="Breadcrumb">
        <Link href="/docs/setup">Setup Guide</Link>
        <span>/</span>
        <span aria-current="page">Branding</span>
      </nav>

      <header className="flex items-center gap-3">
        <div className="flex h-11 w-11 shrink-0 items-center justify-center rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-elevated)] text-[var(--ae-text-secondary)]" aria-hidden>
          <Palette strokeWidth={1.5} className="text-[var(--ae-text-secondary)]" />
        </div>
        <div className="flex min-w-0 flex-col gap-1 [&_h1]:text-[1.5rem] [&_h1]:font-medium [&_h1]:leading-tight [&_h1]:tracking-[-0.015em] [&_h1]:text-[var(--ae-text-primary)] [&_p]:text-[0.875rem] [&_p]:text-[var(--ae-text-secondary)]">
          <h1>Branding</h1>
          <p>Customize your panel&apos;s appearance and identity</p>
        </div>
      </header>

      <p className="text-[1rem] leading-relaxed text-[var(--ae-text-secondary)]">
        Personalize your Aelion Cloud installation with custom branding. 
        These settings affect how your panel appears to users.
      </p>

      <div className="flex flex-col gap-6">
        <h2 className="text-[1.125rem] font-medium leading-tight text-[var(--ae-text-primary)]">Branding Options</h2>
        
        <DocsCard className="border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)]">
          <DocsCardContent className="p-4 space-y-4">
            <div className="flex items-start gap-3">
              <Type strokeWidth={1.5} className="h-5 w-5 text-[var(--ae-text-secondary)] mt-0.5" />
              <div>
                <h3 className="font-medium text-[var(--ae-text-primary)]">Site Name</h3>
                <p className="text-sm text-[var(--ae-text-secondary)] mt-1">
                  The name displayed in the header, browser title, and various UI elements.
                  Default is &quot;Aelion Cloud&quot;.
                </p>
                <div className="mt-2 p-2 rounded bg-[var(--ae-bg-elevated)] text-sm">
                  <span className="text-[var(--ae-text-secondary)]">Example:</span>
                  <span className="text-[var(--ae-text-primary)] ml-2">My Gaming Network</span>
                </div>
              </div>
            </div>
          </DocsCardContent>
        </DocsCard>

        <DocsCard className="border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)]">
          <DocsCardContent className="p-4 space-y-4">
            <div className="flex items-start gap-3">
              <FileText strokeWidth={1.5} className="h-5 w-5 text-[var(--ae-text-secondary)] mt-0.5" />
              <div>
                <h3 className="font-medium text-[var(--ae-text-primary)]">Site Description</h3>
                <p className="text-sm text-[var(--ae-text-secondary)] mt-1">
                  A short description shown on the login page and used for SEO purposes.
                  Keep it brief and descriptive.
                </p>
                <div className="mt-2 p-2 rounded bg-[var(--ae-bg-elevated)] text-sm">
                  <span className="text-[var(--ae-text-secondary)]">Example:</span>
                  <span className="text-[var(--ae-text-primary)] ml-2">Premium Minecraft Server Hosting</span>
                </div>
              </div>
            </div>
          </DocsCardContent>
        </DocsCard>

        <h2 className="text-[1.125rem] font-medium leading-tight text-[var(--ae-text-primary)]">Where Branding Appears</h2>
        
        <ul className="text-[var(--ae-text-primary)] space-y-2">
          <li>• <strong>Login Page:</strong> Site name and description are prominently displayed</li>
          <li>• <strong>Browser Tab:</strong> Site name appears in the page title</li>
          <li>• <strong>Sidebar:</strong> Site name shown in the navigation header</li>
          <li>• <strong>Emails:</strong> Used in notification emails (if configured)</li>
        </ul>

        <h2 className="text-[1.125rem] font-medium leading-tight text-[var(--ae-text-primary)]">Advanced Customization</h2>
        
        <DocsAlert className="bg-[var(--ae-bg-elevated)] border-[var(--ae-border-subtle)]">
          <ImageIcon strokeWidth={1.5} className="h-4 w-4 text-[var(--ae-text-secondary)]" />
          <DocsAlertTitle className="text-[var(--ae-text-primary)]">Logo & Colors</DocsAlertTitle>
          <DocsAlertDescription className="text-[var(--ae-text-secondary)]">
            Additional branding options like custom logos and color themes can be configured 
            in the System Configuration panel after setup. Navigate to Settings → Branding 
            to upload a logo and customize colors.
          </DocsAlertDescription>
        </DocsAlert>

        <DocsAlert className="bg-[var(--ae-bg-elevated)] border-[var(--ae-border-subtle)]">
          <Lightbulb strokeWidth={1.5} className="h-4 w-4 text-[var(--ae-text-primary)]" />
          <DocsAlertTitle className="text-[var(--ae-text-primary)]">Tip</DocsAlertTitle>
          <DocsAlertDescription className="text-[var(--ae-text-secondary)]">
            All branding settings can be changed later in the System Configuration panel. 
            The setup wizard just configures the essential settings to get you started.
          </DocsAlertDescription>
        </DocsAlert>
      </div>

      <div className="flex flex-col gap-8r">
        <Link href="/docs/setup/admin-account">
          <ActionButton variant="ghost" className="text-[var(--ae-text-secondary)] hover:text-[var(--ae-text-primary)]">
            <ArrowLeft strokeWidth={1.5} className="h-4 w-4 mr-2" />
            Admin Account
          </ActionButton>
        </Link>
        <Link href="/docs/setup/urls">
          <ActionButton variant="ghost" className="text-[var(--ae-text-secondary)] hover:text-[var(--ae-text-primary)]">
            Public Panel URL
            <ArrowRight strokeWidth={1.5} className="h-4 w-4 ml-2" />
          </ActionButton>
        </Link>
      </div>
    </div>
  )
}
