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
import {
  AlertTriangle,
  Cpu,
  Database,
  Gauge,
  HardDrive,
  Settings,
  Zap,
} from 'lucide-react'

export const metadata: Metadata = {
  title: 'Performance Tuning - Aelion Cloud',
  description: 'JVM G1GC/ZGC/Aikar flags, daemon telemetry buffers, PostgreSQL/Redis sizing, and template sync bandwidth',
}

const SIZING_TIERS = [
  { scale: 'Small (< 20 servers)', panel: '1 vCPU, 512 MB RAM', postgres: '1 vCPU, 1 GB RAM (shared_buffers 256 MB)', redis: '256 MB maxmemory' },
  { scale: 'Medium (20–100 servers)', panel: '2 vCPU, 1–2 GB RAM', postgres: '2 vCPU, 2–4 GB RAM (shared_buffers 1 GB)', redis: '512 MB maxmemory (allkeys-lru)' },
  { scale: 'Large (100+ servers)', panel: '2+ replicas × 2–4 vCPU, 2–4 GB RAM', postgres: '4+ vCPU, 8+ GB RAM on NVMe', redis: '1–2 GB maxmemory + AOF' },
] as const

const MEMORY_GUIDELINES = [
  { type: 'Proxy (Velocity / BungeeCord)', players: 'Any', ram: '512 MB – 2 GB' },
  { type: 'Vanilla', players: '1 – 10', ram: '2 – 4 GB' },
  { type: 'Paper / Purpur', players: '10 – 50', ram: '4 – 8 GB' },
  { type: 'Modded (Light)', players: '1 – 20', ram: '6 – 10 GB' },
  { type: 'Modded (Heavy)', players: '1 – 20', ram: '10 – 16 GB' },
] as const

const TELEMETRY_BUFFERS = [
  { param: 'CONSOLE_BUFFER_SIZE', defaultValue: '1000 lines (batch max 200)', behavior: 'In-memory ring per server on daemon; outbound RPC batches cap at 200 lines per flush.' },
  { param: 'CONSOLE_FLUSH_INTERVAL', defaultValue: '100 ms (min 10 ms)', behavior: 'Coalesces console lines into batches before sending to panel.' },
  { param: 'Stats push throttle', defaultValue: '1000 ms (min 100 ms)', behavior: 'Throttles per-server CPU/memory stats events inside telemetryBuffer.' },
  { param: 'Daemon outbound telemetry queue', defaultValue: '256 events (drop-oldest)', behavior: 'Control events (start/stop/drain) preempt telemetry; oldest telemetry drops under congestion.' },
  { param: 'Panel inbound telemetry queue', defaultValue: '2048 events per node (drop-oldest)', behavior: 'Prevents console floods from starving RPC stream reads or delaying status updates.' },
] as const

