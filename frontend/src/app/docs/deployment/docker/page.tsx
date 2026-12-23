import { Metadata } from 'next'
import { DocsCode } from '@/components/docs'
import Link from 'next/link'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'
import { Badge } from '@/components/ui/badge'
import { Container, Server, HardDrive, ArrowRight } from 'lucide-react'

export const metadata: Metadata = {
  title: 'Docker Deployment - Aelion Cloud',
  description: 'Deploy Aelion Cloud with official Docker images and compose files',
}

export default function DockerDeploymentPage() {
  return (
    <div className="space-y-8">
      <div>
        <div className="flex items-center gap-3 mb-2">
          <Container className="h-8 w-8 text-slate-400" />
          <h1 className="text-3xl font-bold text-white">Docker Deployment</h1>
        </div>
        <p className="text-slate-400">
          Official images and compose stacks for panel and daemon hosts
        </p>
      </div>

      <Card className="border-slate-700 bg-slate-800/50">
        <CardHeader>
          <CardTitle className="text-white">Images</CardTitle>
        </CardHeader>
        <CardContent>
          <div className="overflow-x-auto">
            <table className="w-full text-sm">
              <thead>
                <tr className="border-b border-slate-700">
                  <th className="text-left py-2 px-3 text-slate-400">Image</th>
                  <th className="text-left py-2 px-3 text-slate-400">Purpose</th>
                  <th className="text-left py-2 px-3 text-slate-400">Ports</th>
                </tr>
              </thead>
              <tbody>
                <tr className="border-b border-slate-700/50">
                  <td className="py-2 px-3 font-mono text-slate-300">aelion-cloud/panel</td>
                  <td className="py-2 px-3 text-slate-400">Frontend + backend + daemon RPC</td>
                  <td className="py-2 px-3 text-slate-400">80, 443</td>
                </tr>
                <tr>
                  <td className="py-2 px-3 font-mono text-slate-300">aelion-cloud/daemon</td>
                  <td className="py-2 px-3 text-slate-400">Node agent on game hosts</td>
                  <td className="py-2 px-3 text-slate-400">25565+ (game servers)</td>
                </tr>
              </tbody>
            </table>
          </div>
        </CardContent>
      </Card>

      <Card className="border-slate-700 bg-slate-800/50">
        <CardHeader>
          <CardTitle className="text-white">Port Model</CardTitle>
          <CardDescription>One origin for UI, API, and daemon RPC</CardDescription>
        </CardHeader>
        <CardContent className="space-y-3 text-sm text-slate-400">
          <p>
            <Badge variant="outline" className="mr-2">80 / 443</Badge> Panel UI, REST <code className="bg-slate-800 px-1 rounded">/api</code>, Connect-RPC <code className="bg-slate-800 px-1 rounded">/rpc</code> (browsers and daemons)
          </p>
          <p>
            <Badge variant="outline" className="mr-2">8080</Badge> Development panel (`yarn dev:backend`)
          </p>
        </CardContent>
      </Card>

      <Card className="border-slate-700 bg-slate-800/50">
        <CardHeader>
          <CardTitle className="text-white">Build Images</CardTitle>
        </CardHeader>
        <CardContent>
                    <DocsCode lang="bash" code={`# From repo root
docker build -t aelion-cloud/panel:dev -f docker/Dockerfile.panel .
docker build -t aelion-cloud/daemon:dev -f docker/Dockerfile.daemon .`} />
        </CardContent>
      </Card>

      <Card className="border-slate-700 bg-slate-800/50">
        <CardHeader>
          <CardTitle className="text-white">Compose Files</CardTitle>
          <CardDescription>In the repo <code className="bg-slate-800 px-1 rounded">docker/</code> directory</CardDescription>
        </CardHeader>
        <CardContent>
          <ul className="space-y-2 text-sm text-slate-400">
            <li><strong className="text-white">docker-compose.yml</strong> - Panel + daemon (external Postgres, Redis)</li>
            <li><strong className="text-white">docker-compose.prod.yml</strong> - Full production stack with Caddy, Postgres, Redis</li>
            <li><strong className="text-white">docker-compose.local.yml</strong> - Postgres, Redis, MinIO for local dev</li>
            <li><strong className="text-white">docker-compose.distributed.yml</strong> - Distributed deployment reference</li>
          </ul>
          <p className="text-sm text-slate-500 mt-4">
            Example full stack: <code className="bg-slate-800 px-1 rounded">examples/docker/docker-compose.full.yml</code>
          </p>
        </CardContent>
      </Card>

      <Card className="bg-slate-800/60 border-slate-600">
        <CardHeader>
          <div className="flex items-center gap-2">
            <Server className="h-5 w-5 text-amber-400" />
            <CardTitle className="text-amber-400">Dependencies</CardTitle>
          </div>
        </CardHeader>
        <CardContent className="text-sm text-slate-400 space-y-2">
          <p>The panel image does not bundle PostgreSQL. Provide DATABASE_URL pointing to Postgres 14+.</p>
          <p>Redis is required (`REDIS_URL`). RabbitMQ is not used - jobs run on River inside Postgres.</p>
        </CardContent>
      </Card>

      <Card className="bg-slate-800/60 border-slate-600">
        <CardContent className="pt-6">
          <div className="flex items-center justify-between">
            <div className="flex items-center gap-3">
              <HardDrive className="h-5 w-5 text-slate-400" />
              <div>
                <p className="font-medium text-white">Exposing to the internet</p>
                <p className="text-sm text-slate-400">Reverse proxy, TLS, and same-origin /rpc</p>
              </div>
            </div>
            <Link href="/docs/deployment/expose" className="flex items-center gap-1 text-slate-400 hover:text-slate-200 text-sm">
              Expose guide <ArrowRight className="h-4 w-4" />
            </Link>
          </div>
        </CardContent>
      </Card>
    </div>
  )
}
