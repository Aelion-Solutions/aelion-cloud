import { Metadata } from 'next'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'
import { Badge } from '@/components/ui/badge'
import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert'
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
        <h1 className="text-3xl font-bold text-white mb-2">System Requirements</h1>
        <p className="text-slate-400">
          Platforms, software, and sizing for the alpha panel, backend, and daemon.
        </p>
      </div>

      <Card className="border-slate-700 bg-slate-800/50">
        <CardHeader>
          <div className="flex items-center gap-3">
            <Monitor className="h-6 w-6 text-slate-400" />
            <div>
              <CardTitle className="text-white">Supported platforms</CardTitle>
              <CardDescription className="text-slate-400">
                What we target today. Alpha - Linux is the production path.
              </CardDescription>
            </div>
          </div>
        </CardHeader>
        <CardContent className="space-y-4">
          <div className="overflow-x-auto">
            <table className="w-full text-sm">
              <thead>
                <tr className="border-b border-slate-700">
                  <th className="text-left py-2 px-3 text-slate-400">Component</th>
                  <th className="text-left py-2 px-3 text-slate-400">Linux</th>
                  <th className="text-left py-2 px-3 text-slate-400">Windows</th>
                  <th className="text-left py-2 px-3 text-slate-400">Needs</th>
                </tr>
              </thead>
              <tbody>
                {platformMatrix.map((row) => (
                  <tr key={row.component} className="border-b border-slate-700/50 align-top">
                    <td className="py-3 px-3 text-white font-medium">{row.component}</td>
                    <td className="py-3 px-3 text-slate-400">{row.linux}</td>
                    <td className="py-3 px-3 text-slate-400">{row.windows}</td>
                    <td className="py-3 px-3 text-slate-500">{row.notes}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
          <Alert className="bg-slate-800/60 border-slate-600">
            <AlertCircle className="h-4 w-4 text-amber-400" />
            <AlertTitle className="text-amber-400">Production guidance</AlertTitle>
            <AlertDescription className="text-slate-400">
              Linux systemd is the production path for the panel and AEmon. Windows services are supported.
              macOS is not a supported host OS. Game-server capacity is dominated by Minecraft (Java) memory
              and CPU on each node, not by the Go daemon itself.
            </AlertDescription>
          </Alert>
        </CardContent>
      </Card>

      <Card className="border-slate-700 bg-slate-800/50">
        <CardHeader>
          <div className="flex items-center gap-3">
            <Server className="h-6 w-6 text-slate-400" />
            <div>
              <CardTitle className="text-white">Panel host sizing</CardTitle>
              <CardDescription className="text-slate-400">Frontend, backend, and database access</CardDescription>
            </div>
          </div>
        </CardHeader>
        <CardContent>
          <div className="grid gap-4 md:grid-cols-2">
            <div className="p-4 rounded-lg bg-slate-900/50 border border-slate-700/50">
              <Badge className="mb-3 bg-slate-700/50 text-amber-400 border-slate-600">Minimum</Badge>
              <ul className="space-y-2 text-sm text-slate-400">
                <li className="flex items-center gap-2"><Cpu className="h-4 w-4" /> 1 CPU core</li>
                <li className="flex items-center gap-2"><HardDrive className="h-4 w-4" /> 512MB RAM for light development</li>
                <li className="flex items-center gap-2"><Database className="h-4 w-4" /> PostgreSQL 14+</li>
                <li className="flex items-center gap-2"><Wifi className="h-4 w-4" /> Stable network path to nodes</li>
              </ul>
            </div>
            <div className="p-4 rounded-lg bg-slate-900/50 border border-slate-600">
              <Badge className="mb-3 bg-slate-700/50 text-emerald-400 border-slate-600">Recommended</Badge>
              <ul className="space-y-2 text-sm text-slate-400">
                <li className="flex items-center gap-2"><Cpu className="h-4 w-4" /> 2+ CPU cores</li>
                <li className="flex items-center gap-2"><HardDrive className="h-4 w-4" /> 1GB+ RAM</li>
                <li className="flex items-center gap-2"><Database className="h-4 w-4" /> Managed or backed-up PostgreSQL</li>
                <li className="flex items-center gap-2"><Wifi className="h-4 w-4" /> HTTPS reverse proxy for production</li>
              </ul>
            </div>
          </div>
        </CardContent>
      </Card>

      <Card className="border-slate-700 bg-slate-800/50">
        <CardHeader>
          <CardTitle className="text-white">Software requirements</CardTitle>
          <CardDescription className="text-slate-400">Required and optional services</CardDescription>
        </CardHeader>
        <CardContent>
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
              <div key={item.title} className="p-4 rounded-lg bg-slate-900/50 border border-slate-700/50">
                <div className="flex items-center gap-2 mb-2">
                  <CheckCircle2 className={item.required ? 'h-4 w-4 text-emerald-400' : 'h-4 w-4 text-slate-500'} />
                  <span className="font-medium text-white">{item.title}</span>
                  <Badge variant="outline" className="text-xs">{item.required ? 'Required' : 'Optional'}</Badge>
                </div>
                <p className="text-sm text-slate-400">{item.value}</p>
              </div>
            ))}
          </div>
        </CardContent>
      </Card>

      <Alert className="bg-slate-800/60 border-slate-600">
        <AlertCircle className="h-4 w-4 text-slate-300" />
        <AlertTitle className="text-slate-400">Redis required</AlertTitle>
        <AlertDescription className="text-slate-400">
          Redis is required for the Go backend (rate limiting, 2FA pending tokens, and related session state).
          Set <code className="bg-slate-900 px-1 rounded">REDIS_URL</code> in the root{' '}
          <code className="bg-slate-900 px-1 rounded">.env</code>. RabbitMQ is no longer used - background jobs
          run on River inside Postgres.
        </AlertDescription>
      </Alert>

      <Card className="border-slate-700 bg-slate-800/50">
        <CardHeader>
          <CardTitle className="text-white">Default ports</CardTitle>
          <CardDescription className="text-slate-400">Configure these for your deployment</CardDescription>
        </CardHeader>
        <CardContent>
          <div className="overflow-x-auto">
            <table className="w-full text-sm">
              <thead>
                <tr className="border-b border-slate-700">
                  <th className="text-left py-2 px-4 text-slate-400">Port</th>
                  <th className="text-left py-2 px-4 text-slate-400">Service</th>
                  <th className="text-left py-2 px-4 text-slate-400">Use</th>
                </tr>
              </thead>
              <tbody>
                {[
                  ['80 / 443', 'Panel', 'UI, REST /api, Connect-RPC /rpc'],
                  ['8080', 'Panel (dev)', 'yarn dev:backend'],
                  ['3000', 'Next.js HMR', 'yarn dev:ui only'],
                  ['25565+', 'Minecraft servers', 'Player traffic on daemon nodes'],
                ].map(([port, service, use]) => (
                  <tr key={port} className="border-b border-slate-700/50">
                    <td className="py-2 px-4 text-white font-mono">{port}</td>
                    <td className="py-2 px-4 text-slate-400">{service}</td>
                    <td className="py-2 px-4 text-slate-400">{use}</td>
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
