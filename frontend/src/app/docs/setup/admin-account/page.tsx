import { DocsAlert, DocsAlertDescription, DocsAlertTitle, DocsCard, DocsCardContent } from '@/components/docs'
import { ActionButton } from '@/ui'
import { Metadata } from 'next'
import Link from 'next/link'
import { 
  User,
  AlertTriangle,
  Lightbulb,
  ArrowLeft,
  ArrowRight,
  Shield,
  Key,
  Check,
  Copy
} from 'lucide-react'

export const metadata: Metadata = {
  title: 'Admin Account - Setup Guide - Aelion Cloud Documentation',
  description: 'Learn how to create the admin account in Aelion Cloud',
}

export default function AdminAccountPage() {
  return (
    <div className="flex flex-col gap-8">
      <nav className="flex flex-wrap items-center gap-2 text-[0.8125rem] text-[var(--ae-text-muted)] [&_a]:transition-[color] [&_a]:hover:text-[var(--ae-text-primary)] [&_[aria-current='page']]:font-medium [&_[aria-current='page']]:text-[var(--ae-text-primary)]" aria-label="Breadcrumb">
        <Link href="/docs/setup">Setup Guide</Link>
        <span>/</span>
        <span aria-current="page">Admin Account</span>
      </nav>

      <header className="flex items-center gap-3">
        <div className="flex h-11 w-11 shrink-0 items-center justify-center rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-elevated)] text-[var(--ae-text-secondary)]" aria-hidden>
          <User strokeWidth={1.5} className="text-[var(--ae-text-secondary)]" />
        </div>
        <div className="flex min-w-0 flex-col gap-1 [&_h1]:text-[1.5rem] [&_h1]:font-medium [&_h1]:leading-tight [&_h1]:tracking-[-0.015em] [&_h1]:text-[var(--ae-text-primary)] [&_p]:text-[0.875rem] [&_p]:text-[var(--ae-text-secondary)]">
          <h1>Admin Account</h1>
          <p>Create your administrator account</p>
        </div>
      </header>

      <p className="text-[1rem] leading-relaxed text-[var(--ae-text-secondary)]">
        The admin account is the first user account created during setup. This account has full 
        administrative privileges and cannot be deleted.
      </p>

      <div className="flex flex-col gap-6">
        <h2 className="text-[1.125rem] font-medium leading-tight text-[var(--ae-text-primary)]">Required Fields</h2>
        
        <DocsCard className="border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)]">
          <DocsCardContent className="p-4 space-y-4">
            <div>
              <h3 className="font-medium text-[var(--ae-text-primary)] flex items-center gap-2">
                <User strokeWidth={1.5} className="h-4 w-4 text-[var(--ae-text-secondary)]" />
                Username
              </h3>
              <p className="text-sm text-[var(--ae-text-secondary)] mt-1">
                The username you&apos;ll use to log in. Default is <code className="bg-[var(--ae-bg-elevated)] text-[var(--ae-text-primary)] px-2 py-0.5 rounded">admin</code>.
                Choose something memorable but not easily guessable.
              </p>
            </div>
          </DocsCardContent>
        </DocsCard>

        <DocsCard className="border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)]">
          <DocsCardContent className="p-4 space-y-4">
            <div>
              <h3 className="font-medium text-[var(--ae-text-primary)] flex items-center gap-2">
                <span className="text-[var(--ae-text-secondary)]">@</span>
                Email Address
              </h3>
              <p className="text-sm text-[var(--ae-text-secondary)] mt-1">
                A valid email address for account recovery and notifications. 
                This will also be used for any email-based features in the future.
              </p>
            </div>
          </DocsCardContent>
        </DocsCard>

        <h2 className="text-[1.125rem] font-medium leading-tight text-[var(--ae-text-primary)]">Password Options</h2>
        
        <p className="text-[var(--ae-text-primary)]">
          You have two options for setting your admin password:
        </p>

        <div className="grid gap-4 md:grid-cols-2">
          <DocsCard className="border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)]">
            <DocsCardContent className="p-4">
              <div className="flex items-center gap-2 mb-2">
                <Key strokeWidth={1.5} className="h-5 w-5 text-[var(--ae-text-secondary)]" />
                <h3 className="font-medium text-[var(--ae-text-primary)]">Auto-Generated (Recommended)</h3>
              </div>
              <p className="text-sm text-[var(--ae-text-secondary)]">
                Let the system generate a strong, random password for you. 
                The password will be displayed on the completion screen for you to copy.
              </p>
              <div className="mt-3 space-y-1 rounded bg-[var(--ae-bg-elevated)] border border-[var(--ae-border-subtle)] p-2">
                <p className="flex items-center gap-1.5 text-xs text-[var(--ae-text-primary)]">
                  <Check strokeWidth={1.5} className="h-3.5 w-3.5 shrink-0 text-[var(--ae-status-live)]" aria-hidden="true" />
                  <span>Cryptographically secure</span>
                </p>
                <p className="flex items-center gap-1.5 text-xs text-[var(--ae-text-primary)]">
                  <Check strokeWidth={1.5} className="h-3.5 w-3.5 shrink-0 text-[var(--ae-status-live)]" aria-hidden="true" />
                  <span>Long and random</span>
                </p>
              </div>
            </DocsCardContent>
          </DocsCard>

          <DocsCard className="border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)]">
            <DocsCardContent className="p-4">
              <div className="flex items-center gap-2 mb-2">
                <Shield strokeWidth={1.5} className="h-5 w-5 text-[var(--ae-text-primary)]" />
                <h3 className="font-medium text-[var(--ae-text-primary)]">Custom Password</h3>
              </div>
              <p className="text-sm text-[var(--ae-text-secondary)]">
                Set your own password. Must be at least 8 characters long.
                You&apos;ll need to confirm the password.
              </p>
              <div className="mt-3 space-y-1 rounded bg-[var(--ae-bg-elevated)] border border-[var(--ae-border-subtle)] p-2">
                <p className="flex items-center gap-1.5 text-xs text-[var(--ae-text-primary)]">
                  <AlertTriangle strokeWidth={1.5} className="h-3.5 w-3.5 shrink-0 text-[var(--ae-status-warn)]" aria-hidden="true" />
                  <span>Choose a strong password</span>
                </p>
                <p className="flex items-center gap-1.5 text-xs text-[var(--ae-text-primary)]">
                  <AlertTriangle strokeWidth={1.5} className="h-3.5 w-3.5 shrink-0 text-[var(--ae-status-warn)]" aria-hidden="true" />
                  <span>Don&apos;t reuse passwords</span>
                </p>
              </div>
            </DocsCardContent>
          </DocsCard>
        </div>

        <DocsAlert className="bg-[var(--ae-bg-elevated)] border-[var(--ae-border-subtle)] mt-6">
          <AlertTriangle strokeWidth={1.5} className="h-4 w-4 text-[var(--ae-status-warn)]" />
          <DocsAlertTitle className="text-[var(--ae-status-warn)]">Important</DocsAlertTitle>
          <DocsAlertDescription className="text-[var(--ae-text-secondary)]">
            <p>
              <strong>Save your password immediately!</strong> The auto-generated password is only shown once 
              on the completion screen. If you lose it, you&apos;ll need to reset the database or use the 
              password recovery feature (if email is configured).
            </p>
          </DocsAlertDescription>
        </DocsAlert>

        <h2 className="text-[1.125rem] font-medium leading-tight text-[var(--ae-text-primary)]">After Setup</h2>
        
        <DocsCard className="border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)]">
          <DocsCardContent className="p-4">
            <div className="flex items-start gap-3">
              <Copy strokeWidth={1.5} className="h-5 w-5 text-[var(--ae-text-secondary)] mt-0.5" />
              <div>
                <h3 className="font-medium text-[var(--ae-text-primary)]">Copy Your Credentials</h3>
                <p className="text-sm text-[var(--ae-text-secondary)] mt-1">
                  On the completion screen, you&apos;ll see your username and password. 
                  Use the copy buttons to save them to a secure location like a password manager.
                </p>
              </div>
            </div>
          </DocsCardContent>
        </DocsCard>

        <DocsAlert className="bg-[var(--ae-bg-elevated)] border-[var(--ae-border-subtle)]">
          <Lightbulb strokeWidth={1.5} className="h-4 w-4 text-[var(--ae-text-primary)]" />
          <DocsAlertTitle className="text-[var(--ae-text-primary)]">Best Practices</DocsAlertTitle>
          <DocsAlertDescription className="text-[var(--ae-text-secondary)]">
            <ul className="mt-2 space-y-1">
              <li>• Use a password manager to store your credentials</li>
              <li>• Create additional admin accounts as backup</li>
              <li>• Consider setting up 2FA after initial login (if available)</li>
              <li>• Don&apos;t share admin credentials - create separate accounts for each administrator</li>
            </ul>
          </DocsAlertDescription>
        </DocsAlert>
      </div>

      <div className="flex flex-col gap-8r">
        <Link href="/docs/setup">
          <ActionButton variant="ghost" className="text-[var(--ae-text-secondary)] hover:text-[var(--ae-text-primary)]">
            <ArrowLeft strokeWidth={1.5} className="h-4 w-4 mr-2" />
            Setup Overview
          </ActionButton>
        </Link>
        <Link href="/docs/setup/branding">
          <ActionButton variant="ghost" className="text-[var(--ae-text-secondary)] hover:text-[var(--ae-text-primary)]">
            Branding
            <ArrowRight strokeWidth={1.5} className="h-4 w-4 ml-2" />
          </ActionButton>
        </Link>
      </div>
    </div>
  )
}
