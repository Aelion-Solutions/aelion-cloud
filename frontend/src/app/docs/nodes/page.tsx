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
          <Server className="h-8 w-8 text-slate-400" />
          <h1 className="text-3xl font-bold text-white">Node Management</h1>
        </div>
        <p className="text-slate-400">
          Expand your infrastructure with multiple nodes to host more servers
        </p>
      </div>

      {/* What are Nodes */}
      <Card className="border-slate-700 bg-slate-800/50">
        <CardHeader>
          <CardTitle className="text-white">What are Nodes?</CardTitle>
          <CardDescription>Understanding the multi-node architecture</CardDescription>
        </CardHeader>
        <CardContent className="space-y-4">
          <p className="text-slate-400">
            Nodes are physical or virtual machines that run the Aelion Daemon. 
            Each node can host multiple Minecraft servers and communicates securely 
            with the central panel using RSA key-based authentication.
          </p>
          <div className="grid gap-4 md:grid-cols-3">
            <div className="p-4 rounded-lg bg-slate-900/50 border border-slate-700/50 text-center">
              <div className="text-2xl font-bold text-white">Panel</div>
              <p className="text-sm text-slate-400">Central management</p>
            </div>
            <div className="p-4 rounded-lg bg-slate-900/50 border border-slate-700/50 text-center">
              <div className="text-2xl font-bold text-slate-400">↔</div>
              <p className="text-sm text-slate-400">RSA Encrypted</p>
            </div>
            <div className="p-4 rounded-lg bg-slate-900/50 border border-slate-700/50 text-center">
              <div className="text-2xl font-bold text-white">Nodes</div>
              <p className="text-sm text-slate-400">Run game servers</p>
            </div>
          </div>
        </CardContent>
      </Card>

      {/* Security Model */}
      <Card className="bg-slate-800/60 border-slate-600">
        <CardHeader>
          <div className="flex items-center gap-2">
            <Shield className="h-5 w-5 text-emerald-400" />
            <CardTitle className="text-white">Secure Authentication</CardTitle>
          </div>
          <CardDescription>RSA key-based mutual authentication</CardDescription>
        </CardHeader>
        <CardContent className="space-y-4">
          <p className="text-slate-400">
            Aelion Cloud uses RSA-4096 key pairs for secure node authentication. This eliminates 
            the need for shared secrets and provides cryptographic verification of both parties.
          </p>
          <div className="grid gap-3 md:grid-cols-2">
            <div className="p-3 rounded-lg bg-slate-900/50 border border-slate-700/50">
              <div className="flex items-center gap-2 mb-2">
                <Key className="h-4 w-4 text-amber-400" />
                <span className="font-medium text-white">No Shared Secrets</span>
              </div>
              <p className="text-sm text-slate-400">
                Each node has its own RSA key pair - no shared passwords to leak
              </p>
            </div>
            <div className="p-3 rounded-lg bg-slate-900/50 border border-slate-700/50">
              <div className="flex items-center gap-2 mb-2">
                <Shield className="h-4 w-4 text-emerald-400" />
                <span className="font-medium text-white">Mutual Authentication</span>
              </div>
              <p className="text-sm text-slate-400">
                Both panel and node verify each other&apos;s identity on every connection
              </p>
            </div>
          </div>
        </CardContent>
      </Card>

      {/* Quick Links */}
      <div className="grid gap-4 md:grid-cols-2">
        <Link href="/docs/nodes/setup">
          <Card className="h-full border-slate-700 bg-slate-800/50 hover:bg-slate-800 transition-colors cursor-pointer group">
            <CardHeader>
              <div className="flex items-center justify-between">
                <Plus className="h-6 w-6 text-emerald-400" />
                <ArrowRight className="h-4 w-4 text-slate-500 group-hover:text-slate-300" />
              </div>
              <CardTitle className="text-white">Adding Nodes</CardTitle>
            </CardHeader>
            <CardContent>
              <CardDescription className="text-slate-400">
                Learn how to add new nodes to your panel
              </CardDescription>
            </CardContent>
          </Card>
        </Link>

        <Link href="/docs/nodes/daemon">
          <Card className="h-full border-slate-700 bg-slate-800/50 hover:bg-slate-800 transition-colors cursor-pointer group">
            <CardHeader>
              <div className="flex items-center justify-between">
                <Settings className="h-6 w-6 text-slate-400" />
                <ArrowRight className="h-4 w-4 text-slate-500 group-hover:text-slate-300" />
              </div>
              <CardTitle className="text-white">Daemon Configuration</CardTitle>
            </CardHeader>
            <CardContent>
              <CardDescription className="text-slate-400">
                Configure and troubleshoot the daemon service
              </CardDescription>
            </CardContent>
          </Card>
        </Link>

        <Link href="/docs/nodes/remote-config">
          <Card className="h-full border-slate-700 bg-slate-800/50 hover:bg-slate-800 transition-colors cursor-pointer group">
            <CardHeader>
              <div className="flex items-center justify-between">
                <Settings className="h-6 w-6 text-slate-400" />
                <ArrowRight className="h-4 w-4 text-slate-500 group-hover:text-slate-300" />
              </div>
              <CardTitle className="text-white">Remote Configuration</CardTitle>
            </CardHeader>
            <CardContent>
              <CardDescription className="text-slate-400">
                Push daemon settings from the panel
              </CardDescription>
            </CardContent>
          </Card>
        </Link>
      </div>

      {/* Node Status Indicators */}
      <Card className="border-slate-700 bg-slate-800/50">
        <CardHeader>
          <CardTitle className="text-white">Node Status Indicators</CardTitle>
          <CardDescription>Understanding node health and authentication status</CardDescription>
        </CardHeader>
        <CardContent>
          <p className="text-sm text-slate-400 mb-4">
            Online and offline are live connection states based on whether the daemon is currently connected to the panel. Maintenance and error are persisted states that stay with the node until you clear them.
          </p>
          <div className="grid gap-4 md:grid-cols-2">
            <div className="p-4 rounded-lg bg-slate-900/50 border border-slate-700/50">
              <div className="flex items-center gap-2 mb-3">
                <Activity className="h-5 w-5 text-emerald-400" />
                <span className="font-medium text-white">Online</span>
              </div>
              <p className="text-sm text-slate-400">
                Node is connected and authenticated. Ready to host servers.
              </p>
            </div>
            <div className="p-4 rounded-lg bg-slate-900/50 border border-slate-700/50">
              <div className="flex items-center gap-2 mb-3">
                <Activity className="h-5 w-5 text-red-400" />
                <span className="font-medium text-white">Offline</span>
              </div>
              <p className="text-sm text-slate-400">
                Node is not responding. Check daemon status and network.
              </p>
            </div>
            <div className="p-4 rounded-lg bg-slate-900/50 border border-slate-700/50">
              <div className="flex items-center gap-2 mb-3">
                <Shield className="h-5 w-5 text-amber-400" />
                <span className="font-medium text-white">Pending Registration</span>
              </div>
              <p className="text-sm text-slate-400">
                Node created but not yet registered. Use the registration token.
              </p>
            </div>
            <div className="p-4 rounded-lg bg-slate-900/50 border border-slate-700/50">
              <div className="flex items-center gap-2 mb-3">
                <KeyRound className="h-5 w-5 text-slate-400" />
                <span className="font-medium text-white">Key Rotation Due</span>
              </div>
              <p className="text-sm text-slate-400">
                Node keys should be rotated for security best practices.
              </p>
            </div>
          </div>
        </CardContent>
      </Card>

      {/* Node Resources */}
      <Card className="border-slate-700 bg-slate-800/50">
        <CardHeader>
          <CardTitle className="text-white">Resource Monitoring</CardTitle>
          <CardDescription>Track node resource usage in real-time</CardDescription>
        </CardHeader>
        <CardContent>
          <p className="mb-4 text-sm text-slate-400">
            Open any node from the dashboard to see live allocation bars, current free RAM and disk, daemon-reported hardware details, and the latest system snapshot from that machine.
          </p>
          <div className="grid gap-4 md:grid-cols-3">
            <div className="p-4 rounded-lg bg-slate-900/50 border border-slate-700/50">
              <div className="flex items-center gap-2 mb-2">
                <Cpu className="h-5 w-5 text-amber-400" />
                <span className="font-medium text-white">CPU Usage</span>
              </div>
              <p className="text-sm text-slate-400">
                Review assigned CPU capacity and server allocation on each node
              </p>
            </div>
            <div className="p-4 rounded-lg bg-slate-900/50 border border-slate-700/50">
              <div className="flex items-center gap-2 mb-2">
                <HardDrive className="h-5 w-5 text-emerald-400" />
                <span className="font-medium text-white">Memory</span>
              </div>
              <p className="text-sm text-slate-400">
                Track live free RAM alongside allocated server memory
              </p>
            </div>
            <div className="p-4 rounded-lg bg-slate-900/50 border border-slate-700/50">
              <div className="flex items-center gap-2 mb-2">
                <Network className="h-5 w-5 text-slate-400" />
                <span className="font-medium text-white">Network</span>
              </div>
              <p className="text-sm text-slate-400">
                View daemon-reported host details, interfaces, and runtime status
              </p>
            </div>
          </div>
        </CardContent>
      </Card>

      {/* Key Concepts */}
      <Card className="border-slate-700 bg-slate-800/50">
        <CardHeader>
          <CardTitle className="text-white">Key Concepts</CardTitle>
          <CardDescription>Important terms and concepts</CardDescription>
        </CardHeader>
        <CardContent>
          <ul className="space-y-3 text-slate-400">
            <li className="flex items-start gap-2">
              <span className="text-slate-500 mt-1">•</span>
              <span><strong className="text-white">Daemon:</strong> The software that runs on each node to manage servers</span>
            </li>
            <li className="flex items-start gap-2">
              <span className="text-slate-500 mt-1">•</span>
              <span><strong className="text-white">FQDN:</strong> The fully qualified domain name or IP address of the node</span>
            </li>
            <li className="flex items-start gap-2">
              <span className="text-slate-500 mt-1">•</span>
              <span><strong className="text-white">Allocations:</strong> Port assignments available for servers on a node</span>
            </li>
            <li className="flex items-start gap-2">
              <span className="text-slate-500 mt-1">•</span>
              <span><strong className="text-white">Registration Token:</strong> One-time JWT token used to securely register a daemon with the panel</span>
            </li>
            <li className="flex items-start gap-2">
              <span className="text-slate-500 mt-1">•</span>
              <span><strong className="text-white">RSA Key Pair:</strong> Cryptographic keys used for mutual authentication between panel and node</span>
            </li>
            <li className="flex items-start gap-2">
              <span className="text-slate-500 mt-1">•</span>
              <span><strong className="text-white">Key Rotation:</strong> Periodic regeneration of authentication keys (recommended every 90 days)</span>
            </li>
          </ul>
        </CardContent>
      </Card>
    </div>
  )
}
