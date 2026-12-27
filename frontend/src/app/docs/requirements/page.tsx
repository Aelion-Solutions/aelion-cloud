import { DocsAlert, DocsAlertDescription, DocsAlertTitle, DocsCard, DocsCardContent, DocsCardDescription, DocsCardHeader, DocsCardTitle } from '@/components/docs'
import { Tag } from '@/ui'
import { Metadata } from 'next'
import { AlertCircle, CheckCircle2, Cpu, Database, HardDrive, Monitor, Server, Wifi } from 'lucide-react'

export const metadata: Metadata = {
  title: 'System Requirements - Aelion Cloud',
  description: 'Requirements for running Aelion Cloud',
}

const platformMatrix = [
  {
    component: 'Panel',
    linux: 'Production: systemd service',
    windows: 'Windows service',
    notes: 'Go binary (embedded dashboard). PostgreSQL + Redis required.',
  },
  {
    component: 'PostgreSQL',
    linux: 'Recommended',
    windows: 'OK (Docker or local install)',
    notes: 'Required; managed Postgres fine',
  },
  {
    component: 'Daemon node (AEmon)',
    linux: 'Production: systemd service',
    windows: 'Windows service',
    notes: 'Go binary + Java 17+ for Minecraft',
  },
  {
    component: 'Docker Compose stack',
    linux: 'Recommended',
    windows: 'OK via Docker Desktop',
    notes: 'Local deps and container deploy',
  },
  {
    component: 'Browser clients',
    linux: 'Modern Chromium / Firefox',
    windows: 'Modern Chromium / Firefox / Edge',
    notes: 'Dashboard UI only - any modern browser, including Safari',
  },
] as const

