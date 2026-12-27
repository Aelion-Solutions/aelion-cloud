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
import {
  ArrowRight,
  Cpu,
  Gauge,
  HardDrive,
  Puzzle,
  Save,
  Send,
  Settings2,
  Wifi,
} from 'lucide-react'

export const metadata: Metadata = {
  title: 'Node Remote Configuration - Aelion Cloud',
  description: 'Configure daemon Resources, Snapshots, Performance, and Features from the NodeRemoteConfig slide-over drawer',
}

const RESOURCES_FIELDS = [
  { field: 'CPU Warning', range: '50–99%', defaultValue: '80%', notes: 'Triggers node resource warning alerts above this CPU utilization.' },
  { field: 'Memory Warning', range: '50–99%', defaultValue: '85%', notes: 'Triggers warning alerts based on reported memory pressure.' },
  { field: 'Disk Warning', range: '50–99%', defaultValue: '90%', notes: 'Triggers warning alerts when node storage usage crosses threshold.' },
  { field: 'Auto-detect Java', range: 'Boolean', defaultValue: 'Enabled', notes: 'Discovers installed JDK runtimes on the node automatically.' },
  { field: 'Preferred Java Version', range: '8–25 (optional)', defaultValue: 'Empty', notes: 'Pins a preferred major JDK version when multiple runtimes exist.' },
] as const

const SNAPSHOTS_FIELDS = [
  { field: 'Auto Snapshot', range: 'Boolean', defaultValue: 'Disabled', notes: 'Enables scheduled local snapshots on the node.' },
  { field: 'Snapshot Interval', range: '1–168 hours', defaultValue: '24 hours', notes: 'Editable when Auto Snapshot is enabled (stored in ms).' },
  { field: 'Max Snapshots to Keep', range: '1–50', defaultValue: '5', notes: 'Oldest local snapshots are pruned beyond this retention count.' },
  { field: 'Compress Snapshots', range: 'Boolean', defaultValue: 'Enabled', notes: 'Applies gzip compression to reduce local disk footprint.' },
] as const

const PERFORMANCE_FIELDS = [
  { field: 'Heartbeat Interval', range: '5–120 seconds', defaultValue: '30 s', notes: 'Cadence for daemon status and telemetry heartbeats.' },
  { field: 'Heartbeat Timeout', range: '30–300 seconds', defaultValue: '90 s', notes: 'Panel marks the node offline if no heartbeat arrives within this window.' },
  { field: 'Console Buffer Size', range: '100–10000 lines', defaultValue: '1000', notes: 'In-memory console scrollback lines retained per server on the daemon.' },
  { field: 'Flush Interval', range: '50–1000 ms', defaultValue: '100 ms', notes: 'Coalescing window for outbound console line batches.' },
] as const

const FEATURES_FIELDS = [
  { field: 'Metrics Collection', range: 'Boolean', defaultValue: 'Enabled', notes: 'Collects and ships per-server and host telemetry to the panel.' },
  { field: 'Auto Update', range: 'Boolean', defaultValue: 'Disabled', notes: 'Permits automatic daemon upgrades when new signed releases ship.' },
  { field: 'Debug Mode', range: 'Boolean', defaultValue: 'Disabled', notes: 'Enables verbose daemon logging (increases disk I/O and log volume).' },
] as const

