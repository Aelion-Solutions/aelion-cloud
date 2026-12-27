import { Metadata } from 'next'
import Link from 'next/link'
import {
  Settings,
  Globe,
  User,
  Palette,
  Shield,
  ArrowRight,
  Lightbulb,
  CheckCircle2,
} from 'lucide-react'

export const metadata: Metadata = {
  title: 'Setup Guide - Aelion Cloud Documentation',
  description: 'Complete guide to setting up Aelion Cloud',
}

const steps = [
  {
    title: 'Admin Account',
    description: 'Create your administrator account',
    icon: User,
    href: '/docs/setup/admin-account',
  },
  {
    title: 'Branding',
    description: 'Customize your panel appearance',
    icon: Palette,
    href: '/docs/setup/branding',
  },
  {
    title: 'Public Panel URL',
    description: 'Set the origin this instance will advertise',
    icon: Globe,
    href: '/docs/setup/urls',
  },
  {
    title: 'Security Settings',
    description: 'Configure authentication and security options',
    icon: Shield,
    href: '/docs/setup/security',
  },
]

export default function SetupPage() {
  return (
    <div className="flex flex-col gap-8">
      <header className="flex items-center gap-3">
        <div className="flex h-11 w-11 shrink-0 items-center justify-center rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-elevated)] text-[var(--ae-text-secondary)]" aria-hidden>
          <Settings strokeWidth={1.5} />
        </div>
        <div className="flex min-w-0 flex-col gap-1 [&_h1]:text-[1.5rem] [&_h1]:font-medium [&_h1]:leading-tight [&_h1]:tracking-[-0.015em] [&_h1]:text-[var(--ae-text-primary)] [&_p]:text-[0.875rem] [&_p]:text-[var(--ae-text-secondary)]">
          <h1>Setup Guide</h1>
          <p>Complete walkthrough of the initial setup wizard</p>
        </div>
      </header>

      <p className="text-[1rem] leading-relaxed text-[var(--ae-text-secondary)]">
        The setup wizard guides you through configuring Aelion Cloud for first use.
        This process only needs to be completed once when you first install the panel.
      </p>

      <aside className="grid w-full grid-cols-[1rem_1fr] items-start gap-x-3 gap-y-1 rounded-[var(--ae-radius-md)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-elevated)] px-4 py-3 text-[0.875rem] text-[var(--ae-text-secondary)] [&>svg]:mt-0.5 [&>svg]:size-4 [&>svg]:text-[var(--ae-accent)]" role="note">
        <Lightbulb strokeWidth={1.5} aria-hidden />
        <p className="col-start-2 font-medium text-[var(--ae-text-primary)]">Tip</p>
        <p className="col-start-2 text-[0.875rem] text-[var(--ae-text-secondary)]">
          All settings configured during setup can be changed later in the System Configuration panel
          (accessible to administrators).
        </p>
      </aside>

      <section className="flex flex-col gap-4" aria-labelledby="setup-steps-heading">
        <h2 id="setup-steps-heading" className="text-[1.125rem] font-medium leading-tight text-[var(--ae-text-primary)]">
          Setup Steps
        </h2>
        <div className="flex flex-col gap-3">
          {steps.map((step, index) => (
            <Link key={step.href} href={step.href} className="group grid min-h-14 w-full grid-cols-[2rem_1.25rem_minmax(0,1fr)_1rem] items-center gap-x-4 rounded-[var(--ae-radius-md)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)] px-4 py-3 transition-[background-color,border-color] duration-[var(--ae-duration-fast)] ease-[var(--ae-ease)] hover:border-[var(--ae-border-control)] hover:bg-[var(--ae-bg-hover)]">
              <span className="flex h-8 w-8 items-center justify-center rounded-[var(--ae-radius-sm)] bg-[var(--ae-bg-elevated)] font-mono text-[0.8125rem] font-medium text-[var(--ae-text-primary)]">{index + 1}</span>
              <step.icon strokeWidth={1.5} className="h-5 w-5 justify-self-center text-[var(--ae-text-secondary)]" aria-hidden />
              <div className="flex min-w-0 flex-col gap-0.5 [&_h3]:text-[0.875rem] [&_h3]:font-medium [&_h3]:text-[var(--ae-text-primary)] [&_p]:text-[0.8125rem] [&_p]:text-[var(--ae-text-secondary)]">
                <h3>{step.title}</h3>
                <p>{step.description}</p>
              </div>
              <ArrowRight strokeWidth={1.5} className="h-4 w-4 justify-self-end text-[var(--ae-text-muted)] transition-[color] duration-[var(--ae-duration-fast)] group-hover:text-[var(--ae-text-primary)]" aria-hidden />
            </Link>
          ))}
        </div>
      </section>

      <section className="flex flex-col gap-3 rounded-[var(--ae-radius-md)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)] p-5" aria-labelledby="before-you-begin-heading">
        <h2 id="before-you-begin-heading" className="flex items-center gap-2 text-[0.9375rem] font-medium text-[var(--ae-text-primary)] [&>svg]:size-4 [&>svg]:text-[var(--ae-status-live)]">
          <CheckCircle2 strokeWidth={1.5} aria-hidden />
          Before You Begin
        </h2>
        <p className="text-[0.8125rem] text-[var(--ae-text-muted)]">Make sure you have the following ready</p>
        <ul className="flex flex-col gap-2 text-[0.875rem] text-[var(--ae-text-secondary)] [&_li]:flex [&_li]:items-start [&_li]:gap-2 [&_li]:before:content-['•'] [&_li]:before:text-[var(--ae-status-live)]">
          <li>Panel running and accessible (production: 80/443; local dev: :8080)</li>
          <li>An email address for the admin account</li>
          <li>Knowledge of your panel&apos;s public URL (if using a custom domain)</li>
          <li>A secure location to store your admin password</li>
          <li>
            If the wizard says the panel is not ready, see{' '}
            <Link href="/docs/setup/backend-connection" className="text-[var(--ae-text-primary)] underline-offset-2 hover:underline">
              Panel not ready
            </Link>
          </li>
        </ul>
      </section>

      <section className="flex flex-col gap-4" aria-labelledby="after-setup-heading">
        <h2 id="after-setup-heading" className="text-[1.125rem] font-medium leading-tight text-[var(--ae-text-primary)]">
          After setup
        </h2>
        <p className="text-[var(--ae-text-secondary)] mb-4">
          The wizard only configures the panel. To run Minecraft you still need a node and a server:
        </p>
        <ol className="list-decimal list-inside space-y-2 text-[var(--ae-text-primary)]">
          <li>
            <Link href="/docs/nodes/setup" className="text-[var(--ae-text-primary)] underline-offset-2 hover:underline">
              Add a node and register the daemon
            </Link>
          </li>
          <li>
            <Link href="/docs/servers/creating" className="text-[var(--ae-text-primary)] underline-offset-2 hover:underline">
              Create your first server
            </Link>
          </li>
          <li>
            Open the game port on the node (
            <Link href="/docs/networking" className="text-[var(--ae-text-primary)] underline-offset-2 hover:underline">
              networking
            </Link>
            )
          </li>
        </ol>
      </section>
    </div>
  )
}
