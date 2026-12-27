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
import Link from 'next/link'
import {
  Activity,
  ArrowRight,
  Cpu,
  HardDrive,
  KeyRound,
  Plus,
  Server,
  Settings,
  Settings2,
  Shield,
} from 'lucide-react'

export const metadata: Metadata = {
  title: 'Nodes - Aelion Cloud',
  description: 'Multi-node daemon architecture, MemAvailable reporting, booked capacity, cordon/drain, and migration',
}

const NODE_STATES = [
  { state: 'Online', tone: 'live' as const, scope: 'Live session', meaning: 'Authenticated Connect-RPC session active; eligible for placements unless cordoned.' },
  { state: 'Offline', tone: 'fault' as const, scope: 'Live session', meaning: 'No active daemon session or heartbeat timeout exceeded.' },
  { state: 'Maintenance / Error', tone: 'warn' as const, scope: 'Persisted', meaning: 'Operator-set or fault state retained across reconnects until cleared.' },
  { state: 'Pending Registration', tone: 'neutral' as const, scope: 'Auth state', meaning: 'Node record created; waiting for one-time JWT registration exchange.' },
  { state: 'Key Rotation Due', tone: 'warn' as const, scope: 'Auth state', meaning: 'Node RSA keypair passed the 90-day rotation window; run daemonctl rotate-keys.' },
] as const

const DRAIN_PHASES = [
  { phase: 'idle', action: 'Normal scheduling; new placements permitted.' },
  { phase: 'cordoned', action: 'Node marked unschedulable (NODE_DRAINING); running servers stay untouched.' },
  { phase: 'draining', action: 'Group-managed servers surge onto healthy peers, players evacuate, and evacuated instances are removed.' },
  { phase: 'blocked', action: 'Stateful standalone servers remain active on the node while stopStandalone is false.' },
  { phase: 'drained', action: 'Zero active servers remain; safe for OS reboots, kernel updates, or daemon replacement.' },
] as const

