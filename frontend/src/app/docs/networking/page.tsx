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
  AlertTriangle,
  ArrowRight,
  Globe,
  Lock,
  Network,
  Router,
  Server,
  Shield,
} from 'lucide-react'

export const metadata: Metadata = {
  title: 'Networking - Aelion Cloud',
  description: 'Port matrix, h2c vs TLS rules, proxy backend sync (SyncProxiesForChild), firewall rules, and DNS',
}

const PORT_TABLE = [
  { service: 'Panel HTTPS (or reverse proxy)', port: '443', proto: 'TCP', direction: 'Inbound to panel', notes: 'Public dashboard UI, REST /api, and Connect-RPC /rpc (browsers + daemons).' },
  { service: 'Panel HTTP / h2c', port: '80 (prod) / 8080 (dev)', proto: 'TCP', direction: 'Inbound or local upstream', notes: 'Redirects to 443 when TLS is active, or receives local h2c from Caddy/Nginx.' },
  { service: 'Daemon Connect-RPC', port: 'None (outbound to 443)', proto: 'TCP (HTTP/2)', direction: 'Outbound from node', notes: 'Daemons dial the panel /rpc endpoint; zero inbound daemon RPC ports. Legacy DAEMON_RPC_PORT is removed.' },
  { service: 'Daemon SFTP (optional)', port: '2222', proto: 'TCP', direction: 'Inbound to node', notes: 'Disabled by default. Enable with AELION_SFTP_ENABLED=true and advertise via AELION_PUBLIC_IP.' },
  { service: 'Minecraft Proxy (Velocity/BungeeCord)', port: '25565', proto: 'TCP', direction: 'Inbound to proxy node', notes: 'Public player entry point.' },
  { service: 'Minecraft Backend Servers', port: '25566+', proto: 'TCP', direction: 'Proxy node -> game node', notes: 'Keep firewalled to proxy node IPs only so players cannot bypass proxy forwarding.' },
  { service: 'Aelion Aero control port', port: '25580', proto: 'TCP', direction: 'Local only', notes: 'Never expose it publicly.' },
  { service: 'PostgreSQL / Redis', port: '5432 / 6379', proto: 'TCP', direction: 'Panel -> DB/Redis', notes: 'Bind to loopback or private network only.' },
] as const

const DNS_RECORDS = [
  { type: 'A', name: 'panel', value: '203.0.113.10', purpose: 'Panel UI, REST /api, and daemon Connect-RPC origin' },
  { type: 'A', name: 'proxy1', value: '203.0.113.20', purpose: 'Public Minecraft proxy host' },
  { type: 'A', name: 'node1', value: '203.0.113.21', purpose: 'Game server host / SFTP target' },
  { type: 'SRV', name: '_minecraft._tcp.play', value: '0 5 25565 proxy1.example.com', purpose: 'Lets players join play.example.com without specifying a port' },
] as const

