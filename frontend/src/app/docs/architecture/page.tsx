import { DocsCard, DocsCardContent, DocsCardDescription, DocsCardHeader, DocsCardTitle } from '@/components/docs'
import { Tag } from '@/ui'
import { Metadata } from 'next'
import { ArrowRight, Cpu, Database, FileKey, Network, Package, Server } from 'lucide-react'

export const metadata: Metadata = {
  title: 'Architecture - Aelion Cloud',
  description: 'Aelion Cloud components and communication model',
}

export default function ArchitecturePage() {
  return (
    <div className="space-y-8">
      <div>
        <Tag className="mb-3 bg-[var(--ae-bg-elevated)] text-[var(--ae-text-secondary)] border-[var(--ae-border-subtle)]">Minecraft control panel</Tag>
        <h1 className="text-3xl font-medium text-[var(--ae-text-primary)] mb-2">System Architecture</h1>
        <p className="text-[var(--ae-text-secondary)]">
          Aelion Cloud is a panel and AEmon (node agent) system for managing Minecraft servers across nodes.
        </p>
      </div>

      <DocsCard className="border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)]">
        <DocsCardHeader>
          <DocsCardTitle className="text-[var(--ae-text-primary)]">Core components</DocsCardTitle>
          <DocsCardDescription className="text-[var(--ae-text-secondary)]">What runs where</DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent className="space-y-4">
          {[
            {
              icon: Database,
              title: 'Panel',
              desc: 'One Go binary (`aelion-panel`) serving the dashboard, REST /api, and Connect-RPC /rpc (browser streams and AEmon sessions) on 80/443.',
              badge: '80 / 443',
            },
            {
              icon: Cpu,
              title: 'AEmon',
              desc: 'Node agent (`aelion-daemon`) that connects outbound to the panel /rpc endpoint and manages Minecraft processes and files.',
              badge: 'Outbound /rpc',
            },
            {
              icon: Server,
              title: 'Node',
              desc: 'A physical or virtual machine running AEmon and hosting Minecraft server data.',
              badge: 'Java required',
            },
          ].map((item) => (
            <div key={item.title} className="p-4 rounded-lg bg-[var(--ae-bg-elevated)] border border-[var(--ae-border-subtle)]">
              <div className="flex items-center gap-3 mb-2">
                <item.icon className="h-5 w-5 text-[var(--ae-text-secondary)]" />
                <h3 className="font-semibold text-[var(--ae-text-primary)]">{item.title}</h3>
                <Tag tone="neutral" className="text-xs">{item.badge}</Tag>
              </div>
              <p className="text-sm text-[var(--ae-text-secondary)]">{item.desc}</p>
            </div>
          ))}
        </DocsCardContent>
      </DocsCard>

      <DocsCard className="border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)]">
        <DocsCardHeader>
          <DocsCardTitle className="flex items-center gap-2 text-[var(--ae-text-primary)]">
            <Network strokeWidth={1.5} className="h-5 w-5 text-[var(--ae-text-secondary)]" />
            Communication flow
          </DocsCardTitle>
          <DocsCardDescription className="text-[var(--ae-text-secondary)]">REST for CRUD, Connect-RPC for streams and daemon sessions</DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent className="space-y-4">
          <div className="flex flex-wrap items-center gap-2 text-sm text-[var(--ae-text-primary)]">
            <Tag className="bg-[var(--ae-bg-elevated)] text-[var(--ae-status-live)] border-[var(--ae-border-subtle)]">Browser</Tag>
            <ArrowRight strokeWidth={1.5} className="h-4 w-4 text-[var(--ae-text-secondary)]" />
            <Tag className="bg-[var(--ae-bg-elevated)] text-[var(--ae-text-secondary)] border-[var(--ae-border-subtle)]">Panel</Tag>
            <ArrowRight strokeWidth={1.5} className="h-4 w-4 text-[var(--ae-text-secondary)]" />
            <Tag className="bg-[var(--ae-bg-elevated)] text-[var(--ae-status-warn)] border-[var(--ae-border-subtle)]">AEmon</Tag>
          </div>
          <ul className="space-y-2 text-sm text-[var(--ae-text-secondary)]">
            <li>- The web UI uses REST APIs for normal data operations.</li>
            <li>- Console and realtime updates use Connect-RPC panel services.</li>
            <li>- Daemons initiate outbound Connect-RPC sessions to the panel <code className="bg-[var(--ae-bg-elevated)] text-[var(--ae-text-primary)] px-1 rounded">/rpc</code> endpoint.</li>
            <li>- Players connect directly to Minecraft server ports on daemon nodes.</li>
          </ul>
        </DocsCardContent>
      </DocsCard>

      <DocsCard className="border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)]">
        <DocsCardHeader>
          <DocsCardTitle className="flex items-center gap-2 text-[var(--ae-text-primary)]">
            <FileKey strokeWidth={1.5} className="h-5 w-5 text-[var(--ae-status-warn)]" />
            Node security
          </DocsCardTitle>
          <DocsCardDescription className="text-[var(--ae-text-secondary)]">Registration and credentials</DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent className="space-y-3 text-[var(--ae-text-secondary)]">
          <p>
            Nodes register with a one-time token and use RSA key material for daemon-to-panel authentication.
            The panel encrypts node private keys with the master secret.
          </p>
          <p>
            Daemon credentials live under the daemon data directory in <code className="bg-[var(--ae-bg-elevated)] text-[var(--ae-text-primary)] px-1 rounded">.ae</code>
            files managed by the daemon.
          </p>
        </DocsCardContent>
      </DocsCard>

      <DocsCard className="border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)]">
        <DocsCardHeader>
          <DocsCardTitle className="flex items-center gap-2 text-[var(--ae-text-primary)]">
            <Package strokeWidth={1.5} className="h-5 w-5 text-[var(--ae-text-secondary)]" />
            Templates and plugins
          </DocsCardTitle>
        </DocsCardHeader>
        <DocsCardContent className="space-y-3 text-[var(--ae-text-secondary)]">
          <p>
            Templates are Minecraft server file bundles: configs, plugin folders, JARs, and entry point settings.
            They are not panel plugins.
          </p>
          <p>
            Hypervisor and panel add-on systems are planned separately and are not part of the current shipped architecture.
          </p>
        </DocsCardContent>
      </DocsCard>

      <DocsCard className="border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)]">
        <DocsCardHeader>
          <DocsCardTitle className="text-[var(--ae-text-primary)]">Multi-Panel High Availability (HA)</DocsCardTitle>
          <DocsCardDescription className="text-[var(--ae-text-secondary)]">
            Redis-backed distributed leader election for multi-replica deployments
          </DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent className="space-y-3 text-sm text-[var(--ae-text-secondary)]">
          <p>
            You can run multiple stateless <code className="bg-[var(--ae-bg-elevated)] text-[var(--ae-text-primary)] px-1 rounded">aelion-panel</code>{' '}
            replicas behind a load balancer sharing PostgreSQL and Redis. Singleton background loops
            (<code className="bg-[var(--ae-bg-elevated)] text-[var(--ae-text-primary)] px-1 rounded">AutoScaler</code>,{' '}
            <code className="bg-[var(--ae-bg-elevated)] text-[var(--ae-text-primary)] px-1 rounded">Reconciliation</code>,{' '}
            <code className="bg-[var(--ae-bg-elevated)] text-[var(--ae-text-primary)] px-1 rounded">Schedules</code>,{' '}
            <code className="bg-[var(--ae-bg-elevated)] text-[var(--ae-text-primary)] px-1 rounded">PluginUpdateChecker</code>,{' '}
            <code className="bg-[var(--ae-bg-elevated)] text-[var(--ae-text-primary)] px-1 rounded">MetricsCollector</code>,{' '}
            <code className="bg-[var(--ae-bg-elevated)] text-[var(--ae-text-primary)] px-1 rounded">BackupScheduler</code>, and{' '}
            <code className="bg-[var(--ae-bg-elevated)] text-[var(--ae-text-primary)] px-1 rounded">ConsoleLogPruner</code>) acquire
            auto-renewed Redis leases so only one replica executes each loop at a time.
          </p>
          <p>
            Inspect replica identity and active lock ownership in{' '}
            <strong className="text-[var(--ae-text-primary)]">Admin → Overview</strong> (High Availability &amp;
            Leader Locks card) or via <code className="bg-[var(--ae-bg-elevated)] text-[var(--ae-text-primary)] px-1 rounded">GET /api/system/health</code>.
            Single-panel deployments without HA fall back automatically to local single-node mode.
          </p>
        </DocsCardContent>
      </DocsCard>

      <DocsCard className="border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)]">
        <DocsCardHeader>
          <DocsCardTitle className="text-[var(--ae-text-primary)]">Terminology</DocsCardTitle>
        </DocsCardHeader>
        <DocsCardContent>
          <div className="overflow-x-auto">
            <table className="w-full text-sm">
              <tbody>
                {[
                  ['Panel', 'Frontend plus backend control plane.'],
                  ['Server', 'A Minecraft server instance, not the host machine.'],
                  ['Node', 'Machine running the daemon.'],
                  ['Server Group', 'Logical group used for organization and optional auto-scaling.'],
                  ['Template', 'Reusable Minecraft server files and startup settings.'],
                  ['Plugin', 'Minecraft plugin files inside server or template folders.'],
                ].map(([term, desc]) => (
                  <tr key={term} className="border-b border-[var(--ae-border-subtle)]">
                    <td className="py-2 px-3 text-[var(--ae-text-primary)] font-medium">{term}</td>
                    <td className="py-2 px-3 text-[var(--ae-text-secondary)]">{desc}</td>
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
