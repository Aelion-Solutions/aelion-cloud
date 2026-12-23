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
          <Settings2 className="h-8 w-8 text-slate-400" />
          <h1 className="text-3xl font-bold text-white">Remote Configuration</h1>
        </div>
        <p className="text-slate-400">
          Save daemon settings in the panel and push them to connected nodes.
        </p>
      </div>

      <Card className="border-slate-700 bg-slate-800/50">
        <CardHeader>
          <CardTitle className="text-white">Overview</CardTitle>
          <CardDescription className="text-slate-400">Centralized node settings without editing each host manually</CardDescription>
        </CardHeader>
        <CardContent className="space-y-4">
          <p className="text-slate-400">
            Remote configuration is stored in the panel database. When a daemon is online,
            saved changes can be pushed over the existing Connect-RPC session.
          </p>
          <div className="grid gap-3 md:grid-cols-2">
            <div className="p-3 rounded-lg bg-slate-900/50 border border-slate-700">
              <div className="flex items-center gap-2 mb-1">
                <Save className="h-4 w-4 text-emerald-400" />
                <span className="font-medium text-white">Save</span>
              </div>
              <p className="text-sm text-slate-400">Persists config in the panel.</p>
            </div>
            <div className="p-3 rounded-lg bg-slate-900/50 border border-slate-700">
              <div className="flex items-center gap-2 mb-1">
                <Send className="h-4 w-4 text-slate-400" />
                <span className="font-medium text-white">Push</span>
              </div>
              <p className="text-sm text-slate-400">Sends the saved config to a connected daemon.</p>
            </div>
          </div>
        </CardContent>
      </Card>

      <Card className="border-slate-700 bg-slate-800/50">
        <CardHeader>
          <CardTitle className="text-white">Opening Remote Config</CardTitle>
        </CardHeader>
        <CardContent className="space-y-3 text-slate-400 text-sm">
          <ol className="list-decimal list-inside space-y-2">
            <li>Go to <strong className="text-white">Nodes</strong> in the dashboard.</li>
            <li>Open a node&apos;s menu or node detail page.</li>
            <li>Choose <strong className="text-white">Remote Config</strong>.</li>
          </ol>
          <p>
            Reading requires <Badge variant="outline" className="text-xs">nodes.read</Badge>.
            Editing requires <Badge variant="outline" className="text-xs ml-1">nodes.update</Badge>.
          </p>
        </CardContent>
      </Card>

      <Card className="border-slate-700 bg-slate-800/50">
        <CardHeader>
          <CardTitle className="text-white">Configuration tabs</CardTitle>
          <CardDescription className="text-slate-400">Settings grouped in the remote config dialog</CardDescription>
        </CardHeader>
        <CardContent>
          <div className="grid gap-3 md:grid-cols-2">
            {[
              { icon: Cpu, title: 'Resources', desc: 'CPU, memory, and disk warning thresholds.' },
              { icon: HardDrive, title: 'Snapshots', desc: 'Automatic snapshot interval, retention, and compression options.' },
              { icon: Gauge, title: 'Performance', desc: 'Heartbeat interval, timeout, console buffer size, and Java detection.' },
              { icon: Puzzle, title: 'Features', desc: 'Metrics collection, debug mode, and daemon feature toggles.' },
            ].map((item) => (
              <div key={item.title} className="p-4 rounded-lg bg-slate-900/50 border border-slate-700">
                <div className="flex items-center gap-2 mb-2">
                  <item.icon className="h-4 w-4 text-slate-400" />
                  <span className="font-medium text-white">{item.title}</span>
                </div>
                <p className="text-sm text-slate-400">{item.desc}</p>
              </div>
            ))}
          </div>
        </CardContent>
      </Card>

      <Card className="border-slate-700 bg-slate-800/50">
        <CardHeader>
          <CardTitle className="flex items-center gap-2 text-white">
            <Wifi className="h-5 w-5 text-slate-400" />
            Daemon side
          </CardTitle>
        </CardHeader>
        <CardContent className="space-y-3 text-slate-400 text-sm">
          <p>
            The daemon applies pushed config and caches a copy under its daemon data directory.
            Some changes apply immediately; others may require restarting the daemon process.
          </p>
          <p>
            If the daemon is offline when you save, the panel keeps the config so you can push it later.
          </p>
        </CardContent>
      </Card>

      <Card className="bg-slate-800/60 border-slate-600">
        <CardContent className="pt-6">
          <div className="flex items-center justify-between gap-4">
            <div>
              <p className="font-medium text-white">REST API</p>
              <p className="text-sm text-slate-400">Automate remote config with the nodes API.</p>
            </div>
            <Link href="/docs/api" className="flex items-center gap-1 text-slate-400 hover:text-slate-200 text-sm">
              API Reference <ArrowRight className="h-4 w-4" />
            </Link>
          </div>
        </CardContent>
      </Card>
    </div>
  )
}
