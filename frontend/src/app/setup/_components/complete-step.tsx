import { useState } from 'react'
import { ArrowRight, Check, Copy, Eye, EyeOff } from 'lucide-react'
import { ActionButton } from '@/ui'
import { copyText } from '@/lib/clipboard'
import { StepHeading } from './step-heading'

interface CompleteStepProps {
  admin: {
    username: string
    email: string
    password: string
  }
  onSignIn: () => void
}

const NEXT_STEPS = [
  {
    label: 'Sign in',
    detail: 'The first time, you get a recovery key. Store it in a safe place.',
  },
  {
    label: 'Add a node',
    detail: 'A node is a machine that runs your Minecraft servers. The panel gives you the command for it.',
  },
  {
    label: 'Create your first server',
    detail: 'Pick the software and version, and start it.',
  },
] as const

const LABEL_CLASS = 'text-[0.8125rem] leading-5 text-[var(--ae-text-secondary)]'
const VALUE_CLASS =
  'min-w-0 truncate font-mono text-[0.8125rem] leading-5 text-[var(--ae-text-primary)]'

export function CompleteStep({ admin, onSignIn }: CompleteStepProps) {
  const [showPassword, setShowPassword] = useState(false)
  const [passwordCopied, setPasswordCopied] = useState(false)

  const copyPassword = async () => {
    if (await copyText(admin.password)) {
      setPasswordCopied(true)
      setTimeout(() => setPasswordCopied(false), 2000)
    }
  }

  return (
    <div className="space-y-5">
      <StepHeading
        title="Your panel is ready"
        description="Save your sign-in details now. The password is not shown again."
      />

      <dl className="grid grid-cols-[auto_minmax(0,1fr)] items-center gap-x-5 gap-y-2 rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-recessed)] px-3.5 py-3">
        <dt className={LABEL_CLASS}>Username</dt>
        <dd className={VALUE_CLASS}>{admin.username}</dd>
        <dt className={LABEL_CLASS}>Email</dt>
        <dd className={VALUE_CLASS}>{admin.email}</dd>
        <dt className={LABEL_CLASS}>Password</dt>
        <dd className="flex min-w-0 items-center justify-between gap-2">
          <span className={showPassword ? `${VALUE_CLASS} select-all` : VALUE_CLASS}>
            {showPassword ? admin.password : '••••••••••••'}
          </span>
          <span className="flex shrink-0 gap-1">
            <ActionButton
              variant="ghost"
              size="icon"
              aria-label={showPassword ? 'Hide password' : 'Show password'}
              className="h-7 w-7"
              onClick={() => setShowPassword(!showPassword)}
            >
              {showPassword ? (
                <EyeOff size={15} strokeWidth={1.5} aria-hidden="true" />
              ) : (
                <Eye size={15} strokeWidth={1.5} aria-hidden="true" />
              )}
            </ActionButton>
            <ActionButton
              variant="ghost"
              size="icon"
              aria-label={passwordCopied ? 'Password copied' : 'Copy password'}
              className="h-7 w-7"
              onClick={() => void copyPassword()}
            >
              {passwordCopied ? (
                <Check
                  size={15}
                  strokeWidth={1.5}
                  className="text-[var(--ae-status-live)]"
                  aria-hidden="true"
                />
              ) : (
                <Copy size={15} strokeWidth={1.5} aria-hidden="true" />
              )}
            </ActionButton>
          </span>
        </dd>
      </dl>

      <section className="space-y-3">
        <h3 className="text-[0.875rem] font-medium leading-5 text-[var(--ae-text-primary)]">
          What comes next
        </h3>
        <ol className="space-y-3">
          {NEXT_STEPS.map((step, index) => (
            <li key={step.label} className="flex gap-3 text-[0.8125rem] leading-5">
              <span
                aria-hidden="true"
                className="w-3 shrink-0 font-medium tabular-nums text-[var(--ae-text-muted)]"
              >
                {index + 1}
              </span>
              <div className="min-w-0">
                <p className="font-medium text-[var(--ae-text-primary)]">{step.label}</p>
                <p className="text-[var(--ae-text-secondary)]">{step.detail}</p>
              </div>
            </li>
          ))}
        </ol>
      </section>

      <ActionButton
        variant="primary"
        className="w-full"
        trailingIcon={<ArrowRight size={15} strokeWidth={1.5} />}
        onClick={onSignIn}
      >
        Sign in and add a node
      </ActionButton>
    </div>
  )
}
