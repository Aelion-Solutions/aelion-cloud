import { Metadata } from 'next'
import { DocsCode } from '@/components/docs'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'
import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert'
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
          <Archive className="h-8 w-8 text-muted-foreground" />
          <h1 className="text-3xl font-bold text-foreground">Snapshots &amp; Recovery</h1>
        </div>
        <p className="text-muted-foreground">
          Use snapshots for server files, PostgreSQL tools for the database, and panel JSON export for settings metadata.
        </p>
      </div>

      <Alert className="bg-muted/60 border-border">
        <AlertTriangle className="h-4 w-4 text-amber-600 dark:text-amber-400" />
        <AlertTitle className="text-amber-600 dark:text-amber-400">Snapshots are not secure backups by default</AlertTitle>
        <AlertDescription className="text-muted-foreground">
          Local snapshots live on the same daemon nodes as the servers they protect. They help with accidental
          deletes and rollbacks, but they are not a durable off-site backup. If a disk fails, a node is lost, or
          the host is compromised, those snapshots can be lost with it. Admins should run their own backup process
          for critical data, or configure S3 / MinIO snapshot offsite targets so copies leave the node.
        </AlertDescription>
      </Alert>

      <Card className="border-border bg-card">
        <CardHeader>
          <CardTitle className="text-foreground">What to back up</CardTitle>
          <CardDescription className="text-muted-foreground">Current product paths</CardDescription>
        </CardHeader>
        <CardContent>
          <div className="grid gap-4 md:grid-cols-2">
            {[
              { icon: Database, title: 'PostgreSQL database', desc: 'Back up with pg_dump, psql restore, or managed database snapshots.' },
              { icon: Server, title: 'Panel JSON export', desc: '/api/backup exports settings, users, nodes, and related metadata as JSON.' },
              { icon: HardDrive, title: 'Server files', desc: 'Use server Snapshots for Minecraft worlds, plugins, configs, and JARs.' },
              { icon: Key, title: 'Recovery key', desc: 'Generated on first admin login and shown once. Store it offline or in a password manager.' },
            ].map((item) => (
              <div key={item.title} className="p-4 rounded-lg bg-muted/50 border border-border">
                <div className="flex items-center gap-2 mb-2">
                  <item.icon className="h-4 w-4 text-emerald-600 dark:text-emerald-400" />
                  <span className="font-medium text-foreground">{item.title}</span>
                </div>
                <p className="text-sm text-muted-foreground">{item.desc}</p>
              </div>
            ))}
          </div>
        </CardContent>
      </Card>

      <Card className="border-border bg-card">
        <CardHeader>
          <CardTitle className="flex items-center gap-2 text-foreground">
            <Database className="h-5 w-5 text-muted-foreground" />
            PostgreSQL backup
          </CardTitle>
          <CardDescription className="text-muted-foreground">The panel database is not restored by copying files into a data directory</CardDescription>
        </CardHeader>
        <CardContent className="space-y-4">
          <p className="text-muted-foreground">
            Use PostgreSQL-native tooling for database backup and restore.
          </p>
          <DocsCode lang="bash" code={`# Backup
pg_dump "$DATABASE_URL" > aelion.sql

# Restore into a prepared database
psql "$DATABASE_URL" < aelion.sql`} />
        </CardContent>
      </Card>

      <Card className="border-border bg-card">
        <CardHeader>
          <CardTitle className="flex items-center gap-2 text-foreground">
            <Server className="h-5 w-5 text-muted-foreground" />
            Panel JSON backup
          </CardTitle>
          <CardDescription className="text-muted-foreground">Export and restore through /api/backup</CardDescription>
        </CardHeader>
        <CardContent className="space-y-3 text-muted-foreground">
          <p>
            The panel backup API exports JSON metadata such as settings, roles, users, nodes, templates, and groups.
            Sensitive values such as passwords, node auth tokens, and 2FA secrets are excluded.
          </p>
          <p>
            Restore is limited and security-conscious: settings and selected metadata can be restored, while users
            and nodes must be recreated or re-registered when required.
          </p>
        </CardContent>
      </Card>

      <Card className="border-border bg-card">
        <CardHeader>
          <CardTitle className="flex items-center gap-2 text-foreground">
            <HardDrive className="h-5 w-5 text-emerald-600 dark:text-emerald-400" />
            Server file recovery
          </CardTitle>
          <CardDescription className="text-muted-foreground">Snapshots are the product path for server files</CardDescription>
        </CardHeader>
        <CardContent className="space-y-4">
          <p className="text-muted-foreground">
            Use server Snapshots to capture and restore Minecraft server files from daemon nodes.
            This is the built-in path for world, plugin, config, and JAR recovery.
          </p>
          <ul className="space-y-2 text-sm text-muted-foreground">
            {[
              'Create snapshots before risky changes or template rollouts.',
              'Use snapshot scheduling for recurring server file protection.',
              'Configure S3 or MinIO offsite targets when you need copies outside the node.',
              'Restore snapshots from the server backup endpoints or UI when recovery is needed.',
            ].map((item) => (
              <li key={item} className="flex items-start gap-2">
                <CheckCircle2 className="h-4 w-4 text-emerald-600 dark:text-emerald-400 mt-0.5" />
                <span>{item}</span>
              </li>
            ))}
          </ul>
        </CardContent>
      </Card>

      <Card className="bg-muted/60 border-border">
        <CardHeader>
          <CardTitle className="flex items-center gap-2 text-amber-600 dark:text-amber-400">
            <Key className="h-5 w-5 text-amber-600 dark:text-amber-400" />
            Recovery key and master secret
          </CardTitle>
        </CardHeader>
        <CardContent className="space-y-3 text-muted-foreground">
          <p>
            The recovery key is generated on the first admin login, not during setup, and is shown once.
            It protects recovery access to the master secret.
          </p>
          <p>
            The master secret is used to encrypt node private keys. API keys are hashed for verification
            and are not decrypted from the master secret.
          </p>
        </CardContent>
      </Card>

      <Alert className="bg-muted/60 border-border">
        <AlertTriangle className="h-4 w-4 text-amber-600 dark:text-amber-400" />
        <AlertTitle className="text-destructive">Current migration limitation</AlertTitle>
        <AlertDescription className="text-muted-foreground">
          There is no shipped unlock or migrate-with-recovery API. If the encrypted master secret detects an HWID
          change and reports <code className="bg-muted text-foreground px-1 rounded">requiresMigration: true</code>, backend startup
          currently fails until the environment is corrected or recovery support is implemented.
        </AlertDescription>
      </Alert>

      <Card className="border-border bg-card">
        <CardHeader>
          <CardTitle className="flex items-center gap-2 text-foreground">
            <RefreshCw className="h-5 w-5 text-muted-foreground" />
            Recovery checklist
          </CardTitle>
        </CardHeader>
        <CardContent>
          <ul className="space-y-2 text-sm text-muted-foreground">
            <li>- Keep regular PostgreSQL dumps or managed database snapshots.</li>
            <li>- Export panel JSON after important settings, template, or node metadata changes.</li>
            <li>- Use Snapshots for Minecraft server files and test restore paths periodically.</li>
            <li>- Treat local snapshots as recovery aids only; use S3/MinIO offsite or your own backups for durable copies.</li>
            <li>- Store the first-login recovery key separately from backups.</li>
          </ul>
        </CardContent>
      </Card>
    </div>
  )
}
