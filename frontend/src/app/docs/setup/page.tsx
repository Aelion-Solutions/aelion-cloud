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
import { Metadata } from 'next'
import Link from 'next/link'
import {
  Activity,
  ArrowRight,
  CheckCircle2,
  Globe,
  KeyRound,
  Lightbulb,
  Palette,
  Settings,
  Shield,
  User,
  type LucideIcon,
} from 'lucide-react'

export const metadata: Metadata = {
  title: 'Setup Guide - Aelion Cloud Documentation',
  description: 'Walkthrough of the 6-step initial setup wizard at /setup.',
}

interface WizardStepDoc {
  number: string
  title: string
  description: string
  icon: LucideIcon
  href: string
}

const steps: readonly WizardStepDoc[] = [
  {
    number: '1',
    title: 'Environment check',
    description: 'Confirm the panel can reach PostgreSQL and Redis before continuing.',
    icon: Activity,
    href: '/docs/setup/backend-connection',
  },
  {
    number: '2',
    title: 'Verify access (Setup token)',
    description: 'Paste the one-time setup token printed to the panel startup logs.',
    icon: KeyRound,
    href: '/docs/setup/admin-account',
  },
  {
    number: '3',
    title: 'Admin account',
    description: 'Create the first administrator account with an auto-generated or custom password.',
    icon: User,
    href: '/docs/setup/admin-account',
  },
  {
    number: '4',
    title: 'Branding',
    description: 'Set the site name and short description shown across the Vantage UI.',
    icon: Palette,
    href: '/docs/setup/branding',
  },
  {
    number: '5',
    title: 'Public panel URL',
    description: 'Set the public origin advertised to daemons, plugins, and generated links.',
    icon: Globe,
    href: '/docs/setup/urls',
  },
  {
    number: '6',
    title: 'Security defaults',
    description: 'Configure registration, TOTP 2FA, session timeout, and login lockout limits.',
    icon: Shield,
    href: '/docs/setup/security',
  },
]

