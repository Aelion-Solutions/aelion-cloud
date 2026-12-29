import { useState } from 'react'
import Link from 'next/link'
import { User, Mail, Copy, Check, Eye, EyeOff, ArrowRight, ExternalLink } from 'lucide-react'
import { ActionButton, StatusMark } from '@/ui'
import { copyText } from '@/lib/clipboard'

interface CompleteStepProps {
  setupComplete: {
    admin: {
      username: string
      email: string
      password: string
    }
    message: string
  }
  goToLogin: () => void
}

const NEXT_STEPS = [
  {
    label: 'Add a node',
    detail: 'Register a host that will run Minecraft processes',
    href: '/docs/nodes/setup',
  },
  {
    label: 'Install and register the daemon',
    detail: 'Use the registration token from the node page',
    href: '/docs/nodes/setup',
  },
  {
    label: 'Create your first server',
    detail: 'Pick software, version, and the online node',
    href: '/docs/servers/creating',
  },
  {
    label: 'Open the game port on the node',
    detail: 'Players connect to the node address, not the panel URL',
    href: '/docs/networking',
  },
] as const

export function CompleteStep({ setupComplete, goToLogin }: CompleteStepProps) {
  const [showPassword, setShowPassword] = useState(false)
  const [passwordCopied, setPasswordCopied] = useState(false)

  const copyPassword = () => {
    void copyText(setupComplete.admin.password).then((ok) => {
      if (ok) {
        setPasswordCopied(true)
        setTimeout(() => setPasswordCopied(false), 2000)
      }
    })
  }

  return (
    <div className="space-y-5">
      <div className="space-y-1.5">
        <StatusMark tone="live" variant="tag" label="Ready" />
        <h2 className="text-[1.125rem] font-medium leading-6 tracking-[-0.015em] text-[var(--ae-text-primary)]">
          Setup complete
        </h2>
        <p className="text-[0.875rem] leading-5 text-[var(--ae-text-secondary)]">
          {setupComplete.message}
        </p>
      </div>

      <section className="rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-recessed)]">
        <div className="border-b border-[var(--ae-border-subtle)] px-3.5 py-2">
          <h3 className="text-[0.8125rem] font-medium text-[var(--ae-text-secondary)]">
            Admin credentials
          </h3>
        </div>
        <div className="space-y-2.5 p-3.5">
          <div className="flex items-center gap-2 text-[0.8125rem]">
            <User
              size={14}
              strokeWidth={1.5}
              className="shrink-0 text-[var(--ae-text-muted)]"
              aria-hidden="true"
            />
            <span className="w-16 shrink-0 text-[0.75rem] text-[var(--ae-text-muted)]">
              Username
            </span>
            <code className="rounded-[var(--ae-radius-xs)] bg-[var(--ae-bg-surface)] px-1.5 py-0.5 font-mono text-[0.75rem] text-[var(--ae-text-primary)]">
              {setupComplete.admin.username}
            </code>
          </div>
          <div className="flex items-center gap-2 text-[0.8125rem]">
            <Mail
              size={14}
              strokeWidth={1.5}
              className="shrink-0 text-[var(--ae-text-muted)]"
              aria-hidden="true"
            />
            <span className="w-16 shrink-0 text-[0.75rem] text-[var(--ae-text-muted)]">Email</span>
            <code className="rounded-[var(--ae-radius-xs)] bg-[var(--ae-bg-surface)] px-1.5 py-0.5 font-mono text-[0.75rem] text-[var(--ae-text-primary)]">
              {setupComplete.admin.email}
            </code>
          </div>
          <div className="flex items-center gap-2 text-[0.8125rem]">
            <span className="w-[5.25rem] shrink-0 text-[0.75rem] text-[var(--ae-text-muted)]">
              Password
            </span>
            <code className="flex min-w-0 flex-1 items-center justify-between gap-2 overflow-x-auto rounded-[var(--ae-radius-xs)] bg-[var(--ae-bg-surface)] px-2 py-1 font-mono text-[0.75rem] text-[var(--ae-text-primary)]">
              <span className="truncate">
                {showPassword ? setupComplete.admin.password : '••••••••••••••••••••'}
              </span>
              <span className="flex shrink-0 gap-0.5">
                <ActionButton
                  type="button"
                  variant="ghost"
                  size="icon"
                  aria-label={showPassword ? 'Hide password' : 'Show password'}
                  className="h-6 w-6"
                  onClick={() => setShowPassword(!showPassword)}
                >
                  {showPassword ? (
                    <EyeOff size={14} strokeWidth={1.5} aria-hidden="true" />
                  ) : (
                    <Eye size={14} strokeWidth={1.5} aria-hidden="true" />
                  )}
                </ActionButton>
                <ActionButton
                  type="button"
                  variant="ghost"
                  size="icon"
                  aria-label="Copy password"
                  className="h-6 w-6"
                  onClick={copyPassword}
                >
                  {passwordCopied ? (
                    <Check
                      size={14}
                      strokeWidth={1.5}
                      className="text-[var(--ae-status-live)]"
                      aria-hidden="true"
                    />
                  ) : (
                    <Copy size={14} strokeWidth={1.5} aria-hidden="true" />
                  )}
                </ActionButton>
              </span>
            </code>
          </div>
        </div>
      </section>

      <p className="text-[0.75rem] leading-4 text-[var(--ae-text-muted)]">
        Store the password securely before continuing to login
      </p>

      <section className="rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-recessed)]">
        <div className="border-b border-[var(--ae-border-subtle)] px-3.5 py-2">
          <h3 className="text-[0.8125rem] font-medium text-[var(--ae-text-secondary)]">
            Next steps
          </h3>
        </div>
        <ol className="space-y-2.5 p-3.5">
          {NEXT_STEPS.map((step, index) => (
            <li key={step.label} className="flex gap-2.5 text-[0.75rem] leading-4">
              <span className="flex h-5 w-5 shrink-0 items-center justify-center rounded-[var(--ae-radius-xs)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)] font-mono text-[0.75rem] font-medium tabular-nums text-[var(--ae-text-secondary)]">
                {index + 1}
              </span>
              <span className="min-w-0">
                <span className="font-medium text-[var(--ae-text-primary)]">{step.label}</span>
                <span className="mt-0.5 block text-[var(--ae-text-secondary)]">{step.detail}</span>
                <Link
                  href={step.href}
                  target="_blank"
                  rel="noopener noreferrer"
                  className="mt-0.5 inline-flex items-center gap-1 font-medium text-[var(--ae-accent)] underline-offset-2 hover:underline"
                >
                  <span>Docs</span>
                  <ExternalLink size={11} strokeWidth={1.5} aria-hidden="true" />
                </Link>
              </span>
            </li>
          ))}
        </ol>
      </section>

      <div className="space-y-2">
        <ActionButton
          variant="primary"
          className="w-full"
          trailingIcon={<ArrowRight size={15} strokeWidth={1.5} />}
          onClick={goToLogin}
        >
          Continue to login
        </ActionButton>
        <ActionButton variant="ghost" size="sm" className="w-full" asChild>
          <Link href="/docs/nodes/setup" target="_blank" rel="noopener noreferrer">
            <span>Open docs: Adding nodes</span>
            <ExternalLink size={13} strokeWidth={1.5} aria-hidden="true" />
          </Link>
        </ActionButton>
      </div>
    </div>
  )
}