export default function NodesOverviewPage() {
  return (
    <div className="space-y-8">
      <div>
        <div className="mb-2 flex items-center gap-3">
          <Server strokeWidth={1.5} className="h-8 w-8 text-[var(--ae-text-secondary)]" aria-hidden="true" />
          <h1 className="text-3xl font-medium text-[var(--ae-text-primary)]">Nodes</h1>
        </div>
        <p className="text-[var(--ae-text-secondary)]">
          Multi-node fleet architecture, RSA mutual authentication, Linux memory accounting, maintenance drains, and host migration.
        </p>
      </div>

      {/* Navigation Cards */}
      <div className="grid gap-4 md:grid-cols-3">
        {[
          {
            href: '/docs/nodes/setup',
            icon: Plus,
            title: 'Node Setup & Auth',
            desc: 'Registration tokens, RSA key exchange, revocation, and machine migration.',
          },
          {
            href: '/docs/nodes/daemon',
            icon: Settings,
            title: 'Daemon Reference',
            desc: 'aelion-daemon architecture, systemd unit, daemonctl CLI, and env vars.',
          },
          {
            href: '/docs/nodes/remote-config',
            icon: Settings2,
            title: 'Remote Configuration',
            desc: 'Slide-over drawer for Resources, Snapshots, Performance, and Features.',
          },
        ].map((item) => (
          <Link key={item.href} href={item.href} className="group block">
            <DocsCard className="h-full transition-[color,background-color,border-color] duration-[var(--ae-duration-fast)] ease-[var(--ae-ease)] hover:border-[var(--ae-border-control)]">
              <DocsCardHeader>
                <div className="flex items-center justify-between">
                  <item.icon strokeWidth={1.5} className="h-5 w-5 text-[var(--ae-text-secondary)]" aria-hidden="true" />
                  <ArrowRight
                    strokeWidth={1.5}
                    className="h-4 w-4 text-[var(--ae-text-muted)] transition-[color] duration-[var(--ae-duration-fast)] ease-[var(--ae-ease)] group-hover:text-[var(--ae-text-primary)]"
                    aria-hidden="true"
                  />
                </div>
                <DocsCardTitle>{item.title}</DocsCardTitle>
                <DocsCardDescription>{item.desc}</DocsCardDescription>
              </DocsCardHeader>
            </DocsCard>
          </Link>
        ))}
      </div>

      {/* Architecture & Security Model */}
      <DocsCard>
        <DocsCardHeader>
          <div className="flex items-center gap-2">
            <Shield strokeWidth={1.5} className="h-5 w-5 text-[var(--ae-status-live)]" aria-hidden="true" />
            <DocsCardTitle>Outbound Connect-RPC and RSA Authentication</DocsCardTitle>
          </div>
          <DocsCardDescription>Nodes initiate outbound HTTP/2 connections to the panel with zero inbound control ports</DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent className="space-y-3 text-sm text-[var(--ae-text-secondary)]">
          <p>
            Each node runs <code className="text-[var(--ae-text-primary)]">aelion-daemon</code>, which dials the panel&apos;s{' '}
            <code className="text-[var(--ae-text-primary)]">/rpc</code> endpoint over HTTP/2 and maintains a bidirectional Connect-RPC session for
            commands, heartbeats, hardware telemetry, and console streams.
          </p>
          <ul className="list-disc space-y-1.5 pl-5">
            <li>
              Registration exchanges a single-use HS256 JWT token for an RSA-4096 keypair generated on the node (the panel enforces RSA &gt;= 2048-bit PKIX PEM and rejects duplicate key fingerprints across nodes).
            </li>
            <li>
              Every session reconnect performs mutual RSA challenge-response authentication without static shared passwords.
            </li>
            <li>
              Revoking a node immediately invalidates its stored keypair and disconnects its active RPC session.
            </li>
          </ul>
        </DocsCardContent>
      </DocsCard>

      {/* MemAvailable & Booked Capacity */}
      <DocsCard>
        <DocsCardHeader>
          <div className="flex items-center gap-2">
            <HardDrive strokeWidth={1.5} className="h-5 w-5 text-[var(--ae-text-secondary)]" aria-hidden="true" />
            <DocsCardTitle>Memory Reporting (MemAvailable) and Booked Allocation</DocsCardTitle>
          </div>
          <DocsCardDescription>How live OS memory telemetry and placement reservations work together</DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent className="space-y-4 text-sm text-[var(--ae-text-secondary)]">
          <div className="grid gap-3 md:grid-cols-2">
            <div className="rounded-[var(--ae-radius-md)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-elevated)] p-4">
              <div className="mb-1.5 flex items-center gap-2">
                <Activity strokeWidth={1.5} className="h-4 w-4 text-[var(--ae-status-live)]" aria-hidden="true" />
                <span className="font-medium text-[var(--ae-text-primary)]">Linux /proc/meminfo MemAvailable</span>
              </div>
              <p>
                On Linux, <code className="text-[var(--ae-text-primary)]">aelion-daemon</code> reads{' '}
                <code className="text-[var(--ae-text-primary)]">MemAvailable</code> from <code className="text-[var(--ae-text-primary)]">/proc/meminfo</code>{' '}
                (falling back to <code className="text-[var(--ae-text-primary)]">MemFree + Buffers + Cached + SReclaimable</code> on older kernels), clamped to{' '}
                <code className="text-[var(--ae-text-primary)]">MemTotal</code>. Reclaimable page cache is not falsely counted as consumed RAM.
              </p>
            </div>
            <div className="rounded-[var(--ae-radius-md)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-elevated)] p-4">
              <div className="mb-1.5 flex items-center gap-2">
                <Cpu strokeWidth={1.5} className="h-4 w-4 text-[var(--ae-text-secondary)]" aria-hidden="true" />
                <span className="font-medium text-[var(--ae-text-primary)]">Booked Allocation Headroom</span>
              </div>
              <p>
                Server placement checks booked capacity against{' '}
                <code className="text-[var(--ae-text-primary)]">effectiveMaxMemory - allocatedMemoryMb</code>, where{' '}
                <code className="text-[var(--ae-text-primary)]">effectiveMaxMemory</code> is{' '}
                <code className="text-[var(--ae-text-primary)]">totalMemoryMb - reservedMemoryMb</code> (or an explicit{' '}
                <code className="text-[var(--ae-text-primary)]">maxAllocatableMemoryMb</code> cap). Auto-placement picks the healthy node with the largest booked memory headroom, breaking ties by booked CPU cores.
              </p>
            </div>
          </div>

          <DocsAlert tone="neutral">
            <HardDrive strokeWidth={1.5} aria-hidden="true" />
            <DocsAlertTitle>Overallocation controls</DocsAlertTitle>
            <DocsAlertDescription>
              By default, the panel rejects server creations that exceed a node&apos;s booked memory or CPU ceiling.
              You can enable <code className="text-[var(--ae-text-primary)]">allowMemoryOverallocation</code> or{' '}
              <code className="text-[var(--ae-text-primary)]">allowCpuOverallocation</code> per node for dev/oversubscribed hosts, while reserving OS headroom via{' '}
              <code className="text-[var(--ae-text-primary)]">reservedMemoryMb</code> and <code className="text-[var(--ae-text-primary)]">reservedDiskMb</code>.
            </DocsAlertDescription>
          </DocsAlert>
        </DocsCardContent>
      </DocsCard>

      {/* Node Status Table */}
      <DocsCard>
        <DocsCardHeader>
          <DocsCardTitle>Node States</DocsCardTitle>
        </DocsCardHeader>
        <DocsCardContent>
          <DocsTable>
            <DocsTableHeader>
              <DocsTableRow>
                <DocsTableHead>State</DocsTableHead>
                <DocsTableHead>Source</DocsTableHead>
                <DocsTableHead>Meaning</DocsTableHead>
              </DocsTableRow>
            </DocsTableHeader>
            <DocsTableBody>
              {NODE_STATES.map((item) => (
                <DocsTableRow key={item.state}>
                  <DocsTableCell><Tag tone={item.tone}>{item.state}</Tag></DocsTableCell>
                  <DocsTableCell className="text-xs text-[var(--ae-text-muted)]">{item.scope}</DocsTableCell>
                  <DocsTableCell>{item.meaning}</DocsTableCell>
                </DocsTableRow>
              ))}
            </DocsTableBody>
          </DocsTable>
        </DocsCardContent>
      </DocsCard>

      {/* Cordon, Drain, and Machine Migration */}
      <DocsCard>
        <DocsCardHeader>
          <div className="flex items-center gap-2">
            <KeyRound strokeWidth={1.5} className="h-5 w-5 text-[var(--ae-status-warn)]" aria-hidden="true" />
            <DocsCardTitle>Cordon, Maintenance Drain, and Machine Migration</DocsCardTitle>
          </div>
          <DocsCardDescription>Zero-surprise node evacuation and hardware replacement workflows</DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent className="space-y-4">
          <div className="grid gap-3 md:grid-cols-3 text-sm">
            <div className="rounded-[var(--ae-radius-md)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-elevated)] p-3.5">
              <p className="mb-1 font-medium text-[var(--ae-text-primary)]">Cordon</p>
              <p className="text-xs text-[var(--ae-text-secondary)]">
                <code className="text-[var(--ae-text-primary)]">POST /api/nodes/:id/cordon</code> blocks new placements while existing servers continue running uninterrupted.
              </p>
            </div>
            <div className="rounded-[var(--ae-radius-md)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-elevated)] p-3.5">
              <p className="mb-1 font-medium text-[var(--ae-text-primary)]">Drain (Evacuate)</p>
              <p className="text-xs text-[var(--ae-text-secondary)]">
                <code className="text-[var(--ae-text-primary)]">POST /api/nodes/:id/drain</code> cordons the node, surges group replacements on healthy nodes, evacuates players within{' '}
                <code className="text-[var(--ae-text-primary)]">graceTimeoutSeconds</code> (5–600s, default 60s), and preserves stateful standalone servers unless{' '}
                <code className="text-[var(--ae-text-primary)]">stopStandalone: true</code> is set (worlds are never deleted).
              </p>
            </div>
            <div className="rounded-[var(--ae-radius-md)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-elevated)] p-3.5">
              <p className="mb-1 font-medium text-[var(--ae-text-primary)]">Machine Migration</p>
              <p className="text-xs text-[var(--ae-text-secondary)]">
                <code className="text-[var(--ae-text-primary)]">POST /api/nodes/:id/migrate</code> disconnects the old host, generates a new backend RSA keypair, and issues a fresh registration token (default 24h) to bind the node record to replacement hardware.
              </p>
            </div>
          </div>

          <DocsTable>
            <DocsTableHeader>
              <DocsTableRow>
                <DocsTableHead>Drain Phase</DocsTableHead>
                <DocsTableHead>Behavior (GET /api/nodes/:id/drain-status)</DocsTableHead>
              </DocsTableRow>
            </DocsTableHeader>
            <DocsTableBody>
              {DRAIN_PHASES.map((row) => (
                <DocsTableRow key={row.phase}>
                  <DocsTableCell className="font-mono text-xs text-[var(--ae-text-primary)]">{row.phase}</DocsTableCell>
                  <DocsTableCell>{row.action}</DocsTableCell>
                </DocsTableRow>
              ))}
            </DocsTableBody>
          </DocsTable>

          <p className="text-xs text-[var(--ae-text-muted)]">
            Resume scheduling after maintenance with <code className="text-[var(--ae-text-primary)]">POST /api/nodes/:id/drain/stop</code> or the Undrain action on the node detail banner.
          </p>
        </DocsCardContent>
      </DocsCard>
    </div>
  )
}
