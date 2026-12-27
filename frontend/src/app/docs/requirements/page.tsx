import {
  DocsAlert,
  DocsAlertDescription,
  DocsAlertTitle,
  DocsCard,
  DocsCardContent,
  DocsCardDescription,
  DocsCardHeader,
  DocsCardTitle,
  DocsTable,
  DocsTableBody,
  DocsTableCell,
  DocsTableHead,
  DocsTableHeader,
  DocsTableRow,
} from '@/components/docs'
import { Tag } from '@/ui'
import { Metadata } from 'next'
import { AlertTriangle, Cpu, Database, Monitor, Network, Server } from 'lucide-react'

export const metadata: Metadata = {
  title: 'System Requirements - Aelion Cloud',
  description: 'Host platforms, software versions, hardware sizing, and network ports for Aelion Cloud.',
}

const platformMatrix = [
  {
    component: 'Panel (aelion-panel)',
    linux: 'Primary (systemd service)',
    windows: 'Supported (Windows service)',
    notes: 'Single Go binary with embedded Next.js 16 static UI. Requires PostgreSQL and Redis.',
  },
  {
    component: 'Daemon (aelion-daemon)',
    linux: 'Primary (systemd service)',
    windows: 'Supported (Windows service)',
    notes: 'Lightweight Go agent per game host. Requires Java 17+ for Minecraft servers.',
  },
  {
    component: 'PostgreSQL',
    linux: 'Local or managed',
    windows: 'Local, Docker, or managed',
    notes: 'Version 14+ required. Stores panel state and River background job queues.',
  },
  {
    component: 'Redis',
    linux: 'Local or managed',
    windows: 'Docker or managed',
    notes: 'Version 6+ required. Handles rate limits, sessions, 2FA tokens, and HA locks.',
  },
  {
    component: 'Browser UI',
    linux: 'Chromium / Firefox',
    windows: 'Chromium / Firefox / Edge',
    notes: 'Any modern desktop or mobile browser (including Safari on macOS/iOS).',
  },
] as const

const softwareStack = [
  {
    software: 'PostgreSQL',
    version: '14+',
    scope: 'Panel',
    required: true,
    purpose: 'Primary database and River background job queue (RabbitMQ is not used).',
  },
  {
    software: 'Redis',
    version: '6+',
    scope: 'Panel',
    required: true,
    purpose: 'Rate limiting, session/2FA tokens, action throttling, and multi-panel HA leader locks.',
  },
  {
    software: 'Java (JDK/JRE)',
    version: '17+ (21+ recommended)',
    scope: 'Daemon nodes',
    required: true,
    purpose: 'Runs Minecraft server and proxy JVMs (Paper, Vanilla, Velocity, BungeeCord).',
  },
  {
    software: 'Go',
    version: '1.26+',
    scope: 'Source builds only',
    required: false,
    purpose: 'Builds aelion-panel and aelion-daemon from source; not needed for release binaries or Docker.',
  },
  {
    software: 'Node.js + Yarn 4',
    version: 'Node 22+ (24+ recommended)',
    scope: 'Source builds only',
    required: false,
    purpose: 'Builds @aelion/shared and static frontend assets via Corepack; not required at runtime.',
  },
  {
    software: 'Docker Engine',
    version: '24+ with Compose v2',
    scope: 'Optional',
    required: false,
    purpose: 'Containerized panel/daemon deployment or local development dependencies.',
  },
  {
    software: 'S3 / MinIO',
    version: 'S3-compatible API',
    scope: 'Optional',
    required: false,
    purpose: 'Offsite storage for server snapshot archives.',
  },
] as const

const sizingTiers = [
  {
    tier: 'Panel (minimum)',
    cpu: '1 vCPU',
    ram: '512 MB',
    storage: '2 GB SSD',
    notes: 'Small private networks or testing; co-located DB needs extra RAM.',
  },
  {
    tier: 'Panel (recommended)',
    cpu: '2+ vCPU',
    ram: '1-2 GB',
    storage: '10+ GB SSD',
    notes: 'Dedicated panel host with backed-up PostgreSQL, Redis, and HTTPS proxy.',
  },
  {
    tier: 'Panel (HA cluster)',
    cpu: '2+ vCPU per replica',
    ram: '2 GB per replica',
    storage: 'Shared Postgres + Redis',
    notes: '2+ stateless aelion-panel replicas behind a load balancer.',
  },
  {
    tier: 'Daemon node (AEmon)',
    cpu: '2+ cores + JVM headroom',
    ram: '100 MB agent + server RAM',
    storage: 'NVMe SSD for worlds & snapshots',
    notes: 'Node sizing is driven by Minecraft JVM memory, world size, and snapshot retention.',
  },
] as const

