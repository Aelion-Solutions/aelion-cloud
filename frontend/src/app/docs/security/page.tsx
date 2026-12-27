import { DocsAlert, DocsAlertDescription, DocsAlertTitle, DocsCard, DocsCardContent, DocsCardDescription, DocsCardHeader, DocsCardTitle } from '@/components/docs'
import { Metadata } from 'next'
import { AlertCircle, CheckCircle2, FileKey, Globe, Key, Lock, Server, Shield } from 'lucide-react'

export const metadata: Metadata = {
  title: 'Security - Aelion Cloud',
  description: 'Security practices and current limitations for Aelion Cloud',
}

export default function SecurityPage() {
  return (
    <div className="space-y-8">
      <div>
        <div className="flex items-center gap-3 mb-2">
          <Shield strokeWidth={1.5} className="h-8 w-8 text-[var(--ae-text-secondary)]" />
          <h1 className="text-3xl font-medium text-[var(--ae-text-primary)]">Security</h1>
        </div>
        <p className="text-[var(--ae-text-secondary)]">
          Secure the panel, backend, database, daemon nodes, and Minecraft server hosts.
        </p>
      </div>

      <DocsCard className="border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)]">
        <DocsCardHeader>
          <DocsCardTitle className="text-[var(--ae-text-primary)]">Security model</DocsCardTitle>
          <DocsCardDescription className="text-[var(--ae-text-secondary)]">What the shipped product does today</DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent>
          <div className="grid gap-4 md:grid-cols-2">
            {[
              { icon: Lock, title: 'JWT sessions', desc: 'Access JWTs expire quickly; refresh cookies last longer and stay httpOnly.' },
              { icon: Key, title: 'Password hashing', desc: 'User passwords and API keys are hashed, not stored as plaintext.' },
              { icon: Server, title: 'Node key auth', desc: 'Registered daemons use RSA key material for node authentication.' },
              { icon: FileKey, title: 'Master secret', desc: 'Encrypts node private keys. It is not used to decrypt API keys.' },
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
            <Globe strokeWidth={1.5} className="h-5 w-5 text-[var(--ae-text-secondary)]" />
            Network exposure
          </DocsCardTitle>
          <DocsCardDescription className="text-[var(--ae-text-secondary)]">Expose only what needs to be public</DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent className="space-y-4">
          <p className="text-[var(--ae-text-secondary)]">
            Use HTTPS in production and put the panel behind a reverse proxy.
            Daemons connect outbound to the panel; players connect to Minecraft ports on nodes.
          </p>
          <div className="overflow-x-auto">
            <table className="w-full text-sm">
              <tbody>
                {[
                  ['80/443', 'Panel (UI + /api + /rpc)', 'Public web and daemon access'],
                  ['8080', 'Panel (dev)', 'Local development'],
                  ['3000', 'Next.js HMR', 'Development only'],
                  ['25565+', 'Minecraft servers', 'Public player traffic as needed'],
                ].map(([port, service, exposure]) => (
                  <tr key={port} className="border-b border-[var(--ae-border-subtle)]">
                    <td className="py-2 px-4 font-mono text-[var(--ae-status-warn)]">{port}</td>
                    <td className="py-2 px-4 text-[var(--ae-text-secondary)]">{service}</td>
                    <td className="py-2 px-4 text-[var(--ae-text-secondary)]">{exposure}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </DocsCardContent>
      </DocsCard>

      <DocsCard className="bg-[var(--ae-bg-elevated)] border-[var(--ae-border-subtle)]">
        <DocsCardHeader>
          <DocsCardTitle className="flex items-center gap-2 text-[var(--ae-status-warn)]">
            <Key strokeWidth={1.5} className="h-5 w-5 text-[var(--ae-status-warn)]" />
            Recovery key
          </DocsCardTitle>
          <DocsCardDescription className="text-[var(--ae-text-secondary)]">Shown once on first admin login</DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent className="space-y-3 text-[var(--ae-text-secondary)]">
          <p>
            The recovery key is generated on the first admin login and displayed once. Store it somewhere
            separate from your database and server file backups.
          </p>
          <p>
            It is tied to recovery of the master secret, which encrypts node private keys in the database.
            API keys are hashed and cannot be recovered from the master secret.
          </p>
        </DocsCardContent>
      </DocsCard>

      <DocsAlert className="bg-[var(--ae-bg-elevated)] border-[var(--ae-border-subtle)]">
        <AlertCircle strokeWidth={1.5} className="h-4 w-4 text-[var(--ae-status-fault)]" />
        <DocsAlertTitle className="text-[var(--ae-status-fault)]">Migration limitation</DocsAlertTitle>
        <DocsAlertDescription className="text-[var(--ae-text-secondary)]">
          Aelion does not currently ship an unlock or migrate-with-recovery API. If a hardware identity change
          causes <code className="bg-[var(--ae-bg-elevated)] text-[var(--ae-text-primary)] px-1 rounded">requiresMigration: true</code> while loading the master
          secret, backend startup fails until the deployment issue is resolved.
        </DocsAlertDescription>
      </DocsAlert>

      <DocsCard className="border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)]">
        <DocsCardHeader>
          <DocsCardTitle className="flex items-center gap-2 text-[var(--ae-text-primary)]">
            <Server strokeWidth={1.5} className="h-5 w-5 text-[var(--ae-text-secondary)]" />
            Node security
          </DocsCardTitle>
        </DocsCardHeader>
        <DocsCardContent>
          <ul className="space-y-3 text-[var(--ae-text-secondary)]">
            {[
              'Generate node registration tokens from the panel and treat them as short-lived secrets.',
              'Keep daemon hosts patched and restrict filesystem access to server data.',
              'Rotate or re-register nodes when a daemon host is compromised.',
              'Use Snapshots for server file recovery and PostgreSQL tools for database recovery.',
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
          <DocsCardTitle className="text-[var(--ae-text-primary)]">Production checklist</DocsCardTitle>
        </DocsCardHeader>
        <DocsCardContent>
          <ul className="space-y-2 text-sm text-[var(--ae-text-secondary)]">
            <li>- HTTPS enabled with valid certificates.</li>
            <li>- PostgreSQL backups tested with restore commands.</li>
            <li>- Recovery key stored securely after first admin login.</li>
            <li>- Rate limiting enabled by production mode or <code className="bg-[var(--ae-bg-elevated)] text-[var(--ae-text-primary)] px-1 rounded">RATE_LIMIT_ENABLED</code>.</li>
            <li>- Database, environment variables, and daemon data protected from untrusted users.</li>
          </ul>
        </DocsCardContent>
      </DocsCard>
    </div>
  )
}
