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
import { Metadata } from 'next'
import Link from 'next/link'
import {
  AlertCircle,
  CheckCircle2,
  Clock,
  FileKey,
  Globe,
  Key,
  Lock,
  Server,
  Shield,
  ShieldCheck,
  UserCheck,
} from 'lucide-react'

export const metadata: Metadata = {
  title: 'Security - Aelion Cloud',
  description: 'Authentication, 2FA, scoped API keys, RBAC, HTTP security headers, rate limits, and network hardening',
}

const RATE_LIMITS = [
  ['Login & auth endpoints', '30 requests / 15 min', 'Per client IP'],
  ['Session refresh', '10 requests / min', 'Per client IP'],
  ['REST API & /mcp', '100 requests / min', 'Per IP (or IP + user ID)'],
  ['Client health telemetry', '20 requests / min', 'Per authenticated user'],
  ['Player avatar proxy', '120 requests / min (burst 60)', 'Per client IP'],
] as const

const PORT_EXPOSURE = [
  ['80 / 443', 'Panel (UI + /api + /rpc)', 'Public HTTPS via reverse proxy (or private VPN)'],
  ['2222', 'Daemon SFTP (optional)', 'Expose only when AELION_SFTP_ENABLED=true'],
  ['25565+', 'Minecraft servers', 'Public player traffic as needed'],
  ['25580', 'Aelion Aero control port', 'Localhost only — never expose publicly'],
] as const

