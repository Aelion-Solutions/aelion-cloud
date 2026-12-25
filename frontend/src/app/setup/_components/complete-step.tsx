import { useState } from 'react'
import Link from 'next/link'
import { Button } from '@/components/ui/button'
import { CheckCircle2, User, Mail, Copy, Eye, EyeOff, ArrowRight, ExternalLink } from 'lucide-react'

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
    detail: 'Register a host that will run Minecraft processes.',
    href: '/docs/nodes/setup',
  },
  {
    label: 'Install and register the daemon',
    detail: 'Use the registration token from the node page.',
    href: '/docs/nodes/setup',
  },
  {
    label: 'Create your first server',
    detail: 'Pick software, version, and the online node.',
    href: '/docs/servers/creating',
  },
  {
    label: 'Open the game port on the node',
    detail: 'Players connect to the node address, not the panel URL.',
    href: '/docs/networking',
  },
] as const

export function CompleteStep({ setupComplete, goToLogin }: CompleteStepProps) {
  const [showPassword, setShowPassword] = useState(false)
  const [passwordCopied, setPasswordCopied] = useState(false)

  const copyPassword = () => {
    void navigator.clipboard.writeText(setupComplete.admin.password)
    setPasswordCopied(true)
    setTimeout(() => setPasswordCopied(false), 2000)
  }

  return (
    <div className="space-y-5">
      <div className="space-y-1">
        <div className="mb-2 flex items-center gap-2 text-success">
          <CheckCircle2 className="h-5 w-5" />
          <span className="text-xs font-medium uppercase tracking-wide">Ready</span>
        </div>
        <h2 className="text-lg font-semibold tracking-tight text-foreground">Setup complete</h2>
        <p className="text-sm text-muted-foreground">
          {setupComplete.message}
        </p>
      </div>

      <section className="rounded-sm border border-border/80 bg-muted/15">
        <div className="border-b border-border/60 px-3 py-2">
          <h3 className="text-xs font-medium uppercase tracking-wide text-muted-foreground">
            Admin credentials
          </h3>
        </div>
        <div className="space-y-2.5 p-3">
          <div className="flex items-center gap-2 text-sm">
            <User className="h-3.5 w-3.5 shrink-0 text-muted-foreground" />
            <span className="w-16 shrink-0 text-[11px] text-muted-foreground">Username</span>
            <code className="rounded-sm bg-muted/50 px-1.5 py-0.5 font-mono text-xs text-foreground">
              {setupComplete.admin.username}
            </code>
          </div>
          <div className="flex items-center gap-2 text-sm">
            <Mail className="h-3.5 w-3.5 shrink-0 text-muted-foreground" />
            <span className="w-16 shrink-0 text-[11px] text-muted-foreground">Email</span>
            <code className="rounded-sm bg-muted/50 px-1.5 py-0.5 font-mono text-xs text-foreground">
              {setupComplete.admin.email}
            </code>
          </div>
          <div className="flex items-center gap-2 text-sm">
            <span className="w-[4.75rem] shrink-0 text-[11px] text-muted-foreground">Password</span>
            <code className="flex min-w-0 flex-1 items-center justify-between gap-2 overflow-x-auto rounded-sm bg-muted/50 px-1.5 py-1 font-mono text-xs text-foreground">
              <span className="truncate">
                {showPassword ? setupComplete.admin.password : '••••••••••••••••••••'}
              </span>
              <span className="flex shrink-0 gap-0.5">
                <Button
                  type="button"
                  variant="ghost"
                  size="icon"
                  className="h-6 w-6 text-muted-foreground hover:text-foreground"
                  onClick={() => setShowPassword(!showPassword)}
                >
                  {showPassword ? <EyeOff className="h-3.5 w-3.5" /> : <Eye className="h-3.5 w-3.5" />}
                </Button>
                <Button
                  type="button"
                  variant="ghost"
                  size="icon"
                  className="h-6 w-6 text-muted-foreground hover:text-foreground"
                  onClick={copyPassword}
                >
                  <Copy className={`h-3.5 w-3.5 ${passwordCopied ? 'text-success' : ''}`} />
                </Button>
              </span>
            </code>
          </div>
        </div>
      </section>

      <p className="text-[11px] text-muted-foreground">
        Store the password securely before continuing to login.
      </p>

      <section className="rounded-sm border border-border/80 bg-muted/15">
        <div className="border-b border-border/60 px-3 py-2">
          <h3 className="text-xs font-medium uppercase tracking-wide text-muted-foreground">
            Next steps
          </h3>
        </div>
        <ol className="space-y-2.5 p-3">
          {NEXT_STEPS.map((step, index) => (
            <li key={step.label} className="flex gap-2.5 text-[11px] leading-snug">
              <span className="flex h-4 w-4 shrink-0 items-center justify-center rounded-full bg-muted text-[10px] font-medium text-muted-foreground">
                {index + 1}
              </span>
              <span className="min-w-0">
                <span className="font-medium text-foreground">{step.label}</span>
                <span className="mt-0.5 block text-muted-foreground">{step.detail}</span>
                <Link
                  href={step.href}
                  target="_blank"
                  rel="noopener noreferrer"
                  className="mt-0.5 inline-flex items-center gap-0.5 text-foreground underline-offset-2 hover:underline"
                >
                  Docs
                  <ExternalLink className="h-2.5 w-2.5" />
                </Link>
              </span>
            </li>
          ))}
        </ol>
      </section>

      <div className="space-y-2">
        <Button className="w-full" onClick={goToLogin}>
          Continue to login
          <ArrowRight className="ml-1.5 h-3.5 w-3.5" />
        </Button>
        <Button variant="ghost" className="h-8 w-full text-muted-foreground hover:text-foreground" asChild>
          <Link href="/docs/nodes/setup" target="_blank" rel="noopener noreferrer">
            Open docs: Adding nodes
            <ExternalLink className="ml-1.5 h-3.5 w-3.5" />
          </Link>
        </Button>
      </div>
    </div>
  )
}