export default function NodeRemoteConfigPage() {
  return (
    <div className="space-y-8">
      <div>
        <div className="mb-2 flex items-center gap-3">
          <Settings2 strokeWidth={1.5} className="h-8 w-8 text-[var(--ae-text-secondary)]" aria-hidden="true" />
          <h1 className="text-3xl font-medium text-[var(--ae-text-primary)]">Remote Configuration</h1>
        </div>
        <p className="text-[var(--ae-text-secondary)]">
          Edit and push versioned daemon settings from the <code className="text-[var(--ae-text-primary)]">NodeRemoteConfig</code> slide-over drawer without SSH access.
        </p>
      </div>

      {/* Drawer Workflow */}
      <DocsCard>
        <DocsCardHeader>
          <DocsCardTitle>Using the Slide-Over Drawer</DocsCardTitle>
          <DocsCardDescription>Open from Nodes &rarr; node action menu or node detail page &rarr; Remote Config</DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent className="space-y-4 text-sm text-[var(--ae-text-secondary)]">
          <p>
            The drawer header shows the node&apos;s live connection status (<Tag tone="live">Connected</Tag> or{' '}
            <Tag tone="neutral">Offline</Tag>), the current monotonic config version (<Tag tone="mono">vN</Tag>),
            and the <code className="text-[var(--ae-text-primary)]">Last pushed</code> timestamp.
            Viewing requires <Tag tone="mono">nodes.read</Tag>; saving or pushing requires <Tag tone="mono">nodes.update</Tag>.
          </p>
          <div className="grid gap-3 md:grid-cols-2">
            <div className="rounded-[var(--ae-radius-md)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-elevated)] p-3.5">
              <div className="mb-1 flex items-center gap-2">
                <Save strokeWidth={1.5} className="h-4 w-4 text-[var(--ae-status-live)]" aria-hidden="true" />
                <span className="font-medium text-[var(--ae-text-primary)]">Save</span>
              </div>
              <p>
                Calls <code className="text-[var(--ae-text-primary)]">PUT /api/nodes/:id/remote-config</code>, increments the stored version in PostgreSQL, and pushes immediately if the daemon is connected.
              </p>
            </div>
            <div className="rounded-[var(--ae-radius-md)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-elevated)] p-3.5">
              <div className="mb-1 flex items-center gap-2">
                <Send strokeWidth={1.5} className="h-4 w-4 text-[var(--ae-text-secondary)]" aria-hidden="true" />
                <span className="font-medium text-[var(--ae-text-primary)]">Push Config</span>
              </div>
              <p>
                Calls <code className="text-[var(--ae-text-primary)]">POST /api/nodes/:id/remote-config/push</code> to re-deliver the saved configuration over the active Connect-RPC control channel.
              </p>
            </div>
          </div>
        </DocsCardContent>
      </DocsCard>

      {/* Tab 1: Resources */}
      <DocsCard>
        <DocsCardHeader>
          <div className="flex items-center gap-2">
            <Cpu strokeWidth={1.5} className="h-5 w-5 text-[var(--ae-text-secondary)]" aria-hidden="true" />
            <DocsCardTitle>Tab 1: Resources</DocsCardTitle>
          </div>
          <DocsCardDescription>Warning threshold sliders and Java runtime selection</DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent>
          <DocsTable>
            <DocsTableHeader>
              <DocsTableRow>
                <DocsTableHead>Setting</DocsTableHead>
                <DocsTableHead>Range / Type</DocsTableHead>
                <DocsTableHead>Default</DocsTableHead>
                <DocsTableHead>Effect</DocsTableHead>
              </DocsTableRow>
            </DocsTableHeader>
            <DocsTableBody>
              {RESOURCES_FIELDS.map((row) => (
                <DocsTableRow key={row.field}>
                  <DocsTableCell className="font-medium text-[var(--ae-text-primary)]">{row.field}</DocsTableCell>
                  <DocsTableCell className="font-mono text-xs">{row.range}</DocsTableCell>
                  <DocsTableCell className="font-mono text-xs">{row.defaultValue}</DocsTableCell>
                  <DocsTableCell>{row.notes}</DocsTableCell>
                </DocsTableRow>
              ))}
            </DocsTableBody>
          </DocsTable>
        </DocsCardContent>
      </DocsCard>

      {/* Tab 2: Snapshots */}
      <DocsCard>
        <DocsCardHeader>
          <div className="flex items-center gap-2">
            <HardDrive strokeWidth={1.5} className="h-5 w-5 text-[var(--ae-text-secondary)]" aria-hidden="true" />
            <DocsCardTitle>Tab 2: Snapshots</DocsCardTitle>
          </div>
          <DocsCardDescription>Scheduled local node snapshots, retention cap, and gzip compression</DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent>
          <DocsTable>
            <DocsTableHeader>
              <DocsTableRow>
                <DocsTableHead>Setting</DocsTableHead>
                <DocsTableHead>Range / Type</DocsTableHead>
                <DocsTableHead>Default</DocsTableHead>
                <DocsTableHead>Effect</DocsTableHead>
              </DocsTableRow>
            </DocsTableHeader>
            <DocsTableBody>
              {SNAPSHOTS_FIELDS.map((row) => (
                <DocsTableRow key={row.field}>
                  <DocsTableCell className="font-medium text-[var(--ae-text-primary)]">{row.field}</DocsTableCell>
                  <DocsTableCell className="font-mono text-xs">{row.range}</DocsTableCell>
                  <DocsTableCell className="font-mono text-xs">{row.defaultValue}</DocsTableCell>
                  <DocsTableCell>{row.notes}</DocsTableCell>
                </DocsTableRow>
              ))}
            </DocsTableBody>
          </DocsTable>
        </DocsCardContent>
      </DocsCard>

      {/* Tab 3: Performance */}
      <DocsCard>
        <DocsCardHeader>
          <div className="flex items-center gap-2">
            <Gauge strokeWidth={1.5} className="h-5 w-5 text-[var(--ae-text-secondary)]" aria-hidden="true" />
            <DocsCardTitle>Tab 3: Performance</DocsCardTitle>
          </div>
          <DocsCardDescription>Heartbeat cadence and daemon console batching</DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent>
          <DocsTable>
            <DocsTableHeader>
              <DocsTableRow>
                <DocsTableHead>Setting</DocsTableHead>
                <DocsTableHead>Range / Type</DocsTableHead>
                <DocsTableHead>Default</DocsTableHead>
                <DocsTableHead>Effect</DocsTableHead>
              </DocsTableRow>
            </DocsTableHeader>
            <DocsTableBody>
              {PERFORMANCE_FIELDS.map((row) => (
                <DocsTableRow key={row.field}>
                  <DocsTableCell className="font-medium text-[var(--ae-text-primary)]">{row.field}</DocsTableCell>
                  <DocsTableCell className="font-mono text-xs">{row.range}</DocsTableCell>
                  <DocsTableCell className="font-mono text-xs">{row.defaultValue}</DocsTableCell>
                  <DocsTableCell>{row.notes}</DocsTableCell>
                </DocsTableRow>
              ))}
            </DocsTableBody>
          </DocsTable>
        </DocsCardContent>
      </DocsCard>

      {/* Tab 4: Features */}
      <DocsCard>
        <DocsCardHeader>
          <div className="flex items-center gap-2">
            <Puzzle strokeWidth={1.5} className="h-5 w-5 text-[var(--ae-text-secondary)]" aria-hidden="true" />
            <DocsCardTitle>Tab 4: Features</DocsCardTitle>
          </div>
          <DocsCardDescription>Telemetry, automatic daemon updates, and debug logging</DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent>
          <DocsTable>
            <DocsTableHeader>
              <DocsTableRow>
                <DocsTableHead>Setting</DocsTableHead>
                <DocsTableHead>Type</DocsTableHead>
                <DocsTableHead>Default</DocsTableHead>
                <DocsTableHead>Effect</DocsTableHead>
              </DocsTableRow>
            </DocsTableHeader>
            <DocsTableBody>
              {FEATURES_FIELDS.map((row) => (
                <DocsTableRow key={row.field}>
                  <DocsTableCell className="font-medium text-[var(--ae-text-primary)]">{row.field}</DocsTableCell>
                  <DocsTableCell className="font-mono text-xs">{row.range}</DocsTableCell>
                  <DocsTableCell className="font-mono text-xs">{row.defaultValue}</DocsTableCell>
                  <DocsTableCell>{row.notes}</DocsTableCell>
                </DocsTableRow>
              ))}
            </DocsTableBody>
          </DocsTable>
        </DocsCardContent>
      </DocsCard>

      {/* Daemon Caching & API Automation */}
      <DocsCard>
        <DocsCardHeader>
          <div className="flex items-center gap-2">
            <Wifi strokeWidth={1.5} className="h-5 w-5 text-[var(--ae-text-secondary)]" aria-hidden="true" />
            <DocsCardTitle>Daemon Persistence and API Automation</DocsCardTitle>
          </div>
        </DocsCardHeader>
        <DocsCardContent className="space-y-4">
          <DocsAlert tone="neutral">
            <Wifi strokeWidth={1.5} aria-hidden="true" />
            <DocsAlertTitle>Offline persistence</DocsAlertTitle>
            <DocsAlertDescription>
              Each daemon writes received configs to <code className="text-[var(--ae-text-primary)]">/var/lib/aelion/daemon/remote-config.json</code> so settings survive daemon restarts.
              If a node is offline during Save, the panel retains the updated version in PostgreSQL and you can click{' '}
              <strong className="font-medium text-[var(--ae-text-primary)]">Push Config</strong> after it reconnects.
            </DocsAlertDescription>
          </DocsAlert>

          <DocsCode
            lang="bash"
            code={`# Read current remote config for a node
curl -H "Authorization: Bearer <TOKEN>" \\
  "https://panel.example.com/api/nodes/<node-id>/remote-config"

# Push saved configuration to a connected daemon
curl -X POST -H "Authorization: Bearer <TOKEN>" \\
  "https://panel.example.com/api/nodes/<node-id>/remote-config/push"`}
          />

          <div className="flex justify-end">
            <Link
              href="/docs/api"
              className="inline-flex items-center gap-1 text-sm text-[var(--ae-text-secondary)] transition-[color] duration-[var(--ae-duration-fast)] ease-[var(--ae-ease)] hover:text-[var(--ae-text-primary)]"
            >
              API Reference <ArrowRight strokeWidth={1.5} className="h-4 w-4" aria-hidden="true" />
            </Link>
          </div>
        </DocsCardContent>
      </DocsCard>
    </div>
  )
}
