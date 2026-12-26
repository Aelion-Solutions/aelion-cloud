import { Metadata } from 'next'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'
import { Badge } from '@/components/ui/badge'
import { ArrowRight, Cpu, Database, FileKey, Network, Package, Server } from 'lucide-react'

export const metadata: Metadata = {
  title: 'Architecture - Aelion Cloud',
  description: 'Aelion Cloud components and communication model',
}

export default function ArchitecturePage() {
  return (
    <div className="space-y-8">
      <div>
        <Badge className="mb-3 bg-muted text-muted-foreground border-border">Minecraft control panel</Badge>
        <h1 className="text-3xl font-bold text-foreground mb-2">System Architecture</h1>
        <p className="text-muted-foreground">
          Aelion Cloud is a panel and AEmon (node agent) system for managing Minecraft servers across nodes.
        </p>
      </div>

      <Card className="border-border bg-card">
        <CardHeader>
          <CardTitle className="text-foreground">Core components</CardTitle>
          <CardDescription className="text-muted-foreground">What runs where</CardDescription>
        </CardHeader>
        <CardContent className="space-y-4">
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
            <div key={item.title} className="p-4 rounded-lg bg-muted/50 border border-border">
              <div className="flex items-center gap-3 mb-2">
                <item.icon className="h-5 w-5 text-muted-foreground" />
                <h3 className="font-semibold text-foreground">{item.title}</h3>
                <Badge variant="outline" className="text-xs">{item.badge}</Badge>
              </div>
              <p className="text-sm text-muted-foreground">{item.desc}</p>
            </div>
          ))}
        </CardContent>
      </Card>

      <Card className="border-border bg-card">
        <CardHeader>
          <CardTitle className="flex items-center gap-2 text-foreground">
            <Network className="h-5 w-5 text-muted-foreground" />
            Communication flow
          </CardTitle>
          <CardDescription className="text-muted-foreground">REST for CRUD, Connect-RPC for streams and daemon sessions</CardDescription>
        </CardHeader>
        <CardContent className="space-y-4">
          <div className="flex flex-wrap items-center gap-2 text-sm text-foreground/90">
            <Badge className="bg-muted text-emerald-600 dark:text-emerald-400 border-border">Browser</Badge>
            <ArrowRight className="h-4 w-4 text-muted-foreground" />
            <Badge className="bg-muted text-muted-foreground border-border">Panel</Badge>
            <ArrowRight className="h-4 w-4 text-muted-foreground" />
            <Badge className="bg-muted text-amber-600 dark:text-amber-400 border-border">AEmon</Badge>
          </div>
          <ul className="space-y-2 text-sm text-muted-foreground">
            <li>- The web UI uses REST APIs for normal data operations.</li>
            <li>- Console and realtime updates use Connect-RPC panel services.</li>
            <li>- Daemons initiate outbound Connect-RPC sessions to the panel <code className="bg-muted text-foreground px-1 rounded">/rpc</code> endpoint.</li>
            <li>- Players connect directly to Minecraft server ports on daemon nodes.</li>
          </ul>
        </CardContent>
      </Card>

      <Card className="border-border bg-card">
        <CardHeader>
          <CardTitle className="flex items-center gap-2 text-foreground">
            <FileKey className="h-5 w-5 text-amber-600 dark:text-amber-400" />
            Node security
          </CardTitle>
          <CardDescription className="text-muted-foreground">Registration and credentials</CardDescription>
        </CardHeader>
        <CardContent className="space-y-3 text-muted-foreground">
          <p>
            Nodes register with a one-time token and use RSA key material for daemon-to-panel authentication.
            The panel encrypts node private keys with the master secret.
          </p>
          <p>
            Daemon credentials live under the daemon data directory in <code className="bg-muted text-foreground px-1 rounded">.ae</code>
            files managed by the daemon.
          </p>
        </CardContent>
      </Card>

      <Card className="border-border bg-card">
        <CardHeader>
          <CardTitle className="flex items-center gap-2 text-foreground">
            <Package className="h-5 w-5 text-muted-foreground" />
            Templates and plugins
          </CardTitle>
        </CardHeader>
        <CardContent className="space-y-3 text-muted-foreground">
          <p>
            Templates are Minecraft server file bundles: configs, plugin folders, JARs, and entry point settings.
            They are not panel plugins.
          </p>
          <p>
            Hypervisor and panel add-on systems are planned separately and are not part of the current shipped architecture.
          </p>
        </CardContent>
      </Card>

      <Card className="border-border bg-card">
        <CardHeader>
          <CardTitle className="text-foreground">Multi-Panel High Availability (HA)</CardTitle>
          <CardDescription className="text-muted-foreground">
            Redis-backed distributed leader election for multi-replica deployments
          </CardDescription>
        </CardHeader>
        <CardContent className="space-y-3 text-sm text-muted-foreground">
          <p>
            You can run multiple stateless <code className="bg-muted text-foreground px-1 rounded">aelion-panel</code>{' '}
            replicas behind a load balancer sharing PostgreSQL and Redis. Singleton background loops
            (<code className="bg-muted text-foreground px-1 rounded">AutoScaler</code>,{' '}
            <code className="bg-muted text-foreground px-1 rounded">Reconciliation</code>,{' '}
            <code className="bg-muted text-foreground px-1 rounded">Schedules</code>,{' '}
            <code className="bg-muted text-foreground px-1 rounded">PluginUpdateChecker</code>,{' '}
            <code className="bg-muted text-foreground px-1 rounded">MetricsCollector</code>,{' '}
            <code className="bg-muted text-foreground px-1 rounded">BackupScheduler</code>, and{' '}
            <code className="bg-muted text-foreground px-1 rounded">ConsoleLogPruner</code>) acquire
            auto-renewed Redis leases so only one replica executes each loop at a time.
          </p>
          <p>
            Inspect replica identity and active lock ownership in{' '}
            <strong className="text-foreground">Admin → Overview</strong> (High Availability &amp;
            Leader Locks card) or via <code className="bg-muted text-foreground px-1 rounded">GET /api/system/health</code>.
            Single-panel deployments without HA fall back automatically to local single-node mode.
          </p>
        </CardContent>
      </Card>

      <Card className="border-border bg-card">
        <CardHeader>
          <CardTitle className="text-foreground">Terminology</CardTitle>
        </CardHeader>
        <CardContent>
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
                  <tr key={term} className="border-b border-border/60">
                    <td className="py-2 px-3 text-foreground font-medium">{term}</td>
                    <td className="py-2 px-3 text-muted-foreground">{desc}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </CardContent>
      </Card>
    </div>
  )
}
