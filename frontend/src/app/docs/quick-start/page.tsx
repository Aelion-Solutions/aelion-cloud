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
          <Rocket className="h-8 w-8 text-slate-400" />
          <h1 className="text-3xl font-bold text-white">Quick Start</h1>
          <Badge className="bg-slate-700/50 text-amber-400 border-slate-600">Alpha</Badge>
        </div>
        <p className="text-slate-400">
          Aelion Cloud currently runs from the monorepo or Docker images. Release binaries are not the primary path.
        </p>
      </div>

      <Card className="border-slate-700 bg-slate-800/50">
        <CardHeader>
          <CardTitle className="text-white">Prerequisites</CardTitle>
          <CardDescription className="text-slate-400">Install these before starting locally</CardDescription>
        </CardHeader>
        <CardContent>
          <ul className="space-y-3 text-slate-400">
            {[
              'Node.js 22+ (24+ recommended) with Corepack enabled',
              'Yarn 4 from the pinned packageManager field',
              'Go 1.26+ for the panel backend (or use the panel Docker image)',
              'PostgreSQL and Redis for the panel',
              'Java on daemon nodes for Minecraft servers',
              'Docker if you want the local dependency stack or container deployment',
            ].map((item) => (
              <li key={item} className="flex items-start gap-2">
                <CheckCircle2 className="h-4 w-4 text-emerald-400 mt-0.5" />
                <span>{item}</span>
              </li>
            ))}
          </ul>
        </CardContent>
      </Card>

      <div className="space-y-4">
        <h2 className="text-xl font-semibold text-white">Local development path</h2>

        <Card className="border-slate-700 bg-slate-800/50">
          <CardHeader>
            <div className="flex items-center gap-3">
              <Badge className="h-8 w-8 flex items-center justify-center rounded-full bg-slate-700 text-slate-200">1</Badge>
              <div>
                <CardTitle className="text-white">Install dependencies</CardTitle>
                <CardDescription className="text-slate-400">Run from the repository root</CardDescription>
              </div>
            </div>
          </CardHeader>
          <CardContent>
            <DocsCode lang="bash" code={`corepack enable
yarn install`} />
          </CardContent>
        </Card>

        <Card className="border-slate-700 bg-slate-800/50">
          <CardHeader>
            <div className="flex items-center gap-3">
              <Badge className="h-8 w-8 flex items-center justify-center rounded-full bg-slate-700 text-slate-200">2</Badge>
              <div>
                <CardTitle className="flex items-center gap-2 text-white">
                  <Database className="h-5 w-5 text-slate-400" />
                  Start local dependencies
                </CardTitle>
                <CardDescription className="text-slate-400">PostgreSQL and Redis are required; MinIO is optional for offsite snapshot work</CardDescription>
              </div>
            </div>
          </CardHeader>
          <CardContent className="space-y-3">
            <DocsCode lang="bash" code={`cd docker
docker compose -f docker-compose.local.yml up -d`} />
            <p className="text-sm text-slate-400">
              Copy the root <code className="bg-slate-900 px-1 rounded">.env.example</code> to <code className="bg-slate-900 px-1 rounded">.env</code> and adjust URLs, secrets, and <code className="bg-slate-900 px-1 rounded">DATABASE_URL</code>.
            </p>
          </CardContent>
        </Card>

        <Card className="border-slate-700 bg-slate-800/50">
          <CardHeader>
            <div className="flex items-center gap-3">
              <Badge className="h-8 w-8 flex items-center justify-center rounded-full bg-slate-700 text-slate-200">3</Badge>
              <div>
                <CardTitle className="flex items-center gap-2 text-white">
                  <Terminal className="h-5 w-5 text-slate-400" />
                  Run services
                </CardTitle>
                <CardDescription className="text-slate-400">Use separate terminals for the services you need</CardDescription>
              </div>
            </div>
          </CardHeader>
          <CardContent>
            <DocsCode lang="bash" code={`yarn dev:backend
yarn dev:ui
yarn dev:daemon`} />
          </CardContent>
        </Card>

        <Card className="border-slate-700 bg-slate-800/50">
          <CardHeader>
            <div className="flex items-center gap-3">
              <Badge className="h-8 w-8 flex items-center justify-center rounded-full bg-slate-700 text-slate-200">4</Badge>
              <div>
                <CardTitle className="flex items-center gap-2 text-white">
                  <Server className="h-5 w-5 text-emerald-400" />
                  Open the panel
                </CardTitle>
                <CardDescription className="text-slate-400">Complete setup and register nodes</CardDescription>
              </div>
            </div>
          </CardHeader>
          <CardContent className="space-y-3 text-slate-400">
            <p>
              Open <code className="bg-slate-900 px-1 rounded">http://localhost:3000</code>, complete setup,
              then add daemon nodes and create Minecraft servers.
            </p>
            <p>
              The panel defaults to port <code className="bg-slate-900 px-1 rounded">8080</code> in development
              (UI, REST, and daemon RPC on one listener). Production uses <code className="bg-slate-900 px-1 rounded">80</code>/<code className="bg-slate-900 px-1 rounded">443</code>.
            </p>
          </CardContent>
        </Card>
      </div>

      <Card className="bg-slate-800/60 border-slate-600">
        <CardHeader>
          <CardTitle className="text-slate-400">Docker deployment</CardTitle>
        </CardHeader>
        <CardContent className="text-slate-400">
          For containerized panel and daemon deployment, use <Link href="/docs/deployment/docker" className="text-slate-400 hover:text-slate-200">Deployment - Docker</Link> and the repository&apos;s <code className="bg-slate-900 px-1 rounded">docker/README.md</code>.
          <Link href="/docs/setup" className="mt-4 flex items-center gap-2 text-slate-400 hover:text-slate-200">
            Continue to setup guide <ArrowRight className="h-4 w-4" />
          </Link>
        </CardContent>
      </Card>
    </div>
  )
}
