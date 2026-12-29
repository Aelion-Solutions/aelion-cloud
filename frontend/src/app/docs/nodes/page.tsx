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
  { phase: 'draining', action: 'Each group server is replaced on another node first. Once the replacement has started, players are moved and the old server is removed. Up to four servers are handled at a time.' },
  { phase: 'blocked', action: 'Standalone servers still run on the node, or a group server could not be replaced after three attempts. The status says which one and why.' },
  { phase: 'drained', action: 'Zero active servers remain; stopped standalone servers may stay. Safe for OS reboots, kernel updates, or daemon replacement.' },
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
          <DocsCardTitle>How Nodes Connect</DocsCardTitle>
        </DocsCardHeader>
        <DocsCardContent className="space-y-3 text-sm text-[var(--ae-text-secondary)]">
          <p>
            Each node runs <code className="text-[var(--ae-text-primary)]">aelion-daemon</code>, which connects outbound to the panel. Nodes need no inbound
            control port. <Link href="/docs/nodes/setup" className="text-[var(--ae-text-primary)] underline underline-offset-2">Node Setup</Link>{' '}
            covers registration, keys, and moving a node to another machine.
          </p>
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
            <DocsCardTitle>Cordon and Maintenance Drain</DocsCardTitle>
          </div>
          <DocsCardDescription>Empty a node before maintenance</DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent className="space-y-4">
          <div className="grid gap-3 md:grid-cols-2 text-sm">
            <div className="rounded-[var(--ae-radius-md)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-elevated)] p-3.5">
              <p className="mb-1 font-medium text-[var(--ae-text-primary)]">Cordon</p>
              <p className="text-xs text-[var(--ae-text-secondary)]">
                <code className="text-[var(--ae-text-primary)]">POST /api/nodes/:id/cordon</code> blocks new placements while existing servers continue running uninterrupted.
              </p>
            </div>
            <div className="rounded-[var(--ae-radius-md)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-elevated)] p-3.5">
              <p className="mb-1 font-medium text-[var(--ae-text-primary)]">Drain (Evacuate)</p>
              <p className="text-xs text-[var(--ae-text-secondary)]">
                <code className="text-[var(--ae-text-primary)]">POST /api/nodes/:id/drain</code> cordons the node, surges group replacements on healthy nodes, gives players on each server time to move, up to{' '}
                <code className="text-[var(--ae-text-primary)]">graceTimeoutSeconds</code> (5–600s, default 60s), and preserves stateful standalone servers unless{' '}
                <code className="text-[var(--ae-text-primary)]">stopStandalone: true</code> is set (worlds are never deleted).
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
            While no other node has room, the drain waits and group servers keep running. A running drain continues after a panel restart. Resume scheduling after maintenance with <code className="text-[var(--ae-text-primary)]">POST /api/nodes/:id/drain/stop</code> or the Undrain action on the node detail banner.
          </p>
        </DocsCardContent>
      </DocsCard>
    </div>
  )
}
