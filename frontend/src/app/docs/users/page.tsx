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
import { Tag } from '@/ui'
import { Metadata } from 'next'
import Link from 'next/link'
import {
  AlertCircle,
  CheckSquare,
  FolderKey,
  KeyRound,
  Plus,
  ScrollText,
  Server,
  Shield,
  Users,
} from 'lucide-react'

export const metadata: Metadata = {
  title: 'Users & Permissions - Aelion Cloud',
  description: 'Manage users, custom roles, permission checklists, group access, SFTP credentials, and audit logs',
}

export default function UsersPage() {
  return (
    <div className="space-y-8">
      <div>
        <div className="mb-2 flex items-center gap-3">
          <Users strokeWidth={1.5} aria-hidden="true" className="h-8 w-8 text-[var(--ae-text-secondary)]" />
          <h1 className="text-3xl font-medium text-[var(--ae-text-primary)]">Users &amp; Permissions</h1>
        </div>
        <p className="text-[var(--ae-text-secondary)]">
          Control who can access the panel, what actions roles allow, which servers each user can operate, and how activity is audited.
        </p>
      </div>

      <DocsCard>
        <DocsCardHeader>
          <DocsCardTitle className="flex items-center gap-2">
            <Plus strokeWidth={1.5} aria-hidden="true" className="h-5 w-5 text-[var(--ae-status-live)]" />
            Creating &amp; managing users
          </DocsCardTitle>
          <DocsCardDescription>
            User accounts live at <code className="font-mono">/users</code>
          </DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent className="space-y-3">
          <ol className="list-decimal space-y-1.5 pl-5">
            <li>Open <strong className="font-medium text-[var(--ae-text-primary)]">Users</strong> (<code className="rounded bg-[var(--ae-bg-elevated)] px-1 text-[var(--ae-text-primary)]">/users</code>).</li>
            <li>Create an account with a username, email address, password, and assigned role.</li>
            <li>Grant access to specific servers through the server&apos;s <strong className="font-medium text-[var(--ae-text-primary)]">Access</strong> tab or through <strong className="font-medium text-[var(--ae-text-primary)]">Server Group</strong> membership.</li>
          </ol>
        </DocsCardContent>
      </DocsCard>

      <DocsCard>
        <DocsCardHeader>
          <DocsCardTitle className="flex items-center gap-2">
            <CheckSquare strokeWidth={1.5} aria-hidden="true" className="h-5 w-5 text-[var(--ae-text-secondary)]" />
            Roles &amp; permission checklist
          </DocsCardTitle>
          <DocsCardDescription>
            Configure under Administration → Access &amp; security → Roles
          </DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent className="space-y-3">
          <p>
            Roles define panel-wide permissions using dot-notation grants (for example{' '}
            <code className="rounded bg-[var(--ae-bg-elevated)] px-1 text-[var(--ae-text-primary)]">servers.read</code>,{' '}
            <code className="rounded bg-[var(--ae-bg-elevated)] px-1 text-[var(--ae-text-primary)]">servers.execute</code>,{' '}
            <code className="rounded bg-[var(--ae-bg-elevated)] px-1 text-[var(--ae-text-primary)]">nodes.update</code>,{' '}
            <code className="rounded bg-[var(--ae-bg-elevated)] px-1 text-[var(--ae-text-primary)]">logs.audit</code>).
          </p>
          <ul className="list-disc space-y-1.5 pl-5">
            <li><strong className="font-medium text-[var(--ae-text-primary)]">Custom roles:</strong> create roles with a custom name, color badge, and hierarchy precedence (1–999; the built-in <code className="rounded bg-[var(--ae-bg-elevated)] px-1 text-[var(--ae-text-primary)]">Admin</code> role is fixed at 1000 and cannot be modified).</li>
            <li><strong className="font-medium text-[var(--ae-text-primary)]">Category checklist:</strong> toggle entire permission categories at once or pick individual permissions using the searchable checklist.</li>
            <li><strong className="font-medium text-[var(--ae-text-primary)]">Bulk user assignment:</strong> assign one or more users directly to a role from the role list.</li>
          </ul>
        </DocsCardContent>
      </DocsCard>

      <DocsCard>
        <DocsCardHeader>
          <DocsCardTitle className="flex items-center gap-2">
            <Server strokeWidth={1.5} aria-hidden="true" className="h-5 w-5 text-[var(--ae-text-secondary)]" />
            Per-server &amp; per-group access control
          </DocsCardTitle>
          <DocsCardDescription>Direct ServerMember ACLs and inherited Server Group membership</DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent className="space-y-4">
          <p>
            While roles control what features a user can use across the panel, access to individual servers is
            scoped through two ACL layers: direct server membership on a server&apos;s{' '}
            <strong className="font-medium text-[var(--ae-text-primary)]">Access</strong> tab (
            <code className="rounded bg-[var(--ae-bg-elevated)] px-1 text-[var(--ae-text-primary)]">/api/servers/:id/members</code>)
            and inherited membership on a <strong className="font-medium text-[var(--ae-text-primary)]">Server Group</strong>{' '}
            (<code className="rounded bg-[var(--ae-bg-elevated)] px-1 text-[var(--ae-text-primary)]">GroupMember</code>).
          </p>
          <div className="grid gap-4 md:grid-cols-3">
            {[
              ['viewer', 'Read-only access to status, metrics, console output, and SFTP file downloads.'],
              ['operator', 'Day-to-day control: console commands, start/stop/restart, snapshots, and read/write file access.'],
              ['owner', 'Full server or group management, including managing member access and ownership transfer.'],
            ].map(([level, desc]) => (
              <div
                key={level}
                className="rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-elevated)] p-4"
              >
                <Tag tone="mono" className="mb-2">
                  {level}
                </Tag>
                <p className="text-sm text-[var(--ae-text-secondary)]">{desc}</p>
              </div>
            ))}
          </div>
        </DocsCardContent>
      </DocsCard>

      <DocsAlert tone="neutral">
        <AlertCircle strokeWidth={1.5} aria-hidden="true" className="h-4 w-4" />
        <DocsAlertTitle>No separate User Groups model</DocsAlertTitle>
        <DocsAlertDescription>
          Aelion Cloud uses Roles for global permissions, <code className="rounded bg-[var(--ae-bg-surface)] px-1 text-[var(--ae-text-primary)]">ServerMember</code> for
          direct server access, and <code className="rounded bg-[var(--ae-bg-surface)] px-1 text-[var(--ae-text-primary)]">GroupMember</code> on
          Server Groups for inherited access across related servers.
        </DocsAlertDescription>
      </DocsAlert>

      <div className="grid gap-4 md:grid-cols-2">
        <DocsCard>
          <DocsCardHeader>
            <DocsCardTitle className="flex items-center gap-2">
              <FolderKey strokeWidth={1.5} aria-hidden="true" className="h-5 w-5 text-[var(--ae-text-secondary)]" />
              SFTP credentials
            </DocsCardTitle>
            <DocsCardDescription>Per-user credentials under Account → SFTP</DocsCardDescription>
          </DocsCardHeader>
          <DocsCardContent className="space-y-2.5">
            <p>
              Users can enable, rotate, or revoke their personal SFTP password under{' '}
              <strong className="font-medium text-[var(--ae-text-primary)]">Account → SFTP</strong>. Passwords are
              displayed once on creation or rotation.
            </p>
            <p>
              Node folders automatically follow each user&apos;s server ACL level (<code className="rounded bg-[var(--ae-bg-elevated)] px-1 text-[var(--ae-text-primary)]">viewer</code> is
              read-only; <code className="rounded bg-[var(--ae-bg-elevated)] px-1 text-[var(--ae-text-primary)]">operator</code> and{' '}
              <code className="rounded bg-[var(--ae-bg-elevated)] px-1 text-[var(--ae-text-primary)]">owner</code> are read/write). See{' '}
              <Link
                href="/docs/servers/files"
                className="text-[var(--ae-text-primary)] underline underline-offset-2"
              >
                File Manager
              </Link>{' '}
              for daemon setup details.
            </p>
          </DocsCardContent>
        </DocsCard>

        <DocsCard>
          <DocsCardHeader>
            <DocsCardTitle className="flex items-center gap-2">
              <ScrollText strokeWidth={1.5} aria-hidden="true" className="h-5 w-5 text-[var(--ae-text-secondary)]" />
              Audit logging
            </DocsCardTitle>
            <DocsCardDescription>Administration → Operations → Logs → Audit Trail</DocsCardDescription>
          </DocsCardHeader>
          <DocsCardContent className="space-y-2.5">
            <p>
              Every mutating action — sign-ins, role updates, server power actions, file edits, and configuration
              changes — is recorded with timestamp, actor, action, resource, resource ID, and client IP.
            </p>
            <p>
              Filter the Audit Trail by date range, action, resource type, or resource ID, and export filtered
              records as JSON for compliance review.
            </p>
          </DocsCardContent>
        </DocsCard>
      </div>

      <DocsCard>
        <DocsCardHeader>
          <DocsCardTitle className="flex items-center gap-2">
            <Shield strokeWidth={1.5} aria-hidden="true" className="h-5 w-5 text-[var(--ae-status-live)]" />
            Access control best practices
          </DocsCardTitle>
        </DocsCardHeader>
        <DocsCardContent>
          <ul className="list-disc space-y-1.5 pl-5">
            <li>Grant the lowest role and server ACL level an operator actually needs.</li>
            <li>Use Server Group membership when teams share access to a fleet of related servers.</li>
            <li>Require 2FA under <strong className="font-medium text-[var(--ae-text-primary)]">Administration → Access &amp; security → Security</strong> and keep admin accounts limited to trusted operators.</li>
            <li>Remove stale <code className="rounded bg-[var(--ae-bg-elevated)] px-1 text-[var(--ae-text-primary)]">ServerMember</code> rows, <code className="rounded bg-[var(--ae-bg-elevated)] px-1 text-[var(--ae-text-primary)]">GroupMember</code> rows, and unused API keys promptly.</li>
          </ul>
        </DocsCardContent>
      </DocsCard>

      <DocsCard>
        <DocsCardHeader>
          <DocsCardTitle className="flex items-center gap-2">
            <KeyRound strokeWidth={1.5} aria-hidden="true" className="h-5 w-5 text-[var(--ae-text-secondary)]" />
            Related security guides
          </DocsCardTitle>
        </DocsCardHeader>
        <DocsCardContent>
          <p>
            For TOTP 2FA, session revocation, scoped API keys, and HTTP security headers, read the{' '}
            <Link
              href="/docs/security"
              className="text-[var(--ae-text-primary)] underline underline-offset-2"
            >
              Security guide
            </Link>
            .
          </p>
        </DocsCardContent>
      </DocsCard>
    </div>
  )
}