export default function SecurityPage() {
  return (
    <div className="space-y-8">
      <div>
        <div className="mb-2 flex items-center gap-3">
          <Shield strokeWidth={1.5} aria-hidden="true" className="h-8 w-8 text-[var(--ae-text-secondary)]" />
          <h1 className="text-3xl font-medium text-[var(--ae-text-primary)]">Security</h1>
        </div>
        <p className="text-[var(--ae-text-secondary)]">
          How Aelion Cloud protects user sessions, API keys, daemon nodes, HTTP traffic, and external requests.
        </p>
      </div>

      <DocsCard>
        <DocsCardHeader>
          <DocsCardTitle>Authentication, 2FA &amp; sessions</DocsCardTitle>
          <DocsCardDescription>Account protection and cluster-wide policies</DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent>
          <div className="grid gap-4 md:grid-cols-2">
            {[
              {
                icon: Lock,
                title: 'JWT & httpOnly refresh sessions',
                desc: 'Short-lived access JWTs pair with httpOnly refresh cookies and CSRF protection on state-changing browser requests. Inspect and revoke individual devices or all other sessions under Account → Security.',
              },
              {
                icon: ShieldCheck,
                title: 'TOTP 2FA',
                desc: 'Every user can enroll an authenticator app under Account → Security. Administrators can require 2FA for all accounts under Administration → Access & security → Security.',
              },
              {
                icon: UserCheck,
                title: 'Lockout & session policy',
                desc: 'Configure session timeout, refresh token validity, max failed login attempts, lockout duration, email verification, and public registration under Administration → Access & security → Security.',
              },
              {
                icon: FileKey,
                title: 'Hashed credentials & node RSA keys',
                desc: 'User passwords and API keys are one-way hashed. Daemon nodes authenticate with RSA key pairs whose private keys are encrypted with the panel master secret.',
              },
            ].map((item) => (
              <div
                key={item.title}
                className="rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-elevated)] p-4"
              >
                <div className="mb-1.5 flex items-center gap-2">
                  <item.icon
                    strokeWidth={1.5}
                    aria-hidden="true"
                    className="h-4 w-4 text-[var(--ae-status-live)]"
                  />
                  <span className="font-medium text-[var(--ae-text-primary)]">{item.title}</span>
                </div>
                <p className="text-sm text-[var(--ae-text-secondary)]">{item.desc}</p>
              </div>
            ))}
          </div>
        </DocsCardContent>
      </DocsCard>

      <DocsCard>
        <DocsCardHeader>
          <DocsCardTitle className="flex items-center gap-2">
            <Key strokeWidth={1.5} aria-hidden="true" className="h-5 w-5 text-[var(--ae-text-secondary)]" />
            Scoped API keys &amp; RBAC
          </DocsCardTitle>
          <DocsCardDescription>Least-privilege automation across REST, Connect-RPC, and MCP</DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent className="space-y-3">
          <p>
            Create personal API keys under{' '}
            <strong className="font-medium text-[var(--ae-text-primary)]">Account → API keys</strong> or manage
            all keys under{' '}
            <strong className="font-medium text-[var(--ae-text-primary)]">
              Administration → Access &amp; security → API keys
            </strong>
            . Secret keys are shown once at creation time.
          </p>
          <ul className="list-disc space-y-1.5 pl-5">
            <li>
              <strong className="font-medium text-[var(--ae-text-primary)]">Strict permission scoping:</strong>{' '}
              keys use dot-notation permissions (such as{' '}
              <code className="rounded bg-[var(--ae-bg-elevated)] px-1 text-[var(--ae-text-primary)]">servers.read</code>,{' '}
              <code className="rounded bg-[var(--ae-bg-elevated)] px-1 text-[var(--ae-text-primary)]">servers.execute</code>,{' '}
              <code className="rounded bg-[var(--ae-bg-elevated)] px-1 text-[var(--ae-text-primary)]">servers.update</code>,{' '}
              <code className="rounded bg-[var(--ae-bg-elevated)] px-1 text-[var(--ae-text-primary)]">nodes.read</code>,{' '}
              <code className="rounded bg-[var(--ae-bg-elevated)] px-1 text-[var(--ae-text-primary)]">system.metrics.read</code>)
              and never bypass their selected grants, even if created by an admin.
            </li>
            <li>
              <strong className="font-medium text-[var(--ae-text-primary)]">Works on REST &amp; Connect-RPC:</strong>{' '}
              send <code className="rounded bg-[var(--ae-bg-elevated)] px-1 text-[var(--ae-text-primary)]">X-API-Key: ael_...</code> to
              both <code className="rounded bg-[var(--ae-bg-elevated)] px-1 text-[var(--ae-text-primary)]">/api/*</code> and{' '}
              <code className="rounded bg-[var(--ae-bg-elevated)] px-1 text-[var(--ae-text-primary)]">/rpc</code>.
            </li>
            <li>
              <strong className="font-medium text-[var(--ae-text-primary)]">Remote MCP endpoint (<code className="font-mono">/mcp</code>):</strong>{' '}
              disabled by default (<code className="rounded bg-[var(--ae-bg-elevated)] px-1 text-[var(--ae-text-primary)]">MCP_ENABLED=false</code>,{' '}
              <code className="rounded bg-[var(--ae-bg-elevated)] px-1 text-[var(--ae-text-primary)]">MCP_ALLOW_MUTATIONS=false</code>).
              Enforces header-only auth (<code className="rounded bg-[var(--ae-bg-elevated)] px-1 text-[var(--ae-text-primary)]">X-API-Key</code> or{' '}
              <code className="rounded bg-[var(--ae-bg-elevated)] px-1 text-[var(--ae-text-primary)]">Authorization: Bearer</code>) and ignores browser cookies to prevent CSRF.
            </li>
          </ul>
          <p className="text-sm">
            See{' '}
            <Link
              href="/docs/users"
              className="text-[var(--ae-text-primary)] underline underline-offset-2"
            >
              Users &amp; Permissions
            </Link>{' '}
            for role hierarchy and per-server or per-group access control.
          </p>
        </DocsCardContent>
      </DocsCard>

      <DocsCard>
        <DocsCardHeader>
          <DocsCardTitle className="flex items-center gap-2">
            <Clock strokeWidth={1.5} aria-hidden="true" className="h-5 w-5 text-[var(--ae-text-secondary)]" />
            HTTP headers, rate limits &amp; avatar proxy
          </DocsCardTitle>
          <DocsCardDescription>Built-in transport and request hardening</DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent className="space-y-4">
          <div className="space-y-1.5">
            <h3 className="font-medium text-[var(--ae-text-primary)]">Default security headers</h3>
            <p className="text-sm">
              Every response includes{' '}
              <code className="rounded bg-[var(--ae-bg-elevated)] px-1 text-[var(--ae-text-primary)]">X-Content-Type-Options: nosniff</code>,{' '}
              <code className="rounded bg-[var(--ae-bg-elevated)] px-1 text-[var(--ae-text-primary)]">X-Frame-Options: DENY</code>,{' '}
              <code className="rounded bg-[var(--ae-bg-elevated)] px-1 text-[var(--ae-text-primary)]">Referrer-Policy: strict-origin-when-cross-origin</code>, and{' '}
              <code className="rounded bg-[var(--ae-bg-elevated)] px-1 text-[var(--ae-text-primary)]">Permissions-Policy</code>.
              Over HTTPS (or when behind a trusted reverse proxy),{' '}
              <code className="rounded bg-[var(--ae-bg-elevated)] px-1 text-[var(--ae-text-primary)]">Strict-Transport-Security</code>{' '}
              is added automatically, and forwarded IP headers from untrusted peers are stripped.
            </p>
          </div>

          <div className="space-y-2">
            <h3 className="font-medium text-[var(--ae-text-primary)]">Fail-closed rate limits</h3>
            <p className="text-sm">
              Enabled in production or when{' '}
              <code className="rounded bg-[var(--ae-bg-elevated)] px-1 text-[var(--ae-text-primary)]">RATE_LIMIT_ENABLED=true</code>.
              Backed by Redis fixed windows that fail closed (HTTP 503) if Redis is unreachable:
            </p>
            <DocsTable>
              <DocsTableHeader>
                <DocsTableRow>
                  <DocsTableHead>Surface</DocsTableHead>
                  <DocsTableHead>Limit</DocsTableHead>
                  <DocsTableHead>Scope</DocsTableHead>
                </DocsTableRow>
              </DocsTableHeader>
              <DocsTableBody>
                {RATE_LIMITS.map(([surface, limit, scope]) => (
                  <DocsTableRow key={surface}>
                    <DocsTableCell className="font-medium text-[var(--ae-text-primary)]">{surface}</DocsTableCell>
                    <DocsTableCell className="font-mono">{limit}</DocsTableCell>
                    <DocsTableCell>{scope}</DocsTableCell>
                  </DocsTableRow>
                ))}
              </DocsTableBody>
            </DocsTable>
          </div>

          <div className="space-y-1.5">
            <h3 className="font-medium text-[var(--ae-text-primary)]">SSRF-hardened player avatar proxy</h3>
            <p className="text-sm">
              <code className="rounded bg-[var(--ae-bg-elevated)] px-1 text-[var(--ae-text-primary)]">
                GET /api/players/:uuid/avatar
              </code>{' '}
              validates canonical Minecraft UUIDs, only contacts Mojang&apos;s fixed session and texture hosts
              through a safe HTTP transport that blocks redirects and private IP ranges, enforces a 256 KiB
              response cap and 128×128 max skin size, and falls back to offline Steve/Alex heads on upstream errors.
            </p>
          </div>
        </DocsCardContent>
      </DocsCard>

      <DocsCard>
        <DocsCardHeader>
          <DocsCardTitle className="flex items-center gap-2">
            <Globe strokeWidth={1.5} aria-hidden="true" className="h-5 w-5 text-[var(--ae-text-secondary)]" />
            Network exposure
          </DocsCardTitle>
          <DocsCardDescription>Expose only the ports players and operators need</DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent className="space-y-3">
          <p>
            Put the panel behind an HTTPS reverse proxy (or a private VPN such as WireGuard or Tailscale).
            Daemon nodes initiate outbound connections to the panel, so nodes do not need an inbound control port.
          </p>
          <DocsTable>
            <DocsTableHeader>
              <DocsTableRow>
                <DocsTableHead className="w-28">Port</DocsTableHead>
                <DocsTableHead className="w-52">Service</DocsTableHead>
                <DocsTableHead>Recommended exposure</DocsTableHead>
              </DocsTableRow>
            </DocsTableHeader>
            <DocsTableBody>
              {PORT_EXPOSURE.map(([port, service, exposure]) => (
                <DocsTableRow key={port}>
                  <DocsTableCell className="font-mono text-[var(--ae-text-primary)]">{port}</DocsTableCell>
                  <DocsTableCell className="font-medium text-[var(--ae-text-primary)]">{service}</DocsTableCell>
                  <DocsTableCell>{exposure}</DocsTableCell>
                </DocsTableRow>
              ))}
            </DocsTableBody>
          </DocsTable>
        </DocsCardContent>
      </DocsCard>

      <DocsCard>
        <DocsCardHeader>
          <DocsCardTitle className="flex items-center gap-2">
            <Key strokeWidth={1.5} aria-hidden="true" className="h-5 w-5 text-[var(--ae-status-warn)]" />
            First-login recovery key
          </DocsCardTitle>
          <DocsCardDescription>Displayed once on initial admin sign-in</DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent className="space-y-3">
          <p>
            On the first admin login, Aelion Cloud generates a one-time recovery key linked to the master secret
            that encrypts daemon private keys. Store it offline in a password manager, separate from your
            database backups.
          </p>
        </DocsCardContent>
      </DocsCard>

      <DocsAlert tone="fault">
        <AlertCircle strokeWidth={1.5} aria-hidden="true" className="h-4 w-4" />
        <DocsAlertTitle>Hardware migration limitation</DocsAlertTitle>
        <DocsAlertDescription>
          Aelion Cloud does not yet ship an interactive unlock or migrate-with-recovery endpoint. If an HWID
          change reports{' '}
          <code className="rounded bg-[var(--ae-bg-surface)] px-1 text-[var(--ae-text-primary)]">
            requiresMigration: true
          </code>
          , backend startup halts until the host environment is corrected or nodes are re-registered.
        </DocsAlertDescription>
      </DocsAlert>

      <DocsCard>
        <DocsCardHeader>
          <DocsCardTitle className="flex items-center gap-2">
            <Server strokeWidth={1.5} aria-hidden="true" className="h-5 w-5 text-[var(--ae-text-secondary)]" />
            Production hardening checklist
          </DocsCardTitle>
        </DocsCardHeader>
        <DocsCardContent>
          <ul className="space-y-2">
            {[
              'Serve the panel strictly over HTTPS with valid TLS certificates and TRUST_PROXY / TRUSTED_PROXIES configured.',
              'Require 2FA for all operators and admins under Administration → Access & security → Security.',
              'Treat daemon registration tokens as short-lived secrets and rotate compromised nodes promptly.',
              'Keep MCP_ENABLED=false unless needed, and leave MCP_ALLOW_MUTATIONS=false for read-only assistants.',
              'Back up PostgreSQL and test restores regularly; store your recovery key separately.',
            ].map((item) => (
              <li key={item} className="flex items-start gap-2">
                <CheckCircle2
                  strokeWidth={1.5}
                  aria-hidden="true"
                  className="mt-0.5 h-4 w-4 shrink-0 text-[var(--ae-status-live)]"
                />
                <span>{item}</span>
              </li>
            ))}
          </ul>
        </DocsCardContent>
      </DocsCard>
    </div>
  )
}