export default function SetupPage() {
  return (
    <div className="flex flex-col gap-8">
      <header className="flex items-start gap-3">
        <div
          className="flex h-11 w-11 shrink-0 items-center justify-center rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-elevated)] text-[var(--ae-text-secondary)]"
          aria-hidden="true"
        >
          <Settings size={20} strokeWidth={1.5} />
        </div>
        <div className="flex min-w-0 flex-col gap-1">
          <h1 className="text-[1.5rem] font-medium leading-tight tracking-[-0.015em] text-[var(--ae-text-primary)]">
            Setup Guide
          </h1>
          <p className="text-[0.875rem] leading-relaxed text-[var(--ae-text-secondary)]">
            Initialize a new Aelion Cloud panel with the one-time 6-step wizard at <code className="rounded-[var(--ae-radius-xs)] bg-[var(--ae-bg-elevated)] px-1.5 py-0.5 font-mono text-[var(--ae-text-primary)]">/setup</code>.
          </p>
        </div>
      </header>

      <DocsAlert>
        <Lightbulb size={16} strokeWidth={1.5} aria-hidden="true" />
        <DocsAlertTitle>Reversible after setup</DocsAlertTitle>
        <DocsAlertDescription>
          Branding, public URL, and security settings configured here can be updated later under{' '}
          <strong className="font-medium text-[var(--ae-text-primary)]">Admin → Settings</strong>. Once setup finishes, <code className="font-mono text-[var(--ae-text-primary)]">/setup</code> redirects to <code className="font-mono text-[var(--ae-text-primary)]">/login</code>.
        </DocsAlertDescription>
      </DocsAlert>

      <section className="flex flex-col gap-3" aria-labelledby="setup-steps-heading">
        <h2
          id="setup-steps-heading"
          className="text-[1.125rem] font-medium leading-tight text-[var(--ae-text-primary)]"
        >
          The 6 Setup Steps
        </h2>
        <div className="flex flex-col gap-2.5">
          {steps.map((step) => {
            const Icon = step.icon
            return (
              <Link
                key={step.number}
                href={step.href}
                className="group grid min-h-14 w-full grid-cols-[2rem_1.25rem_minmax(0,1fr)_1rem] items-center gap-x-4 rounded-[var(--ae-radius-md)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)] px-4 py-3 transition-[background-color,border-color] duration-[var(--ae-duration-fast)] ease-[var(--ae-ease)] hover:border-[var(--ae-border-control)] hover:bg-[var(--ae-bg-hover)]"
              >
                <span className="flex h-8 w-8 items-center justify-center rounded-[var(--ae-radius-sm)] bg-[var(--ae-bg-elevated)] font-mono text-[0.8125rem] font-medium text-[var(--ae-text-primary)]">
                  {step.number}
                </span>
                <Icon
                  size={18}
                  strokeWidth={1.5}
                  className="justify-self-center text-[var(--ae-text-secondary)]"
                  aria-hidden="true"
                />
                <div className="flex min-w-0 flex-col gap-0.5">
                  <h3 className="text-[0.875rem] font-medium text-[var(--ae-text-primary)]">
                    {step.title}
                  </h3>
                  <p className="text-[0.8125rem] text-[var(--ae-text-secondary)]">
                    {step.description}
                  </p>
                </div>
                <ArrowRight
                  size={15}
                  strokeWidth={1.5}
                  className="justify-self-end text-[var(--ae-text-muted)] transition-[color] duration-[var(--ae-duration-fast)] ease-[var(--ae-ease)] group-hover:text-[var(--ae-text-primary)]"
                  aria-hidden="true"
                />
              </Link>
            )
          })}
        </div>
      </section>

      <DocsCard>
        <DocsCardHeader>
          <div className="flex items-center gap-2">
            <CheckCircle2 size={18} strokeWidth={1.5} aria-hidden="true" className="text-[var(--ae-status-live)]" />
            <DocsCardTitle>Before You Begin</DocsCardTitle>
          </div>
          <DocsCardDescription>Have these ready before opening /setup.</DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent>
          <ul className="space-y-2 text-[0.875rem] text-[var(--ae-text-secondary)]">
            <li>
              <strong className="font-medium text-[var(--ae-text-primary)]">Panel running:</strong>{' '}
              Accessible on port <code className="font-mono text-[var(--ae-text-primary)]">80</code>/<code className="font-mono text-[var(--ae-text-primary)]">443</code> in production or <code className="font-mono text-[var(--ae-text-primary)]">:8080</code> locally. If the wizard shows Panel not ready, see{' '}
              <Link
                href="/docs/setup/backend-connection"
                className="text-[var(--ae-text-primary)] underline underline-offset-2"
              >
                Environment &amp; Connection
              </Link>
              .
            </li>
            <li>
              <strong className="font-medium text-[var(--ae-text-primary)]">PostgreSQL &amp; Redis online:</strong>{' '}
              Both <code className="font-mono text-[var(--ae-text-primary)]">DATABASE_URL</code> and <code className="font-mono text-[var(--ae-text-primary)]">REDIS_URL</code> must be reachable.
            </li>
            <li>
              <strong className="font-medium text-[var(--ae-text-primary)]">Terminal or log access:</strong>{' '}
              Needed to copy the one-time setup token printed when the panel starts.
            </li>
            <li>
              <strong className="font-medium text-[var(--ae-text-primary)]">Admin email &amp; public URL:</strong>{' '}
              An email address for the initial admin account and the HTTPS domain (or LAN IP) clients and daemons will use.
            </li>
          </ul>
        </DocsCardContent>
      </DocsCard>

      <DocsCard>
        <DocsCardHeader>
          <DocsCardTitle>After Setup Completes</DocsCardTitle>
          <DocsCardDescription>
            The wizard initializes the control plane only. Bring up your first Minecraft server next.
          </DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent>
          <ol className="list-decimal space-y-2 pl-5 text-[0.875rem] text-[var(--ae-text-secondary)]">
            <li>
              Sign in with your new admin account and save the one-time{' '}
              <strong className="font-medium text-[var(--ae-text-primary)]">recovery key</strong> shown on first login.
            </li>
            <li>
              <Link
                href="/docs/nodes/setup"
                className="text-[var(--ae-text-primary)] underline underline-offset-2"
              >
                Add a node and register AEmon
              </Link>{' '}
              with the registration token.
            </li>
            <li>
              <Link
                href="/docs/servers/creating"
                className="text-[var(--ae-text-primary)] underline underline-offset-2"
              >
                Create your first server
              </Link>{' '}
              on that online node.
            </li>
            <li>
              Open the game port on the node firewall (
              <Link
                href="/docs/networking"
                className="text-[var(--ae-text-primary)] underline underline-offset-2"
              >
                Networking guide
              </Link>
              ).
            </li>
          </ol>
        </DocsCardContent>
      </DocsCard>
    </div>
  )
}