export default function NetworkingPage() {
  return (
    <div className="space-y-8">
      <div>
        <div className="mb-2 flex items-center gap-3">
          <Network strokeWidth={1.5} className="h-8 w-8 text-[var(--ae-text-secondary)]" aria-hidden="true" />
          <h1 className="text-3xl font-medium text-[var(--ae-text-primary)]">Networking</h1>
        </div>
        <p className="text-[var(--ae-text-secondary)]">
          Port matrix, HTTP/2 h2c vs TLS transport rules, automatic proxy backend synchronization, firewall policies, and DNS records.
        </p>
      </div>

      {/* Exact Port Table */}
      <DocsCard>
        <DocsCardHeader>
          <div className="flex items-center gap-2">
            <Router strokeWidth={1.5} className="h-5 w-5 text-[var(--ae-text-secondary)]" aria-hidden="true" />
            <DocsCardTitle>Port Matrix</DocsCardTitle>
          </div>
          <DocsCardDescription>All TCP listeners and outbound flows across panel, daemon, and Minecraft hosts</DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent>
          <DocsTable>
            <DocsTableHeader>
              <DocsTableRow>
                <DocsTableHead>Component</DocsTableHead>
                <DocsTableHead>Port</DocsTableHead>
                <DocsTableHead>Protocol</DocsTableHead>
                <DocsTableHead>Direction</DocsTableHead>
                <DocsTableHead>Notes</DocsTableHead>
              </DocsTableRow>
            </DocsTableHeader>
            <DocsTableBody>
              {PORT_TABLE.map((row) => (
                <DocsTableRow key={row.service}>
                  <DocsTableCell className="font-medium text-[var(--ae-text-primary)]">{row.service}</DocsTableCell>
                  <DocsTableCell className="font-mono text-xs text-[var(--ae-text-primary)]">{row.port}</DocsTableCell>
                  <DocsTableCell className="font-mono text-xs">{row.proto}</DocsTableCell>
                  <DocsTableCell className="text-xs">{row.direction}</DocsTableCell>
                  <DocsTableCell>{row.notes}</DocsTableCell>
                </DocsTableRow>
              ))}
            </DocsTableBody>
          </DocsTable>
        </DocsCardContent>
      </DocsCard>

      {/* h2c Cleartext vs TLS */}
      <DocsCard>
        <DocsCardHeader>
          <div className="flex items-center gap-2">
            <Lock strokeWidth={1.5} className="h-5 w-5 text-[var(--ae-status-live)]" aria-hidden="true" />
            <DocsCardTitle>HTTP/2 h2c Cleartext vs TLS</DocsCardTitle>
          </div>
          <DocsCardDescription>Connect-RPC requires HTTP/2 framing for bidirectional daemon sessions</DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent className="space-y-4 text-sm text-[var(--ae-text-secondary)]">
          <div className="grid gap-3 md:grid-cols-2">
            <div className="rounded-[var(--ae-radius-md)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-elevated)] p-4">
              <div className="mb-1.5 flex items-center gap-2">
                <Tag tone="live">Production default</Tag>
                <span className="font-medium text-[var(--ae-text-primary)]">TLS on :443 (ALPN h2)</span>
              </div>
              <p>
                Terminate TLS either via Caddy/Nginx (<code className="text-[var(--ae-text-primary)]">TRUST_PROXY=true</code>, h2c over loopback to panel :80)
                or directly in <code className="text-[var(--ae-text-primary)]">aelion-panel</code> using <code className="text-[var(--ae-text-primary)]">TLS_CERT</code> and{' '}
                <code className="text-[var(--ae-text-primary)]">TLS_KEY</code>. Daemons connect to{' '}
                <code className="text-[var(--ae-text-primary)]">https://panel.example.com/rpc</code>.
              </p>
            </div>
            <div className="rounded-[var(--ae-radius-md)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-elevated)] p-4">
              <div className="mb-1.5 flex items-center gap-2">
                <Tag tone="warn">Isolated LAN / VPN only</Tag>
                <span className="font-medium text-[var(--ae-text-primary)]">Cleartext h2c</span>
              </div>
              <p>
                When <code className="text-[var(--ae-text-primary)]">AELION_ENV=production</code> and no TLS cert or reverse proxy is present,
                startup fails closed unless <code className="text-[var(--ae-text-primary)]">DAEMON_RPC_ALLOW_CLEARTEXT=true</code> is explicitly set.
                Use cleartext h2c only inside a VPN, a private VLAN, or loopback container links. Browser sign-in over HTTP also needs a private address, which Tailscale&apos;s 100.x range is not.
              </p>
            </div>
          </div>

          <p>
            For complete Caddyfile, Nginx <code className="text-[var(--ae-text-primary)]">grpc_pass</code> streaming timeout, Cloudflare Tunnel, and VPN (CGNAT) configs, see{' '}
            <Link
              href="/docs/deployment/expose"
              className="inline-flex items-center gap-1 text-[var(--ae-text-primary)] underline underline-offset-2"
            >
              Exposing to the Internet <ArrowRight strokeWidth={1.5} className="h-3.5 w-3.5" aria-hidden="true" />
            </Link>
          </p>
        </DocsCardContent>
      </DocsCard>

      {/* Proxy Networks & SyncProxiesForChild */}
      <DocsCard>
        <DocsCardHeader>
          <div className="flex items-center gap-2">
            <Server strokeWidth={1.5} className="h-5 w-5 text-[var(--ae-text-secondary)]" aria-hidden="true" />
            <DocsCardTitle>Minecraft Proxy Networks and Automatic Backend Sync</DocsCardTitle>
          </div>
          <DocsCardDescription>Topology relations, forwarding configuration, and SyncProxiesForChild</DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent className="space-y-4 text-sm text-[var(--ae-text-secondary)]">
          <div className="grid gap-3 md:grid-cols-2">
            {[
              { name: 'Velocity', badge: 'Recommended', detail: 'Modern forwarding (player-info-forwarding-mode = "modern") with shared secret.' },
              { name: 'BungeeCord', badge: 'Legacy', detail: 'Classic proxy; requires ip_forward: true and firewalled backend ports.' },
            ].map((proxy) => (
              <div key={proxy.name} className="rounded-[var(--ae-radius-md)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-elevated)] p-3.5">
                <div className="mb-1.5 flex items-center justify-between gap-2">
                  <span className="font-medium text-[var(--ae-text-primary)]">{proxy.name}</span>
                  <Tag tone={proxy.name === 'Velocity' ? 'live' : 'neutral'}>{proxy.badge}</Tag>
                </div>
                <p className="text-xs">{proxy.detail}</p>
              </div>
            ))}
          </div>

          <div className="rounded-[var(--ae-radius-md)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-elevated)] p-4">
            <p className="mb-2 font-medium text-[var(--ae-text-primary)]">Aelion Aero Proxy Attachment Rules</p>
            <ul className="list-disc space-y-1.5 pl-5 text-sm text-[var(--ae-text-secondary)]">
              <li>
                <strong className="font-medium text-[var(--ae-text-primary)]">Live in-memory registry:</strong> Attached backends are pushed directly into the proxy&apos;s live registry in memory, including stopped servers so named routes remain consistent.
              </li>
              <li>
                <strong className="font-medium text-[var(--ae-text-primary)]">Auto-join eligibility:</strong> Only running or starting servers with the <code className="text-[var(--ae-text-primary)]">lobby</code> or <code className="text-[var(--ae-text-primary)]">try</code> role are added to the proxy&apos;s automatic join/fallback order.
              </li>
              <li>
                <strong className="font-medium text-[var(--ae-text-primary)]">One proxy per backend:</strong> Each backend server attaches to at most one proxy at a time.
              </li>
              <li>
                <strong className="font-medium text-[var(--ae-text-primary)]">Automatic and manual sync:</strong> Linking a child (<code className="text-[var(--ae-text-primary)]">LinkChildToProxy</code>) enables forwarding and pushes routes; state changes trigger <code className="text-[var(--ae-text-primary)]">SyncProxiesForChild</code> on every parent proxy. Use <strong className="font-medium text-[var(--ae-text-primary)]">Force resync</strong> (<code className="text-[var(--ae-text-primary)]">POST /api/servers/:id/proxy-resync</code>) to re-apply the full live registry immediately.
              </li>
              <li>
                <strong className="font-medium text-[var(--ae-text-primary)]">Group attachment:</strong> Setting <code className="text-[var(--ae-text-primary)]">proxyServerId</code> on a server group automatically attaches scaled instances on creation and cleans them up on scale-down.
              </li>
              <li>
                <strong className="font-medium text-[var(--ae-text-primary)]">Safe detach behavior:</strong> Detaching a backend from its last proxy automatically restores <code className="text-[var(--ae-text-primary)]">online-mode=true</code> on the backend server.
              </li>
            </ul>
          </div>

          <DocsAlert tone="warn">
            <AlertTriangle strokeWidth={1.5} aria-hidden="true" />
            <DocsAlertTitle>Firewall backend Minecraft ports from the public internet</DocsAlertTitle>
            <DocsAlertDescription>
              Backend servers behind Velocity or BungeeCord run with <code className="text-[var(--ae-text-primary)]">online-mode=false</code>.
              Allow TCP <code className="text-[var(--ae-text-primary)]">25566+</code> only from your proxy host IP (or loopback/private VLAN) so attackers cannot join backend servers directly with spoofed UUIDs.
            </DocsAlertDescription>
          </DocsAlert>
        </DocsCardContent>
      </DocsCard>

      {/* Firewall Rules */}
      <DocsCard>
        <DocsCardHeader>
          <div className="flex items-center gap-2">
            <Shield strokeWidth={1.5} className="h-5 w-5 text-[var(--ae-status-warn)]" aria-hidden="true" />
            <DocsCardTitle>Firewall Rules</DocsCardTitle>
          </div>
          <DocsCardDescription>Least-privilege rules for panel, proxy, and backend node hosts</DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent className="space-y-4">
          <div className="grid gap-4 md:grid-cols-2">
            <DocsCode
              lang="bash"
              filename="UFW (Debian / Ubuntu)"
              code={`# Panel host
sudo ufw allow 80/tcp
sudo ufw allow 443/tcp

# Proxy host (public player entry)
sudo ufw allow 25565/tcp

# Backend game node (allow backends ONLY from proxy IP)
sudo ufw allow from 203.0.113.20 to any port 25566:25650 proto tcp
# Optional SFTP (only if AELION_SFTP_ENABLED=true)
# sudo ufw allow 2222/tcp`}
            />
            <DocsCode
              lang="bash"
              filename="firewalld (RHEL / Rocky / AlmaLinux)"
              code={`# Panel host
sudo firewall-cmd --permanent --add-service=http
sudo firewall-cmd --permanent --add-service=https
sudo firewall-cmd --reload

# Backend game node (proxy-only rich rule)
sudo firewall-cmd --permanent --add-rich-rule='
  rule family="ipv4" source address="203.0.113.20/32"
  port port="25566-25650" protocol="tcp" accept'
sudo firewall-cmd --reload`}
            />
          </div>
        </DocsCardContent>
      </DocsCard>

      {/* DNS Configuration */}
      <DocsCard>
        <DocsCardHeader>
          <div className="flex items-center gap-2">
            <Globe strokeWidth={1.5} className="h-5 w-5 text-[var(--ae-text-secondary)]" aria-hidden="true" />
            <DocsCardTitle>DNS Records</DocsCardTitle>
          </div>
          <DocsCardDescription>Example zone records for panel, proxy, and node hosts</DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent>
          <DocsTable>
            <DocsTableHeader>
              <DocsTableRow>
                <DocsTableHead>Type</DocsTableHead>
                <DocsTableHead>Name</DocsTableHead>
                <DocsTableHead>Target / Value</DocsTableHead>
                <DocsTableHead>Purpose</DocsTableHead>
              </DocsTableRow>
            </DocsTableHeader>
            <DocsTableBody>
              {DNS_RECORDS.map((row) => (
                <DocsTableRow key={`${row.type}-${row.name}`}>
                  <DocsTableCell><Tag tone="mono">{row.type}</Tag></DocsTableCell>
                  <DocsTableCell className="font-mono text-xs text-[var(--ae-text-primary)]">{row.name}</DocsTableCell>
                  <DocsTableCell className="font-mono text-xs">{row.value}</DocsTableCell>
                  <DocsTableCell>{row.purpose}</DocsTableCell>
                </DocsTableRow>
              ))}
            </DocsTableBody>
          </DocsTable>
        </DocsCardContent>
      </DocsCard>
    </div>
  )
}
