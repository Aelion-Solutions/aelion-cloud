import { Metadata } from 'next'
import Link from 'next/link'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'
import { Badge } from '@/components/ui/badge'
import { ArrowRight, Cpu, Gauge, HardDrive, Puzzle, Save, Send, Settings2, Wifi } from 'lucide-react'

export const metadata: Metadata = {
  title: 'Remote Configuration - Aelion Cloud',
  description: 'Manage daemon settings from the panel',
}

export default function NodeRemoteConfigPage() {
  return (
    <div className="space-y-8">
      <div>
        <div className="flex items-center gap-3 mb-2">
          <Settings2 className="h-8 w-8 text-muted-foreground" />
          <h1 className="text-3xl font-bold text-foreground">Remote Configuration</h1>
        </div>
        <p className="text-muted-foreground">
          Save daemon settings in the panel and push them to connected nodes.
        </p>
      </div>

      <Card className="border-border bg-card">
        <CardHeader>
          <CardTitle className="text-foreground">Overview</CardTitle>
          <CardDescription className="text-muted-foreground">Centralized node settings without editing each host manually</CardDescription>
        </CardHeader>
        <CardContent className="space-y-4">
          <p className="text-muted-foreground">
            Remote configuration is stored in the panel database. When a daemon is online,
            saved changes can be pushed over the existing Connect-RPC session.
          </p>
          <div className="grid gap-3 md:grid-cols-2">
            <div className="p-3 rounded-lg bg-muted/50 border border-border">
              <div className="flex items-center gap-2 mb-1">
                <Save className="h-4 w-4 text-emerald-600 dark:text-emerald-400" />
                <span className="font-medium text-foreground">Save</span>
              </div>
              <p className="text-sm text-muted-foreground">Persists config in the panel.</p>
            </div>
            <div className="p-3 rounded-lg bg-muted/50 border border-border">
              <div className="flex items-center gap-2 mb-1">
                <Send className="h-4 w-4 text-muted-foreground" />
                <span className="font-medium text-foreground">Push</span>
              </div>
              <p className="text-sm text-muted-foreground">Sends the saved config to a connected daemon.</p>
            </div>
          </div>
        </CardContent>
      </Card>

      <Card className="border-border bg-card">
        <CardHeader>
          <CardTitle className="text-foreground">Opening Remote Config</CardTitle>
        </CardHeader>
        <CardContent className="space-y-3 text-muted-foreground text-sm">
          <ol className="list-decimal list-inside space-y-2">
            <li>Go to <strong className="text-foreground">Nodes</strong> in the dashboard.</li>
            <li>Open a node&apos;s menu or node detail page.</li>
            <li>Choose <strong className="text-foreground">Remote Config</strong>.</li>
          </ol>
          <p>
            Reading requires <Badge variant="outline" className="text-xs">nodes.read</Badge>.
            Editing requires <Badge variant="outline" className="text-xs ml-1">nodes.update</Badge>.
          </p>
        </CardContent>
      </Card>

      <Card className="border-border bg-card">
        <CardHeader>
          <CardTitle className="text-foreground">Configuration tabs</CardTitle>
          <CardDescription className="text-muted-foreground">Settings grouped in the remote config dialog</CardDescription>
        </CardHeader>
        <CardContent>
          <div className="grid gap-3 md:grid-cols-2">
            {[
              { icon: Cpu, title: 'Resources', desc: 'CPU, memory, and disk warning thresholds.' },
              { icon: HardDrive, title: 'Snapshots', desc: 'Automatic snapshot interval, retention, and compression options.' },
              { icon: Gauge, title: 'Performance', desc: 'Heartbeat interval, timeout, console buffer size, and Java detection.' },
              { icon: Puzzle, title: 'Features', desc: 'Metrics collection, debug mode, and daemon feature toggles.' },
            ].map((item) => (
              <div key={item.title} className="p-4 rounded-lg bg-muted/50 border border-border">
                <div className="flex items-center gap-2 mb-2">
                  <item.icon className="h-4 w-4 text-muted-foreground" />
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
            <Wifi className="h-5 w-5 text-muted-foreground" />
            Daemon side
          </CardTitle>
        </CardHeader>
        <CardContent className="space-y-3 text-muted-foreground text-sm">
          <p>
            The daemon applies pushed config and caches a copy under its daemon data directory.
            Some changes apply immediately; others may require restarting the daemon process.
          </p>
          <p>
            If the daemon is offline when you save, the panel keeps the config so you can push it later.
          </p>
        </CardContent>
      </Card>

      <Card className="bg-muted/60 border-border">
        <CardContent className="pt-6">
          <div className="flex items-center justify-between gap-4">
            <div>
              <p className="font-medium text-foreground">REST API</p>
              <p className="text-sm text-muted-foreground">Automate remote config with the nodes API.</p>
            </div>
            <Link href="/docs/api" className="flex items-center gap-1 text-muted-foreground hover:text-foreground text-sm">
              API Reference <ArrowRight className="h-4 w-4" />
            </Link>
          </div>
        </CardContent>
      </Card>
    </div>
  )
}
