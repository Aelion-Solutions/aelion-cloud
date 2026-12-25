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
    <div className="docs-page">
      <header className="docs-page-header">
        <div className="docs-page-header__icon" aria-hidden>
          <Settings />
        </div>
        <div className="docs-page-header__text">
          <h1>Setup Guide</h1>
          <p>Complete walkthrough of the initial setup wizard</p>
        </div>
      </header>

      <p className="docs-lead">
        The setup wizard guides you through configuring Aelion Cloud for first use.
        This process only needs to be completed once when you first install the panel.
      </p>

      <aside className="docs-callout docs-callout--tip" role="note">
        <Lightbulb aria-hidden />
        <p className="docs-callout__title">Tip</p>
        <p className="docs-callout__body">
          All settings configured during setup can be changed later in the System Configuration panel
          (accessible to administrators).
        </p>
      </aside>

      <section className="docs-section" aria-labelledby="setup-steps-heading">
        <h2 id="setup-steps-heading" className="docs-section__title">
          Setup Steps
        </h2>
        <div className="docs-step-list">
          {steps.map((step, index) => (
            <Link key={step.href} href={step.href} className="docs-step-row">
              <span className="docs-step-num">{index + 1}</span>
              <step.icon className="docs-step-icon" aria-hidden />
              <div className="docs-step-body">
                <h3>{step.title}</h3>
                <p>{step.description}</p>
              </div>
              <ArrowRight className="docs-step-arrow" aria-hidden />
            </Link>
          ))}
        </div>
      </section>

      <section className="docs-panel docs-panel--ok" aria-labelledby="before-you-begin-heading">
        <h2 id="before-you-begin-heading" className="docs-panel__title">
          <CheckCircle2 aria-hidden />
          Before You Begin
        </h2>
        <p className="docs-panel__desc">Make sure you have the following ready</p>
        <ul className="docs-checklist docs-checklist--ok">
          <li>Panel running and accessible (production: 80/443; local dev: :8080)</li>
          <li>An email address for the admin account</li>
          <li>Knowledge of your panel&apos;s public URL (if using a custom domain)</li>
          <li>A secure location to store your admin password</li>
          <li>
            If the wizard says the panel is not ready, see{' '}
            <Link href="/docs/setup/backend-connection" className="text-foreground underline-offset-2 hover:underline">
              Panel not ready
            </Link>
          </li>
        </ul>
      </section>

      <section className="docs-section" aria-labelledby="after-setup-heading">
        <h2 id="after-setup-heading" className="docs-section__title">
          After setup
        </h2>
        <p className="text-muted-foreground mb-4">
          The wizard only configures the panel. To run Minecraft you still need a node and a server:
        </p>
        <ol className="list-decimal list-inside space-y-2 text-foreground/90">
          <li>
            <Link href="/docs/nodes/setup" className="text-foreground underline-offset-2 hover:underline">
              Add a node and register the daemon
            </Link>
          </li>
          <li>
            <Link href="/docs/servers/creating" className="text-foreground underline-offset-2 hover:underline">
              Create your first server
            </Link>
          </li>
          <li>
            Open the game port on the node (
            <Link href="/docs/networking" className="text-foreground underline-offset-2 hover:underline">
              networking
            </Link>
            )
          </li>
        </ol>
      </section>
    </div>
  )
}
