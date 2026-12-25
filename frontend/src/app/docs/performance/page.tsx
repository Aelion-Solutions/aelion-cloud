import { Metadata } from 'next'
import { DocsCode } from '@/components/docs'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'
import { Badge } from '@/components/ui/badge'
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
          <Gauge className="h-8 w-8 text-muted-foreground" />
          <h1 className="text-3xl font-bold text-foreground">Performance Tuning</h1>
        </div>
        <p className="text-muted-foreground">
          Optimize your infrastructure for maximum performance
        </p>
      </div>

      {/* Overview */}
      <Card className="border-border bg-card">
        <CardHeader>
          <CardTitle className="text-foreground">Performance Overview</CardTitle>
          <CardDescription>Key areas affecting performance</CardDescription>
        </CardHeader>
        <CardContent className="space-y-4">
          <p className="text-foreground/90">
            Performance optimization in Aelion Cloud involves tuning multiple layers: the panel 
            itself, the daemon nodes, and the individual Minecraft servers.
          </p>
          
          <div className="grid gap-3 md:grid-cols-3">
            {[
              { icon: Server, title: 'Panel', desc: 'API server & database', color: 'blue' },
              { icon: Cpu, title: 'Nodes', desc: 'Daemon resource management', color: 'purple' },
              { icon: Zap, title: 'Game Servers', desc: 'JVM & Minecraft tuning', color: 'emerald' },
            ].map((item) => (
              <div key={item.title} className="p-3 rounded-lg bg-muted/50 border border-border/60 text-center">
                <item.icon className={`h-8 w-8 text-${item.color}-500 mx-auto mb-2`} />
                <span className="font-medium text-foreground block">{item.title}</span>
                <span className="text-sm text-muted-foreground">{item.desc}</span>
              </div>
            ))}
          </div>
        </CardContent>
      </Card>

      {/* Panel Performance */}
      <Card className="border-border bg-card">
        <CardHeader>
          <div className="flex items-center gap-2">
            <Database className="h-5 w-5 text-muted-foreground" />
            <CardTitle className="text-foreground">Panel Performance</CardTitle>
          </div>
          <CardDescription>Optimizing the control panel</CardDescription>
        </CardHeader>
        <CardContent className="space-y-4">
          <div className="p-4 rounded-lg bg-muted/50 border border-border">
            <h4 className="font-semibold text-foreground mb-3">Database Optimization</h4>
            <ul className="space-y-2 text-sm text-muted-foreground">
              <li className="flex items-start gap-2">
                <CheckCircle2 className="h-4 w-4 text-emerald-600 dark:text-emerald-400 mt-0.5" />
                <span><strong className="text-foreground">PostgreSQL:</strong> Required. Use connection pooling and regular VACUUM/ANALYZE for larger deployments.</span>
              </li>
              <li className="flex items-start gap-2">
                <CheckCircle2 className="h-4 w-4 text-emerald-600 dark:text-emerald-400 mt-0.5" />
                <span><strong className="text-foreground">SSD storage:</strong> Keep Postgres and panel data on fast disks for best I/O.</span>
              </li>
            </ul>
          </div>

          <div className="p-4 rounded-lg bg-muted/50 border border-border">
            <h4 className="font-semibold text-foreground mb-3">Resource Requirements</h4>
            <div className="overflow-x-auto">
              <table className="w-full text-sm">
                <thead>
                  <tr className="border-b border-border">
                    <th className="text-left py-2 px-3 text-muted-foreground">Scale</th>
                    <th className="text-left py-2 px-3 text-muted-foreground">Servers</th>
                    <th className="text-left py-2 px-3 text-muted-foreground">RAM</th>
                    <th className="text-left py-2 px-3 text-muted-foreground">CPU</th>
                  </tr>
                </thead>
                <tbody>
                  <tr className="border-b border-border/60">
                    <td className="py-2 px-3 text-foreground">Small</td>
                    <td className="py-2 px-3 text-muted-foreground">&lt;20</td>
                    <td className="py-2 px-3 text-muted-foreground">512MB</td>
                    <td className="py-2 px-3 text-muted-foreground">1 core</td>
                  </tr>
                  <tr className="border-b border-border/60">
                    <td className="py-2 px-3 text-foreground">Medium</td>
                    <td className="py-2 px-3 text-muted-foreground">20-100</td>
                    <td className="py-2 px-3 text-muted-foreground">1-2GB</td>
                    <td className="py-2 px-3 text-muted-foreground">2 cores</td>
                  </tr>
                  <tr>
                    <td className="py-2 px-3 text-foreground">Large</td>
                    <td className="py-2 px-3 text-muted-foreground">100+</td>
                    <td className="py-2 px-3 text-muted-foreground">2-4GB</td>
                    <td className="py-2 px-3 text-muted-foreground">4+ cores</td>
                  </tr>
                </tbody>
              </table>
            </div>
          </div>
        </CardContent>
      </Card>

      {/* JVM Tuning */}
      <Card className="bg-muted/60 border-border">
        <CardHeader>
          <div className="flex items-center gap-2">
            <Zap className="h-5 w-5 text-emerald-600 dark:text-emerald-400" />
            <CardTitle className="text-foreground">JVM Tuning for Minecraft</CardTitle>
          </div>
          <CardDescription>Optimize Java Virtual Machine settings</CardDescription>
        </CardHeader>
        <CardContent className="space-y-4">
          <p className="text-foreground/90">
            Proper JVM configuration is critical for Minecraft server performance. The daemon always sets
            <code className="bg-muted text-foreground px-1 rounded mx-1">-Xmx&#123;memory&#125;M</code> and sets
            <code className="bg-muted text-foreground px-1 rounded mx-1">-Xms</code> to the server memory when it is 512 MB or lower, otherwise it caps
            <code className="bg-muted text-foreground px-1 rounded mx-1">-Xms</code> at 512 MB. Additional JVM arguments are optional tuning.
          </p>

          {/* Recommended Flags */}
          <div className="p-4 rounded-lg bg-muted/50 border border-border">
            <div className="flex items-center gap-2 mb-3">
              <Badge className="bg-muted text-muted-foreground border-border">Optional</Badge>
              <span className="font-medium text-foreground">Aikar&apos;s Flags (Manual Tuning)</span>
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
            <p className="text-xs text-muted-foreground mt-2">
              Aikar flags are advice you can add to a server or template configuration; they are not panel defaults.
            </p>
          </div>

          {/* Memory Guidelines */}
          <div className="p-4 rounded-lg bg-muted/50 border border-border">
            <h4 className="font-semibold text-foreground mb-3">
              <MemoryStick className="h-4 w-4 inline mr-2 text-muted-foreground" />
              Memory Allocation Guidelines
            </h4>
            <div className="overflow-x-auto">
              <table className="w-full text-sm">
                <thead>
                  <tr className="border-b border-border">
                    <th className="text-left py-2 px-3 text-muted-foreground">Server Type</th>
                    <th className="text-left py-2 px-3 text-muted-foreground">Players</th>
                    <th className="text-left py-2 px-3 text-muted-foreground">Recommended RAM</th>
                  </tr>
                </thead>
                <tbody>
                  <tr className="border-b border-border/60">
                    <td className="py-2 px-3 text-foreground">Vanilla</td>
                    <td className="py-2 px-3 text-muted-foreground">1-10</td>
                    <td className="py-2 px-3 text-muted-foreground">2-4GB</td>
                  </tr>
                  <tr className="border-b border-border/60">
                    <td className="py-2 px-3 text-foreground">Paper/Spigot</td>
                    <td className="py-2 px-3 text-muted-foreground">10-50</td>
                    <td className="py-2 px-3 text-muted-foreground">4-8GB</td>
                  </tr>
                  <tr className="border-b border-border/60">
                    <td className="py-2 px-3 text-foreground">Modded (Light)</td>
                    <td className="py-2 px-3 text-muted-foreground">1-20</td>
                    <td className="py-2 px-3 text-muted-foreground">6-10GB</td>
                  </tr>
                  <tr className="border-b border-border/60">
                    <td className="py-2 px-3 text-foreground">Modded (Heavy)</td>
                    <td className="py-2 px-3 text-muted-foreground">1-20</td>
                    <td className="py-2 px-3 text-muted-foreground">10-16GB</td>
                  </tr>
                  <tr>
                    <td className="py-2 px-3 text-foreground">Proxy (Velocity/BungeeCord)</td>
                    <td className="py-2 px-3 text-muted-foreground">Any</td>
                    <td className="py-2 px-3 text-muted-foreground">512MB-2GB</td>
                  </tr>
                </tbody>
              </table>
            </div>
          </div>

          <div className="flex items-start gap-2 p-3 rounded-lg bg-muted/60 border border-border">
            <AlertTriangle className="h-4 w-4 text-amber-600 dark:text-amber-400 mt-0.5" />
            <p className="text-sm text-muted-foreground">
              <strong className="text-amber-600 dark:text-amber-400">Important:</strong> Do not assume <code className="bg-muted text-foreground px-1 rounded">-Xms</code> equals <code className="bg-muted text-foreground px-1 rounded">-Xmx</code>. Aelion sets <code className="bg-muted text-foreground px-1 rounded">-Xmx</code> to the configured memory and keeps startup heap lower for servers above 512 MB.
            </p>
          </div>
        </CardContent>
      </Card>

      {/* Node Optimization */}
      <Card className="border-border bg-card">
        <CardHeader>
          <div className="flex items-center gap-2">
            <Cpu className="h-5 w-5 text-muted-foreground" />
            <CardTitle className="text-foreground">Node Optimization</CardTitle>
          </div>
          <CardDescription>Daemon and system-level tuning</CardDescription>
        </CardHeader>
        <CardContent className="space-y-4">
          <div className="grid gap-4 md:grid-cols-2">
            <div className="p-4 rounded-lg bg-muted/50 border border-border">
              <h4 className="font-semibold text-foreground mb-3">Storage</h4>
              <ul className="space-y-1 text-sm text-muted-foreground">
                <li className="flex items-center gap-2">
                  <CheckCircle2 className="h-4 w-4 text-emerald-600 dark:text-emerald-400" />
                  <span>Use NVMe SSDs for server data</span>
                </li>
                <li className="flex items-center gap-2">
                  <CheckCircle2 className="h-4 w-4 text-emerald-600 dark:text-emerald-400" />
                  <span>Separate OS and server drives</span>
                </li>
                <li className="flex items-center gap-2">
                  <CheckCircle2 className="h-4 w-4 text-emerald-600 dark:text-emerald-400" />
                  <span>RAID 10 for redundancy + speed</span>
                </li>
              </ul>
            </div>
            <div className="p-4 rounded-lg bg-muted/50 border border-border">
              <h4 className="font-semibold text-foreground mb-3">CPU</h4>
              <ul className="space-y-1 text-sm text-muted-foreground">
                <li className="flex items-center gap-2">
                  <CheckCircle2 className="h-4 w-4 text-emerald-600 dark:text-emerald-400" />
                  <span>High single-core performance</span>
                </li>
                <li className="flex items-center gap-2">
                  <CheckCircle2 className="h-4 w-4 text-emerald-600 dark:text-emerald-400" />
                  <span>1-2 cores per server instance</span>
                </li>
                <li className="flex items-center gap-2">
                  <CheckCircle2 className="h-4 w-4 text-emerald-600 dark:text-emerald-400" />
                  <span>Disable CPU power saving</span>
                </li>
              </ul>
            </div>
          </div>

          {/* Linux Tuning */}
          <div className="p-4 rounded-lg bg-muted/50 border border-border">
            <h4 className="font-semibold text-foreground mb-3">Linux System Tuning</h4>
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
        </CardContent>
      </Card>

      {/* Server-Specific Tuning */}
      <Card className="border-border bg-card">
        <CardHeader>
          <div className="flex items-center gap-2">
            <Settings className="h-5 w-5 text-amber-600 dark:text-amber-400" />
            <CardTitle className="text-foreground">Minecraft Server Tuning</CardTitle>
          </div>
          <CardDescription>In-game performance optimization</CardDescription>
        </CardHeader>
        <CardContent className="space-y-4">
          <div className="grid gap-4 md:grid-cols-2">
            {/* server.properties */}
            <div className="p-4 rounded-lg bg-muted/50 border border-border">
              <h4 className="font-semibold text-foreground mb-3">server.properties</h4>
              <div className="space-y-2 text-sm">
                <div className="flex justify-between">
                  <code className="text-amber-600 dark:text-amber-400">view-distance</code>
                  <span className="text-muted-foreground">6-10 (lower = better)</span>
                </div>
                <div className="flex justify-between">
                  <code className="text-amber-600 dark:text-amber-400">simulation-distance</code>
                  <span className="text-muted-foreground">6-8 (Paper only)</span>
                </div>
                <div className="flex justify-between">
                  <code className="text-amber-600 dark:text-amber-400">max-tick-time</code>
                  <span className="text-muted-foreground">-1 (disable watchdog)</span>
                </div>
                <div className="flex justify-between">
                  <code className="text-amber-600 dark:text-amber-400">network-compression-threshold</code>
                  <span className="text-muted-foreground">256 (default is good)</span>
                </div>
              </div>
            </div>

            {/* Paper-specific */}
            <div className="p-4 rounded-lg bg-muted/50 border border-border">
              <h4 className="font-semibold text-foreground mb-3">Paper/Spigot Configs</h4>
              <div className="space-y-2 text-sm">
                <div className="flex justify-between">
                  <code className="text-amber-600 dark:text-amber-400">entity-activation-range</code>
                  <span className="text-muted-foreground">Reduce ranges</span>
                </div>
                <div className="flex justify-between">
                  <code className="text-amber-600 dark:text-amber-400">mob-spawn-range</code>
                  <span className="text-muted-foreground">6 (match view-distance)</span>
                </div>
                <div className="flex justify-between">
                  <code className="text-amber-600 dark:text-amber-400">tick-inactive-villagers</code>
                  <span className="text-muted-foreground">false</span>
                </div>
                <div className="flex justify-between">
                  <code className="text-amber-600 dark:text-amber-400">hopper.disable-move-event</code>
                  <span className="text-muted-foreground">true</span>
                </div>
              </div>
            </div>
          </div>

          <div className="p-3 rounded-lg bg-muted/60 border border-border">
            <p className="text-sm text-muted-foreground">
              <strong className="text-foreground">Recommended:</strong> Use{' '}
              <a href="https://github.com/YouHaveTrouble/minecraft-optimization" target="_blank" rel="noopener noreferrer" className="text-foreground/90 underline-offset-2 hover:text-foreground hover:underline">
                YouHaveTrouble&apos;s optimization guide
              </a>{' '}
              for detailed Paper/Spigot configuration recommendations.
            </p>
          </div>
        </CardContent>
      </Card>

      {/* Monitoring */}
      <Card className="border-border bg-card">
        <CardHeader>
          <div className="flex items-center gap-2">
            <Gauge className="h-5 w-5 text-muted-foreground" />
            <CardTitle className="text-foreground">Performance Monitoring</CardTitle>
          </div>
        </CardHeader>
        <CardContent className="space-y-4">
          <p className="text-muted-foreground">
            Monitor key metrics to identify bottlenecks and track improvements.
          </p>

          <div className="grid gap-3 md:grid-cols-2">
            <div className="p-3 rounded-lg bg-muted/50 border border-border/60">
              <span className="font-medium text-foreground">TPS (Ticks Per Second)</span>
              <p className="text-sm text-muted-foreground">Target: 20.0 (any drop indicates lag)</p>
            </div>
            <div className="p-3 rounded-lg bg-muted/50 border border-border/60">
              <span className="font-medium text-foreground">MSPT (Milliseconds Per Tick)</span>
              <p className="text-sm text-muted-foreground">Target: &lt;50ms (20 TPS = 50ms/tick)</p>
            </div>
            <div className="p-3 rounded-lg bg-muted/50 border border-border/60">
              <span className="font-medium text-foreground">Memory Usage</span>
              <p className="text-sm text-muted-foreground">70-80% is healthy (too low = wasted)</p>
            </div>
            <div className="p-3 rounded-lg bg-muted/50 border border-border/60">
              <span className="font-medium text-foreground">CPU Usage</span>
              <p className="text-sm text-muted-foreground">Per-server core usage (MC is single-threaded)</p>
            </div>
          </div>

                      <DocsCode lang="text" code={`/tps                    # Check TPS (Paper/Spigot)
/mspt                   # Check MSPT (Paper)
/timings on             # Start profiling
/timings report         # Generate timing report`} />
        </CardContent>
      </Card>
    </div>
  )
}