export default function PerformancePage() {
  return (
    <div className="space-y-8">
      <div>
        <div className="mb-2 flex items-center gap-3">
          <Gauge strokeWidth={1.5} className="h-8 w-8 text-[var(--ae-text-secondary)]" aria-hidden="true" />
          <h1 className="text-3xl font-medium text-[var(--ae-text-primary)]">Performance Tuning</h1>
        </div>
        <p className="text-[var(--ae-text-secondary)]">
          JVM garbage collection (G1GC, Generational ZGC, Aikar), daemon telemetry buffers, PostgreSQL/Redis sizing, and template sync bandwidth.
        </p>
      </div>

      {/* JVM Tuning */}
      <DocsCard>
        <DocsCardHeader>
          <div className="flex items-center gap-2">
            <Zap strokeWidth={1.5} className="h-5 w-5 text-[var(--ae-status-live)]" aria-hidden="true" />
            <DocsCardTitle>JVM Tuning (G1GC, Aikar, and Generational ZGC)</DocsCardTitle>
          </div>
          <DocsCardDescription>Heap sizing rules and validated JVM flags in Aelion Cloud</DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent className="space-y-4 text-sm text-[var(--ae-text-secondary)]">
          <DocsAlert tone="warn">
            <AlertTriangle strokeWidth={1.5} aria-hidden="true" />
            <DocsAlertTitle>Do not pass -Xmx or -Xms in custom JVM arguments</DocsAlertTitle>
            <DocsAlertDescription>
              The daemon injects <code className="text-[var(--ae-text-primary)]">-Xmx&lt;memory&gt;M</code> automatically from the server&apos;s allocated memory field
              (with startup <code className="text-[var(--ae-text-primary)]">-Xms</code> capped at <code className="text-[var(--ae-text-primary)]">512M</code> unless server memory is lower).
              The backend validator intentionally rejects <code className="text-[var(--ae-text-primary)]">-Xmx</code>, <code className="text-[var(--ae-text-primary)]">-Xms</code>,{' '}
              <code className="text-[var(--ae-text-primary)]">-XX:MaxRAM*</code>, <code className="text-[var(--ae-text-primary)]">-javaagent</code>, and classpath overrides in custom{' '}
              <code className="text-[var(--ae-text-primary)]">jvmArgs</code> so memory reservations stay enforced.
            </DocsAlertDescription>
          </DocsAlert>

          <div className="space-y-2">
            <div className="flex items-center gap-2">
              <Tag tone="live">4–12 GB Heaps (Java 17 / 21)</Tag>
              <span className="font-medium text-[var(--ae-text-primary)]">Aikar&apos;s G1GC Flags</span>
            </div>
            <DocsCode
              lang="text"
              filename="Paste into Server or Template JVM Arguments"
              code={`-XX:+UseG1GC -XX:+ParallelRefProcEnabled -XX:MaxGCPauseMillis=200 -XX:+UnlockExperimentalVMOptions -XX:+DisableExplicitGC -XX:+AlwaysPreTouch -XX:G1NewSizePercent=30 -XX:G1MaxNewSizePercent=40 -XX:G1HeapRegionSize=8M -XX:G1ReservePercent=20 -XX:G1HeapWastePercent=5 -XX:G1MixedGCCountTarget=4 -XX:InitiatingHeapOccupancyPercent=15 -XX:G1MixedGCLiveThresholdPercent=90 -XX:G1RSetUpdatingPauseTimePercent=5 -XX:SurvivorRatio=32 -XX:+PerfDisableSharedMem -XX:MaxTenuringThreshold=1`}
            />
            <p className="text-xs text-[var(--ae-text-muted)]">
              For heaps above 12 GB on G1GC, increase <code className="text-[var(--ae-text-primary)]">G1NewSizePercent=40</code>,{' '}
              <code className="text-[var(--ae-text-primary)]">G1MaxNewSizePercent=50</code>, <code className="text-[var(--ae-text-primary)]">G1HeapRegionSize=16M</code>,{' '}
              <code className="text-[var(--ae-text-primary)]">G1ReservePercent=15</code>, and <code className="text-[var(--ae-text-primary)]">InitiatingHeapOccupancyPercent=20</code>.
            </p>
          </div>

          <div className="space-y-2">
            <div className="flex items-center gap-2">
              <Tag tone="active">12 GB+ Heaps (Java 21 / 25)</Tag>
              <span className="font-medium text-[var(--ae-text-primary)]">Generational ZGC</span>
            </div>
            <DocsCode
              lang="text"
              filename="Low-pause Generational ZGC (Java 21+; ZGenerational is default on Java 23+)"
              code={`-XX:+UseZGC -XX:+ZGenerational -XX:+AlwaysPreTouch -XX:+DisableExplicitGC -XX:+PerfDisableSharedMem`}
            />
            <p className="text-xs text-[var(--ae-text-muted)]">
              ZGC trades ~10–15% higher CPU and memory overhead for sub-millisecond GC pauses. Leave at least 20% headroom inside the allocated heap and keep extra CPU cores available for concurrent GC threads.
            </p>
          </div>

          <DocsTable>
            <DocsTableHeader>
              <DocsTableRow>
                <DocsTableHead>Server Profile</DocsTableHead>
                <DocsTableHead>Concurrent Players</DocsTableHead>
                <DocsTableHead>Recommended Allocation</DocsTableHead>
              </DocsTableRow>
            </DocsTableHeader>
            <DocsTableBody>
              {MEMORY_GUIDELINES.map((row) => (
                <DocsTableRow key={row.type}>
                  <DocsTableCell className="font-medium text-[var(--ae-text-primary)]">{row.type}</DocsTableCell>
                  <DocsTableCell>{row.players}</DocsTableCell>
                  <DocsTableCell className="font-mono text-xs">{row.ram}</DocsTableCell>
                </DocsTableRow>
              ))}
            </DocsTableBody>
          </DocsTable>
        </DocsCardContent>
      </DocsCard>

      {/* Daemon Telemetry Buffers */}
      <DocsCard>
        <DocsCardHeader>
          <div className="flex items-center gap-2">
            <Cpu strokeWidth={1.5} className="h-5 w-5 text-[var(--ae-text-secondary)]" aria-hidden="true" />
            <DocsCardTitle>Daemon Telemetry Buffers and Backpressure</DocsCardTitle>
          </div>
          <DocsCardDescription>How aelion-daemon and aelion-panel isolate control commands from console bursts</DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent className="space-y-4">
          <DocsTable>
            <DocsTableHeader>
              <DocsTableRow>
                <DocsTableHead>Buffer / Parameter</DocsTableHead>
                <DocsTableHead>Default</DocsTableHead>
                <DocsTableHead>Behavior</DocsTableHead>
              </DocsTableRow>
            </DocsTableHeader>
            <DocsTableBody>
              {TELEMETRY_BUFFERS.map((row) => (
                <DocsTableRow key={row.param}>
                  <DocsTableCell className="font-mono text-xs text-[var(--ae-text-primary)]">{row.param}</DocsTableCell>
                  <DocsTableCell className="font-mono text-xs">{row.defaultValue}</DocsTableCell>
                  <DocsTableCell>{row.behavior}</DocsTableCell>
                </DocsTableRow>
              ))}
            </DocsTableBody>
          </DocsTable>
          <p className="text-sm text-[var(--ae-text-secondary)]">
            Adjust <code className="text-[var(--ae-text-primary)]">Console Buffer Size</code> and{' '}
            <code className="text-[var(--ae-text-primary)]">Flush Interval</code> per node in the{' '}
            <strong className="font-medium text-[var(--ae-text-primary)]">Remote Config &rarr; Performance</strong> tab.
            Increasing flush interval from 100 ms to 250–500 ms cuts RPC framing overhead on high-density nodes with chatty plugins.
          </p>
        </DocsCardContent>
      </DocsCard>

      {/* PostgreSQL and Redis Sizing */}
      <DocsCard>
        <DocsCardHeader>
          <div className="flex items-center gap-2">
            <Database strokeWidth={1.5} className="h-5 w-5 text-[var(--ae-text-secondary)]" aria-hidden="true" />
            <DocsCardTitle>Panel, PostgreSQL, and Redis Sizing</DocsCardTitle>
          </div>
          <DocsCardDescription>Control-plane capacity guidelines across fleet sizes</DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent className="space-y-4">
          <DocsTable>
            <DocsTableHeader>
              <DocsTableRow>
                <DocsTableHead>Fleet Scale</DocsTableHead>
                <DocsTableHead>aelion-panel</DocsTableHead>
                <DocsTableHead>PostgreSQL 14–18</DocsTableHead>
                <DocsTableHead>Redis 7–8</DocsTableHead>
              </DocsTableRow>
            </DocsTableHeader>
            <DocsTableBody>
              {SIZING_TIERS.map((row) => (
                <DocsTableRow key={row.scale}>
                  <DocsTableCell className="font-medium text-[var(--ae-text-primary)]">{row.scale}</DocsTableCell>
                  <DocsTableCell>{row.panel}</DocsTableCell>
                  <DocsTableCell>{row.postgres}</DocsTableCell>
                  <DocsTableCell>{row.redis}</DocsTableCell>
                </DocsTableRow>
              ))}
            </DocsTableBody>
          </DocsTable>

          <ul className="list-disc space-y-1.5 pl-5 text-sm text-[var(--ae-text-secondary)]">
            <li>
              PostgreSQL stores state, audit logs, metrics time series, and River job queues. Place <code className="text-[var(--ae-text-primary)]">PGDATA</code> on NVMe storage and keep autovacuum active so console-pruning and job-completion churn never bloat tables.
            </li>
            <li>
              Redis handles live console pub/sub, Aero player/TPS telemetry caching, session lookups, and HA leader locks. Configure <code className="text-[var(--ae-text-primary)]">--maxmemory-policy allkeys-lru</code> with AOF enabled (<code className="text-[var(--ae-text-primary)]">--appendonly yes</code>).
            </li>
          </ul>
        </DocsCardContent>
      </DocsCard>

      {/* Template Sync Bandwidth */}
      <DocsCard>
        <DocsCardHeader>
          <div className="flex items-center gap-2">
            <HardDrive strokeWidth={1.5} className="h-5 w-5 text-[var(--ae-text-secondary)]" aria-hidden="true" />
            <DocsCardTitle>Template Sync Bandwidth and Storage</DocsCardTitle>
          </div>
          <DocsCardDescription>Minimizing panel egress and sync latency across large node fleets</DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent className="space-y-3 text-sm text-[var(--ae-text-secondary)]">
          <ul className="list-disc space-y-1.5 pl-5">
            <li>
              The panel builds compressed <code className="text-[var(--ae-text-primary)]">.archives/&lt;checksum&gt;.tar.gz</code> bundles on demand using singleflight deduplication (retaining the active archive plus at most one previous revision) and skips transfers whenever a daemon&apos;s cached manifest checksum already matches.
            </li>
            <li>
              Keep mutable worlds, dynmap tiles, and multi-gigabyte logs out of templates so minor plugin or config edits do not trigger large re-transfers to every node.
            </li>
            <li>
              For fleets syncing heavy modpack templates across WAN links, place nodes on private gigabit peering where possible and roll out template updates gradually by group instead of syncing every node simultaneously.
            </li>
          </ul>
        </DocsCardContent>
      </DocsCard>

      {/* Host & Minecraft Tuning */}
      <DocsCard>
        <DocsCardHeader>
          <div className="flex items-center gap-2">
            <Settings strokeWidth={1.5} className="h-5 w-5 text-[var(--ae-text-secondary)]" aria-hidden="true" />
            <DocsCardTitle>Linux Host and Minecraft Server Tuning</DocsCardTitle>
          </div>
        </DocsCardHeader>
        <DocsCardContent className="space-y-4">
          <DocsCode
            lang="properties"
            filename="/etc/sysctl.d/99-aelion-node.conf"
            code={`# Socket buffer sizing for busy game and proxy nodes
net.core.rmem_max = 16777216
net.core.wmem_max = 16777216
net.core.somaxconn = 65535
net.ipv4.tcp_max_syn_backlog = 65535
fs.file-max = 1048576
vm.swappiness = 1`}
          />

          <div className="grid gap-3 md:grid-cols-2 text-sm">
            <div className="rounded-[var(--ae-radius-md)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-elevated)] p-4">
              <p className="mb-2 font-medium text-[var(--ae-text-primary)]">server.properties &amp; Paper baselines</p>
              <ul className="space-y-1 text-xs text-[var(--ae-text-secondary)]">
                <li><code className="text-[var(--ae-text-primary)]">view-distance</code>: 6–10 chunks (primary CPU/RAM lever)</li>
                <li><code className="text-[var(--ae-text-primary)]">simulation-distance</code>: 5–8 chunks</li>
                <li><code className="text-[var(--ae-text-primary)]">network-compression-threshold</code>: 256 (or -1 behind Velocity on same LAN)</li>
                <li><code className="text-[var(--ae-text-primary)]">tick-inactive-villagers</code>: false (Paper world config)</li>
              </ul>
            </div>
            <div className="rounded-[var(--ae-radius-md)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-elevated)] p-4">
              <p className="mb-2 font-medium text-[var(--ae-text-primary)]">Target Runtime Thresholds</p>
              <ul className="space-y-1 text-xs text-[var(--ae-text-secondary)]">
                <li><strong className="font-medium text-[var(--ae-text-primary)]">TPS:</strong> 20.0 steady (investigate plugins below 19.0)</li>
                <li><strong className="font-medium text-[var(--ae-text-primary)]">MSPT:</strong> &lt; 35 ms average, &lt; 50 ms p95</li>
                <li><strong className="font-medium text-[var(--ae-text-primary)]">CPU governor:</strong> <code className="text-[var(--ae-text-primary)]">performance</code> on bare-metal nodes</li>
                <li><strong className="font-medium text-[var(--ae-text-primary)]">Profiler:</strong> Use Spark (<code className="text-[var(--ae-text-primary)]">/spark profiler</code>) to pinpoint tick spikes</li>
              </ul>
            </div>
          </div>
        </DocsCardContent>
      </DocsCard>
    </div>
  )
}
