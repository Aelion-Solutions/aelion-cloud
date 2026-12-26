import { Metadata } from 'next'
import Link from 'next/link'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'
import { 
  Server,
  Plus,
  Settings,
  ArrowRight,
  Activity,
  HardDrive,
  Cpu,
  Network,
  Shield,
  Key,
  KeyRound
} from 'lucide-react'

export const metadata: Metadata = {
  title: 'Node Management - Aelion Cloud',
  description: 'Learn how to manage nodes in Aelion Cloud',
}

export default function NodesOverviewPage() {
  return (
    <div className="space-y-8">
      <div>
        <div className="flex items-center gap-3 mb-2">
          <Server className="h-8 w-8 text-muted-foreground" />
          <h1 className="text-3xl font-bold text-foreground">Node Management</h1>
        </div>
        <p className="text-muted-foreground">
          Expand your infrastructure with multiple nodes to host more servers
        </p>
      </div>

      {/* What are Nodes */}
      <Card className="border-border bg-card">
        <CardHeader>
          <CardTitle className="text-foreground">What are Nodes?</CardTitle>
          <CardDescription>Understanding the multi-node architecture</CardDescription>
        </CardHeader>
        <CardContent className="space-y-4">
          <p className="text-muted-foreground">
            Nodes are physical or virtual machines that run the Aelion Daemon. 
            Each node can host multiple Minecraft servers and communicates securely 
            with the central panel using RSA key-based authentication.
          </p>
          <div className="grid gap-4 md:grid-cols-3">
            <div className="p-4 rounded-lg bg-muted/50 border border-border/60 text-center">
              <div className="text-2xl font-bold text-foreground">Panel</div>
              <p className="text-sm text-muted-foreground">Central management</p>
            </div>
            <div className="p-4 rounded-lg bg-muted/50 border border-border/60 text-center">
              <div className="text-2xl font-bold text-muted-foreground">↔</div>
              <p className="text-sm text-muted-foreground">RSA Encrypted</p>
            </div>
            <div className="p-4 rounded-lg bg-muted/50 border border-border/60 text-center">
              <div className="text-2xl font-bold text-foreground">Nodes</div>
              <p className="text-sm text-muted-foreground">Run game servers</p>
            </div>
          </div>
        </CardContent>
      </Card>

      {/* Security Model */}
      <Card className="bg-muted/60 border-border">
        <CardHeader>
          <div className="flex items-center gap-2">
            <Shield className="h-5 w-5 text-emerald-600 dark:text-emerald-400" />
            <CardTitle className="text-foreground">Secure Authentication</CardTitle>
          </div>
          <CardDescription>RSA key-based mutual authentication</CardDescription>
        </CardHeader>
        <CardContent className="space-y-4">
          <p className="text-muted-foreground">
            Aelion Cloud uses RSA-4096 key pairs for secure node authentication. This eliminates 
            the need for shared secrets and provides cryptographic verification of both parties.
          </p>
          <div className="grid gap-3 md:grid-cols-2">
            <div className="p-3 rounded-lg bg-muted/50 border border-border/60">
              <div className="flex items-center gap-2 mb-2">
                <Key className="h-4 w-4 text-amber-600 dark:text-amber-400" />
                <span className="font-medium text-foreground">No Shared Secrets</span>
              </div>
              <p className="text-sm text-muted-foreground">
                Each node has its own RSA key pair - no shared passwords to leak
              </p>
            </div>
            <div className="p-3 rounded-lg bg-muted/50 border border-border/60">
              <div className="flex items-center gap-2 mb-2">
                <Shield className="h-4 w-4 text-emerald-600 dark:text-emerald-400" />
                <span className="font-medium text-foreground">Mutual Authentication</span>
              </div>
              <p className="text-sm text-muted-foreground">
                Both panel and node verify each other&apos;s identity on every connection
              </p>
            </div>
          </div>
        </CardContent>
      </Card>

      {/* Quick Links */}
      <div className="grid gap-4 md:grid-cols-2">
        <Link href="/docs/nodes/setup">
          <Card className="h-full border-border bg-card hover:bg-muted/70 transition-colors cursor-pointer group">
            <CardHeader>
              <div className="flex items-center justify-between">
                <Plus className="h-6 w-6 text-emerald-600 dark:text-emerald-400" />
                <ArrowRight className="h-4 w-4 text-muted-foreground group-hover:text-foreground" />
              </div>
              <CardTitle className="text-foreground">Adding Nodes</CardTitle>
            </CardHeader>
            <CardContent>
              <CardDescription className="text-muted-foreground">
                Learn how to add new nodes to your panel
              </CardDescription>
            </CardContent>
          </Card>
        </Link>

        <Link href="/docs/nodes/daemon">
          <Card className="h-full border-border bg-card hover:bg-muted/70 transition-colors cursor-pointer group">
            <CardHeader>
              <div className="flex items-center justify-between">
                <Settings className="h-6 w-6 text-muted-foreground" />
                <ArrowRight className="h-4 w-4 text-muted-foreground group-hover:text-foreground" />
              </div>
              <CardTitle className="text-foreground">Daemon Configuration</CardTitle>
            </CardHeader>
            <CardContent>
              <CardDescription className="text-muted-foreground">
                Configure and troubleshoot the daemon service
              </CardDescription>
            </CardContent>
          </Card>
        </Link>

        <Link href="/docs/nodes/remote-config">
          <Card className="h-full border-border bg-card hover:bg-muted/70 transition-colors cursor-pointer group">
            <CardHeader>
              <div className="flex items-center justify-between">
                <Settings className="h-6 w-6 text-muted-foreground" />
                <ArrowRight className="h-4 w-4 text-muted-foreground group-hover:text-foreground" />
              </div>
              <CardTitle className="text-foreground">Remote Configuration</CardTitle>
            </CardHeader>
            <CardContent>
              <CardDescription className="text-muted-foreground">
                Push daemon settings from the panel
              </CardDescription>
            </CardContent>
          </Card>
        </Link>
      </div>

      {/* Node Status Indicators */}
      <Card className="border-border bg-card">
        <CardHeader>
          <CardTitle className="text-foreground">Node Status Indicators</CardTitle>
          <CardDescription>Understanding node health and authentication status</CardDescription>
        </CardHeader>
        <CardContent>
          <p className="text-sm text-muted-foreground mb-4">
            Online and offline are live connection states based on whether the daemon is currently connected to the panel. Maintenance and error are persisted states that stay with the node until you clear them.
          </p>
          <div className="grid gap-4 md:grid-cols-2">
            <div className="p-4 rounded-lg bg-muted/50 border border-border/60">
              <div className="flex items-center gap-2 mb-3">
                <Activity className="h-5 w-5 text-emerald-600 dark:text-emerald-400" />
                <span className="font-medium text-foreground">Online</span>
              </div>
              <p className="text-sm text-muted-foreground">
                Node is connected and authenticated. Ready to host servers.
              </p>
            </div>
            <div className="p-4 rounded-lg bg-muted/50 border border-border/60">
              <div className="flex items-center gap-2 mb-3">
                <Activity className="h-5 w-5 text-destructive" />
                <span className="font-medium text-foreground">Offline</span>
              </div>
              <p className="text-sm text-muted-foreground">
                Node is not responding. Check daemon status and network.
              </p>
            </div>
            <div className="p-4 rounded-lg bg-muted/50 border border-border/60">
              <div className="flex items-center gap-2 mb-3">
                <Shield className="h-5 w-5 text-amber-600 dark:text-amber-400" />
                <span className="font-medium text-foreground">Pending Registration</span>
              </div>
              <p className="text-sm text-muted-foreground">
                Node created but not yet registered. Use the registration token.
              </p>
            </div>
            <div className="p-4 rounded-lg bg-muted/50 border border-border/60">
              <div className="flex items-center gap-2 mb-3">
                <KeyRound className="h-5 w-5 text-muted-foreground" />
                <span className="font-medium text-foreground">Key Rotation Due</span>
              </div>
              <p className="text-sm text-muted-foreground">
                Node keys should be rotated for security best practices.
              </p>
            </div>
          </div>
        </CardContent>
      </Card>

      {/* Node Resources */}
      <Card className="border-border bg-card">
        <CardHeader>
          <CardTitle className="text-foreground">Resource Monitoring</CardTitle>
          <CardDescription>Track node resource usage in real-time</CardDescription>
        </CardHeader>
        <CardContent>
          <p className="mb-4 text-sm text-muted-foreground">
            Open any node from the dashboard to see live allocation bars, current free RAM and disk, daemon-reported hardware details, and the latest system snapshot from that machine.
          </p>
          <div className="grid gap-4 md:grid-cols-3">
            <div className="p-4 rounded-lg bg-muted/50 border border-border/60">
              <div className="flex items-center gap-2 mb-2">
                <Cpu className="h-5 w-5 text-amber-600 dark:text-amber-400" />
                <span className="font-medium text-foreground">CPU Usage</span>
              </div>
              <p className="text-sm text-muted-foreground">
                Review assigned CPU capacity and server allocation on each node
              </p>
            </div>
            <div className="p-4 rounded-lg bg-muted/50 border border-border/60">
              <div className="flex items-center gap-2 mb-2">
                <HardDrive className="h-5 w-5 text-emerald-600 dark:text-emerald-400" />
                <span className="font-medium text-foreground">Memory</span>
              </div>
              <p className="text-sm text-muted-foreground">
                Track live free RAM alongside allocated server memory
              </p>
            </div>
            <div className="p-4 rounded-lg bg-muted/50 border border-border/60">
              <div className="flex items-center gap-2 mb-2">
                <Network className="h-5 w-5 text-muted-foreground" />
                <span className="font-medium text-foreground">Network</span>
              </div>
              <p className="text-sm text-muted-foreground">
                View daemon-reported host details, interfaces, and runtime status
              </p>
            </div>
          </div>
        </CardContent>
      </Card>

      {/* Node Cordon & Maintenance Drain */}
      <Card className="border-border bg-card">
        <CardHeader>
          <CardTitle className="text-foreground">Cordon &amp; Maintenance Drain</CardTitle>
          <CardDescription>
            Safely take nodes out of rotation before kernel patches, daemon upgrades, or hardware maintenance
          </CardDescription>
        </CardHeader>
        <CardContent className="space-y-4">
          <p className="text-sm text-muted-foreground">
            From any node detail page or via the API, operators can cordon a node to block new
            server placements or initiate a full maintenance drain to evacuate ephemeral group
            servers cleanly before rebooting.
          </p>
          <div className="grid gap-3 md:grid-cols-3 text-sm">
            <div className="p-3 rounded-lg bg-muted/50 border border-border/60">
              <p className="font-medium text-foreground mb-1">1. Cordon</p>
              <p className="text-xs text-muted-foreground">
                Marks the node unschedulable (<code className="bg-muted text-foreground px-1 rounded">POST /api/nodes/:id/cordon</code>)
                while allowing existing servers to keep running.
              </p>
            </div>
            <div className="p-3 rounded-lg bg-muted/50 border border-border/60">
              <p className="font-medium text-foreground mb-1">2. Drain &amp; Evacuate</p>
              <p className="text-xs text-muted-foreground">
                Evacuates group-managed instances (<code className="bg-muted text-foreground px-1 rounded">POST /api/nodes/:id/drain</code>)
                with configurable grace timeouts and highlights any blocking standalone servers.
              </p>
            </div>
            <div className="p-3 rounded-lg bg-muted/50 border border-border/60">
              <p className="font-medium text-foreground mb-1">3. Monitor &amp; Undrain</p>
              <p className="text-xs text-muted-foreground">
                Track live phase (<code className="bg-muted text-foreground px-1 rounded">cordoned</code>,{' '}
                <code className="bg-muted text-foreground px-1 rounded">draining</code>,{' '}
                <code className="bg-muted text-foreground px-1 rounded">blocked</code>,{' '}
                <code className="bg-muted text-foreground px-1 rounded">drained</code>) and resume
                scheduling with <code className="bg-muted text-foreground px-1 rounded">POST /api/nodes/:id/drain/stop</code>.
              </p>
            </div>
          </div>
        </CardContent>
      </Card>

      {/* Key Concepts */}
      <Card className="border-border bg-card">
        <CardHeader>
          <CardTitle className="text-foreground">Key Concepts</CardTitle>
          <CardDescription>Important terms and concepts</CardDescription>
        </CardHeader>
        <CardContent>
          <ul className="space-y-3 text-muted-foreground">
            <li className="flex items-start gap-2">
              <span className="text-muted-foreground mt-1">•</span>
              <span><strong className="text-foreground">Daemon:</strong> The software that runs on each node to manage servers</span>
            </li>
            <li className="flex items-start gap-2">
              <span className="text-muted-foreground mt-1">•</span>
              <span><strong className="text-foreground">FQDN:</strong> The fully qualified domain name or IP address of the node</span>
            </li>
            <li className="flex items-start gap-2">
              <span className="text-muted-foreground mt-1">•</span>
              <span><strong className="text-foreground">Allocations:</strong> Port assignments available for servers on a node</span>
            </li>
            <li className="flex items-start gap-2">
              <span className="text-muted-foreground mt-1">•</span>
              <span><strong className="text-foreground">Registration Token:</strong> One-time JWT token used to securely register a daemon with the panel</span>
            </li>
            <li className="flex items-start gap-2">
              <span className="text-muted-foreground mt-1">•</span>
              <span><strong className="text-foreground">RSA Key Pair:</strong> Cryptographic keys used for mutual authentication between panel and node</span>
            </li>
            <li className="flex items-start gap-2">
              <span className="text-muted-foreground mt-1">•</span>
              <span><strong className="text-foreground">Key Rotation:</strong> Periodic regeneration of authentication keys (recommended every 90 days)</span>
            </li>
          </ul>
        </CardContent>
      </Card>
    </div>
  )
}
