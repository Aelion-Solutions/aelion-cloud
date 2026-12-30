import {
  DocsAlert,
  DocsAlertDescription,
  DocsAlertTitle,
  DocsCard,
  DocsCardContent,
  DocsCardDescription,
  DocsCardHeader,
  DocsCardTitle,
  DocsCode,
} from '@/components/docs'
import { ActionButton } from '@/ui'
import { Metadata } from 'next'
import Link from 'next/link'
import {
  AlertTriangle,
  ArrowLeft,
  ArrowRight,
  Check,
  Key,
  KeyRound,
  Lock,
  Shield,
  User,
} from 'lucide-react'

export const metadata: Metadata = {
  title: 'Setup Token & Admin Account - Setup Guide - Aelion Cloud Documentation',
  description: 'Verify your one-time setup token, create the initial admin account, and store the first-login recovery key.',
}

export default function AdminAccountPage() {
  return (
    <div className="flex flex-col gap-8">
      <nav
        className="flex flex-wrap items-center gap-2 text-[0.8125rem] text-[var(--ae-text-muted)] [&_a]:transition-[color] [&_a]:hover:text-[var(--ae-text-primary)]"
        aria-label="Breadcrumb"
      >
        <Link href="/docs/setup">Setup Guide</Link>
        <span aria-hidden="true">/</span>
        <span aria-current="page" className="font-medium text-[var(--ae-text-primary)]">
          Setup Token &amp; Admin Account
        </span>
      </nav>

      <header className="flex items-start gap-3">
        <div
          className="flex h-11 w-11 shrink-0 items-center justify-center rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-elevated)] text-[var(--ae-text-secondary)]"
          aria-hidden="true"
        >
          <User size={20} strokeWidth={1.5} />
        </div>
        <div className="flex min-w-0 flex-col gap-1">
          <h1 className="text-[1.5rem] font-medium leading-tight tracking-[-0.015em] text-[var(--ae-text-primary)]">
            Setup Token &amp; Admin Account
          </h1>
          <p className="text-[0.875rem] leading-relaxed text-[var(--ae-text-secondary)]">
            The first two setup steps prove that the panel is yours, then create the administrator account.
          </p>
        </div>
      </header>

      {/* Step 1: Setup Token */}
      <DocsCard>
        <DocsCardHeader>
          <div className="flex items-center gap-2">
            <KeyRound size={18} strokeWidth={1.5} aria-hidden="true" className="text-[var(--ae-text-secondary)]" />
            <DocsCardTitle>Step 1: Connect (Setup Token)</DocsCardTitle>
          </div>
          <DocsCardDescription>
            Prevents unauthorized visitors from claiming an unconfigured panel exposed to a network.
          </DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent className="space-y-4">
          <p className="text-[0.875rem] leading-relaxed text-[var(--ae-text-secondary)]">
            When <code className="rounded-[var(--ae-radius-xs)] bg-[var(--ae-bg-elevated)] px-1.5 py-0.5 font-mono text-[var(--ae-text-primary)]">aelion-panel</code> starts before setup is complete, it generates a one-time setup token and prints it to stdout between <code className="rounded-[var(--ae-radius-xs)] bg-[var(--ae-bg-elevated)] px-1.5 py-0.5 font-mono text-[var(--ae-text-primary)]">SETUP TOKEN</code> banners. If you open the setup link from the installer, the token is filled in and this step is skipped. Otherwise paste the token or the whole link; it is verified against <code className="rounded-[var(--ae-radius-xs)] bg-[var(--ae-bg-elevated)] px-1.5 py-0.5 font-mono text-[var(--ae-text-primary)]">/api/setup/verify-token</code> and automatically deleted once setup completes.
          </p>
          <DocsCode
            lang="bash"
            code={`# Bare-metal systemd host
sudo journalctl -u aelion-panel | grep -A 2 "SETUP TOKEN"

# Docker Compose stack
docker compose -f examples/docker/docker-compose.full.yml logs panel | grep -A 2 "SETUP TOKEN"`}
          />
        </DocsCardContent>
      </DocsCard>

      {/* Step 2: Admin Account */}
      <DocsCard>
        <DocsCardHeader>
          <div className="flex items-center gap-2">
            <User size={18} strokeWidth={1.5} aria-hidden="true" className="text-[var(--ae-text-secondary)]" />
            <DocsCardTitle>Step 2: Create Your Account</DocsCardTitle>
          </div>
          <DocsCardDescription>
            Assigned the built-in Administrator role with full panel access.
          </DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent className="space-y-4">
          <div className="grid gap-3 md:grid-cols-2">
            <div className="rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-elevated)] p-3.5">
              <h3 className="text-[0.875rem] font-medium text-[var(--ae-text-primary)]">Username</h3>
              <p className="mt-1 text-[0.8125rem] leading-relaxed text-[var(--ae-text-secondary)]">
                Defaults to <code className="font-mono text-[var(--ae-text-primary)]">admin</code>. Change it to a non-default operator handle on public hosts.
              </p>
            </div>
            <div className="rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-elevated)] p-3.5">
              <h3 className="text-[0.875rem] font-medium text-[var(--ae-text-primary)]">Email</h3>
              <p className="mt-1 text-[0.8125rem] leading-relaxed text-[var(--ae-text-secondary)]">
                Operator contact address used for account identification and SMTP notifications when configured.
              </p>
            </div>
          </div>

          <div className="grid gap-3 md:grid-cols-2">
            <div className="rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-elevated)] p-4">
              <div className="mb-1.5 flex items-center gap-2">
                <Key size={16} strokeWidth={1.5} aria-hidden="true" className="text-[var(--ae-status-live)]" />
                <h3 className="text-[0.875rem] font-medium text-[var(--ae-text-primary)]">
                  Generated password
                </h3>
              </div>
              <p className="text-[0.8125rem] leading-relaxed text-[var(--ae-text-secondary)]">
                Click <strong className="font-medium text-[var(--ae-text-primary)]">Generate one for me</strong> for a random 20-character password. You see it right away and once more on the last screen, with a copy button.
              </p>
              <ul className="mt-2.5 space-y-1 text-[0.75rem] text-[var(--ae-text-secondary)]">
                <li className="flex items-center gap-1.5">
                  <Check size={13} strokeWidth={1.5} aria-hidden="true" className="text-[var(--ae-status-live)]" />
                  <span>20 random letters and digits</span>
                </li>
                <li className="flex items-center gap-1.5">
                  <Check size={13} strokeWidth={1.5} aria-hidden="true" className="text-[var(--ae-status-live)]" />
                  <span>Shown again on the last screen</span>
                </li>
              </ul>
            </div>

            <div className="rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-elevated)] p-4">
              <div className="mb-1.5 flex items-center gap-2">
                <Shield size={16} strokeWidth={1.5} aria-hidden="true" className="text-[var(--ae-text-secondary)]" />
                <h3 className="text-[0.875rem] font-medium text-[var(--ae-text-primary)]">
                  Your own password
                </h3>
              </div>
              <p className="text-[0.8125rem] leading-relaxed text-[var(--ae-text-secondary)]">
                Type any password from 8 to 72 characters. Letters like ä and emoji count more than once. Use the eye button to check what you typed.
              </p>
            </div>
          </div>

          <DocsAlert tone="warn">
            <AlertTriangle size={16} strokeWidth={1.5} aria-hidden="true" />
            <DocsAlertTitle>Copy credentials before leaving</DocsAlertTitle>
            <DocsAlertDescription>
              The password is not shown again after the last setup screen. Save it to a password manager before you sign in.
            </DocsAlertDescription>
          </DocsAlert>
        </DocsCardContent>
      </DocsCard>

      {/* Lost password */}
      <DocsCard>
        <DocsCardHeader>
          <div className="flex items-center gap-2">
            <Key size={18} strokeWidth={1.5} aria-hidden="true" className="text-[var(--ae-text-secondary)]" />
            <DocsCardTitle>Lost the admin password?</DocsCardTitle>
          </div>
          <DocsCardDescription>
            Set a new random password on the machine that runs the panel. Old sessions of this user are signed out.
          </DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent className="space-y-4">
          <DocsCode
            lang="bash"
            code={`# Linux service
sudo /opt/aelion/bin/aelion-panel reset-password admin

# Docker Compose
docker exec aelion-panel aelion-panel reset-password admin`}
          />
        </DocsCardContent>
      </DocsCard>

      {/* First Login & Recovery Key */}
      <DocsCard>
        <DocsCardHeader>
          <div className="flex items-center gap-2">
            <Lock size={18} strokeWidth={1.5} aria-hidden="true" className="text-[var(--ae-status-warn)]" />
            <DocsCardTitle>First Login &amp; Recovery Key</DocsCardTitle>
          </div>
          <DocsCardDescription>
            Generated once when the initial administrator signs in for the first time.
          </DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent className="space-y-3 text-[0.875rem] leading-relaxed text-[var(--ae-text-secondary)]">
          <p>
            On first admin login, <code className="rounded-[var(--ae-radius-xs)] bg-[var(--ae-bg-elevated)] px-1.5 py-0.5 font-mono text-[var(--ae-text-primary)]">aelion-panel</code> initializes its encrypted master secrets file (used to protect node private keys and stored webhook secrets) and displays a one-time <strong className="font-medium text-[var(--ae-text-primary)]">recovery key</strong>.
          </p>
          <p>
            Store the recovery key offline, separate from your database backups. The panel cannot use it to unlock the secrets file on new hardware yet, so keep the panel on the same host for now.
          </p>
          <ul className="space-y-1 text-[0.8125rem] text-[var(--ae-text-secondary)]">
            <li>• Enable TOTP 2FA on your admin account right after signing in.</li>
            <li>• Create individual accounts for each operator instead of sharing the initial admin login.</li>
          </ul>
        </DocsCardContent>
      </DocsCard>

      <div className="flex items-center justify-between gap-4 border-t border-[var(--ae-border-subtle)] pt-4">
        <ActionButton variant="ghost" asChild>
          <Link href="/docs/setup/backend-connection">
            <ArrowLeft size={15} strokeWidth={1.5} aria-hidden="true" />
            <span>Environment &amp; Readiness</span>
          </Link>
        </ActionButton>
        <ActionButton variant="ghost" asChild>
          <Link href="/docs/setup/branding">
            <span>Branding</span>
            <ArrowRight size={15} strokeWidth={1.5} aria-hidden="true" />
          </Link>
        </ActionButton>
      </div>
    </div>
  )
}
