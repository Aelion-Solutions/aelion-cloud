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
import { Metadata } from 'next'
import {
  AlertTriangle,
  Archive,
  CheckCircle2,
  CloudUpload,
  Database,
  FileJson,
  HardDrive,
  Key,
  RefreshCw,
  RotateCcw,
} from 'lucide-react'

export const metadata: Metadata = {
  title: 'Snapshots & Recovery - Aelion Cloud',
  description: 'Back up and restore Minecraft server snapshots, panel configuration backups, and PostgreSQL data',
}

export default function BackupsRecoveryPage() {
  return (
    <div className="space-y-8">
      <div>
        <div className="mb-2 flex items-center gap-3">
          <Archive strokeWidth={1.5} aria-hidden="true" className="h-8 w-8 text-[var(--ae-text-secondary)]" />
          <h1 className="text-3xl font-medium text-[var(--ae-text-primary)]">Snapshots &amp; Recovery</h1>
        </div>
        <p className="text-[var(--ae-text-secondary)]">
          Protect server files with snapshots, export panel configuration as JSON, and back up PostgreSQL with native database tools.
        </p>
      </div>

      <DocsAlert tone="warn">
        <AlertTriangle strokeWidth={1.5} aria-hidden="true" className="h-4 w-4" />
        <DocsAlertTitle>Local snapshots are not off-site backups</DocsAlertTitle>
        <DocsAlertDescription>
          By default, server snapshots stay on the same daemon node as the server itself. They are great for
          quick rollbacks after accidental edits, but if that host&apos;s disk fails, local snapshots are lost
          too. Enable <strong className="font-medium text-[var(--ae-text-primary)]">S3 or MinIO offsite uploads</strong> or
          run your own off-host backup job for critical worlds.
        </DocsAlertDescription>
      </DocsAlert>

      <DocsCard>
        <DocsCardHeader>
          <DocsCardTitle>What to back up</DocsCardTitle>
          <DocsCardDescription>Four pieces make up a complete recovery plan</DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent>
          <div className="grid gap-4 md:grid-cols-2">
            {[
              {
                icon: HardDrive,
                title: 'Server files (Snapshots)',
                desc: 'Use each server’s Snapshots tab to capture worlds, plugins, configs, and JARs on demand or on a schedule.',
              },
              {
                icon: FileJson,
                title: 'Panel configuration (.aebak)',
                desc: 'Export settings, custom roles, node metadata, template metadata, and server groups under Administration → Operations → Backups.',
              },
              {
                icon: Database,
                title: 'PostgreSQL database',
                desc: 'Use pg_dump / psql or managed database snapshots for full state recovery including users and history.',
              },
              {
                icon: Key,
                title: 'Recovery key',
                desc: 'Shown once on the very first admin login. Store it offline or in a password manager separate from backups.',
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
            <RotateCcw strokeWidth={1.5} aria-hidden="true" className="h-5 w-5 text-[var(--ae-status-live)]" />
            Server snapshots, schedules &amp; restore
          </DocsCardTitle>
          <DocsCardDescription>Managed per server under the Snapshots tab</DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent className="space-y-4">
          <div className="grid gap-4 md:grid-cols-2">
            <div className="rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-elevated)] p-4">
              <h3 className="mb-1.5 font-medium text-[var(--ae-text-primary)]">Creating &amp; scheduling</h3>
              <ul className="list-disc space-y-1 pl-5 text-sm text-[var(--ae-text-secondary)]">
                <li>Create manual snapshots anytime and toggle compression, Worlds, Logs, and Cache.</li>
                <li>Enable recurring schedules from 5 minutes up to 7 days under <strong className="font-medium text-[var(--ae-text-primary)]">Snapshots → Schedule</strong>.</li>
                <li>Configure node-wide retention (1–50 snapshots kept) and gzip compression in Node Remote Config.</li>
              </ul>
            </div>

            <div className="rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-elevated)] p-4">
              <h3 className="mb-1.5 font-medium text-[var(--ae-text-primary)]">Guided snapshot restore</h3>
              <ul className="list-disc space-y-1 pl-5 text-sm text-[var(--ae-text-secondary)]">
                <li>Click the restore icon on any available snapshot to open the restore dialog.</li>
                <li>Optionally take a <strong className="font-medium text-[var(--ae-text-primary)]">pre-restore safety snapshot</strong> (recommended) and choose whether to auto-start afterward.</li>
                <li>The daemon stops the server, restores files, verifies the server JAR is present, and restarts if selected.</li>
              </ul>
            </div>
          </div>

          <div className="rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-elevated)] p-4">
            <div className="mb-1.5 flex items-center gap-2">
              <CloudUpload strokeWidth={1.5} aria-hidden="true" className="h-4 w-4 text-[var(--ae-text-secondary)]" />
              <h3 className="font-medium text-[var(--ae-text-primary)]">Offsite storage (S3 &amp; MinIO)</h3>
            </div>
            <p className="text-sm text-[var(--ae-text-secondary)]">
              Open <strong className="font-medium text-[var(--ae-text-primary)]">Snapshots → Offsite</strong> on a
              server to upload snapshots off the node to <strong className="font-medium text-[var(--ae-text-primary)]">Amazon S3</strong>{' '}
              (bucket, region, access keys) or a self-hosted{' '}
              <strong className="font-medium text-[var(--ae-text-primary)]">MinIO</strong> endpoint. Each snapshot row
              tracks upload status (<code className="rounded bg-[var(--ae-bg-surface)] px-1 text-[var(--ae-text-primary)]">Uploaded</code>,{' '}
              <code className="rounded bg-[var(--ae-bg-surface)] px-1 text-[var(--ae-text-primary)]">Pending</code>, or{' '}
              <code className="rounded bg-[var(--ae-bg-surface)] px-1 text-[var(--ae-text-primary)]">Failed</code>).
            </p>
          </div>
        </DocsCardContent>
      </DocsCard>

      <DocsCard>
        <DocsCardHeader>
          <DocsCardTitle className="flex items-center gap-2">
            <FileJson strokeWidth={1.5} aria-hidden="true" className="h-5 w-5 text-[var(--ae-text-secondary)]" />
            Panel configuration backup &amp; restore
          </DocsCardTitle>
          <DocsCardDescription>
            Export and restore <code className="font-mono">.aebak</code> / <code className="font-mono">.aecnf</code> files in Administration → Operations → Backups
          </DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent className="space-y-4">
          <p>
            Downloading a panel backup exports settings, custom roles, node metadata, template metadata, and
            server groups into a validated JSON file. Sensitive secrets — passwords, node auth tokens, and 2FA
            secrets — are stripped automatically.
          </p>

          <div className="space-y-2">
            <h3 className="font-medium text-[var(--ae-text-primary)]">How panel restore works</h3>
            <ul className="space-y-2.5">
              {[
                {
                  title: 'Security boundary',
                  detail:
                    'Users and node authentication keys are never restored from backup files. Create user accounts and re-register daemon nodes separately when rebuilding an instance.',
                },
                {
                  title: 'Template files',
                  detail:
                    'Backups store template metadata only (names, descriptions, and settings). Re-upload template archives separately after restoring.',
                },
                {
                  title: 'Atomic restore',
                  detail:
                    'Every selected section (settings, roles, groups, and template metadata) restores in a single database transaction. If any step fails, the entire restore rolls back cleanly with nothing changed.',
                },
                {
                  title: 'Refresh required',
                  detail:
                    'Reload your browser tab after a restore completes so the interface loads the newly imported settings.',
                },
              ].map((item) => (
                <li
                  key={item.title}
                  className="flex items-start gap-2.5 rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-elevated)] px-3.5 py-2.5"
                >
                  <CheckCircle2
                    strokeWidth={1.5}
                    aria-hidden="true"
                    className="mt-0.5 h-4 w-4 shrink-0 text-[var(--ae-status-live)]"
                  />
                  <span>
                    <strong className="font-medium text-[var(--ae-text-primary)]">{item.title}:</strong>{' '}
                    {item.detail}
                  </span>
                </li>
              ))}
            </ul>
          </div>
        </DocsCardContent>
      </DocsCard>

      <DocsCard>
        <DocsCardHeader>
          <DocsCardTitle className="flex items-center gap-2">
            <Database strokeWidth={1.5} aria-hidden="true" className="h-5 w-5 text-[var(--ae-text-secondary)]" />
            PostgreSQL database backup
          </DocsCardTitle>
          <DocsCardDescription>Use PostgreSQL tools for complete panel database recovery</DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent className="space-y-3">
          <p>
            For full disaster recovery (including user accounts, audit logs, and historical metrics), back up
            PostgreSQL directly using <code className="rounded bg-[var(--ae-bg-elevated)] px-1 text-[var(--ae-text-primary)]">pg_dump</code> or
            your database provider&apos;s snapshot schedule.
          </p>
          <DocsCode
            lang="bash"
            code={`# Create a SQL dump
pg_dump "$DATABASE_URL" > aelion.sql

# Restore into a fresh PostgreSQL database
psql "$DATABASE_URL" < aelion.sql`}
          />
        </DocsCardContent>
      </DocsCard>

      <DocsCard>
        <DocsCardHeader>
          <DocsCardTitle className="flex items-center gap-2">
            <Key strokeWidth={1.5} aria-hidden="true" className="h-5 w-5 text-[var(--ae-status-warn)]" />
            Recovery key &amp; master secret
          </DocsCardTitle>
        </DocsCardHeader>
        <DocsCardContent className="space-y-3">
          <p>
            The recovery key is generated on your first admin login and shown once. It protects recovery access
            to the master secret, which encrypts daemon node private keys in the database. API keys are one-way
            hashed and are never decrypted from the master secret.
          </p>
        </DocsCardContent>
      </DocsCard>

      <DocsAlert tone="fault">
        <AlertTriangle strokeWidth={1.5} aria-hidden="true" className="h-4 w-4" />
        <DocsAlertTitle>Hardware migration limitation</DocsAlertTitle>
        <DocsAlertDescription>
          Aelion Cloud does not yet ship an interactive unlock or migrate-with-recovery endpoint. If moving the
          panel to new hardware triggers an HWID mismatch with{' '}
          <code className="rounded bg-[var(--ae-bg-surface)] px-1 text-[var(--ae-text-primary)]">
            requiresMigration: true
          </code>
          , backend startup stops until the host environment matches or nodes are re-registered.
        </DocsAlertDescription>
      </DocsAlert>

      <DocsCard>
        <DocsCardHeader>
          <DocsCardTitle className="flex items-center gap-2">
            <RefreshCw strokeWidth={1.5} aria-hidden="true" className="h-5 w-5 text-[var(--ae-text-secondary)]" />
            Quick recovery checklist
          </DocsCardTitle>
        </DocsCardHeader>
        <DocsCardContent>
          <ul className="list-disc space-y-1.5 pl-5">
            <li>Schedule automated PostgreSQL dumps and verify restores periodically.</li>
            <li>Download a fresh <code className="rounded bg-[var(--ae-bg-elevated)] px-1 text-[var(--ae-text-primary)]">.aebak</code> panel export after major settings, role, or group changes.</li>
            <li>Enable server snapshot schedules and S3 or MinIO offsite uploads for important worlds.</li>
            <li>Keep your first-login recovery key stored separately from database and file backups.</li>
          </ul>
        </DocsCardContent>
      </DocsCard>
    </div>
  )
}
