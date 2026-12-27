import { DocsCard, DocsCardContent, DocsCardDescription, DocsCardHeader, DocsCardTitle } from '@/components/docs'
import { Metadata } from 'next'
import Link from 'next/link'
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
          <Server strokeWidth={1.5} className="h-8 w-8 text-[var(--ae-text-secondary)]" />
          <h1 className="text-3xl font-medium text-[var(--ae-text-primary)]">Node Management</h1>
        </div>
        <p className="text-[var(--ae-text-secondary)]">
          Expand your infrastructure with multiple nodes to host more servers
        </p>
      </div>

      {/* What are Nodes */}
      <DocsCard className="border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)]">
        <DocsCardHeader>
          <DocsCardTitle className="text-[var(--ae-text-primary)]">What are Nodes?</DocsCardTitle>
          <DocsCardDescription>Understanding the multi-node architecture</DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent className="space-y-4">
          <p className="text-[var(--ae-text-secondary)]">
            Nodes are physical or virtual machines that run the Aelion Daemon. 
            Each node can host multiple Minecraft servers and communicates securely 
            with the central panel using RSA key-based authentication.
          </p>
          <div className="grid gap-4 md:grid-cols-3">
            <div className="p-4 rounded-lg bg-[var(--ae-bg-elevated)] border border-[var(--ae-border-subtle)] text-center">
              <div className="text-2xl font-medium text-[var(--ae-text-primary)]">Panel</div>
              <p className="text-sm text-[var(--ae-text-secondary)]">Central management</p>
            </div>
            <div className="p-4 rounded-lg bg-[var(--ae-bg-elevated)] border border-[var(--ae-border-subtle)] text-center">
              <div className="text-2xl font-medium text-[var(--ae-text-secondary)]">↔</div>
              <p className="text-sm text-[var(--ae-text-secondary)]">RSA Encrypted</p>
            </div>
            <div className="p-4 rounded-lg bg-[var(--ae-bg-elevated)] border border-[var(--ae-border-subtle)] text-center">
              <div className="text-2xl font-medium text-[var(--ae-text-primary)]">Nodes</div>
              <p className="text-sm text-[var(--ae-text-secondary)]">Run game servers</p>
            </div>
          </div>
        </DocsCardContent>
      </DocsCard>

      {/* Security Model */}
      <DocsCard className="bg-[var(--ae-bg-elevated)] border-[var(--ae-border-subtle)]">
        <DocsCardHeader>
          <div className="flex items-center gap-2">
            <Shield strokeWidth={1.5} className="h-5 w-5 text-[var(--ae-status-live)]" />
            <DocsCardTitle className="text-[var(--ae-text-primary)]">Secure Authentication</DocsCardTitle>
          </div>
          <DocsCardDescription>RSA key-based mutual authentication</DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent className="space-y-4">
          <p className="text-[var(--ae-text-secondary)]">
            Aelion Cloud uses RSA-4096 key pairs for secure node authentication. This eliminates 
            the need for shared secrets and provides cryptographic verification of both parties.
          </p>
          <div className="grid gap-3 md:grid-cols-2">
            <div className="p-3 rounded-lg bg-[var(--ae-bg-elevated)] border border-[var(--ae-border-subtle)]">
              <div className="flex items-center gap-2 mb-2">
                <Key strokeWidth={1.5} className="h-4 w-4 text-[var(--ae-status-warn)]" />
                <span className="font-medium text-[var(--ae-text-primary)]">No Shared Secrets</span>
              </div>
              <p className="text-sm text-[var(--ae-text-secondary)]">
                Each node has its own RSA key pair - no shared passwords to leak
              </p>
            </div>
            <div className="p-3 rounded-lg bg-[var(--ae-bg-elevated)] border border-[var(--ae-border-subtle)]">
              <div className="flex items-center gap-2 mb-2">
                <Shield strokeWidth={1.5} className="h-4 w-4 text-[var(--ae-status-live)]" />
                <span className="font-medium text-[var(--ae-text-primary)]">Mutual Authentication</span>
              </div>
              <p className="text-sm text-[var(--ae-text-secondary)]">
                Both panel and node verify each other&apos;s identity on every connection
              </p>
            </div>
          </div>
        </DocsCardContent>
      </DocsCard>

      {/* Quick Links */}
      <div className="grid gap-4 md:grid-cols-2">
        <Link href="/docs/nodes/setup">
          <DocsCard className="h-full border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)] hover:bg-[var(--ae-bg-hover)] transition-[color,background-color,border-color] duration-[var(--ae-duration-fast)] ease-[var(--ae-ease)] cursor-pointer group">
            <DocsCardHeader>
              <div className="flex items-center justify-between">
                <Plus strokeWidth={1.5} className="h-6 w-6 text-[var(--ae-status-live)]" />
                <ArrowRight strokeWidth={1.5} className="h-4 w-4 text-[var(--ae-text-secondary)] group-hover:text-[var(--ae-text-primary)]" />
              </div>
              <DocsCardTitle className="text-[var(--ae-text-primary)]">Adding Nodes</DocsCardTitle>
            </DocsCardHeader>
            <DocsCardContent>
              <DocsCardDescription className="text-[var(--ae-text-secondary)]">
                Learn how to add new nodes to your panel
              </DocsCardDescription>
            </DocsCardContent>
          </DocsCard>
        </Link>

        <Link href="/docs/nodes/daemon">
          <DocsCard className="h-full border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)] hover:bg-[var(--ae-bg-hover)] transition-[color,background-color,border-color] duration-[var(--ae-duration-fast)] ease-[var(--ae-ease)] cursor-pointer group">
            <DocsCardHeader>
              <div className="flex items-center justify-between">
                <Settings strokeWidth={1.5} className="h-6 w-6 text-[var(--ae-text-secondary)]" />
                <ArrowRight strokeWidth={1.5} className="h-4 w-4 text-[var(--ae-text-secondary)] group-hover:text-[var(--ae-text-primary)]" />
              </div>
              <DocsCardTitle className="text-[var(--ae-text-primary)]">Daemon Configuration</DocsCardTitle>
            </DocsCardHeader>
            <DocsCardContent>
              <DocsCardDescription className="text-[var(--ae-text-secondary)]">
                Configure and troubleshoot the daemon service
              </DocsCardDescription>
            </DocsCardContent>
          </DocsCard>
        </Link>

        <Link href="/docs/nodes/remote-config">
          <DocsCard className="h-full border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)] hover:bg-[var(--ae-bg-hover)] transition-[color,background-color,border-color] duration-[var(--ae-duration-fast)] ease-[var(--ae-ease)] cursor-pointer group">
            <DocsCardHeader>
              <div className="flex items-center justify-between">
                <Settings strokeWidth={1.5} className="h-6 w-6 text-[var(--ae-text-secondary)]" />
                <ArrowRight strokeWidth={1.5} className="h-4 w-4 text-[var(--ae-text-secondary)] group-hover:text-[var(--ae-text-primary)]" />
              </div>
              <DocsCardTitle className="text-[var(--ae-text-primary)]">Remote Configuration</DocsCardTitle>
            </DocsCardHeader>
            <DocsCardContent>
              <DocsCardDescription className="text-[var(--ae-text-secondary)]">
                Push daemon settings from the panel
              </DocsCardDescription>
            </DocsCardContent>
          </DocsCard>
        </Link>
      </div>

      {/* Node Status Indicators */}
      <DocsCard className="border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)]">
        <DocsCardHeader>
          <DocsCardTitle className="text-[var(--ae-text-primary)]">Node Status Indicators</DocsCardTitle>
          <DocsCardDescription>Understanding node health and authentication status</DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent>
          <p className="text-sm text-[var(--ae-text-secondary)] mb-4">
            Online and offline are live connection states based on whether the daemon is currently connected to the panel. Maintenance and error are persisted states that stay with the node until you clear them.
          </p>
          <div className="grid gap-4 md:grid-cols-2">
            <div className="p-4 rounded-lg bg-[var(--ae-bg-elevated)] border border-[var(--ae-border-subtle)]">
              <div className="flex items-center gap-2 mb-3">
                <Activity strokeWidth={1.5} className="h-5 w-5 text-[var(--ae-status-live)]" />
                <span className="font-medium text-[var(--ae-text-primary)]">Online</span>
              </div>
              <p className="text-sm text-[var(--ae-text-secondary)]">
                Node is connected and authenticated. Ready to host servers.
              </p>
            </div>
            <div className="p-4 rounded-lg bg-[var(--ae-bg-elevated)] border border-[var(--ae-border-subtle)]">
              <div className="flex items-center gap-2 mb-3">
                <Activity strokeWidth={1.5} className="h-5 w-5 text-[var(--ae-status-fault)]" />
                <span className="font-medium text-[var(--ae-text-primary)]">Offline</span>
              </div>
              <p className="text-sm text-[var(--ae-text-secondary)]">
                Node is not responding. Check daemon status and network.
              </p>
            </div>
            <div className="p-4 rounded-lg bg-[var(--ae-bg-elevated)] border border-[var(--ae-border-subtle)]">
              <div className="flex items-center gap-2 mb-3">
                <Shield strokeWidth={1.5} className="h-5 w-5 text-[var(--ae-status-warn)]" />
                <span className="font-medium text-[var(--ae-text-primary)]">Pending Registration</span>
              </div>
              <p className="text-sm text-[var(--ae-text-secondary)]">
                Node created but not yet registered. Use the registration token.
              </p>
            </div>
            <div className="p-4 rounded-lg bg-[var(--ae-bg-elevated)] border border-[var(--ae-border-subtle)]">
              <div className="flex items-center gap-2 mb-3">
                <KeyRound strokeWidth={1.5} className="h-5 w-5 text-[var(--ae-text-secondary)]" />
                <span className="font-medium text-[var(--ae-text-primary)]">Key Rotation Due</span>
              </div>
              <p className="text-sm text-[var(--ae-text-secondary)]">
                Node keys should be rotated for security best practices.
              </p>
            </div>
          </div>
        </DocsCardContent>
      </DocsCard>

      {/* Node Resources */}
      <DocsCard className="border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)]">
        <DocsCardHeader>
          <DocsCardTitle className="text-[var(--ae-text-primary)]">Resource Monitoring</DocsCardTitle>
          <DocsCardDescription>Track node resource usage in real-time</DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent>
          <p className="mb-4 text-sm text-[var(--ae-text-secondary)]">
            Open any node from the dashboard to see live allocation bars, current free RAM and disk, daemon-reported hardware details, and the latest system snapshot from that machine.
          </p>
          <div className="grid gap-4 md:grid-cols-3">
            <div className="p-4 rounded-lg bg-[var(--ae-bg-elevated)] border border-[var(--ae-border-subtle)]">
              <div className="flex items-center gap-2 mb-2">
                <Cpu strokeWidth={1.5} className="h-5 w-5 text-[var(--ae-status-warn)]" />
                <span className="font-medium text-[var(--ae-text-primary)]">CPU Usage</span>
              </div>
              <p className="text-sm text-[var(--ae-text-secondary)]">
                Review assigned CPU capacity and server allocation on each node
              </p>
            </div>
            <div className="p-4 rounded-lg bg-[var(--ae-bg-elevated)] border border-[var(--ae-border-subtle)]">
              <div className="flex items-center gap-2 mb-2">
                <HardDrive strokeWidth={1.5} className="h-5 w-5 text-[var(--ae-status-live)]" />
                <span className="font-medium text-[var(--ae-text-primary)]">Memory</span>
              </div>
              <p className="text-sm text-[var(--ae-text-secondary)]">
                Track live free RAM alongside allocated server memory
              </p>
            </div>
            <div className="p-4 rounded-lg bg-[var(--ae-bg-elevated)] border border-[var(--ae-border-subtle)]">
              <div className="flex items-center gap-2 mb-2">
                <Network strokeWidth={1.5} className="h-5 w-5 text-[var(--ae-text-secondary)]" />
                <span className="font-medium text-[var(--ae-text-primary)]">Network</span>
              </div>
              <p className="text-sm text-[var(--ae-text-secondary)]">
                View daemon-reported host details, interfaces, and runtime status
              </p>
            </div>
          </div>
        </DocsCardContent>
      </DocsCard>

      {/* Node Cordon & Maintenance Drain */}
      <DocsCard className="border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)]">
        <DocsCardHeader>
          <DocsCardTitle className="text-[var(--ae-text-primary)]">Cordon &amp; Maintenance Drain</DocsCardTitle>
          <DocsCardDescription>
            Safely take nodes out of rotation before kernel patches, daemon upgrades, or hardware maintenance
          </DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent className="space-y-4">
          <p className="text-sm text-[var(--ae-text-secondary)]">
            From any node detail page or via the API, operators can cordon a node to block new
            server placements or initiate a full maintenance drain to evacuate ephemeral group
            servers cleanly before rebooting.
          </p>
          <div className="grid gap-3 md:grid-cols-3 text-sm">
            <div className="p-3 rounded-lg bg-[var(--ae-bg-elevated)] border border-[var(--ae-border-subtle)]">
              <p className="font-medium text-[var(--ae-text-primary)] mb-1">1. Cordon</p>
              <p className="text-xs text-[var(--ae-text-secondary)]">
                Marks the node unschedulable (<code className="bg-[var(--ae-bg-elevated)] text-[var(--ae-text-primary)] px-1 rounded">POST /api/nodes/:id/cordon</code>)
                while allowing existing servers to keep running.
              </p>
            </div>
            <div className="p-3 rounded-lg bg-[var(--ae-bg-elevated)] border border-[var(--ae-border-subtle)]">
              <p className="font-medium text-[var(--ae-text-primary)] mb-1">2. Drain &amp; Evacuate</p>
              <p className="text-xs text-[var(--ae-text-secondary)]">
                Evacuates group-managed instances (<code className="bg-[var(--ae-bg-elevated)] text-[var(--ae-text-primary)] px-1 rounded">POST /api/nodes/:id/drain</code>)
                with configurable grace timeouts and highlights any blocking standalone servers.
              </p>
            </div>
            <div className="p-3 rounded-lg bg-[var(--ae-bg-elevated)] border border-[var(--ae-border-subtle)]">
              <p className="font-medium text-[var(--ae-text-primary)] mb-1">3. Monitor &amp; Undrain</p>
              <p className="text-xs text-[var(--ae-text-secondary)]">
                Track live phase (<code className="bg-[var(--ae-bg-elevated)] text-[var(--ae-text-primary)] px-1 rounded">cordoned</code>,{' '}
                <code className="bg-[var(--ae-bg-elevated)] text-[var(--ae-text-primary)] px-1 rounded">draining</code>,{' '}
                <code className="bg-[var(--ae-bg-elevated)] text-[var(--ae-text-primary)] px-1 rounded">blocked</code>,{' '}
                <code className="bg-[var(--ae-bg-elevated)] text-[var(--ae-text-primary)] px-1 rounded">drained</code>) and resume
                scheduling with <code className="bg-[var(--ae-bg-elevated)] text-[var(--ae-text-primary)] px-1 rounded">POST /api/nodes/:id/drain/stop</code>.
              </p>
            </div>
          </div>
        </DocsCardContent>
      </DocsCard>

      {/* Key Concepts */}
      <DocsCard className="border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)]">
        <DocsCardHeader>
          <DocsCardTitle className="text-[var(--ae-text-primary)]">Key Concepts</DocsCardTitle>
          <DocsCardDescription>Important terms and concepts</DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent>
          <ul className="space-y-3 text-[var(--ae-text-secondary)]">
            <li className="flex items-start gap-2">
              <span className="text-[var(--ae-text-secondary)] mt-1">•</span>
              <span><strong className="text-[var(--ae-text-primary)]">Daemon:</strong> The software that runs on each node to manage servers</span>
            </li>
            <li className="flex items-start gap-2">
              <span className="text-[var(--ae-text-secondary)] mt-1">•</span>
              <span><strong className="text-[var(--ae-text-primary)]">FQDN:</strong> The fully qualified domain name or IP address of the node</span>
            </li>
            <li className="flex items-start gap-2">
              <span className="text-[var(--ae-text-secondary)] mt-1">•</span>
              <span><strong className="text-[var(--ae-text-primary)]">Allocations:</strong> Port assignments available for servers on a node</span>
            </li>
            <li className="flex items-start gap-2">
              <span className="text-[var(--ae-text-secondary)] mt-1">•</span>
              <span><strong className="text-[var(--ae-text-primary)]">Registration Token:</strong> One-time JWT token used to securely register a daemon with the panel</span>
            </li>
            <li className="flex items-start gap-2">
              <span className="text-[var(--ae-text-secondary)] mt-1">•</span>
              <span><strong className="text-[var(--ae-text-primary)]">RSA Key Pair:</strong> Cryptographic keys used for mutual authentication between panel and node</span>
            </li>
            <li className="flex items-start gap-2">
              <span className="text-[var(--ae-text-secondary)] mt-1">•</span>
              <span><strong className="text-[var(--ae-text-primary)]">Key Rotation:</strong> Periodic regeneration of authentication keys (recommended every 90 days)</span>
            </li>
          </ul>
        </DocsCardContent>
      </DocsCard>
    </div>
  )
}
