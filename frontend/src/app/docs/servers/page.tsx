import { Metadata } from 'next'
import Link from 'next/link'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'
import { Badge } from '@/components/ui/badge'
import { ArrowRight, FileText, FolderOpen, Info, Layers, Lock, Package, Play, Plus, RotateCcw, Server, Square, Terminal } from 'lucide-react'

export const metadata: Metadata = {
  title: 'Server Management - Aelion Cloud',
  description: 'Create and manage Minecraft servers with Aelion Cloud',
}

export default function ServersOverviewPage() {
  return (
    <div className="space-y-8">
      <div>
        <div className="flex items-center gap-3 mb-2">
          <Server className="h-8 w-8 text-muted-foreground" />
          <h1 className="text-3xl font-bold text-foreground">Server Management</h1>
        </div>
        <p className="text-muted-foreground">
          Create, configure, and operate Minecraft servers on daemon nodes.
        </p>
      </div>

      <div className="grid gap-4 md:grid-cols-3">
        {[
          { href: '/docs/servers/creating', icon: Plus, title: 'Creating Servers', desc: 'Create Minecraft server instances.' },
          { href: '/docs/servers/console', icon: Terminal, title: 'Server Console', desc: 'Stream output and send commands.' },
          { href: '/docs/servers/files', icon: FolderOpen, title: 'File Manager', desc: 'Browse and edit server files.' },
        ].map((item) => (
          <Link key={item.href} href={item.href}>
            <Card className="h-full border-border bg-card hover:bg-muted/70 transition-colors cursor-pointer group">
              <CardHeader>
                <div className="flex items-center justify-between">
                  <item.icon className="h-6 w-6 text-muted-foreground" />
                  <ArrowRight className="h-4 w-4 text-muted-foreground group-hover:text-foreground" />
                </div>
                <CardTitle className="text-foreground">{item.title}</CardTitle>
              </CardHeader>
              <CardContent>
                <CardDescription className="text-muted-foreground">{item.desc}</CardDescription>
              </CardContent>
            </Card>
          </Link>
        ))}
      </div>

      <Card className="border-border bg-card">
        <CardHeader>
          <CardTitle className="text-foreground">Server controls</CardTitle>
          <CardDescription className="text-muted-foreground">Basic lifecycle actions</CardDescription>
        </CardHeader>
        <CardContent>
          <div className="grid gap-4 md:grid-cols-2 lg:grid-cols-4">
            {[
              { icon: Play, title: 'Start', desc: 'Start a stopped server.' },
              { icon: Square, title: 'Stop', desc: 'Gracefully stop a running server.' },
              { icon: RotateCcw, title: 'Restart', desc: 'Stop and start the server.' },
              { icon: FileText, title: 'Configure', desc: 'Edit Server, Config, Advanced, and Files.' },
            ].map((item) => (
              <div key={item.title} className="p-4 rounded-lg bg-muted/50 border border-border">
                <div className="flex items-center gap-2 mb-2">
                  <item.icon className="h-5 w-5 text-emerald-600 dark:text-emerald-400" />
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
          <CardTitle className="text-foreground">Key features</CardTitle>
        </CardHeader>
        <CardContent>
          <ul className="space-y-3 text-muted-foreground">
            <li>- <strong className="text-foreground">Minecraft software:</strong> Vanilla, Paper, Velocity, BungeeCord, and custom JAR workflows.</li>
            <li>- <strong className="text-foreground">Recent servers:</strong> The last five servers you open appear under Servers in the dashboard sidebar.</li>
            <li>- <strong className="text-foreground">Provisioning defaults:</strong> New servers can use configured default memory, player, port, and software values.</li>
            <li>- <strong className="text-foreground">Realtime console:</strong> Live output and command send over Connect-RPC.</li>
            <li>- <strong className="text-foreground">Config tab:</strong> Visual editors for <code className="bg-muted text-foreground px-1 rounded">server.properties</code>, ops, whitelist, bans, and proxy primary configs. Panel max players / port in Edit Server can differ from file values.</li>
            <li>- <strong className="text-foreground">Advanced tab:</strong> JVM args and lifecycle toggles (auto-start, restart on crash). Structural fields stay in Edit Server.</li>
            <li>- <strong className="text-foreground">File manager:</strong> List, read, write, create directories, move, copy, and delete server files.</li>
            <li>- <strong className="text-foreground">Snapshots:</strong> Server file snapshots and snapshot scheduling live under Snapshots &amp; Recovery.</li>
            <li>- <strong className="text-foreground">Whitelist and bans:</strong> Prefer the Config tab, or use Minecraft commands / Files for raw edits.</li>
          </ul>
        </CardContent>
      </Card>

      <Card className="border-border bg-card">
        <CardHeader>
          <CardTitle className="flex items-center gap-2 text-foreground">
            <Layers className="h-5 w-5 text-muted-foreground" />
            Server groups
          </CardTitle>
          <CardDescription className="text-muted-foreground">Organization, ACL inheritance, and optional auto-scaling</CardDescription>
        </CardHeader>
        <CardContent className="space-y-3 text-muted-foreground">
          <p>
            Server Groups organize related servers and can provide inherited access through group membership.
            Groups may also be configured for auto-scaling from templates.
          </p>
          <div className="flex items-start gap-2 p-3 rounded-lg bg-muted/60 border border-border">
            <Info className="h-4 w-4 text-foreground/90 mt-0.5" />
            <p className="text-sm">Group-managed servers are ephemeral capacity; put reusable data in templates or snapshots.</p>
          </div>
        </CardContent>
      </Card>

      <Card className="border-border bg-card">
        <CardHeader>
          <CardTitle className="flex items-center gap-2 text-foreground">
            <Package className="h-5 w-5 text-muted-foreground" />
            Server templates
          </CardTitle>
        </CardHeader>
        <CardContent className="space-y-3 text-muted-foreground">
          <p>
            Templates are reusable Minecraft server file sets. They can include configs, plugin folders,
            custom JARs, and an entry point JAR for startup.
          </p>
          <p>
            Creating a standalone server from a template copies those files once. The new server is then a normal
            standalone instance and is not updated when you edit the template. Groups stay linked to a template and
            pick up new revisions through template rollout.
          </p>
        </CardContent>
      </Card>

      <Card className="bg-muted/60 border-border">
        <CardHeader>
          <CardTitle className="flex items-center gap-2 text-amber-600 dark:text-amber-400">
            <Lock className="h-5 w-5 text-amber-600 dark:text-amber-400" />
            Group-managed servers
            <Badge className="bg-muted text-amber-600 dark:text-amber-400 border-border">Auto-scaling</Badge>
          </CardTitle>
        </CardHeader>
        <CardContent className="space-y-2 text-sm text-muted-foreground">
          <p>Group-managed servers are created by the scaler and have restricted direct controls.</p>
          <ul className="space-y-1">
            <li>- Do not store durable-only state on disposable group instances.</li>
            <li>- Use templates for repeatable files and Snapshots for recoverable server data.</li>
            <li>- Multi-select Stop and Delete skip group-managed servers; Restart and Multi Console remain available when running.</li>
            <li>- Manage capacity from the Server Groups scaler, not by bulk-stopping ephemeral members.</li>
          </ul>
        </CardContent>
      </Card>
    </div>
  )
}
