import { DocsCard, DocsCardContent, DocsCardDescription, DocsCardHeader, DocsCardTitle, DocsCode } from '@/components/docs'
import { Tag } from '@/ui'
import { Metadata } from 'next'
import { 
  Gauge,
  Cpu,
  Zap,
  Server,
  Database,
  AlertTriangle,
  CheckCircle2,
  Settings,
  MemoryStick
} from 'lucide-react'

export const metadata: Metadata = {
  title: 'Performance Tuning - Aelion Cloud',
  description: 'Optimize Aelion Cloud and Minecraft server performance',
}

export default function PerformancePage() {
  return (
    <div className="space-y-8">
      <div>
        <div className="flex items-center gap-3 mb-2">
          <Gauge strokeWidth={1.5} className="h-8 w-8 text-[var(--ae-text-secondary)]" />
          <h1 className="text-3xl font-medium text-[var(--ae-text-primary)]">Performance Tuning</h1>
        </div>
        <p className="text-[var(--ae-text-secondary)]">
          Optimize your infrastructure for maximum performance
        </p>
      </div>

      {/* Overview */}
      <DocsCard className="border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)]">
        <DocsCardHeader>
          <DocsCardTitle className="text-[var(--ae-text-primary)]">Performance Overview</DocsCardTitle>
          <DocsCardDescription>Key areas affecting performance</DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent className="space-y-4">
          <p className="text-[var(--ae-text-primary)]">
            Performance optimization in Aelion Cloud involves tuning multiple layers: the panel 
            itself, the daemon nodes, and the individual Minecraft servers.
          </p>
          
          <div className="grid gap-3 md:grid-cols-3">
            {[
              { icon: Server, title: 'Panel', desc: 'API server & database', color: 'blue' },
              { icon: Cpu, title: 'Nodes', desc: 'Daemon resource management', color: 'purple' },
              { icon: Zap, title: 'Game Servers', desc: 'JVM & Minecraft tuning', color: 'emerald' },
            ].map((item) => (
              <div key={item.title} className="p-3 rounded-lg bg-[var(--ae-bg-elevated)] border border-[var(--ae-border-subtle)] text-center">
                <item.icon className={`h-8 w-8 text-${item.color}-500 mx-auto mb-2`} />
                <span className="font-medium text-[var(--ae-text-primary)] block">{item.title}</span>
                <span className="text-sm text-[var(--ae-text-secondary)]">{item.desc}</span>
              </div>
            ))}
          </div>
        </DocsCardContent>
      </DocsCard>

      {/* Panel Performance */}
      <DocsCard className="border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)]">
        <DocsCardHeader>
          <div className="flex items-center gap-2">
            <Database strokeWidth={1.5} className="h-5 w-5 text-[var(--ae-text-secondary)]" />
            <DocsCardTitle className="text-[var(--ae-text-primary)]">Panel Performance</DocsCardTitle>
          </div>
          <DocsCardDescription>Optimizing the control panel</DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent className="space-y-4">
          <div className="p-4 rounded-lg bg-[var(--ae-bg-elevated)] border border-[var(--ae-border-subtle)]">
            <h4 className="font-semibold text-[var(--ae-text-primary)] mb-3">Database Optimization</h4>
            <ul className="space-y-2 text-sm text-[var(--ae-text-secondary)]">
              <li className="flex items-start gap-2">
                <CheckCircle2 strokeWidth={1.5} className="h-4 w-4 text-[var(--ae-status-live)] mt-0.5" />
                <span><strong className="text-[var(--ae-text-primary)]">PostgreSQL:</strong> Required. Use connection pooling and regular VACUUM/ANALYZE for larger deployments.</span>
              </li>
              <li className="flex items-start gap-2">
                <CheckCircle2 strokeWidth={1.5} className="h-4 w-4 text-[var(--ae-status-live)] mt-0.5" />
                <span><strong className="text-[var(--ae-text-primary)]">SSD storage:</strong> Keep Postgres and panel data on fast disks for best I/O.</span>
              </li>
            </ul>
          </div>

          <div className="p-4 rounded-lg bg-[var(--ae-bg-elevated)] border border-[var(--ae-border-subtle)]">
            <h4 className="font-semibold text-[var(--ae-text-primary)] mb-3">Resource Requirements</h4>
            <div className="overflow-x-auto">
              <table className="w-full text-sm">
                <thead>
                  <tr className="border-b border-[var(--ae-border-subtle)]">
                    <th className="text-left py-2 px-3 text-[var(--ae-text-secondary)]">Scale</th>
                    <th className="text-left py-2 px-3 text-[var(--ae-text-secondary)]">Servers</th>
                    <th className="text-left py-2 px-3 text-[var(--ae-text-secondary)]">RAM</th>
                    <th className="text-left py-2 px-3 text-[var(--ae-text-secondary)]">CPU</th>
                  </tr>
                </thead>
                <tbody>
                  <tr className="border-b border-[var(--ae-border-subtle)]">
                    <td className="py-2 px-3 text-[var(--ae-text-primary)]">Small</td>
                    <td className="py-2 px-3 text-[var(--ae-text-secondary)]">&lt;20</td>
                    <td className="py-2 px-3 text-[var(--ae-text-secondary)]">512MB</td>
                    <td className="py-2 px-3 text-[var(--ae-text-secondary)]">1 core</td>
                  </tr>
                  <tr className="border-b border-[var(--ae-border-subtle)]">
                    <td className="py-2 px-3 text-[var(--ae-text-primary)]">Medium</td>
                    <td className="py-2 px-3 text-[var(--ae-text-secondary)]">20-100</td>
                    <td className="py-2 px-3 text-[var(--ae-text-secondary)]">1-2GB</td>
                    <td className="py-2 px-3 text-[var(--ae-text-secondary)]">2 cores</td>
                  </tr>
                  <tr>
                    <td className="py-2 px-3 text-[var(--ae-text-primary)]">Large</td>
                    <td className="py-2 px-3 text-[var(--ae-text-secondary)]">100+</td>
                    <td className="py-2 px-3 text-[var(--ae-text-secondary)]">2-4GB</td>
                    <td className="py-2 px-3 text-[var(--ae-text-secondary)]">4+ cores</td>
                  </tr>
                </tbody>
              </table>
            </div>
          </div>
        </DocsCardContent>
      </DocsCard>

      {/* JVM Tuning */}
      <DocsCard className="bg-[var(--ae-bg-elevated)] border-[var(--ae-border-subtle)]">
        <DocsCardHeader>
          <div className="flex items-center gap-2">
            <Zap strokeWidth={1.5} className="h-5 w-5 text-[var(--ae-status-live)]" />
            <DocsCardTitle className="text-[var(--ae-text-primary)]">JVM Tuning for Minecraft</DocsCardTitle>
          </div>
          <DocsCardDescription>Optimize Java Virtual Machine settings</DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent className="space-y-4">
          <p className="text-[var(--ae-text-primary)]">
            Proper JVM configuration is critical for Minecraft server performance. The daemon always sets
            <code className="bg-[var(--ae-bg-elevated)] text-[var(--ae-text-primary)] px-1 rounded mx-1">-Xmx&#123;memory&#125;M</code> and sets
            <code className="bg-[var(--ae-bg-elevated)] text-[var(--ae-text-primary)] px-1 rounded mx-1">-Xms</code> to the server memory when it is 512 MB or lower, otherwise it caps
            <code className="bg-[var(--ae-bg-elevated)] text-[var(--ae-text-primary)] px-1 rounded mx-1">-Xms</code> at 512 MB. Additional JVM arguments are optional tuning.
          </p>

          {/* Recommended Flags */}
          <div className="p-4 rounded-lg bg-[var(--ae-bg-elevated)] border border-[var(--ae-border-subtle)]">
            <div className="flex items-center gap-2 mb-3">
              <Tag className="bg-[var(--ae-bg-elevated)] text-[var(--ae-text-secondary)] border-[var(--ae-border-subtle)]">Optional</Tag>
              <span className="font-medium text-[var(--ae-text-primary)]">Aikar&apos;s Flags (Manual Tuning)</span>
            </div>
                          <DocsCode lang="text" code={`java -Xms512M -Xmx4096M -XX:+UseG1GC -XX:+ParallelRefProcEnabled \
-XX:MaxGCPauseMillis=200 -XX:+UnlockExperimentalVMOptions \
-XX:+DisableExplicitGC -XX:+AlwaysPreTouch -XX:G1NewSizePercent=30 \
-XX:G1MaxNewSizePercent=40 -XX:G1HeapRegionSize=8M \
-XX:G1ReservePercent=20 -XX:G1HeapWastePercent=5 \
-XX:G1MixedGCCountTarget=4 -XX:InitiatingHeapOccupancyPercent=15 \
-XX:G1MixedGCLiveThresholdPercent=90 -XX:G1RSetUpdatingPauseTimePercent=5 \
-XX:SurvivorRatio=32 -XX:+PerfDisableSharedMem \
-XX:MaxTenuringThreshold=1 -Dusing.aikars.flags=https://mcflags.emc.gs \
-jar server.jar nogui`} />
            <p className="text-xs text-[var(--ae-text-secondary)] mt-2">
              Aikar flags are advice you can add to a server or template configuration; they are not panel defaults.
            </p>
          </div>

          {/* Memory Guidelines */}
          <div className="p-4 rounded-lg bg-[var(--ae-bg-elevated)] border border-[var(--ae-border-subtle)]">
            <h4 className="font-semibold text-[var(--ae-text-primary)] mb-3">
              <MemoryStick strokeWidth={1.5} className="h-4 w-4 inline mr-2 text-[var(--ae-text-secondary)]" />
              Memory Allocation Guidelines
            </h4>
            <div className="overflow-x-auto">
              <table className="w-full text-sm">
                <thead>
                  <tr className="border-b border-[var(--ae-border-subtle)]">
                    <th className="text-left py-2 px-3 text-[var(--ae-text-secondary)]">Server Type</th>
                    <th className="text-left py-2 px-3 text-[var(--ae-text-secondary)]">Players</th>
                    <th className="text-left py-2 px-3 text-[var(--ae-text-secondary)]">Recommended RAM</th>
                  </tr>
                </thead>
                <tbody>
                  <tr className="border-b border-[var(--ae-border-subtle)]">
                    <td className="py-2 px-3 text-[var(--ae-text-primary)]">Vanilla</td>
                    <td className="py-2 px-3 text-[var(--ae-text-secondary)]">1-10</td>
                    <td className="py-2 px-3 text-[var(--ae-text-secondary)]">2-4GB</td>
                  </tr>
                  <tr className="border-b border-[var(--ae-border-subtle)]">
                    <td className="py-2 px-3 text-[var(--ae-text-primary)]">Paper/Spigot</td>
                    <td className="py-2 px-3 text-[var(--ae-text-secondary)]">10-50</td>
                    <td className="py-2 px-3 text-[var(--ae-text-secondary)]">4-8GB</td>
                  </tr>
                  <tr className="border-b border-[var(--ae-border-subtle)]">
                    <td className="py-2 px-3 text-[var(--ae-text-primary)]">Modded (Light)</td>
                    <td className="py-2 px-3 text-[var(--ae-text-secondary)]">1-20</td>
                    <td className="py-2 px-3 text-[var(--ae-text-secondary)]">6-10GB</td>
                  </tr>
                  <tr className="border-b border-[var(--ae-border-subtle)]">
                    <td className="py-2 px-3 text-[var(--ae-text-primary)]">Modded (Heavy)</td>
                    <td className="py-2 px-3 text-[var(--ae-text-secondary)]">1-20</td>
                    <td className="py-2 px-3 text-[var(--ae-text-secondary)]">10-16GB</td>
                  </tr>
                  <tr>
                    <td className="py-2 px-3 text-[var(--ae-text-primary)]">Proxy (Velocity/BungeeCord)</td>
                    <td className="py-2 px-3 text-[var(--ae-text-secondary)]">Any</td>
                    <td className="py-2 px-3 text-[var(--ae-text-secondary)]">512MB-2GB</td>
                  </tr>
                </tbody>
              </table>
            </div>
          </div>

          <div className="flex items-start gap-2 p-3 rounded-lg bg-[var(--ae-bg-elevated)] border border-[var(--ae-border-subtle)]">
            <AlertTriangle strokeWidth={1.5} className="h-4 w-4 text-[var(--ae-status-warn)] mt-0.5" />
            <p className="text-sm text-[var(--ae-text-secondary)]">
              <strong className="text-[var(--ae-status-warn)]">Important:</strong> Do not assume <code className="bg-[var(--ae-bg-elevated)] text-[var(--ae-text-primary)] px-1 rounded">-Xms</code> equals <code className="bg-[var(--ae-bg-elevated)] text-[var(--ae-text-primary)] px-1 rounded">-Xmx</code>. Aelion sets <code className="bg-[var(--ae-bg-elevated)] text-[var(--ae-text-primary)] px-1 rounded">-Xmx</code> to the configured memory and keeps startup heap lower for servers above 512 MB.
            </p>
          </div>
        </DocsCardContent>
      </DocsCard>

      {/* Node Optimization */}
      <DocsCard className="border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)]">
        <DocsCardHeader>
          <div className="flex items-center gap-2">
            <Cpu strokeWidth={1.5} className="h-5 w-5 text-[var(--ae-text-secondary)]" />
            <DocsCardTitle className="text-[var(--ae-text-primary)]">Node Optimization</DocsCardTitle>
          </div>
          <DocsCardDescription>Daemon and system-level tuning</DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent className="space-y-4">
          <div className="grid gap-4 md:grid-cols-2">
            <div className="p-4 rounded-lg bg-[var(--ae-bg-elevated)] border border-[var(--ae-border-subtle)]">
              <h4 className="font-semibold text-[var(--ae-text-primary)] mb-3">Storage</h4>
              <ul className="space-y-1 text-sm text-[var(--ae-text-secondary)]">
                <li className="flex items-center gap-2">
                  <CheckCircle2 strokeWidth={1.5} className="h-4 w-4 text-[var(--ae-status-live)]" />
                  <span>Use NVMe SSDs for server data</span>
                </li>
                <li className="flex items-center gap-2">
                  <CheckCircle2 strokeWidth={1.5} className="h-4 w-4 text-[var(--ae-status-live)]" />
                  <span>Separate OS and server drives</span>
                </li>
                <li className="flex items-center gap-2">
                  <CheckCircle2 strokeWidth={1.5} className="h-4 w-4 text-[var(--ae-status-live)]" />
                  <span>RAID 10 for redundancy + speed</span>
                </li>
              </ul>
            </div>
            <div className="p-4 rounded-lg bg-[var(--ae-bg-elevated)] border border-[var(--ae-border-subtle)]">
              <h4 className="font-semibold text-[var(--ae-text-primary)] mb-3">CPU</h4>
              <ul className="space-y-1 text-sm text-[var(--ae-text-secondary)]">
                <li className="flex items-center gap-2">
                  <CheckCircle2 strokeWidth={1.5} className="h-4 w-4 text-[var(--ae-status-live)]" />
                  <span>High single-core performance</span>
                </li>
                <li className="flex items-center gap-2">
                  <CheckCircle2 strokeWidth={1.5} className="h-4 w-4 text-[var(--ae-status-live)]" />
                  <span>1-2 cores per server instance</span>
                </li>
                <li className="flex items-center gap-2">
                  <CheckCircle2 strokeWidth={1.5} className="h-4 w-4 text-[var(--ae-status-live)]" />
                  <span>Disable CPU power saving</span>
                </li>
              </ul>
            </div>
          </div>

          {/* Linux Tuning */}
          <div className="p-4 rounded-lg bg-[var(--ae-bg-elevated)] border border-[var(--ae-border-subtle)]">
            <h4 className="font-semibold text-[var(--ae-text-primary)] mb-3">Linux System Tuning</h4>
            <DocsCode lang="properties" code={`# Add to /etc/sysctl.conf
# Increase network buffers
net.core.rmem_max = 16777216
net.core.wmem_max = 16777216

# Increase file descriptor limits
fs.file-max = 100000

# Optimize for many connections
net.core.somaxconn = 65535
net.ipv4.tcp_max_syn_backlog = 65535`} />
          </div>
        </DocsCardContent>
      </DocsCard>

      {/* Server-Specific Tuning */}
      <DocsCard className="border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)]">
        <DocsCardHeader>
          <div className="flex items-center gap-2">
            <Settings strokeWidth={1.5} className="h-5 w-5 text-[var(--ae-status-warn)]" />
            <DocsCardTitle className="text-[var(--ae-text-primary)]">Minecraft Server Tuning</DocsCardTitle>
          </div>
          <DocsCardDescription>In-game performance optimization</DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent className="space-y-4">
          <div className="grid gap-4 md:grid-cols-2">
            {/* server.properties */}
            <div className="p-4 rounded-lg bg-[var(--ae-bg-elevated)] border border-[var(--ae-border-subtle)]">
              <h4 className="font-semibold text-[var(--ae-text-primary)] mb-3">server.properties</h4>
              <div className="space-y-2 text-sm">
                <div className="flex justify-between">
                  <code className="text-[var(--ae-status-warn)]">view-distance</code>
                  <span className="text-[var(--ae-text-secondary)]">6-10 (lower = better)</span>
                </div>
                <div className="flex justify-between">
                  <code className="text-[var(--ae-status-warn)]">simulation-distance</code>
                  <span className="text-[var(--ae-text-secondary)]">6-8 (Paper only)</span>
                </div>
                <div className="flex justify-between">
                  <code className="text-[var(--ae-status-warn)]">max-tick-time</code>
                  <span className="text-[var(--ae-text-secondary)]">-1 (disable watchdog)</span>
                </div>
                <div className="flex justify-between">
                  <code className="text-[var(--ae-status-warn)]">network-compression-threshold</code>
                  <span className="text-[var(--ae-text-secondary)]">256 (default is good)</span>
                </div>
              </div>
            </div>

            {/* Paper-specific */}
            <div className="p-4 rounded-lg bg-[var(--ae-bg-elevated)] border border-[var(--ae-border-subtle)]">
              <h4 className="font-semibold text-[var(--ae-text-primary)] mb-3">Paper/Spigot Configs</h4>
              <div className="space-y-2 text-sm">
                <div className="flex justify-between">
                  <code className="text-[var(--ae-status-warn)]">entity-activation-range</code>
                  <span className="text-[var(--ae-text-secondary)]">Reduce ranges</span>
                </div>
                <div className="flex justify-between">
                  <code className="text-[var(--ae-status-warn)]">mob-spawn-range</code>
                  <span className="text-[var(--ae-text-secondary)]">6 (match view-distance)</span>
                </div>
                <div className="flex justify-between">
                  <code className="text-[var(--ae-status-warn)]">tick-inactive-villagers</code>
                  <span className="text-[var(--ae-text-secondary)]">false</span>
                </div>
                <div className="flex justify-between">
                  <code className="text-[var(--ae-status-warn)]">hopper.disable-move-event</code>
                  <span className="text-[var(--ae-text-secondary)]">true</span>
                </div>
              </div>
            </div>
          </div>

          <div className="p-3 rounded-lg bg-[var(--ae-bg-elevated)] border border-[var(--ae-border-subtle)]">
            <p className="text-sm text-[var(--ae-text-secondary)]">
              <strong className="text-[var(--ae-text-primary)]">Recommended:</strong> Use{' '}
              <a href="https://github.com/YouHaveTrouble/minecraft-optimization" target="_blank" rel="noopener noreferrer" className="text-[var(--ae-text-primary)] underline-offset-2 hover:text-[var(--ae-text-primary)] hover:underline">
                YouHaveTrouble&apos;s optimization guide
              </a>{' '}
              for detailed Paper/Spigot configuration recommendations.
            </p>
          </div>
        </DocsCardContent>
      </DocsCard>

      {/* Monitoring */}
      <DocsCard className="border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)]">
        <DocsCardHeader>
          <div className="flex items-center gap-2">
            <Gauge strokeWidth={1.5} className="h-5 w-5 text-[var(--ae-text-secondary)]" />
            <DocsCardTitle className="text-[var(--ae-text-primary)]">Performance Monitoring</DocsCardTitle>
          </div>
        </DocsCardHeader>
        <DocsCardContent className="space-y-4">
          <p className="text-[var(--ae-text-secondary)]">
            Monitor key metrics to identify bottlenecks and track improvements.
          </p>

          <div className="grid gap-3 md:grid-cols-2">
            <div className="p-3 rounded-lg bg-[var(--ae-bg-elevated)] border border-[var(--ae-border-subtle)]">
              <span className="font-medium text-[var(--ae-text-primary)]">TPS (Ticks Per Second)</span>
              <p className="text-sm text-[var(--ae-text-secondary)]">Target: 20.0 (any drop indicates lag)</p>
            </div>
            <div className="p-3 rounded-lg bg-[var(--ae-bg-elevated)] border border-[var(--ae-border-subtle)]">
              <span className="font-medium text-[var(--ae-text-primary)]">MSPT (Milliseconds Per Tick)</span>
              <p className="text-sm text-[var(--ae-text-secondary)]">Target: &lt;50ms (20 TPS = 50ms/tick)</p>
            </div>
            <div className="p-3 rounded-lg bg-[var(--ae-bg-elevated)] border border-[var(--ae-border-subtle)]">
              <span className="font-medium text-[var(--ae-text-primary)]">Memory Usage</span>
              <p className="text-sm text-[var(--ae-text-secondary)]">70-80% is healthy (too low = wasted)</p>
            </div>
            <div className="p-3 rounded-lg bg-[var(--ae-bg-elevated)] border border-[var(--ae-border-subtle)]">
              <span className="font-medium text-[var(--ae-text-primary)]">CPU Usage</span>
              <p className="text-sm text-[var(--ae-text-secondary)]">Per-server core usage (MC is single-threaded)</p>
            </div>
          </div>

                      <DocsCode lang="text" code={`/tps                    # Check TPS (Paper/Spigot)
/mspt                   # Check MSPT (Paper)
/timings on             # Start profiling
/timings report         # Generate timing report`} />
        </DocsCardContent>
      </DocsCard>
    </div>
  )
}
