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
        <Badge className="mb-3 bg-slate-700/50 text-slate-400 border-slate-600">Minecraft control panel</Badge>
        <h1 className="text-3xl font-bold text-white mb-2">System Architecture</h1>
        <p className="text-slate-400">
          Aelion Cloud is a panel and AEmon (node agent) system for managing Minecraft servers across nodes.
        </p>
      </div>

      <Card className="border-slate-700 bg-slate-800/50">
        <CardHeader>
          <CardTitle className="text-white">Core components</CardTitle>
          <CardDescription className="text-slate-400">What runs where</CardDescription>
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
            <div key={item.title} className="p-4 rounded-lg bg-slate-900/50 border border-slate-700">
              <div className="flex items-center gap-3 mb-2">
                <item.icon className="h-5 w-5 text-slate-400" />
                <h3 className="font-semibold text-white">{item.title}</h3>
                <Badge variant="outline" className="text-xs">{item.badge}</Badge>
              </div>
              <p className="text-sm text-slate-400">{item.desc}</p>
            </div>
          ))}
        </CardContent>
      </Card>

      <Card className="border-slate-700 bg-slate-800/50">
        <CardHeader>
          <CardTitle className="flex items-center gap-2 text-white">
            <Network className="h-5 w-5 text-slate-400" />
            Communication flow
          </CardTitle>
          <CardDescription className="text-slate-400">REST for CRUD, Connect-RPC for streams and daemon sessions</CardDescription>
        </CardHeader>
        <CardContent className="space-y-4">
          <div className="flex flex-wrap items-center gap-2 text-sm text-slate-300">
            <Badge className="bg-slate-700/50 text-emerald-400 border-slate-600">Browser</Badge>
            <ArrowRight className="h-4 w-4 text-slate-500" />
            <Badge className="bg-slate-700/50 text-slate-400 border-slate-600">Panel</Badge>
            <ArrowRight className="h-4 w-4 text-slate-500" />
            <Badge className="bg-slate-700/50 text-amber-400 border-slate-600">AEmon</Badge>
          </div>
          <ul className="space-y-2 text-sm text-slate-400">
            <li>- The web UI uses REST APIs for normal data operations.</li>
            <li>- Console and realtime updates use Connect-RPC panel services.</li>
            <li>- Daemons initiate outbound Connect-RPC sessions to the panel <code className="bg-slate-900 px-1 rounded">/rpc</code> endpoint.</li>
            <li>- Players connect directly to Minecraft server ports on daemon nodes.</li>
          </ul>
        </CardContent>
      </Card>

      <Card className="border-slate-700 bg-slate-800/50">
        <CardHeader>
          <CardTitle className="flex items-center gap-2 text-white">
            <FileKey className="h-5 w-5 text-amber-400" />
            Node security
          </CardTitle>
          <CardDescription className="text-slate-400">Registration and credentials</CardDescription>
        </CardHeader>
        <CardContent className="space-y-3 text-slate-400">
          <p>
            Nodes register with a one-time token and use RSA key material for daemon-to-panel authentication.
            The panel encrypts node private keys with the master secret.
          </p>
          <p>
            Daemon credentials live under the daemon data directory in <code className="bg-slate-900 px-1 rounded">.ae</code>
            files managed by the daemon.
          </p>
        </CardContent>
      </Card>

      <Card className="border-slate-700 bg-slate-800/50">
        <CardHeader>
          <CardTitle className="flex items-center gap-2 text-white">
            <Package className="h-5 w-5 text-slate-400" />
            Templates and plugins
          </CardTitle>
        </CardHeader>
        <CardContent className="space-y-3 text-slate-400">
          <p>
            Templates are Minecraft server file bundles: configs, plugin folders, JARs, and entry point settings.
            They are not panel plugins.
          </p>
          <p>
            Hypervisor and panel add-on systems are planned separately and are not part of the current shipped architecture.
          </p>
        </CardContent>
      </Card>

      <Card className="border-slate-700 bg-slate-800/50">
        <CardHeader>
          <CardTitle className="text-white">Terminology</CardTitle>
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
                  <tr key={term} className="border-b border-slate-700/50">
                    <td className="py-2 px-3 text-white font-medium">{term}</td>
                    <td className="py-2 px-3 text-slate-400">{desc}</td>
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
