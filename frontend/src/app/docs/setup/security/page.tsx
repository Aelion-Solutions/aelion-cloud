import { DocsAlert, DocsAlertDescription, DocsAlertTitle, DocsCard, DocsCardContent } from '@/components/docs'
import { ActionButton } from '@/ui'
import { Metadata } from 'next'
import Link from 'next/link'
import { AlertTriangle, ArrowLeft, Clock, KeyRound, Lightbulb, Lock, Mail, Shield, UserPlus } from 'lucide-react'

export const metadata: Metadata = {
  title: 'Security Settings - Setup Guide - Aelion Cloud Documentation',
  description: 'Configure setup security settings in Aelion Cloud',
}

export default function SecurityPage() {
  return (
    <div className="flex flex-col gap-8">
      <nav className="flex flex-wrap items-center gap-2 text-[0.8125rem] text-[var(--ae-text-muted)] [&_a]:transition-[color] [&_a]:hover:text-[var(--ae-text-primary)] [&_[aria-current='page']]:font-medium [&_[aria-current='page']]:text-[var(--ae-text-primary)]" aria-label="Breadcrumb">
        <Link href="/docs/setup">Setup Guide</Link>
        <span>/</span>
        <span aria-current="page">Security Settings</span>
      </nav>

      <header className="flex items-center gap-3">
        <div className="flex h-11 w-11 shrink-0 items-center justify-center rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-elevated)] text-[var(--ae-text-secondary)]" aria-hidden>
          <Shield strokeWidth={1.5} className="text-[var(--ae-text-secondary)]" />
        </div>
        <div className="flex min-w-0 flex-col gap-1 [&_h1]:text-[1.5rem] [&_h1]:font-medium [&_h1]:leading-tight [&_h1]:tracking-[-0.015em] [&_h1]:text-[var(--ae-text-primary)] [&_p]:text-[0.875rem] [&_p]:text-[var(--ae-text-secondary)]">
          <h1>Security Settings</h1>
          <p>Configure account creation, sessions, and login protection.</p>
        </div>
      </header>

      <p className="text-[1rem] leading-relaxed text-[var(--ae-text-secondary)]">
        These settings are stored in the panel and can be changed later by administrators.
      </p>

      <div className="flex flex-col gap-6">
        <h2 className="text-[1.125rem] font-medium leading-tight text-[var(--ae-text-primary)]">Registration</h2>

        <DocsCard className="border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)]">
          <DocsCardContent className="p-4">
            <div className="flex items-start gap-3">
              <UserPlus strokeWidth={1.5} className="h-5 w-5 text-[var(--ae-text-secondary)] mt-0.5" />
              <div>
                <h3 className="font-medium text-[var(--ae-text-primary)]">Allow Registration</h3>
                <p className="text-sm text-[var(--ae-text-secondary)] mt-1">
                  When enabled, visitors can create accounts. When disabled, administrators create users from Management - Users.
                </p>
              </div>
            </div>
          </DocsCardContent>
        </DocsCard>

        <DocsCard className="border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)]">
          <DocsCardContent className="p-4">
            <div className="flex items-start gap-3">
              <Mail strokeWidth={1.5} className="h-5 w-5 text-[var(--ae-text-secondary)] mt-0.5" />
              <div>
                <h3 className="font-medium text-[var(--ae-text-primary)]">Require Email Verification</h3>
                <p className="text-sm text-[var(--ae-text-secondary)] mt-1">
                  This setting is stored, but email verification enforcement is not implemented yet.
                  Do not rely on it to block access for unverified users.
                </p>
                <DocsAlert className="mt-3 bg-[var(--ae-bg-elevated)] border-[var(--ae-border-subtle)]">
                  <AlertTriangle strokeWidth={1.5} className="h-4 w-4 text-[var(--ae-status-warn)]" />
                  <DocsAlertDescription className="text-[var(--ae-text-secondary)] text-xs">
                    Treat email verification as planned behavior until enforcement ships.
                  </DocsAlertDescription>
                </DocsAlert>
              </div>
            </div>
          </DocsCardContent>
        </DocsCard>

        <h2 className="text-[1.125rem] font-medium leading-tight text-[var(--ae-text-primary)]">Session defaults</h2>

        <div className="grid gap-4 md:grid-cols-3">
          <DocsCard className="border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)]">
            <DocsCardContent className="p-4">
              <div className="flex items-start gap-3">
                <Clock strokeWidth={1.5} className="h-5 w-5 text-[var(--ae-text-secondary)] mt-0.5" />
                <div>
                  <h3 className="font-medium text-[var(--ae-text-primary)]">Session Timeout</h3>
                  <p className="text-sm text-[var(--ae-text-secondary)] mt-1">
                    Default: <span className="text-[var(--ae-text-primary)]">15 minutes</span> of inactivity.
                  </p>
                </div>
              </div>
            </DocsCardContent>
          </DocsCard>

          <DocsCard className="border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)]">
            <DocsCardContent className="p-4">
              <div className="flex items-start gap-3">
                <KeyRound strokeWidth={1.5} className="h-5 w-5 text-[var(--ae-text-secondary)] mt-0.5" />
                <div>
                  <h3 className="font-medium text-[var(--ae-text-primary)]">Access JWT</h3>
                  <p className="text-sm text-[var(--ae-text-secondary)] mt-1">
                    Default <code className="bg-[var(--ae-bg-elevated)] text-[var(--ae-text-primary)] px-1 rounded">JWT_EXPIRES_IN=15m</code>.
                  </p>
                </div>
              </div>
            </DocsCardContent>
          </DocsCard>

          <DocsCard className="border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)]">
            <DocsCardContent className="p-4">
              <div className="flex items-start gap-3">
                <Lock strokeWidth={1.5} className="h-5 w-5 text-[var(--ae-text-primary)] mt-0.5" />
                <div>
                  <h3 className="font-medium text-[var(--ae-text-primary)]">Refresh Cookie</h3>
                  <p className="text-sm text-[var(--ae-text-secondary)] mt-1">
                    Default refresh token validity is <span className="text-[var(--ae-text-primary)]">7 days</span>.
                  </p>
                </div>
              </div>
            </DocsCardContent>
          </DocsCard>
        </div>

        <h2 className="text-[1.125rem] font-medium leading-tight text-[var(--ae-text-primary)]">Login protection</h2>

        <DocsCard className="border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)]">
          <DocsCardContent className="p-4 space-y-3">
            <div className="flex items-start gap-3">
              <Lock strokeWidth={1.5} className="h-5 w-5 text-[var(--ae-text-secondary)] mt-0.5" />
              <div>
                <h3 className="font-medium text-[var(--ae-text-primary)]">Max Login Attempts</h3>
                <p className="text-sm text-[var(--ae-text-secondary)] mt-1">
                  Default: 5 failed attempts with a 15 minute lockout window.
                </p>
              </div>
            </div>
            <p className="text-sm text-[var(--ae-text-secondary)]">
              API rate limiting applies in production or when <code className="bg-[var(--ae-bg-elevated)] text-[var(--ae-text-primary)] px-1 rounded">RATE_LIMIT_ENABLED</code> is set.
            </p>
          </DocsCardContent>
        </DocsCard>

        <DocsAlert className="bg-[var(--ae-bg-elevated)] border-[var(--ae-border-subtle)]">
          <Lightbulb strokeWidth={1.5} className="h-4 w-4 text-[var(--ae-text-primary)]" />
          <DocsAlertTitle className="text-[var(--ae-text-primary)]">After setup</DocsAlertTitle>
          <DocsAlertDescription className="text-[var(--ae-text-secondary)] space-y-2">
            <p>
              Log in with the admin account, then bring up your first Minecraft server in this order:
            </p>
            <ol className="list-decimal list-inside space-y-1 text-sm">
              <li>
                <Link href="/docs/nodes/setup" className="text-[var(--ae-text-primary)] underline-offset-2 hover:text-[var(--ae-text-primary)] hover:underline">
                  Add a node
                </Link>
                {' '}and register the daemon
              </li>
              <li>
                <Link href="/docs/servers/creating" className="text-[var(--ae-text-primary)] underline-offset-2 hover:text-[var(--ae-text-primary)] hover:underline">
                  Create a server
                </Link>
                {' '}on that online node
              </li>
              <li>
                Open the game port on the{' '}
                <Link href="/docs/networking" className="text-[var(--ae-text-primary)] underline-offset-2 hover:text-[var(--ae-text-primary)] hover:underline">
                  node firewall / networking
                </Link>
                {' '}(players connect to the node, not the panel)
              </li>
            </ol>
            <p className="text-sm">
              Manage users from Management - Users and API keys from admin settings. IP whitelist enforcement is not a shipped setup feature.
            </p>
          </DocsAlertDescription>
        </DocsAlert>
      </div>

      <div className="flex flex-col gap-8r">
        <Link href="/docs/setup/urls">
          <ActionButton variant="ghost" className="text-[var(--ae-text-secondary)] hover:text-[var(--ae-text-primary)]">
            <ArrowLeft strokeWidth={1.5} className="h-4 w-4 mr-2" />
            Public Panel URL
          </ActionButton>
        </Link>
        <Link href="/docs/setup">
          <ActionButton variant="ghost" className="text-[var(--ae-text-secondary)] hover:text-[var(--ae-text-primary)]">
            Setup Overview
          </ActionButton>
        </Link>
      </div>
    </div>
  )
}
