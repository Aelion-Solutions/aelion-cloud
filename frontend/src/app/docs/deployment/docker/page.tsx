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
          <Container className="h-8 w-8 text-muted-foreground" />
          <h1 className="text-3xl font-bold text-foreground">Docker Deployment</h1>
        </div>
        <p className="text-muted-foreground">
          Official images and compose stacks for panel and daemon hosts
        </p>
      </div>

      <Card className="border-border bg-card">
        <CardHeader>
          <CardTitle className="text-foreground">Images</CardTitle>
        </CardHeader>
        <CardContent>
          <div className="overflow-x-auto">
            <table className="w-full text-sm">
              <thead>
                <tr className="border-b border-border">
                  <th className="text-left py-2 px-3 text-muted-foreground">Image</th>
                  <th className="text-left py-2 px-3 text-muted-foreground">Purpose</th>
                  <th className="text-left py-2 px-3 text-muted-foreground">Ports</th>
                </tr>
              </thead>
              <tbody>
                <tr className="border-b border-border/60">
                  <td className="py-2 px-3 font-mono text-foreground/90">aelion-cloud/panel</td>
                  <td className="py-2 px-3 text-muted-foreground">Frontend + backend + daemon RPC</td>
                  <td className="py-2 px-3 text-muted-foreground">80, 443</td>
                </tr>
                <tr>
                  <td className="py-2 px-3 font-mono text-foreground/90">aelion-cloud/daemon</td>
                  <td className="py-2 px-3 text-muted-foreground">Node agent on game hosts</td>
                  <td className="py-2 px-3 text-muted-foreground">25565+ (game servers)</td>
                </tr>
              </tbody>
            </table>
          </div>
        </CardContent>
      </Card>

      <Card className="border-border bg-card">
        <CardHeader>
          <CardTitle className="text-foreground">Port Model</CardTitle>
          <CardDescription>One origin for UI, API, and daemon RPC</CardDescription>
        </CardHeader>
        <CardContent className="space-y-3 text-sm text-muted-foreground">
          <p>
            <Badge variant="outline" className="mr-2">80 / 443</Badge> Panel UI, REST <code className="bg-muted text-foreground px-1 rounded">/api</code>, Connect-RPC <code className="bg-muted text-foreground px-1 rounded">/rpc</code> (browsers and daemons)
          </p>
          <p>
            <Badge variant="outline" className="mr-2">8080</Badge> Development panel (`yarn dev:backend`)
          </p>
        </CardContent>
      </Card>

      <Card className="border-border bg-card">
        <CardHeader>
          <CardTitle className="text-foreground">Build Images</CardTitle>
        </CardHeader>
        <CardContent>
                    <DocsCode lang="bash" code={`# From repo root
docker build -t aelion-cloud/panel:dev -f docker/Dockerfile.panel .
docker build -t aelion-cloud/daemon:dev -f docker/Dockerfile.daemon .`} />
        </CardContent>
      </Card>

      <Card className="border-border bg-card">
        <CardHeader>
          <CardTitle className="text-foreground">Compose Files</CardTitle>
          <CardDescription>In the repo <code className="bg-muted text-foreground px-1 rounded">docker/</code> directory</CardDescription>
        </CardHeader>
        <CardContent>
          <ul className="space-y-2 text-sm text-muted-foreground">
            <li><strong className="text-foreground">docker-compose.yml</strong> - Panel + daemon (external Postgres, Redis)</li>
            <li><strong className="text-foreground">docker-compose.prod.yml</strong> - Full production stack with Caddy, Postgres, Redis</li>
            <li><strong className="text-foreground">docker-compose.local.yml</strong> - Postgres, Redis, MinIO for local dev</li>
            <li><strong className="text-foreground">docker-compose.distributed.yml</strong> - Distributed deployment reference</li>
          </ul>
          <p className="text-sm text-muted-foreground mt-4">
            Example full stack: <code className="bg-muted text-foreground px-1 rounded">examples/docker/docker-compose.full.yml</code>
          </p>
        </CardContent>
      </Card>

      <Card className="bg-muted/60 border-border">
        <CardHeader>
          <div className="flex items-center gap-2">
            <Server className="h-5 w-5 text-amber-600 dark:text-amber-400" />
            <CardTitle className="text-amber-600 dark:text-amber-400">Dependencies</CardTitle>
          </div>
        </CardHeader>
        <CardContent className="text-sm text-muted-foreground space-y-2">
          <p>The panel image does not bundle PostgreSQL. Provide DATABASE_URL pointing to Postgres 14+.</p>
          <p>Redis is required (`REDIS_URL`). RabbitMQ is not used - jobs run on River inside Postgres.</p>
        </CardContent>
      </Card>

      <Card className="bg-muted/60 border-border">
        <CardContent className="pt-6">
          <div className="flex items-center justify-between">
            <div className="flex items-center gap-3">
              <HardDrive className="h-5 w-5 text-muted-foreground" />
              <div>
                <p className="font-medium text-foreground">Exposing to the internet</p>
                <p className="text-sm text-muted-foreground">Reverse proxy, TLS, and same-origin /rpc</p>
              </div>
            </div>
            <Link href="/docs/deployment/expose" className="flex items-center gap-1 text-muted-foreground hover:text-foreground text-sm">
              Expose guide <ArrowRight className="h-4 w-4" />
            </Link>
          </div>
        </CardContent>
      </Card>
    </div>
  )
}
