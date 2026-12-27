import { DocsAlert, DocsAlertDescription, DocsAlertTitle, DocsCard, DocsCardContent, DocsCardDescription, DocsCardHeader, DocsCardTitle } from '@/components/docs'
import { Tag } from '@/ui'
import { Metadata } from 'next'
import Link from 'next/link'
import { AlertCircle, Box, Package, Server } from 'lucide-react'

export const metadata: Metadata = {
  title: 'Docker Hypervisor Status - Aelion Cloud',
  description: 'Docker deployment guidance and hypervisor status',
}

export default function DockerPage() {
  return (
    <div className="space-y-8">
      <div>
        <div className="flex items-center gap-3 mb-2">
          <Box strokeWidth={1.5} className="h-8 w-8 text-[var(--ae-status-warn)]" />
          <h1 className="text-3xl font-medium text-[var(--ae-text-primary)]">Docker</h1>
          <Tag className="bg-[var(--ae-bg-elevated)] text-[var(--ae-status-warn)] border-[var(--ae-border-subtle)]">No hypervisor plugin</Tag>
        </div>
        <p className="text-[var(--ae-text-secondary)]">
          Docker is documented for running Aelion services, not as a shipped hypervisor integration for game servers.
        </p>
      </div>

      <DocsAlert className="bg-[var(--ae-bg-elevated)] border-[var(--ae-border-subtle)]">
        <AlertCircle strokeWidth={1.5} className="h-4 w-4 text-[var(--ae-status-warn)]" />
        <DocsAlertTitle className="text-[var(--ae-status-warn)]">Do not configure Docker as a hypervisor</DocsAlertTitle>
        <DocsAlertDescription className="text-[var(--ae-text-secondary)]">
          The shipped daemon does not use a Docker hypervisor plugin, Docker socket configuration,
          or container lifecycle API to create Minecraft servers.
        </DocsAlertDescription>
      </DocsAlert>

      <DocsCard className="border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)]">
        <DocsCardHeader>
          <DocsCardTitle className="flex items-center gap-2 text-[var(--ae-text-primary)]">
            <Package strokeWidth={1.5} className="h-5 w-5 text-[var(--ae-text-secondary)]" />
            Docker deployment path
          </DocsCardTitle>
          <DocsCardDescription className="text-[var(--ae-text-secondary)]">Use the real deployment docs</DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent className="space-y-3 text-[var(--ae-text-secondary)]">
          <p>
            Operators who want containers should follow the deployment documentation for running
            the panel, backend, and daemon images.
          </p>
          <ul className="list-disc list-inside space-y-2">
            <li>
              In-app guide: <Link href="/docs/deployment/docker" className="text-[var(--ae-text-secondary)] hover:text-[var(--ae-text-primary)]">Deployment - Docker</Link>
            </li>
            <li>
              Repository guide: <code className="bg-[var(--ae-bg-elevated)] text-[var(--ae-text-primary)] px-1 rounded">docker/README.md</code>
            </li>
            <li>
              Local development dependencies: <code className="bg-[var(--ae-bg-elevated)] text-[var(--ae-text-primary)] px-1 rounded">docker/docker-compose.local.yml</code>
            </li>
          </ul>
        </DocsCardContent>
      </DocsCard>

      <DocsCard className="border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)]">
        <DocsCardHeader>
          <DocsCardTitle className="flex items-center gap-2 text-[var(--ae-text-primary)]">
            <Server strokeWidth={1.5} className="h-5 w-5 text-[var(--ae-status-live)]" />
            Minecraft server management
          </DocsCardTitle>
        </DocsCardHeader>
        <DocsCardContent className="space-y-3 text-[var(--ae-text-secondary)]">
          <p>
            Aelion creates and manages Minecraft server processes through the daemon node model.
            Templates can provide files, plugin folders, and entry point JARs, but they are not Docker images.
          </p>
          <p>
            A future add-on system may provide deeper infrastructure automation. Until then,
            keep Docker orchestration separate from server creation in the panel.
          </p>
        </DocsCardContent>
      </DocsCard>
    </div>
  )
}
