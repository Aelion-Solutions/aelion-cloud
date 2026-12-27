import { DocsCard, DocsCardContent, DocsCardDescription, DocsCardHeader, DocsCardTitle, DocsCode } from '@/components/docs'
import { Tag } from '@/ui'
import { Metadata } from 'next'
import Link from 'next/link'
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
          <Rocket strokeWidth={1.5} className="h-8 w-8 text-[var(--ae-text-secondary)]" />
          <h1 className="text-3xl font-medium text-[var(--ae-text-primary)]">Quick Start</h1>
          <Tag className="bg-[var(--ae-bg-elevated)] text-[var(--ae-status-warn)] border-[var(--ae-border-subtle)]">Alpha</Tag>
        </div>
        <p className="text-[var(--ae-text-secondary)]">
          Aelion Cloud currently runs from the monorepo or Docker images. Release binaries are not the primary path.
        </p>
      </div>

      <DocsCard className="border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)]">
        <DocsCardHeader>
          <DocsCardTitle className="text-[var(--ae-text-primary)]">Prerequisites</DocsCardTitle>
          <DocsCardDescription className="text-[var(--ae-text-secondary)]">Install these before starting locally</DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent>
          <ul className="space-y-3 text-[var(--ae-text-secondary)]">
            {[
              'Node.js 22+ (24+ recommended) with Corepack enabled',
              'Yarn 4 from the pinned packageManager field',
              'Go 1.26+ for the panel backend (or use the panel Docker image)',
              'PostgreSQL and Redis for the panel',
              'Java on daemon nodes for Minecraft servers',
              'Docker if you want the local dependency stack or container deployment',
            ].map((item) => (
              <li key={item} className="flex items-start gap-2">
                <CheckCircle2 strokeWidth={1.5} className="h-4 w-4 text-[var(--ae-status-live)] mt-0.5" />
                <span>{item}</span>
              </li>
            ))}
          </ul>
        </DocsCardContent>
      </DocsCard>

      <div className="space-y-4">
        <h2 className="text-xl font-semibold text-[var(--ae-text-primary)]">Local development path</h2>

        <DocsCard className="border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)]">
          <DocsCardHeader>
            <div className="flex items-center gap-3">
              <Tag className="h-8 w-8 flex items-center justify-center rounded-full bg-[var(--ae-bg-elevated)] text-[var(--ae-text-primary)]">1</Tag>
              <div>
                <DocsCardTitle className="text-[var(--ae-text-primary)]">Install dependencies</DocsCardTitle>
                <DocsCardDescription className="text-[var(--ae-text-secondary)]">Run from the repository root</DocsCardDescription>
              </div>
            </div>
          </DocsCardHeader>
          <DocsCardContent>
            <DocsCode lang="bash" code={`corepack enable
yarn install`} />
          </DocsCardContent>
        </DocsCard>

        <DocsCard className="border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)]">
          <DocsCardHeader>
            <div className="flex items-center gap-3">
              <Tag className="h-8 w-8 flex items-center justify-center rounded-full bg-[var(--ae-bg-elevated)] text-[var(--ae-text-primary)]">2</Tag>
              <div>
                <DocsCardTitle className="flex items-center gap-2 text-[var(--ae-text-primary)]">
                  <Database strokeWidth={1.5} className="h-5 w-5 text-[var(--ae-text-secondary)]" />
                  Start local dependencies
                </DocsCardTitle>
                <DocsCardDescription className="text-[var(--ae-text-secondary)]">PostgreSQL and Redis are required; MinIO is optional for offsite snapshot work</DocsCardDescription>
              </div>
            </div>
          </DocsCardHeader>
          <DocsCardContent className="space-y-3">
            <DocsCode lang="bash" code={`cd docker
docker compose -f docker-compose.local.yml up -d`} />
            <p className="text-sm text-[var(--ae-text-secondary)]">
              Copy the root <code className="bg-[var(--ae-bg-elevated)] text-[var(--ae-text-primary)] px-1 rounded">.env.example</code> to <code className="bg-[var(--ae-bg-elevated)] text-[var(--ae-text-primary)] px-1 rounded">.env</code> and adjust URLs, secrets, and <code className="bg-[var(--ae-bg-elevated)] text-[var(--ae-text-primary)] px-1 rounded">DATABASE_URL</code>.
            </p>
          </DocsCardContent>
        </DocsCard>

        <DocsCard className="border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)]">
          <DocsCardHeader>
            <div className="flex items-center gap-3">
              <Tag className="h-8 w-8 flex items-center justify-center rounded-full bg-[var(--ae-bg-elevated)] text-[var(--ae-text-primary)]">3</Tag>
              <div>
                <DocsCardTitle className="flex items-center gap-2 text-[var(--ae-text-primary)]">
                  <Terminal strokeWidth={1.5} className="h-5 w-5 text-[var(--ae-text-secondary)]" />
                  Run services
                </DocsCardTitle>
                <DocsCardDescription className="text-[var(--ae-text-secondary)]">Use separate terminals for the services you need</DocsCardDescription>
              </div>
            </div>
          </DocsCardHeader>
          <DocsCardContent>
            <DocsCode lang="bash" code={`yarn dev:backend
yarn dev:ui
yarn dev:daemon`} />
          </DocsCardContent>
        </DocsCard>

        <DocsCard className="border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)]">
          <DocsCardHeader>
            <div className="flex items-center gap-3">
              <Tag className="h-8 w-8 flex items-center justify-center rounded-full bg-[var(--ae-bg-elevated)] text-[var(--ae-text-primary)]">4</Tag>
              <div>
                <DocsCardTitle className="flex items-center gap-2 text-[var(--ae-text-primary)]">
                  <Server strokeWidth={1.5} className="h-5 w-5 text-[var(--ae-status-live)]" />
                  Open the panel
                </DocsCardTitle>
                <DocsCardDescription className="text-[var(--ae-text-secondary)]">Complete setup and register nodes</DocsCardDescription>
              </div>
            </div>
          </DocsCardHeader>
          <DocsCardContent className="space-y-3 text-[var(--ae-text-secondary)]">
            <p>
              Open <code className="bg-[var(--ae-bg-elevated)] text-[var(--ae-text-primary)] px-1 rounded">http://localhost:3000</code>, complete setup,
              then add daemon nodes and create Minecraft servers.
            </p>
            <p>
              The panel defaults to port <code className="bg-[var(--ae-bg-elevated)] text-[var(--ae-text-primary)] px-1 rounded">8080</code> in development
              (UI, REST, and daemon RPC on one listener). Production uses <code className="bg-[var(--ae-bg-elevated)] text-[var(--ae-text-primary)] px-1 rounded">80</code>/<code className="bg-[var(--ae-bg-elevated)] text-[var(--ae-text-primary)] px-1 rounded">443</code>.
            </p>
          </DocsCardContent>
        </DocsCard>
      </div>

      <DocsCard className="bg-[var(--ae-bg-elevated)] border-[var(--ae-border-subtle)]">
        <DocsCardHeader>
          <DocsCardTitle className="text-[var(--ae-text-secondary)]">Docker deployment</DocsCardTitle>
        </DocsCardHeader>
        <DocsCardContent className="text-[var(--ae-text-secondary)]">
          For containerized panel and daemon deployment, use <Link href="/docs/deployment/docker" className="text-[var(--ae-text-secondary)] hover:text-[var(--ae-text-primary)]">Deployment - Docker</Link> and the repository&apos;s <code className="bg-[var(--ae-bg-elevated)] text-[var(--ae-text-primary)] px-1 rounded">docker/README.md</code>.
          <Link href="/docs/setup" className="mt-4 flex items-center gap-2 text-[var(--ae-text-secondary)] hover:text-[var(--ae-text-primary)]">
            Continue to setup guide <ArrowRight strokeWidth={1.5} className="h-4 w-4" />
          </Link>
        </DocsCardContent>
      </DocsCard>
    </div>
  )
}
