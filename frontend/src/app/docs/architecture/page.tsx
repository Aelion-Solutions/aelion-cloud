import {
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
import Link from 'next/link'
import {
  ArrowRight,
  Cpu,
  Database,
  FileKey,
  Layers,
  Network,
  Puzzle,
  Server,
  Shield,
} from 'lucide-react'

export const metadata: Metadata = {
  title: 'Architecture - Aelion Cloud',
  description: 'How aelion-panel, aelion-daemon (AEmon), PostgreSQL, Redis, HA leader locks, and AelionAero fit together.',
}

const coreComponents = [
  {
    icon: Server,
    title: 'aelion-panel (Control Plane)',
    badge: 'Go + Embedded Next.js 16',
    summary:
      'Single Go binary serving the embedded Aelion Vantage static UI, REST /api, and ConnectRPC /rpc on one listener (80/443 in production, 8080 in dev). Also mounts optional /mcp (Model Context Protocol) and /metrics (Prometheus) endpoints when enabled.',
  },
  {
    icon: Cpu,
    title: 'aelion-daemon / AEmon (Node Agent)',
    badge: 'Outbound /rpc + SFTP',
    summary:
      'Lightweight Go agent installed on each game host (bare-metal systemd or container). Opens an outbound ConnectRPC session to the panel /rpc endpoint, manages local Minecraft Java processes, syncs templates and snapshots, runs an optional ACL-scoped SFTP server (:2222), and reports systemd sd_notify readiness and watchdog heartbeats.',
  },
  {
    icon: Database,
    title: 'PostgreSQL + River',
    badge: 'Required state & jobs',
    summary:
      'Stores users, RBAC roles, nodes, servers, groups, templates, schedules, and audit logs. Background jobs run on River inside PostgreSQL with no external message broker.',
  },
  {
    icon: Layers,
    title: 'Redis',
    badge: 'Required runtime & HA',
    summary:
      'Backs API rate limiting, session and 2FA pending tokens, action throttling, idempotency caches, and distributed leader-election leases for multi-panel high availability.',
  },
  {
    icon: Puzzle,
    title: 'AelionAero Bridge',
    badge: 'Proxy & Server Plugin',
    summary:
      'Companion plugin deployed into Velocity/BungeeCord proxies and backend servers (plugins/aelionaero/ or plugins/AelionAero/). Identity (aero.ae) and config are injected automatically to sync proxy server lists, stream player telemetry, and coordinate graceful player drains.',
  },
] as const

const haLocks = [
  ['autoscaler', '45s', 'Evaluates Server Group scaling policies and provisions or drains instances.'],
  ['reconciliation', '60s', 'Reconciles desired server and template state across connected nodes.'],
  ['schedules', '45s', 'Triggers recurring cron tasks (restarts, commands, backups).'],
  ['plugin-update-checker', '120s', 'Checks configured plugin sources for newer releases.'],
  ['metrics-collector', '90s', 'Aggregates fleet and server telemetry series.'],
  ['backup-scheduler', '90s', 'Runs scheduled snapshots and offsite S3 uploads.'],
  ['console-log-pruner', '90s', 'Enforces retention limits on persisted console logs.'],
] as const

const terminology = [
  ['Panel (aelion-panel)', 'Control plane binary serving the Vantage web UI, REST /api, ConnectRPC /rpc, /mcp, and /metrics.'],
  ['AEmon (aelion-daemon)', 'Node agent installed on each host that runs Minecraft servers and manages local files.'],
  ['Node', 'Physical or virtual machine running AEmon and hosting Minecraft server directories.'],
  ['Server', 'An individual Minecraft server or proxy instance (Vanilla, Paper, Velocity, BungeeCord, or custom JAR).'],
  ['Template', 'Versioned bundle of server files, configs, plugins, and startup settings synced to nodes.'],
  ['Server Group', 'Logical fleet of servers sharing access rules, template rollouts, and optional auto-scaling.'],
  ['AelionAero', 'Bridge plugin connecting Minecraft proxies and game servers to the panel control plane.'],
] as const

export default function ArchitecturePage() {
  return (
    <div className="flex flex-col gap-8">
      <header className="flex items-start gap-3">
        <div
          className="flex h-11 w-11 shrink-0 items-center justify-center rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-elevated)] text-[var(--ae-text-secondary)]"
          aria-hidden="true"
        >
          <Network size={20} strokeWidth={1.5} />
        </div>
        <div className="flex min-w-0 flex-col gap-1">
          <h1 className="text-[1.5rem] font-medium leading-tight tracking-[-0.015em] text-[var(--ae-text-primary)]">
            System Architecture
          </h1>
          <p className="text-[0.875rem] leading-relaxed text-[var(--ae-text-secondary)]">
            Aelion Cloud separates the central control plane from game hosts so you can manage multiple nodes without exposing daemon APIs to the internet.
          </p>
        </div>
      </header>

      <DocsCard>
        <DocsCardHeader>
          <DocsCardTitle>Core Components</DocsCardTitle>
          <DocsCardDescription>What runs on the control plane versus each game node.</DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent className="space-y-3">
          {coreComponents.map((item) => {
            const Icon = item.icon
            return (
              <div
                key={item.title}
                className="rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-elevated)] p-4"
              >
                <div className="mb-1.5 flex flex-wrap items-center gap-2">
                  <Icon size={16} strokeWidth={1.5} aria-hidden="true" className="text-[var(--ae-text-secondary)]" />
                  <h3 className="text-[0.9375rem] font-medium text-[var(--ae-text-primary)]">
                    {item.title}
                  </h3>
                  <Tag tone="neutral">{item.badge}</Tag>
                </div>
                <p className="text-[0.8125rem] leading-relaxed text-[var(--ae-text-secondary)]">
                  {item.summary}
                </p>
              </div>
            )
          })}
        </DocsCardContent>
      </DocsCard>

      <DocsCard>
        <DocsCardHeader>
          <div className="flex items-center gap-2">
            <Network size={18} strokeWidth={1.5} aria-hidden="true" className="text-[var(--ae-text-secondary)]" />
            <DocsCardTitle>Communication Flow</DocsCardTitle>
          </div>
          <DocsCardDescription>
            REST for CRUD, ConnectRPC for realtime streams and daemon sessions.
          </DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent className="space-y-4">
          <div className="flex flex-wrap items-center gap-2 text-[0.8125rem]">
            <Tag tone="live">Browser / aecli / MCP</Tag>
            <ArrowRight size={14} strokeWidth={1.5} aria-hidden="true" className="text-[var(--ae-text-muted)]" />
            <Tag tone="accent">aelion-panel (:80 / :443)</Tag>
            <ArrowRight size={14} strokeWidth={1.5} aria-hidden="true" className="text-[var(--ae-text-muted)]" />
            <Tag tone="warn">aelion-daemon (outbound /rpc)</Tag>
          </div>
          <ul className="space-y-2 text-[0.875rem] text-[var(--ae-text-secondary)]">
            <li>
              <strong className="font-medium text-[var(--ae-text-primary)]">Control plane traffic:</strong>{' '}
              The embedded Vantage UI, <code className="font-mono text-[var(--ae-text-primary)]">aecli</code>, and external integrations call REST endpoints under <code className="font-mono text-[var(--ae-text-primary)]">/api</code>.
            </li>
            <li>
              <strong className="font-medium text-[var(--ae-text-primary)]">Realtime console &amp; events:</strong>{' '}
              Browser live console and fleet status updates stream over ConnectRPC under <code className="font-mono text-[var(--ae-text-primary)]">/rpc</code>.
            </li>
            <li>
              <strong className="font-medium text-[var(--ae-text-primary)]">Daemon sessions:</strong>{' '}
              AEmon dials outbound to the panel <code className="font-mono text-[var(--ae-text-primary)]">/rpc</code> endpoint. Nodes do not need an inbound management port, which simplifies NAT and firewall rules.
            </li>
            <li>
              <strong className="font-medium text-[var(--ae-text-primary)]">Optional panel endpoints:</strong>{' '}
              Set <code className="font-mono text-[var(--ae-text-primary)]">METRICS_PROMETHEUS_ENABLED=true</code> to expose <code className="font-mono text-[var(--ae-text-primary)]">/metrics</code>, or <code className="font-mono text-[var(--ae-text-primary)]">MCP_ENABLED=true</code> to mount <code className="font-mono text-[var(--ae-text-primary)]">/mcp</code> (read-only unless <code className="font-mono text-[var(--ae-text-primary)]">MCP_ALLOW_MUTATIONS=true</code>).
            </li>
            <li>
              <strong className="font-medium text-[var(--ae-text-primary)]">Player traffic:</strong>{' '}
              Minecraft clients connect directly to game or proxy ports (<code className="font-mono text-[var(--ae-text-primary)]">25565+</code>) on daemon nodes, never through the panel.
            </li>
          </ul>
        </DocsCardContent>
      </DocsCard>

      <DocsCard>
        <DocsCardHeader>
          <div className="flex items-center gap-2">
            <FileKey size={18} strokeWidth={1.5} aria-hidden="true" className="text-[var(--ae-text-secondary)]" />
            <DocsCardTitle>Node Identity &amp; Isolation</DocsCardTitle>
          </div>
          <DocsCardDescription>How nodes register and keep credentials protected.</DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent className="space-y-3 text-[0.875rem] leading-relaxed text-[var(--ae-text-secondary)]">
          <p>
            Each node enrolls with a one-time registration token generated in the panel. During registration, the panel and daemon exchange RSA key material so every subsequent ConnectRPC session is cryptographically authenticated.
          </p>
          <p>
            The panel encrypts node private keys at rest using its master secret (unlocked at startup and backed by the first-login recovery key). On the node, credentials live in managed <code className="rounded-[var(--ae-radius-xs)] bg-[var(--ae-bg-elevated)] px-1.5 py-0.5 font-mono text-[var(--ae-text-primary)]">.ae</code> files under the daemon data directory (<code className="rounded-[var(--ae-radius-xs)] bg-[var(--ae-bg-elevated)] px-1.5 py-0.5 font-mono text-[var(--ae-text-primary)]">/var/lib/aelion/daemon</code> on Linux services) and can be rotated with <code className="rounded-[var(--ae-radius-xs)] bg-[var(--ae-bg-elevated)] px-1.5 py-0.5 font-mono text-[var(--ae-text-primary)]">aelion-daemon rotate-keys</code>.
          </p>
        </DocsCardContent>
      </DocsCard>

      <DocsCard>
        <DocsCardHeader>
          <div className="flex items-center gap-2">
            <Shield size={18} strokeWidth={1.5} aria-hidden="true" className="text-[var(--ae-text-secondary)]" />
            <DocsCardTitle>Multi-Panel High Availability (HA)</DocsCardTitle>
          </div>
          <DocsCardDescription>
            Redis-backed distributed leader leases for running multiple stateless panel replicas.
          </DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent className="space-y-4">
          <p className="text-[0.875rem] leading-relaxed text-[var(--ae-text-secondary)]">
            Run two or more <code className="rounded-[var(--ae-radius-xs)] bg-[var(--ae-bg-elevated)] px-1.5 py-0.5 font-mono text-[var(--ae-text-primary)]">aelion-panel</code> replicas behind a load balancer sharing PostgreSQL and Redis. Seven singleton background loops acquire auto-renewed Redis leases (<code className="rounded-[var(--ae-radius-xs)] bg-[var(--ae-bg-elevated)] px-1.5 py-0.5 font-mono text-[var(--ae-text-primary)]">aelion:ha:leader:*</code>) so only one replica executes each loop at a time.
          </p>

          <DocsTable>
            <DocsTableHeader>
              <DocsTableRow>
                <DocsTableHead>Leader Lock</DocsTableHead>
                <DocsTableHead>Lease TTL</DocsTableHead>
                <DocsTableHead>Responsibility</DocsTableHead>
              </DocsTableRow>
            </DocsTableHeader>
            <DocsTableBody>
              {haLocks.map(([lock, ttl, role]) => (
                <DocsTableRow key={lock}>
                  <DocsTableCell className="font-mono text-[var(--ae-text-primary)]">
                    {lock}
                  </DocsTableCell>
                  <DocsTableCell className="font-mono">{ttl}</DocsTableCell>
                  <DocsTableCell>{role}</DocsTableCell>
                </DocsTableRow>
              ))}
            </DocsTableBody>
          </DocsTable>

          <p className="text-[0.8125rem] text-[var(--ae-text-secondary)]">
            Inspect active lock ownership and replica identity in{' '}
            <strong className="font-medium text-[var(--ae-text-primary)]">Admin → Overview</strong> or via{' '}
            <code className="rounded-[var(--ae-radius-xs)] bg-[var(--ae-bg-elevated)] px-1.5 py-0.5 font-mono text-[var(--ae-text-primary)]">
              GET /api/system/health
            </code>
            . Single-panel installations fall back to local execution automatically. See{' '}
            <Link href="/docs/observability" className="text-[var(--ae-text-primary)] underline underline-offset-2">
              Observability
            </Link>{' '}
            for health and metrics setup.
          </p>
        </DocsCardContent>
      </DocsCard>

      <DocsCard>
        <DocsCardHeader>
          <DocsCardTitle>Terminology</DocsCardTitle>
        </DocsCardHeader>
        <DocsCardContent>
          <DocsTable>
            <DocsTableHeader>
              <DocsTableRow>
                <DocsTableHead>Term</DocsTableHead>
                <DocsTableHead>Meaning</DocsTableHead>
              </DocsTableRow>
            </DocsTableHeader>
            <DocsTableBody>
              {terminology.map(([term, desc]) => (
                <DocsTableRow key={term}>
                  <DocsTableCell className="font-medium text-[var(--ae-text-primary)]">
                    {term}
                  </DocsTableCell>
                  <DocsTableCell>{desc}</DocsTableCell>
                </DocsTableRow>
              ))}
            </DocsTableBody>
          </DocsTable>
        </DocsCardContent>
      </DocsCard>
    </div>
  )
}