const portTable = [
  {
    port: '80 / 443',
    service: 'aelion-panel (production)',
    direction: 'Inbound (browsers & daemons)',
    notes: 'Single origin for UI, REST /api, ConnectRPC /rpc, and optional /mcp or /metrics.',
  },
  {
    port: '8080',
    service: 'aelion-panel (dev)',
    direction: 'Local / LAN',
    notes: 'Default development port for yarn dev:panel.',
  },
  {
    port: '3000',
    service: 'Next.js HMR (dev)',
    direction: 'Local only',
    notes: 'Used only during yarn dev:ui; proxies /api and /rpc to :8080.',
  },
  {
    port: '2222',
    service: 'AEmon SFTP (optional)',
    direction: 'Inbound on daemon node',
    notes: 'Enabled via AELION_SFTP_ENABLED=true; customizable with AELION_SFTP_PORT.',
  },
  {
    port: '25565+',
    service: 'Minecraft servers / proxies',
    direction: 'Inbound on daemon node',
    notes: 'Direct player traffic on game hosts. AEmon itself opens no inbound RPC port.',
  },
] as const

export default function RequirementsPage() {
  return (
    <div className="flex flex-col gap-8">
      <header className="flex items-start gap-3">
        <div
          className="flex h-11 w-11 shrink-0 items-center justify-center rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-elevated)] text-[var(--ae-text-secondary)]"
          aria-hidden="true"
        >
          <Cpu size={20} strokeWidth={1.5} />
        </div>
        <div className="flex min-w-0 flex-col gap-1">
          <h1 className="text-[1.5rem] font-medium leading-tight tracking-[-0.015em] text-[var(--ae-text-primary)]">
            System Requirements
          </h1>
          <p className="text-[0.875rem] leading-relaxed text-[var(--ae-text-secondary)]">
            Supported operating systems, runtime dependencies, hardware sizing, and network ports for running Aelion Cloud.
          </p>
        </div>
      </header>

      <DocsCard>
        <DocsCardHeader>
          <div className="flex items-center gap-2">
            <Monitor size={18} strokeWidth={1.5} aria-hidden="true" className="text-[var(--ae-text-secondary)]" />
            <DocsCardTitle>Supported Platforms</DocsCardTitle>
          </div>
          <DocsCardDescription>
            Linux x86_64 and arm64 with systemd are the primary production targets.
          </DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent className="space-y-4">
          <DocsTable>
            <DocsTableHeader>
              <DocsTableRow>
                <DocsTableHead>Component</DocsTableHead>
                <DocsTableHead>Linux</DocsTableHead>
                <DocsTableHead>Windows</DocsTableHead>
                <DocsTableHead>Notes</DocsTableHead>
              </DocsTableRow>
            </DocsTableHeader>
            <DocsTableBody>
              {platformMatrix.map((row) => (
                <DocsTableRow key={row.component}>
                  <DocsTableCell className="font-medium text-[var(--ae-text-primary)]">
                    {row.component}
                  </DocsTableCell>
                  <DocsTableCell>{row.linux}</DocsTableCell>
                  <DocsTableCell>{row.windows}</DocsTableCell>
                  <DocsTableCell>{row.notes}</DocsTableCell>
                </DocsTableRow>
              ))}
            </DocsTableBody>
          </DocsTable>

          <DocsAlert tone="warn">
            <AlertTriangle size={16} strokeWidth={1.5} aria-hidden="true" />
            <DocsAlertTitle>Host OS support</DocsAlertTitle>
            <DocsAlertDescription>
              macOS is not a supported host OS for running the panel or daemon. You can access the web dashboard and run <code className="font-mono text-[var(--ae-text-primary)]">aecli</code> from macOS, Linux, or Windows clients.
            </DocsAlertDescription>
          </DocsAlert>
        </DocsCardContent>
      </DocsCard>

      <DocsCard>
        <DocsCardHeader>
          <div className="flex items-center gap-2">
            <Database size={18} strokeWidth={1.5} aria-hidden="true" className="text-[var(--ae-text-secondary)]" />
            <DocsCardTitle>Software Dependencies</DocsCardTitle>
          </div>
          <DocsCardDescription>
            Required runtime services versus optional build or storage tools.
          </DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent>
          <DocsTable>
            <DocsTableHeader>
              <DocsTableRow>
                <DocsTableHead>Software</DocsTableHead>
                <DocsTableHead>Version</DocsTableHead>
                <DocsTableHead>Where</DocsTableHead>
                <DocsTableHead>Status</DocsTableHead>
                <DocsTableHead>Role</DocsTableHead>
              </DocsTableRow>
            </DocsTableHeader>
            <DocsTableBody>
              {softwareStack.map((item) => (
                <DocsTableRow key={item.software}>
                  <DocsTableCell className="font-medium text-[var(--ae-text-primary)]">
                    {item.software}
                  </DocsTableCell>
                  <DocsTableCell className="font-mono text-[var(--ae-text-primary)]">
                    {item.version}
                  </DocsTableCell>
                  <DocsTableCell>{item.scope}</DocsTableCell>
                  <DocsTableCell>
                    <Tag tone={item.required ? 'live' : 'neutral'}>
                      {item.required ? 'Required' : 'Optional'}
                    </Tag>
                  </DocsTableCell>
                  <DocsTableCell>{item.purpose}</DocsTableCell>
                </DocsTableRow>
              ))}
            </DocsTableBody>
          </DocsTable>
        </DocsCardContent>
      </DocsCard>

      <DocsCard>
        <DocsCardHeader>
          <div className="flex items-center gap-2">
            <Server size={18} strokeWidth={1.5} aria-hidden="true" className="text-[var(--ae-text-secondary)]" />
            <DocsCardTitle>Hardware Sizing</DocsCardTitle>
          </div>
          <DocsCardDescription>
            Baseline compute and memory recommendations for panel and node hosts.
          </DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent>
          <DocsTable>
            <DocsTableHeader>
              <DocsTableRow>
                <DocsTableHead>Tier</DocsTableHead>
                <DocsTableHead>CPU</DocsTableHead>
                <DocsTableHead>Memory</DocsTableHead>
                <DocsTableHead>Storage</DocsTableHead>
                <DocsTableHead>Notes</DocsTableHead>
              </DocsTableRow>
            </DocsTableHeader>
            <DocsTableBody>
              {sizingTiers.map((row) => (
                <DocsTableRow key={row.tier}>
                  <DocsTableCell className="font-medium text-[var(--ae-text-primary)]">
                    {row.tier}
                  </DocsTableCell>
                  <DocsTableCell>{row.cpu}</DocsTableCell>
                  <DocsTableCell>{row.ram}</DocsTableCell>
                  <DocsTableCell>{row.storage}</DocsTableCell>
                  <DocsTableCell>{row.notes}</DocsTableCell>
                </DocsTableRow>
              ))}
            </DocsTableBody>
          </DocsTable>
        </DocsCardContent>
      </DocsCard>

      <DocsCard>
        <DocsCardHeader>
          <div className="flex items-center gap-2">
            <Network size={18} strokeWidth={1.5} aria-hidden="true" className="text-[var(--ae-text-secondary)]" />
            <DocsCardTitle>Network Ports</DocsCardTitle>
          </div>
          <DocsCardDescription>
            Allow these ports through host firewalls and cloud security groups as needed.
          </DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent>
          <DocsTable>
            <DocsTableHeader>
              <DocsTableRow>
                <DocsTableHead>Port</DocsTableHead>
                <DocsTableHead>Service</DocsTableHead>
                <DocsTableHead>Exposure</DocsTableHead>
                <DocsTableHead>Purpose</DocsTableHead>
              </DocsTableRow>
            </DocsTableHeader>
            <DocsTableBody>
              {portTable.map((row) => (
                <DocsTableRow key={row.port}>
                  <DocsTableCell className="font-mono text-[var(--ae-text-primary)]">
                    {row.port}
                  </DocsTableCell>
                  <DocsTableCell className="font-medium text-[var(--ae-text-primary)]">
                    {row.service}
                  </DocsTableCell>
                  <DocsTableCell>{row.direction}</DocsTableCell>
                  <DocsTableCell>{row.notes}</DocsTableCell>
                </DocsTableRow>
              ))}
            </DocsTableBody>
          </DocsTable>
        </DocsCardContent>
      </DocsCard>
    </div>
  )
}
