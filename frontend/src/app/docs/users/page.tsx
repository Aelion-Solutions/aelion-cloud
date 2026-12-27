import { DocsAlert, DocsAlertDescription, DocsAlertTitle, DocsCard, DocsCardContent, DocsCardDescription, DocsCardHeader, DocsCardTitle } from '@/components/docs'
import { Tag } from '@/ui'
import { Metadata } from 'next'
import { AlertCircle, KeyRound, Plus, Server, Shield, Users } from 'lucide-react'

export const metadata: Metadata = {
  title: 'Users & Permissions - Aelion Cloud',
  description: 'Manage users, roles, and server access in Aelion Cloud',
}

export default function UsersPage() {
  return (
    <div className="space-y-8">
      <div>
        <div className="flex items-center gap-3 mb-2">
          <Users strokeWidth={1.5} className="h-8 w-8 text-[var(--ae-text-secondary)]" />
          <h1 className="text-3xl font-medium text-[var(--ae-text-primary)]">Users &amp; Permissions</h1>
        </div>
        <p className="text-[var(--ae-text-secondary)]">
          Manage panel users, roles, direct server access, and Server Group access inheritance.
        </p>
      </div>

      <DocsCard className="border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)]">
        <DocsCardHeader>
          <DocsCardTitle className="text-[var(--ae-text-primary)]">Where users live</DocsCardTitle>
          <DocsCardDescription className="text-[var(--ae-text-secondary)]">Management page</DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent className="space-y-3 text-[var(--ae-text-secondary)]">
          <p>
            User accounts are managed under <strong className="text-[var(--ae-text-primary)]">Management</strong> at
            <code className="bg-[var(--ae-bg-elevated)] text-[var(--ae-text-primary)] px-1 rounded ml-1">/users</code>.
          </p>
          <p>
            Roles still control broad panel permissions. Server access is controlled separately through
            per-server and per-group ACL rows.
          </p>
        </DocsCardContent>
      </DocsCard>

      <DocsCard className="border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)]">
        <DocsCardHeader>
          <DocsCardTitle className="flex items-center gap-2 text-[var(--ae-text-primary)]">
            <Plus strokeWidth={1.5} className="h-5 w-5 text-[var(--ae-status-live)]" />
            Creating users
          </DocsCardTitle>
        </DocsCardHeader>
        <DocsCardContent>
          <ol className="space-y-3 text-sm text-[var(--ae-text-secondary)] list-decimal list-inside">
            <li>Open <strong className="text-[var(--ae-text-primary)]">Management</strong> and go to <strong className="text-[var(--ae-text-primary)]">Users</strong>.</li>
            <li>Create the user with username, email, password, and role.</li>
            <li>Grant server access from the server&apos;s Access tab or through Server Group membership.</li>
          </ol>
        </DocsCardContent>
      </DocsCard>

      <DocsCard className="border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)]">
        <DocsCardHeader>
          <DocsCardTitle className="flex items-center gap-2 text-[var(--ae-text-primary)]">
            <Server strokeWidth={1.5} className="h-5 w-5 text-[var(--ae-text-secondary)]" />
            Direct server access
          </DocsCardTitle>
          <DocsCardDescription className="text-[var(--ae-text-secondary)]">ServerMember ACL rows</DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent className="space-y-3 text-[var(--ae-text-secondary)]">
          <p>
            Use a server&apos;s <strong className="text-[var(--ae-text-primary)]">Access</strong> tab to grant direct access.
            The REST endpoint is <code className="bg-[var(--ae-bg-elevated)] text-[var(--ae-text-primary)] px-1 rounded">/api/servers/:id/members</code>,
            backed by <code className="bg-[var(--ae-bg-elevated)] text-[var(--ae-text-primary)] px-1 rounded">ServerMember</code>.
          </p>
          <div className="grid gap-4 md:grid-cols-3">
            {[
              ['viewer', 'Read access to view the server.'],
              ['operator', 'Operational access such as console control.'],
              ['owner', 'Highest server ACL level for ownership transfer and management.'],
            ].map(([level, desc]) => (
              <div key={level} className="p-4 rounded-lg bg-[var(--ae-bg-elevated)] border border-[var(--ae-border-subtle)]">
                <Tag className="mb-2 bg-[var(--ae-bg-elevated)] text-[var(--ae-text-secondary)] border-[var(--ae-border-subtle)]">{level}</Tag>
                <p className="text-sm text-[var(--ae-text-secondary)]">{desc}</p>
              </div>
            ))}
          </div>
        </DocsCardContent>
      </DocsCard>

      <DocsCard className="border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)]">
        <DocsCardHeader>
          <DocsCardTitle className="flex items-center gap-2 text-[var(--ae-text-primary)]">
            <KeyRound strokeWidth={1.5} className="h-5 w-5 text-[var(--ae-text-secondary)]" />
            Server Group access inheritance
          </DocsCardTitle>
          <DocsCardDescription className="text-[var(--ae-text-secondary)]">GroupMember rows on Server Groups</DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent className="space-y-3 text-[var(--ae-text-secondary)]">
          <p>
            Aelion does not have a separate User Groups model. Group access means users are members of a
            <strong className="text-[var(--ae-text-primary)]"> Server Group</strong>. Those <code className="bg-[var(--ae-bg-elevated)] text-[var(--ae-text-primary)] px-1 rounded">GroupMember</code>
            rows can grant inherited access to servers in that group.
          </p>
          <p>
            Group membership uses the same <code className="bg-[var(--ae-bg-elevated)] text-[var(--ae-text-primary)] px-1 rounded">viewer</code>,
            <code className="bg-[var(--ae-bg-elevated)] text-[var(--ae-text-primary)] px-1 rounded mx-1">operator</code>, and
            <code className="bg-[var(--ae-bg-elevated)] text-[var(--ae-text-primary)] px-1 rounded ml-1">owner</code> levels.
          </p>
        </DocsCardContent>
      </DocsCard>

      <DocsAlert className="bg-[var(--ae-bg-elevated)] border-[var(--ae-border-subtle)]">
        <AlertCircle strokeWidth={1.5} className="h-4 w-4 text-[var(--ae-status-warn)]" />
        <DocsAlertTitle className="text-[var(--ae-status-warn)]">No User Groups model</DocsAlertTitle>
        <DocsAlertDescription className="text-[var(--ae-text-secondary)]">
          Do not look for a global user-group assignment feature. Use roles for global permissions,
          ServerMember for direct server ACLs, and GroupMember for Server Group inheritance.
        </DocsAlertDescription>
      </DocsAlert>

      <DocsCard className="bg-[var(--ae-bg-elevated)] border-[var(--ae-border-subtle)]">
        <DocsCardHeader>
          <DocsCardTitle className="flex items-center gap-2 text-[var(--ae-text-primary)]">
            <Shield strokeWidth={1.5} className="h-5 w-5 text-[var(--ae-status-live)]" />
            Best practices
          </DocsCardTitle>
        </DocsCardHeader>
        <DocsCardContent>
          <ul className="space-y-2 text-sm text-[var(--ae-text-secondary)]">
            <li>- Grant the lowest role and ACL level needed.</li>
            <li>- Prefer Server Group membership when many servers share the same access.</li>
            <li>- Remove ServerMember or GroupMember rows when access is no longer needed.</li>
            <li>- Keep admin accounts limited to trusted operators.</li>
          </ul>
        </DocsCardContent>
      </DocsCard>
    </div>
  )
}
