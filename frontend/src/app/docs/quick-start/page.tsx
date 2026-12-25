import { Metadata } from 'next'
import Link from 'next/link'
import { DocsCode } from '@/components/docs'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'
import { Badge } from '@/components/ui/badge'
import { Rocket, CheckCircle2, ArrowRight, Database, Server, Terminal } from 'lucide-react'

export const metadata: Metadata = {
  title: 'Quick Start - Aelion Cloud',
  description: 'Start Aelion Cloud from source or Docker during alpha',
}

export default function QuickStartPage() {
  return (
    <div className="space-y-8">
      <div>
        <div className="flex items-center gap-3 mb-2">
          <Rocket className="h-8 w-8 text-muted-foreground" />
          <h1 className="text-3xl font-bold text-foreground">Quick Start</h1>
          <Badge className="bg-muted text-amber-600 dark:text-amber-400 border-border">Alpha</Badge>
        </div>
        <p className="text-muted-foreground">
          Aelion Cloud currently runs from the monorepo or Docker images. Release binaries are not the primary path.
        </p>
      </div>

      <Card className="border-border bg-card">
        <CardHeader>
          <CardTitle className="text-foreground">Prerequisites</CardTitle>
          <CardDescription className="text-muted-foreground">Install these before starting locally</CardDescription>
        </CardHeader>
        <CardContent>
          <ul className="space-y-3 text-muted-foreground">
            {[
              'Node.js 22+ (24+ recommended) with Corepack enabled',
              'Yarn 4 from the pinned packageManager field',
              'Go 1.26+ for the panel backend (or use the panel Docker image)',
              'PostgreSQL and Redis for the panel',
              'Java on daemon nodes for Minecraft servers',
              'Docker if you want the local dependency stack or container deployment',
            ].map((item) => (
              <li key={item} className="flex items-start gap-2">
                <CheckCircle2 className="h-4 w-4 text-emerald-600 dark:text-emerald-400 mt-0.5" />
                <span>{item}</span>
              </li>
            ))}
          </ul>
        </CardContent>
      </Card>

      <div className="space-y-4">
        <h2 className="text-xl font-semibold text-foreground">Local development path</h2>

        <Card className="border-border bg-card">
          <CardHeader>
            <div className="flex items-center gap-3">
              <Badge className="h-8 w-8 flex items-center justify-center rounded-full bg-muted text-foreground">1</Badge>
              <div>
                <CardTitle className="text-foreground">Install dependencies</CardTitle>
                <CardDescription className="text-muted-foreground">Run from the repository root</CardDescription>
              </div>
            </div>
          </CardHeader>
          <CardContent>
            <DocsCode lang="bash" code={`corepack enable
yarn install`} />
          </CardContent>
        </Card>

        <Card className="border-border bg-card">
          <CardHeader>
            <div className="flex items-center gap-3">
              <Badge className="h-8 w-8 flex items-center justify-center rounded-full bg-muted text-foreground">2</Badge>
              <div>
                <CardTitle className="flex items-center gap-2 text-foreground">
                  <Database className="h-5 w-5 text-muted-foreground" />
                  Start local dependencies
                </CardTitle>
                <CardDescription className="text-muted-foreground">PostgreSQL and Redis are required; MinIO is optional for offsite snapshot work</CardDescription>
              </div>
            </div>
          </CardHeader>
          <CardContent className="space-y-3">
            <DocsCode lang="bash" code={`cd docker
docker compose -f docker-compose.local.yml up -d`} />
            <p className="text-sm text-muted-foreground">
              Copy the root <code className="bg-muted text-foreground px-1 rounded">.env.example</code> to <code className="bg-muted text-foreground px-1 rounded">.env</code> and adjust URLs, secrets, and <code className="bg-muted text-foreground px-1 rounded">DATABASE_URL</code>.
            </p>
          </CardContent>
        </Card>

        <Card className="border-border bg-card">
          <CardHeader>
            <div className="flex items-center gap-3">
              <Badge className="h-8 w-8 flex items-center justify-center rounded-full bg-muted text-foreground">3</Badge>
              <div>
                <CardTitle className="flex items-center gap-2 text-foreground">
                  <Terminal className="h-5 w-5 text-muted-foreground" />
                  Run services
                </CardTitle>
                <CardDescription className="text-muted-foreground">Use separate terminals for the services you need</CardDescription>
              </div>
            </div>
          </CardHeader>
          <CardContent>
            <DocsCode lang="bash" code={`yarn dev:backend
yarn dev:ui
yarn dev:daemon`} />
          </CardContent>
        </Card>

        <Card className="border-border bg-card">
          <CardHeader>
            <div className="flex items-center gap-3">
              <Badge className="h-8 w-8 flex items-center justify-center rounded-full bg-muted text-foreground">4</Badge>
              <div>
                <CardTitle className="flex items-center gap-2 text-foreground">
                  <Server className="h-5 w-5 text-emerald-600 dark:text-emerald-400" />
                  Open the panel
                </CardTitle>
                <CardDescription className="text-muted-foreground">Complete setup and register nodes</CardDescription>
              </div>
            </div>
          </CardHeader>
          <CardContent className="space-y-3 text-muted-foreground">
            <p>
              Open <code className="bg-muted text-foreground px-1 rounded">http://localhost:3000</code>, complete setup,
              then add daemon nodes and create Minecraft servers.
            </p>
            <p>
              The panel defaults to port <code className="bg-muted text-foreground px-1 rounded">8080</code> in development
              (UI, REST, and daemon RPC on one listener). Production uses <code className="bg-muted text-foreground px-1 rounded">80</code>/<code className="bg-muted text-foreground px-1 rounded">443</code>.
            </p>
          </CardContent>
        </Card>
      </div>

      <Card className="bg-muted/60 border-border">
        <CardHeader>
          <CardTitle className="text-muted-foreground">Docker deployment</CardTitle>
        </CardHeader>
        <CardContent className="text-muted-foreground">
          For containerized panel and daemon deployment, use <Link href="/docs/deployment/docker" className="text-muted-foreground hover:text-foreground">Deployment - Docker</Link> and the repository&apos;s <code className="bg-muted text-foreground px-1 rounded">docker/README.md</code>.
          <Link href="/docs/setup" className="mt-4 flex items-center gap-2 text-muted-foreground hover:text-foreground">
            Continue to setup guide <ArrowRight className="h-4 w-4" />
          </Link>
        </CardContent>
      </Card>
    </div>
  )
}
