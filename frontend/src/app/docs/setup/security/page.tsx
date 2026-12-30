import {
  DocsAlert,
  DocsAlertDescription,
  DocsAlertTitle,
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
import { ActionButton } from '@/ui'
import { Metadata } from 'next'
import Link from 'next/link'
import {
  AlertTriangle,
  ArrowLeft,
  CheckCircle2,
  Lock,
  Shield,
} from 'lucide-react'

export const metadata: Metadata = {
  title: 'Security Settings - Setup Guide - Aelion Cloud Documentation',
  description: 'Security defaults for two-factor sign-in, sessions, and login lockout, and where to change them.',
}

const securityDefaults = [
  {
    setting: 'Allow user registration',
    defaultVal: 'Off',
    notes: 'Not part of setup. Administrators create accounts under Management → Users.',
  },
  {
    setting: 'Require email verification',
    defaultVal: 'Off',
    notes: 'Not part of setup. Stored in panel settings, but enforcement is not active yet. Do not rely on it to gate access.',
  },
  {
    setting: 'Two-factor authentication',
    defaultVal: 'Off (recommended on)',
    notes: 'When on, every user has to set up an authenticator app after signing in. When off, users can still turn it on for themselves.',
  },
  {
    setting: 'Session timeout',
    defaultVal: '15 min idle / 7d refresh',
    notes: 'Access JWTs default to JWT_EXPIRES_IN=15m; refresh cookies remain valid for 7 days.',
  },
  {
    setting: 'Max login attempts',
    defaultVal: '5 attempts (15m lockout)',
    notes: 'Configurable between 3 and 20 failed attempts before temporary lockout.',
  },
] as const

export default function SecurityPage() {
  return (
    <div className="flex flex-col gap-8">
      <nav
        className="flex flex-wrap items-center gap-2 text-[0.8125rem] text-[var(--ae-text-muted)] [&_a]:transition-[color] [&_a]:hover:text-[var(--ae-text-primary)]"
        aria-label="Breadcrumb"
      >
        <Link href="/docs/setup">Setup Guide</Link>
        <span aria-hidden="true">/</span>
        <span aria-current="page" className="font-medium text-[var(--ae-text-primary)]">
          Security Settings
        </span>
      </nav>

      <header className="flex items-start gap-3">
        <div
          className="flex h-11 w-11 shrink-0 items-center justify-center rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-elevated)] text-[var(--ae-text-secondary)]"
          aria-hidden="true"
        >
          <Shield size={20} strokeWidth={1.5} />
        </div>
        <div className="flex min-w-0 flex-col gap-1">
          <h1 className="text-[1.5rem] font-medium leading-tight tracking-[-0.015em] text-[var(--ae-text-primary)]">
            Security Settings
          </h1>
          <p className="text-[0.875rem] leading-relaxed text-[var(--ae-text-secondary)]">
            The last setup step asks whether to require two-factor sign-in. The session and lockout limits are under More options and already have safe defaults.
          </p>
        </div>
      </header>

      <DocsCard>
        <DocsCardHeader>
          <DocsCardTitle>Security Defaults</DocsCardTitle>
          <DocsCardDescription>
            Every setting can be adjusted later in <strong className="font-medium text-[var(--ae-text-primary)]">Admin → Settings</strong>.
          </DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent>
          <DocsTable>
            <DocsTableHeader>
              <DocsTableRow>
                <DocsTableHead>Setting</DocsTableHead>
                <DocsTableHead>Default</DocsTableHead>
                <DocsTableHead>Behavior</DocsTableHead>
              </DocsTableRow>
            </DocsTableHeader>
            <DocsTableBody>
              {securityDefaults.map((row) => (
                <DocsTableRow key={row.setting}>
                  <DocsTableCell className="font-medium text-[var(--ae-text-primary)]">
                    {row.setting}
                  </DocsTableCell>
                  <DocsTableCell className="font-mono text-[var(--ae-text-primary)]">
                    {row.defaultVal}
                  </DocsTableCell>
                  <DocsTableCell>{row.notes}</DocsTableCell>
                </DocsTableRow>
              ))}
            </DocsTableBody>
          </DocsTable>
        </DocsCardContent>
      </DocsCard>

      <DocsCard>
        <DocsCardHeader>
          <div className="flex items-center gap-2">
            <Lock size={18} strokeWidth={1.5} aria-hidden="true" className="text-[var(--ae-text-secondary)]" />
            <DocsCardTitle>Environment-Level Protections</DocsCardTitle>
          </div>
          <DocsCardDescription>
            Enforced at process startup from <code className="font-mono text-[var(--ae-text-primary)]">/etc/aelion/panel.env</code> or container environment variables.
          </DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent>
          <ul className="space-y-2 text-[0.875rem] text-[var(--ae-text-secondary)]">
            <li>
              <strong className="font-medium text-[var(--ae-text-primary)]">JWT signing keys:</strong>{' '}
              Generate distinct 32+ character random values for <code className="font-mono text-[var(--ae-text-primary)]">JWT_SECRET</code> and <code className="font-mono text-[var(--ae-text-primary)]">JWT_REFRESH_SECRET</code>.
            </li>
            <li>
              <strong className="font-medium text-[var(--ae-text-primary)]">API rate limiting:</strong>{' '}
              Active in production (or when <code className="font-mono text-[var(--ae-text-primary)]">RATE_LIMIT_ENABLED=true</code>), defaulting to 100 requests per 60-second window backed by Redis.
            </li>
            <li>
              <strong className="font-medium text-[var(--ae-text-primary)]">Production hardening:</strong>{' '}
              Review TLS, API keys, and node key rotation in the{' '}
              <Link href="/docs/security" className="text-[var(--ae-text-primary)] underline underline-offset-2">
                Security guide
              </Link>
              .
            </li>
          </ul>
        </DocsCardContent>
      </DocsCard>

      <DocsAlert tone="warn">
        <AlertTriangle size={16} strokeWidth={1.5} aria-hidden="true" />
        <DocsAlertTitle>Email verification is not enforced yet</DocsAlertTitle>
        <DocsAlertDescription>
          Keep <strong className="font-medium text-[var(--ae-text-primary)]">Allow user registration</strong> disabled unless you intend to allow open sign-ups.
        </DocsAlertDescription>
      </DocsAlert>

      <DocsCard>
        <DocsCardHeader>
          <div className="flex items-center gap-2">
            <CheckCircle2 size={18} strokeWidth={1.5} aria-hidden="true" className="text-[var(--ae-status-live)]" />
            <DocsCardTitle>Next Steps After Finishing Setup</DocsCardTitle>
          </div>
        </DocsCardHeader>
        <DocsCardContent>
          <ol className="list-decimal space-y-2 pl-5 text-[0.875rem] text-[var(--ae-text-secondary)]">
            <li>Copy the admin password from the last setup screen and sign in.</li>
            <li>Store the one-time recovery key displayed on your first login.</li>
            <li>
              <Link href="/docs/nodes/setup" className="text-[var(--ae-text-primary)] underline underline-offset-2">
                Register your first daemon node
              </Link>{' '}
              and{' '}
              <Link href="/docs/servers/creating" className="text-[var(--ae-text-primary)] underline underline-offset-2">
                create a Minecraft server
              </Link>
              .
            </li>
          </ol>
        </DocsCardContent>
      </DocsCard>

      <div className="flex items-center justify-between gap-4 border-t border-[var(--ae-border-subtle)] pt-4">
        <ActionButton variant="ghost" asChild>
          <Link href="/docs/setup/urls">
            <ArrowLeft size={15} strokeWidth={1.5} aria-hidden="true" />
            <span>Public Panel URL</span>
          </Link>
        </ActionButton>
        <ActionButton variant="ghost" asChild>
          <Link href="/docs/setup">
            <span>Setup Overview</span>
          </Link>
        </ActionButton>
      </div>
    </div>
  )
}
