import { DocsAlert, DocsAlertDescription, DocsAlertTitle, DocsCard, DocsCardContent, DocsCardDescription, DocsCardHeader, DocsCardTitle, DocsCode } from '@/components/docs'
import { Metadata } from 'next'
import { Archive, AlertTriangle, CheckCircle2, Database, HardDrive, Key, RefreshCw, Server } from 'lucide-react'

export const metadata: Metadata = {
  title: 'Snapshots & Recovery - Aelion Cloud',
  description: 'Backups, snapshots, and current recovery limitations',
}

export default function BackupsRecoveryPage() {
  return (
    <div className="space-y-8">
      <div>
        <div className="flex items-center gap-3 mb-2">
          <Archive strokeWidth={1.5} className="h-8 w-8 text-[var(--ae-text-secondary)]" />
          <h1 className="text-3xl font-medium text-[var(--ae-text-primary)]">Snapshots &amp; Recovery</h1>
        </div>
        <p className="text-[var(--ae-text-secondary)]">
          Use snapshots for server files, PostgreSQL tools for the database, and panel JSON export for settings metadata.
        </p>
      </div>

      <DocsAlert className="bg-[var(--ae-bg-elevated)] border-[var(--ae-border-subtle)]">
        <AlertTriangle strokeWidth={1.5} className="h-4 w-4 text-[var(--ae-status-warn)]" />
        <DocsAlertTitle className="text-[var(--ae-status-warn)]">Snapshots are not secure backups by default</DocsAlertTitle>
        <DocsAlertDescription className="text-[var(--ae-text-secondary)]">
          Local snapshots live on the same daemon nodes as the servers they protect. They help with accidental
          deletes and rollbacks, but they are not a durable off-site backup. If a disk fails, a node is lost, or
          the host is compromised, those snapshots can be lost with it. Admins should run their own backup process
          for critical data, or configure S3 / MinIO snapshot offsite targets so copies leave the node.
        </DocsAlertDescription>
      </DocsAlert>

      <DocsCard className="border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)]">
        <DocsCardHeader>
          <DocsCardTitle className="text-[var(--ae-text-primary)]">What to back up</DocsCardTitle>
          <DocsCardDescription className="text-[var(--ae-text-secondary)]">Current product paths</DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent>
          <div className="grid gap-4 md:grid-cols-2">
            {[
              { icon: Database, title: 'PostgreSQL database', desc: 'Back up with pg_dump, psql restore, or managed database snapshots.' },
              { icon: Server, title: 'Panel JSON export', desc: '/api/backup exports settings, users, nodes, and related metadata as JSON.' },
              { icon: HardDrive, title: 'Server files', desc: 'Use server Snapshots for Minecraft worlds, plugins, configs, and JARs.' },
              { icon: Key, title: 'Recovery key', desc: 'Generated on first admin login and shown once. Store it offline or in a password manager.' },
            ].map((item) => (
              <div key={item.title} className="p-4 rounded-lg bg-[var(--ae-bg-elevated)] border border-[var(--ae-border-subtle)]">
                <div className="flex items-center gap-2 mb-2">
                  <item.icon className="h-4 w-4 text-[var(--ae-status-live)]" />
                  <span className="font-medium text-[var(--ae-text-primary)]">{item.title}</span>
                </div>
                <p className="text-sm text-[var(--ae-text-secondary)]">{item.desc}</p>
              </div>
            ))}
          </div>
        </DocsCardContent>
      </DocsCard>

      <DocsCard className="border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)]">
        <DocsCardHeader>
          <DocsCardTitle className="flex items-center gap-2 text-[var(--ae-text-primary)]">
            <Database strokeWidth={1.5} className="h-5 w-5 text-[var(--ae-text-secondary)]" />
            PostgreSQL backup
          </DocsCardTitle>
          <DocsCardDescription className="text-[var(--ae-text-secondary)]">The panel database is not restored by copying files into a data directory</DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent className="space-y-4">
          <p className="text-[var(--ae-text-secondary)]">
            Use PostgreSQL-native tooling for database backup and restore.
          </p>
          <DocsCode lang="bash" code={`# Backup
pg_dump "$DATABASE_URL" > aelion.sql

# Restore into a prepared database
psql "$DATABASE_URL" < aelion.sql`} />
        </DocsCardContent>
      </DocsCard>

      <DocsCard className="border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)]">
        <DocsCardHeader>
          <DocsCardTitle className="flex items-center gap-2 text-[var(--ae-text-primary)]">
            <Server strokeWidth={1.5} className="h-5 w-5 text-[var(--ae-text-secondary)]" />
            Panel JSON backup
          </DocsCardTitle>
          <DocsCardDescription className="text-[var(--ae-text-secondary)]">Export and restore through /api/backup</DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent className="space-y-3 text-[var(--ae-text-secondary)]">
          <p>
            The panel backup API exports JSON metadata such as settings, roles, users, nodes, templates, and groups.
            Sensitive values such as passwords, node auth tokens, and 2FA secrets are excluded.
          </p>
          <p>
            Restore is limited and security-conscious: settings and selected metadata can be restored, while users
            and nodes must be recreated or re-registered when required.
          </p>
        </DocsCardContent>
      </DocsCard>

      <DocsCard className="border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)]">
        <DocsCardHeader>
          <DocsCardTitle className="flex items-center gap-2 text-[var(--ae-text-primary)]">
            <HardDrive strokeWidth={1.5} className="h-5 w-5 text-[var(--ae-status-live)]" />
            Server file recovery
          </DocsCardTitle>
          <DocsCardDescription className="text-[var(--ae-text-secondary)]">Snapshots are the product path for server files</DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent className="space-y-4">
          <p className="text-[var(--ae-text-secondary)]">
            Use server Snapshots to capture and restore Minecraft server files from daemon nodes.
            This is the built-in path for world, plugin, config, and JAR recovery.
          </p>
          <ul className="space-y-2 text-sm text-[var(--ae-text-secondary)]">
            {[
              'Create snapshots before risky changes or template rollouts.',
              'Use snapshot scheduling for recurring server file protection.',
              'Configure S3 or MinIO offsite targets when you need copies outside the node.',
              'Restore snapshots from the server backup endpoints or UI when recovery is needed.',
            ].map((item) => (
              <li key={item} className="flex items-start gap-2">
                <CheckCircle2 strokeWidth={1.5} className="h-4 w-4 text-[var(--ae-status-live)] mt-0.5" />
                <span>{item}</span>
              </li>
            ))}
          </ul>
        </DocsCardContent>
      </DocsCard>

      <DocsCard className="bg-[var(--ae-bg-elevated)] border-[var(--ae-border-subtle)]">
        <DocsCardHeader>
          <DocsCardTitle className="flex items-center gap-2 text-[var(--ae-status-warn)]">
            <Key strokeWidth={1.5} className="h-5 w-5 text-[var(--ae-status-warn)]" />
            Recovery key and master secret
          </DocsCardTitle>
        </DocsCardHeader>
        <DocsCardContent className="space-y-3 text-[var(--ae-text-secondary)]">
          <p>
            The recovery key is generated on the first admin login, not during setup, and is shown once.
            It protects recovery access to the master secret.
          </p>
          <p>
            The master secret is used to encrypt node private keys. API keys are hashed for verification
            and are not decrypted from the master secret.
          </p>
        </DocsCardContent>
      </DocsCard>

      <DocsAlert className="bg-[var(--ae-bg-elevated)] border-[var(--ae-border-subtle)]">
        <AlertTriangle strokeWidth={1.5} className="h-4 w-4 text-[var(--ae-status-warn)]" />
        <DocsAlertTitle className="text-[var(--ae-status-fault)]">Current migration limitation</DocsAlertTitle>
        <DocsAlertDescription className="text-[var(--ae-text-secondary)]">
          There is no shipped unlock or migrate-with-recovery API. If the encrypted master secret detects an HWID
          change and reports <code className="bg-[var(--ae-bg-elevated)] text-[var(--ae-text-primary)] px-1 rounded">requiresMigration: true</code>, backend startup
          currently fails until the environment is corrected or recovery support is implemented.
        </DocsAlertDescription>
      </DocsAlert>

      <DocsCard className="border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)]">
        <DocsCardHeader>
          <DocsCardTitle className="flex items-center gap-2 text-[var(--ae-text-primary)]">
            <RefreshCw strokeWidth={1.5} className="h-5 w-5 text-[var(--ae-text-secondary)]" />
            Recovery checklist
          </DocsCardTitle>
        </DocsCardHeader>
        <DocsCardContent>
          <ul className="space-y-2 text-sm text-[var(--ae-text-secondary)]">
            <li>- Keep regular PostgreSQL dumps or managed database snapshots.</li>
            <li>- Export panel JSON after important settings, template, or node metadata changes.</li>
            <li>- Use Snapshots for Minecraft server files and test restore paths periodically.</li>
            <li>- Treat local snapshots as recovery aids only; use S3/MinIO offsite or your own backups for durable copies.</li>
            <li>- Store the first-login recovery key separately from backups.</li>
          </ul>
        </DocsCardContent>
      </DocsCard>
    </div>
  )
}
