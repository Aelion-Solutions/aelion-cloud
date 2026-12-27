import { DocsCard, DocsCardContent, DocsCardDescription, DocsCardHeader, DocsCardTitle, DocsCode } from '@/components/docs'
import { Tag } from '@/ui'
import { Metadata } from 'next'
import Link from 'next/link'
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
          <Container strokeWidth={1.5} className="h-8 w-8 text-[var(--ae-text-secondary)]" />
          <h1 className="text-3xl font-medium text-[var(--ae-text-primary)]">Docker Deployment</h1>
        </div>
        <p className="text-[var(--ae-text-secondary)]">
          Official images and compose stacks for panel and daemon hosts
        </p>
      </div>

      <DocsCard className="border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)]">
        <DocsCardHeader>
          <DocsCardTitle className="text-[var(--ae-text-primary)]">Images</DocsCardTitle>
        </DocsCardHeader>
        <DocsCardContent>
          <div className="overflow-x-auto">
            <table className="w-full text-sm">
              <thead>
                <tr className="border-b border-[var(--ae-border-subtle)]">
                  <th className="text-left py-2 px-3 text-[var(--ae-text-secondary)]">Image</th>
                  <th className="text-left py-2 px-3 text-[var(--ae-text-secondary)]">Purpose</th>
                  <th className="text-left py-2 px-3 text-[var(--ae-text-secondary)]">Ports</th>
                </tr>
              </thead>
              <tbody>
                <tr className="border-b border-[var(--ae-border-subtle)]">
                  <td className="py-2 px-3 font-mono text-[var(--ae-text-primary)]">aelion-cloud/panel</td>
                  <td className="py-2 px-3 text-[var(--ae-text-secondary)]">Frontend + backend + daemon RPC</td>
                  <td className="py-2 px-3 text-[var(--ae-text-secondary)]">80, 443</td>
                </tr>
                <tr>
                  <td className="py-2 px-3 font-mono text-[var(--ae-text-primary)]">aelion-cloud/daemon</td>
                  <td className="py-2 px-3 text-[var(--ae-text-secondary)]">Node agent on game hosts</td>
                  <td className="py-2 px-3 text-[var(--ae-text-secondary)]">25565+ (game servers)</td>
                </tr>
              </tbody>
            </table>
          </div>
        </DocsCardContent>
      </DocsCard>

      <DocsCard className="border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)]">
        <DocsCardHeader>
          <DocsCardTitle className="text-[var(--ae-text-primary)]">Port Model</DocsCardTitle>
          <DocsCardDescription>One origin for UI, API, and daemon RPC</DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent className="space-y-3 text-sm text-[var(--ae-text-secondary)]">
          <p>
            <Tag tone="neutral" className="mr-2">80 / 443</Tag> Panel UI, REST <code className="bg-[var(--ae-bg-elevated)] text-[var(--ae-text-primary)] px-1 rounded">/api</code>, Connect-RPC <code className="bg-[var(--ae-bg-elevated)] text-[var(--ae-text-primary)] px-1 rounded">/rpc</code> (browsers and daemons)
          </p>
          <p>
            <Tag tone="neutral" className="mr-2">8080</Tag> Development panel (`yarn dev:backend`)
          </p>
        </DocsCardContent>
      </DocsCard>

      <DocsCard className="border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)]">
        <DocsCardHeader>
          <DocsCardTitle className="text-[var(--ae-text-primary)]">Build Images</DocsCardTitle>
        </DocsCardHeader>
        <DocsCardContent>
                    <DocsCode lang="bash" code={`# From repo root
docker build -t aelion-cloud/panel:dev -f docker/Dockerfile.panel .
docker build -t aelion-cloud/daemon:dev -f docker/Dockerfile.daemon .`} />
        </DocsCardContent>
      </DocsCard>

      <DocsCard className="border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)]">
        <DocsCardHeader>
          <DocsCardTitle className="text-[var(--ae-text-primary)]">Compose Files</DocsCardTitle>
          <DocsCardDescription>In the repo <code className="bg-[var(--ae-bg-elevated)] text-[var(--ae-text-primary)] px-1 rounded">docker/</code> directory</DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent>
          <ul className="space-y-2 text-sm text-[var(--ae-text-secondary)]">
            <li><strong className="text-[var(--ae-text-primary)]">docker-compose.yml</strong> - Panel + daemon (external Postgres, Redis)</li>
            <li><strong className="text-[var(--ae-text-primary)]">docker-compose.prod.yml</strong> - Full production stack with Caddy, Postgres, Redis</li>
            <li><strong className="text-[var(--ae-text-primary)]">docker-compose.local.yml</strong> - Postgres, Redis, MinIO for local dev</li>
            <li><strong className="text-[var(--ae-text-primary)]">docker-compose.distributed.yml</strong> - Distributed deployment reference</li>
          </ul>
          <p className="text-sm text-[var(--ae-text-secondary)] mt-4">
            Example full stack: <code className="bg-[var(--ae-bg-elevated)] text-[var(--ae-text-primary)] px-1 rounded">examples/docker/docker-compose.full.yml</code>
          </p>
        </DocsCardContent>
      </DocsCard>

      <DocsCard className="bg-[var(--ae-bg-elevated)] border-[var(--ae-border-subtle)]">
        <DocsCardHeader>
          <div className="flex items-center gap-2">
            <Server strokeWidth={1.5} className="h-5 w-5 text-[var(--ae-status-warn)]" />
            <DocsCardTitle className="text-[var(--ae-status-warn)]">Dependencies</DocsCardTitle>
          </div>
        </DocsCardHeader>
        <DocsCardContent className="text-sm text-[var(--ae-text-secondary)] space-y-2">
          <p>The panel image does not bundle PostgreSQL. Provide DATABASE_URL pointing to Postgres 14+.</p>
          <p>Redis is required (`REDIS_URL`). RabbitMQ is not used - jobs run on River inside Postgres.</p>
        </DocsCardContent>
      </DocsCard>

      <DocsCard className="bg-[var(--ae-bg-elevated)] border-[var(--ae-border-subtle)]">
        <DocsCardContent className="pt-6">
          <div className="flex items-center justify-between">
            <div className="flex items-center gap-3">
              <HardDrive strokeWidth={1.5} className="h-5 w-5 text-[var(--ae-text-secondary)]" />
              <div>
                <p className="font-medium text-[var(--ae-text-primary)]">Exposing to the internet</p>
                <p className="text-sm text-[var(--ae-text-secondary)]">Reverse proxy, TLS, and same-origin /rpc</p>
              </div>
            </div>
            <Link href="/docs/deployment/expose" className="flex items-center gap-1 text-[var(--ae-text-secondary)] hover:text-[var(--ae-text-primary)] text-sm">
              Expose guide <ArrowRight strokeWidth={1.5} className="h-4 w-4" />
            </Link>
          </div>
        </DocsCardContent>
      </DocsCard>
    </div>
  )
}