export default function RequirementsPage() {
  return (
    <div className="space-y-8">
      <div>
        <h1 className="text-3xl font-medium text-[var(--ae-text-primary)] mb-2">System Requirements</h1>
        <p className="text-[var(--ae-text-secondary)]">
          Platforms, software, and sizing for the alpha panel, backend, and daemon.
        </p>
      </div>

      <DocsCard className="border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)]">
        <DocsCardHeader>
          <div className="flex items-center gap-3">
            <Monitor strokeWidth={1.5} className="h-6 w-6 text-[var(--ae-text-secondary)]" />
            <div>
              <DocsCardTitle className="text-[var(--ae-text-primary)]">Supported platforms</DocsCardTitle>
              <DocsCardDescription className="text-[var(--ae-text-secondary)]">
                What we target today. Alpha - Linux is the production path.
              </DocsCardDescription>
            </div>
          </div>
        </DocsCardHeader>
        <DocsCardContent className="space-y-4">
          <div className="overflow-x-auto">
            <table className="w-full text-sm">
              <thead>
                <tr className="border-b border-[var(--ae-border-subtle)]">
                  <th className="text-left py-2 px-3 text-[var(--ae-text-secondary)]">Component</th>
                  <th className="text-left py-2 px-3 text-[var(--ae-text-secondary)]">Linux</th>
                  <th className="text-left py-2 px-3 text-[var(--ae-text-secondary)]">Windows</th>
                  <th className="text-left py-2 px-3 text-[var(--ae-text-secondary)]">Needs</th>
                </tr>
              </thead>
              <tbody>
                {platformMatrix.map((row) => (
                  <tr key={row.component} className="border-b border-[var(--ae-border-subtle)] align-top">
                    <td className="py-3 px-3 text-[var(--ae-text-primary)] font-medium">{row.component}</td>
                    <td className="py-3 px-3 text-[var(--ae-text-secondary)]">{row.linux}</td>
                    <td className="py-3 px-3 text-[var(--ae-text-secondary)]">{row.windows}</td>
                    <td className="py-3 px-3 text-[var(--ae-text-secondary)]">{row.notes}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
          <DocsAlert className="bg-[var(--ae-bg-elevated)] border-[var(--ae-border-subtle)]">
            <AlertCircle strokeWidth={1.5} className="h-4 w-4 text-[var(--ae-status-warn)]" />
            <DocsAlertTitle className="text-[var(--ae-status-warn)]">Production guidance</DocsAlertTitle>
            <DocsAlertDescription className="text-[var(--ae-text-secondary)]">
              Linux systemd is the production path for the panel and AEmon. Windows services are supported.
              macOS is not a supported host OS. Game-server capacity is dominated by Minecraft (Java) memory
              and CPU on each node, not by the Go daemon itself.
            </DocsAlertDescription>
          </DocsAlert>
        </DocsCardContent>
      </DocsCard>

      <DocsCard className="border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)]">
        <DocsCardHeader>
          <div className="flex items-center gap-3">
            <Server strokeWidth={1.5} className="h-6 w-6 text-[var(--ae-text-secondary)]" />
            <div>
              <DocsCardTitle className="text-[var(--ae-text-primary)]">Panel host sizing</DocsCardTitle>
              <DocsCardDescription className="text-[var(--ae-text-secondary)]">Frontend, backend, and database access</DocsCardDescription>
            </div>
          </div>
        </DocsCardHeader>
        <DocsCardContent>
          <div className="grid gap-4 md:grid-cols-2">
            <div className="p-4 rounded-lg bg-[var(--ae-bg-elevated)] border border-[var(--ae-border-subtle)]">
              <Tag className="mb-3 bg-[var(--ae-bg-elevated)] text-[var(--ae-status-warn)] border-[var(--ae-border-subtle)]">Minimum</Tag>
              <ul className="space-y-2 text-sm text-[var(--ae-text-secondary)]">
                <li className="flex items-center gap-2"><Cpu strokeWidth={1.5} className="h-4 w-4" /> 1 CPU core</li>
                <li className="flex items-center gap-2"><HardDrive strokeWidth={1.5} className="h-4 w-4" /> 512MB RAM for light development</li>
                <li className="flex items-center gap-2"><Database strokeWidth={1.5} className="h-4 w-4" /> PostgreSQL 14+</li>
                <li className="flex items-center gap-2"><Wifi strokeWidth={1.5} className="h-4 w-4" /> Stable network path to nodes</li>
              </ul>
            </div>
            <div className="p-4 rounded-lg bg-[var(--ae-bg-elevated)] border border-[var(--ae-border-subtle)]">
              <Tag className="mb-3 bg-[var(--ae-bg-elevated)] text-[var(--ae-status-live)] border-[var(--ae-border-subtle)]">Recommended</Tag>
              <ul className="space-y-2 text-sm text-[var(--ae-text-secondary)]">
                <li className="flex items-center gap-2"><Cpu strokeWidth={1.5} className="h-4 w-4" /> 2+ CPU cores</li>
                <li className="flex items-center gap-2"><HardDrive strokeWidth={1.5} className="h-4 w-4" /> 1GB+ RAM</li>
                <li className="flex items-center gap-2"><Database strokeWidth={1.5} className="h-4 w-4" /> Managed or backed-up PostgreSQL</li>
                <li className="flex items-center gap-2"><Wifi strokeWidth={1.5} className="h-4 w-4" /> HTTPS reverse proxy for production</li>
              </ul>
            </div>
          </div>
        </DocsCardContent>
      </DocsCard>

      <DocsCard className="border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)]">
        <DocsCardHeader>
          <DocsCardTitle className="text-[var(--ae-text-primary)]">Software requirements</DocsCardTitle>
          <DocsCardDescription className="text-[var(--ae-text-secondary)]">Required and optional services</DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent>
          <div className="grid gap-4 md:grid-cols-2">
            {[
              { title: 'Node.js', value: '22+ required, 24+ recommended (panel)', required: true },
              { title: 'Yarn', value: 'Yarn 4 via Corepack (panel workspaces)', required: true },
              { title: 'Go', value: '1.26+ required for the Go backend (or use panel Docker image)', required: true },
              { title: 'PostgreSQL', value: 'Required panel database', required: true },
              { title: 'Redis', value: 'Required for rate limiting, sessions, and 2FA tokens', required: true },
              { title: 'Java on nodes', value: '17+ required to run Minecraft servers', required: true },
              { title: 'MinIO / S3', value: 'Optional for offsite snapshot testing or storage work', required: false },
              { title: 'Docker', value: 'Optional for local dependencies and container deployment', required: false },
            ].map((item) => (
              <div key={item.title} className="p-4 rounded-lg bg-[var(--ae-bg-elevated)] border border-[var(--ae-border-subtle)]">
                <div className="flex items-center gap-2 mb-2">
                  <CheckCircle2 strokeWidth={1.5} className={item.required ? 'h-4 w-4 text-[var(--ae-status-live)]' : 'h-4 w-4 text-[var(--ae-text-secondary)]'} />
                  <span className="font-medium text-[var(--ae-text-primary)]">{item.title}</span>
                  <Tag tone="neutral" className="text-xs">{item.required ? 'Required' : 'Optional'}</Tag>
                </div>
                <p className="text-sm text-[var(--ae-text-secondary)]">{item.value}</p>
              </div>
            ))}
          </div>
        </DocsCardContent>
      </DocsCard>

      <DocsAlert className="bg-[var(--ae-bg-elevated)] border-[var(--ae-border-subtle)]">
        <AlertCircle strokeWidth={1.5} className="h-4 w-4 text-[var(--ae-text-primary)]" />
        <DocsAlertTitle className="text-[var(--ae-text-secondary)]">Redis required</DocsAlertTitle>
        <DocsAlertDescription className="text-[var(--ae-text-secondary)]">
          Redis is required for the Go backend (rate limiting, 2FA pending tokens, and related session state).
          Set <code className="bg-[var(--ae-bg-elevated)] text-[var(--ae-text-primary)] px-1 rounded">REDIS_URL</code> in the root{' '}
          <code className="bg-[var(--ae-bg-elevated)] text-[var(--ae-text-primary)] px-1 rounded">.env</code>. RabbitMQ is no longer used - background jobs
          run on River inside Postgres.
        </DocsAlertDescription>
      </DocsAlert>

      <DocsCard className="border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)]">
        <DocsCardHeader>
          <DocsCardTitle className="text-[var(--ae-text-primary)]">Default ports</DocsCardTitle>
          <DocsCardDescription className="text-[var(--ae-text-secondary)]">Configure these for your deployment</DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent>
          <div className="overflow-x-auto">
            <table className="w-full text-sm">
              <thead>
                <tr className="border-b border-[var(--ae-border-subtle)]">
                  <th className="text-left py-2 px-4 text-[var(--ae-text-secondary)]">Port</th>
                  <th className="text-left py-2 px-4 text-[var(--ae-text-secondary)]">Service</th>
                  <th className="text-left py-2 px-4 text-[var(--ae-text-secondary)]">Use</th>
                </tr>
              </thead>
              <tbody>
                {[
                  ['80 / 443', 'Panel', 'UI, REST /api, Connect-RPC /rpc'],
                  ['8080', 'Panel (dev)', 'yarn dev:backend'],
                  ['3000', 'Next.js HMR', 'yarn dev:ui only'],
                  ['25565+', 'Minecraft servers', 'Player traffic on daemon nodes'],
                ].map(([port, service, use]) => (
                  <tr key={port} className="border-b border-[var(--ae-border-subtle)]">
                    <td className="py-2 px-4 text-[var(--ae-text-primary)] font-mono">{port}</td>
                    <td className="py-2 px-4 text-[var(--ae-text-secondary)]">{service}</td>
                    <td className="py-2 px-4 text-[var(--ae-text-secondary)]">{use}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </DocsCardContent>
      </DocsCard>
    </div>
  )
}
