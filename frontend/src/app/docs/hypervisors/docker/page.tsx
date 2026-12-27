import {
  DocsAlert,
  DocsAlertDescription,
  DocsAlertTitle,
  DocsCard,
  DocsCardContent,
  DocsCardDescription,
  DocsCardHeader,
  DocsCardTitle,
  DocsCode,
  DocsTable,
  DocsTableBody,
  DocsTableCell,
  DocsTableHead,
  DocsTableHeader,
  DocsTableRow,
} from '@/components/docs'
import { Tag } from '@/ui'
import { Metadata } from 'next'
import Link from 'next/link'
import { AlertCircle, ArrowRight, Box, HardDrive, Network } from 'lucide-react'

export const metadata: Metadata = {
  title: 'Docker Host Tuning - Aelion Cloud',
  description: 'Host storage, networking, and resource limit guidance for containerized Aelion Cloud daemons',
}

const TUNING_ROWS = [
  { layer: 'Runtime model', guidance: 'aelion-daemon runs Minecraft JVMs as child processes inside the daemon container. It does not mount /var/run/docker.sock or spawn nested containers.' },
  { layer: 'Memory limits', guidance: 'Set container memory limit equal to booked server RAM plus 1.5–2 GB overhead for daemon, OS page cache, and JVM metaspace. Never rely on Docker swap.' },
  { layer: 'Storage driver & volumes', guidance: 'Mount /app/data on a local ext4/XFS NVMe bind mount or named volume. Avoid overlayfs upperdir for active world chunks to prevent copy-up latency.' },
  { layer: 'Networking', guidance: 'Prefer network_mode: host on Linux game nodes to avoid docker-proxy userland NAT overhead and preserve player source IPs across large port ranges (25565+).' },
  { layer: 'File descriptors', guidance: 'Raise nofile ulimit to at least 65536 (1048576 recommended) for busy proxy or multi-server nodes.' },
] as const

export default function DockerHypervisorPage() {
  return (
    <div className="space-y-8">
      <div>
        <div className="mb-2 flex items-center gap-3">
          <Box strokeWidth={1.5} className="h-8 w-8 text-[var(--ae-text-secondary)]" aria-hidden="true" />
          <h1 className="text-3xl font-medium text-[var(--ae-text-primary)]">Docker Host Tuning</h1>
          <Tag tone="live">Official Images</Tag>
        </div>
        <p className="text-[var(--ae-text-secondary)]">
          Storage, networking, and cgroup resource configuration when running <code className="text-[var(--ae-text-primary)]">ghcr.io/aelion-solutions/aelion-cloud/daemon</code> on Docker hosts.
        </p>
      </div>

      <DocsAlert tone="warn">
        <AlertCircle strokeWidth={1.5} aria-hidden="true" />
        <DocsAlertTitle>No Docker socket or per-server container plugin</DocsAlertTitle>
        <DocsAlertDescription>
          Do not mount <code className="text-[var(--ae-text-primary)]">/var/run/docker.sock</code> into the daemon container.
          Aelion Cloud uses Docker to package <code className="text-[var(--ae-text-primary)]">aelion-panel</code> and{' '}
          <code className="text-[var(--ae-text-primary)]">aelion-daemon</code>; individual Minecraft servers run as managed Java processes inside the daemon host.
        </DocsAlertDescription>
      </DocsAlert>

      <DocsCard>
        <DocsCardHeader>
          <DocsCardTitle>Host Configuration Guidelines</DocsCardTitle>
          <DocsCardDescription>Production settings for high-throughput Docker daemon nodes</DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent>
          <DocsTable>
            <DocsTableHeader>
              <DocsTableRow>
                <DocsTableHead>Area</DocsTableHead>
                <DocsTableHead>Recommendation</DocsTableHead>
              </DocsTableRow>
            </DocsTableHeader>
            <DocsTableBody>
              {TUNING_ROWS.map((row) => (
                <DocsTableRow key={row.layer}>
                  <DocsTableCell className="font-medium text-[var(--ae-text-primary)]">{row.layer}</DocsTableCell>
                  <DocsTableCell>{row.guidance}</DocsTableCell>
                </DocsTableRow>
              ))}
            </DocsTableBody>
          </DocsTable>
        </DocsCardContent>
      </DocsCard>

      <DocsCard>
        <DocsCardHeader>
          <div className="flex items-center gap-2">
            <Network strokeWidth={1.5} className="h-5 w-5 text-[var(--ae-text-secondary)]" aria-hidden="true" />
            <DocsCardTitle>Dedicated Game Node Compose Example</DocsCardTitle>
          </div>
          <DocsCardDescription>Host networking with local NVMe bind mount and explicit ulimits</DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent>
          <DocsCode
            lang="yaml"
            filename="docker-compose.node.yml"
            code={/* nosemgrep: javascript.lang.correctness.missing-template-string-indicator.missing-template-string-indicator */ `services:
  aelion-daemon:
    image: ghcr.io/aelion-solutions/aelion-cloud/daemon:latest
    container_name: aelion-daemon
    restart: unless-stopped
    network_mode: host
    ulimits:
      nofile:
        soft: 1048576
        hard: 1048576
    environment:
      AELION_PANEL_URL: https://panel.example.com
      AELION_DATA_DIR: /app/data
      AELION_SFTP_ENABLED: "false"
      LOG_LEVEL: info
    volumes:
      - /srv/aelion/data:/app/data`}
          />
        </DocsCardContent>
      </DocsCard>

      <DocsCard className="bg-[var(--ae-bg-elevated)]">
        <DocsCardContent className="pt-5">
          <div className="flex items-center justify-between gap-4">
            <div className="flex items-center gap-3">
              <HardDrive strokeWidth={1.5} className="h-5 w-5 text-[var(--ae-text-secondary)]" aria-hidden="true" />
              <div>
                <p className="font-medium text-[var(--ae-text-primary)]">Full Docker Compose deployment</p>
                <p className="text-sm text-[var(--ae-text-secondary)]">Compose stacks, GHCR tags, and first-run setup tokens.</p>
              </div>
            </div>
            <Link
              href="/docs/deployment/docker"
              className="inline-flex items-center gap-1 text-sm text-[var(--ae-text-secondary)] transition-[color] duration-[var(--ae-duration-fast)] ease-[var(--ae-ease)] hover:text-[var(--ae-text-primary)]"
            >
              Docker deployment <ArrowRight strokeWidth={1.5} className="h-4 w-4" aria-hidden="true" />
            </Link>
          </div>
        </DocsCardContent>
      </DocsCard>
    </div>
  )
}
