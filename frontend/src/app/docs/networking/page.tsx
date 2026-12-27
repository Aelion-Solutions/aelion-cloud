import { DocsCard, DocsCardContent, DocsCardDescription, DocsCardHeader, DocsCardTitle, DocsCode } from '@/components/docs'
import { Tag } from '@/ui'
import { Metadata } from 'next'
import { 
  Network,
  Globe,
  Shield,
  Server,
  Router,
  Cloud,
  Lock,
  AlertTriangle,
  CheckCircle2,
  ExternalLink
} from 'lucide-react'

export const metadata: Metadata = {
  title: 'Networking Guide - Aelion Cloud',
  description: 'Configure networking, ports, proxies, and DNS for Aelion Cloud',
}

export default function NetworkingPage() {
  return (
    <div className="space-y-8">
      <div>
        <div className="flex items-center gap-3 mb-2">
          <Network strokeWidth={1.5} className="h-8 w-8 text-[var(--ae-text-secondary)]" />
          <h1 className="text-3xl font-medium text-[var(--ae-text-primary)]">Networking Guide</h1>
        </div>
        <p className="text-[var(--ae-text-secondary)]">
          Configure ports, proxies, DNS, and secure connections
        </p>
      </div>

      {/* Port Requirements */}
      <DocsCard className="border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)]">
        <DocsCardHeader>
          <div className="flex items-center gap-2">
            <Router strokeWidth={1.5} className="h-5 w-5 text-[var(--ae-status-warn)]" />
            <DocsCardTitle className="text-[var(--ae-text-primary)]">Port Requirements</DocsCardTitle>
          </div>
          <DocsCardDescription>Ports used by Aelion Cloud components</DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent className="space-y-4">
          <div className="overflow-x-auto">
            <table className="w-full text-sm">
              <thead>
                <tr className="border-b border-[var(--ae-border-subtle)]">
                  <th className="text-left py-2 px-3 text-[var(--ae-text-secondary)]">Service</th>
                  <th className="text-left py-2 px-3 text-[var(--ae-text-secondary)]">Port</th>
                  <th className="text-left py-2 px-3 text-[var(--ae-text-secondary)]">Protocol</th>
                  <th className="text-left py-2 px-3 text-[var(--ae-text-secondary)]">Description</th>
                </tr>
              </thead>
              <tbody>
                <tr className="border-b border-[var(--ae-border-subtle)]">
                  <td className="py-2 px-3 text-[var(--ae-text-primary)]">Panel</td>
                  <td className="py-2 px-3"><code className="text-[var(--ae-status-live)]">80 / 443</code></td>
                  <td className="py-2 px-3 text-[var(--ae-text-secondary)]">TCP</td>
                  <td className="py-2 px-3 text-[var(--ae-text-secondary)]">UI, REST /api, and Connect-RPC /rpc (browsers and daemons)</td>
                </tr>
                <tr className="border-b border-[var(--ae-border-subtle)]">
                  <td className="py-2 px-3 text-[var(--ae-text-primary)]">Panel (dev)</td>
                  <td className="py-2 px-3"><code className="text-[var(--ae-status-live)]">8080</code></td>
                  <td className="py-2 px-3 text-[var(--ae-text-secondary)]">TCP</td>
                  <td className="py-2 px-3 text-[var(--ae-text-secondary)]">yarn dev:backend - Next.js on :3000 rewrites here</td>
                </tr>
                <tr className="border-b border-[var(--ae-border-subtle)]">
                  <td className="py-2 px-3 text-[var(--ae-text-primary)]">Minecraft (Java)</td>
                  <td className="py-2 px-3"><code className="text-[var(--ae-status-live)]">25565+</code></td>
                  <td className="py-2 px-3 text-[var(--ae-text-secondary)]">TCP</td>
                  <td className="py-2 px-3 text-[var(--ae-text-secondary)]">Game servers (configurable)</td>
                </tr>
              </tbody>
            </table>
          </div>

          <div className="flex items-start gap-2 p-3 rounded-lg bg-[var(--ae-bg-elevated)] border border-[var(--ae-border-subtle)]">
            <AlertTriangle strokeWidth={1.5} className="h-4 w-4 text-[var(--ae-status-warn)] mt-0.5" />
            <p className="text-sm text-[var(--ae-text-secondary)]">
              <strong className="text-[var(--ae-status-warn)]">Security:</strong> In production, daemons should connect to <code className="bg-[var(--ae-bg-elevated)] text-[var(--ae-text-primary)] px-1 rounded">https://panel.example.com/rpc</code> on the same origin as the dashboard. Optional Caddy terminates TLS and reverse-proxies h2c to the panel on port 80.
            </p>
          </div>
        </DocsCardContent>
      </DocsCard>

      {/* Firewall Configuration */}
      <DocsCard className="border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)]">
        <DocsCardHeader>
          <div className="flex items-center gap-2">
            <Shield strokeWidth={1.5} className="h-5 w-5 text-[var(--ae-status-warn)]" />
            <DocsCardTitle className="text-[var(--ae-text-primary)]">Firewall Configuration</DocsCardTitle>
          </div>
        </DocsCardHeader>
        <DocsCardContent className="space-y-4">
          <div className="grid gap-4 md:grid-cols-2">
            {/* UFW */}
            <div className="p-4 rounded-lg bg-[var(--ae-bg-elevated)] border border-[var(--ae-border-subtle)]">
              <h4 className="font-semibold text-[var(--ae-text-primary)] mb-3">UFW (Ubuntu/Debian)</h4>
                              <DocsCode lang="bash" code={`# Panel server
sudo ufw allow 80/tcp      # HTTP
sudo ufw allow 443/tcp     # HTTPS

# Node server - outbound to panel HTTPS; game ports inbound for players
sudo ufw allow out to PANEL_IP port 443
sudo ufw allow 25565:25600/tcp   # Game ports`} />
            </div>

            {/* firewalld */}
            <div className="p-4 rounded-lg bg-[var(--ae-bg-elevated)] border border-[var(--ae-border-subtle)]">
              <h4 className="font-semibold text-[var(--ae-text-primary)] mb-3">firewalld (CentOS/RHEL)</h4>
                              <DocsCode lang="bash" code={`# Panel server
firewall-cmd --permanent --add-service=http
firewall-cmd --permanent --add-service=https

# Node server
firewall-cmd --permanent --add-port=25565-25600/tcp
firewall-cmd --reload`} />
            </div>
          </div>
        </DocsCardContent>
      </DocsCard>

      {/* Reverse Proxy */}
      <DocsCard className="border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)]">
        <DocsCardHeader>
          <div className="flex items-center gap-2">
            <Server strokeWidth={1.5} className="h-5 w-5 text-[var(--ae-text-secondary)]" />
            <DocsCardTitle className="text-[var(--ae-text-primary)]">Reverse Proxy Setup</DocsCardTitle>
          </div>
          <DocsCardDescription>Recommended for production deployments</DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent className="space-y-4">
          <p className="text-[var(--ae-text-primary)]">
            A reverse proxy handles SSL termination, load balancing, and provides an additional 
            security layer between users and your application. In production, use <code className="bg-[var(--ae-bg-elevated)] text-[var(--ae-text-primary)] px-1 rounded">https://panel.example.com/rpc</code> for daemon connections; the repo&apos;s <code className="bg-[var(--ae-bg-elevated)] text-[var(--ae-text-primary)] px-1 rounded">docker/Caddyfile</code> is the routing source of truth.
          </p>

          {/* Nginx */}
          <div className="p-4 rounded-lg bg-[var(--ae-bg-elevated)] border border-[var(--ae-border-subtle)]">
            <div className="flex items-center gap-2 mb-3">
              <Tag className="bg-[var(--ae-bg-elevated)] text-[var(--ae-status-live)] border-[var(--ae-border-subtle)]">Recommended</Tag>
              <span className="font-semibold text-[var(--ae-text-primary)]">Nginx Configuration</span>
            </div>
                          <DocsCode lang="nginx" code={/* nosemgrep: javascript.lang.correctness.missing-template-string-indicator.missing-template-string-indicator */ `server {
    listen 80;
    listen 443 ssl http2;
    server_name panel.example.com;

    ssl_certificate /etc/ssl/certs/panel.crt;
    ssl_certificate_key /etc/ssl/private/panel.key;

    # Connect-RPC (panel streams + daemon sessions) needs HTTP/2 to the panel.
    location /rpc/ {
        grpc_pass grpc://127.0.0.1:80;
        grpc_set_header Host $host;
        grpc_set_header X-Real-IP $remote_addr;
        grpc_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        grpc_set_header X-Forwarded-Proto $scheme;
    }

    location / {
        proxy_pass http://127.0.0.1:80;
        proxy_http_version 1.1;
        proxy_set_header Upgrade $http_upgrade;
        proxy_set_header Connection 'upgrade';
        proxy_set_header Host $host;
        proxy_set_header X-Real-IP $remote_addr;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto $scheme;
        proxy_cache_bypass $http_upgrade;
    }
}`} />
          </div>

          {/* Caddy */}
          <div className="p-4 rounded-lg bg-[var(--ae-bg-elevated)] border border-[var(--ae-border-subtle)]">
            <span className="font-semibold text-[var(--ae-text-primary)]">Caddy (Auto SSL)</span>
                          <DocsCode lang="caddyfile" code={/* nosemgrep: javascript.lang.correctness.missing-template-string-indicator.missing-template-string-indicator */ `panel.example.com {
    reverse_proxy localhost:80 {
        transport http {
            versions h2c
        }
    }
}`} />
          </div>
        </DocsCardContent>
      </DocsCard>

      {/* Cloudflare Tunnel */}
      <DocsCard className="bg-[var(--ae-bg-elevated)] border-[var(--ae-border-subtle)]">
        <DocsCardHeader>
          <div className="flex items-center gap-2">
            <Cloud strokeWidth={1.5} className="h-5 w-5 text-[var(--ae-text-secondary)]" />
            <DocsCardTitle className="text-[var(--ae-text-secondary)]">Cloudflare Tunnel</DocsCardTitle>
          </div>
          <DocsCardDescription>Zero Trust access without port forwarding</DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent className="space-y-4">
          <p className="text-[var(--ae-text-primary)]">
            Cloudflare Tunnel creates an encrypted tunnel from your server to Cloudflare&apos;s edge, 
            eliminating the need to expose ports to the internet.
          </p>

          <div className="grid gap-3 md:grid-cols-2">
            <div className="p-3 rounded-lg bg-[var(--ae-bg-elevated)] border border-[var(--ae-border-subtle)]">
              <CheckCircle2 strokeWidth={1.5} className="h-5 w-5 text-[var(--ae-status-live)] mb-2" />
              <span className="font-medium text-[var(--ae-text-primary)] block">Benefits</span>
              <ul className="text-sm text-[var(--ae-text-secondary)] mt-1 space-y-1">
                <li>• No open inbound ports</li>
                <li>• Free automatic SSL</li>
                <li>• DDoS protection</li>
                <li>• Works behind NAT/CGNAT</li>
              </ul>
            </div>
            <div className="p-3 rounded-lg bg-[var(--ae-bg-elevated)] border border-[var(--ae-border-subtle)]">
              <AlertTriangle strokeWidth={1.5} className="h-5 w-5 text-[var(--ae-status-warn)] mb-2" />
              <span className="font-medium text-[var(--ae-text-primary)] block">Limitations</span>
              <ul className="text-sm text-[var(--ae-text-secondary)] mt-1 space-y-1">
                <li>• Web panel only (HTTP/HTTPS)</li>
                <li>• Minecraft servers need separate solution</li>
                <li>• Adds latency (~10-50ms)</li>
              </ul>
            </div>
          </div>

          <div className="p-4 rounded-lg bg-[var(--ae-bg-elevated)] border border-[var(--ae-border-subtle)]">
            <h4 className="font-semibold text-[var(--ae-text-primary)] mb-3">Setup Steps</h4>
            <ol className="list-decimal list-inside text-sm text-[var(--ae-text-secondary)] space-y-2">
              <li>Install cloudflared: <code className="text-[var(--ae-text-primary)]">curl -L https://github.com/cloudflare/cloudflared/releases/latest/download/cloudflared-linux-amd64 -o /usr/local/bin/cloudflared</code></li>
              <li>Login: <code className="text-[var(--ae-text-primary)]">cloudflared tunnel login</code></li>
              <li>Create tunnel: <code className="text-[var(--ae-text-primary)]">cloudflared tunnel create aelion-panel</code></li>
              <li>Point the tunnel at the panel listener (<code className="text-[var(--ae-text-primary)]">http://localhost:80</code> in production, or <code className="text-[var(--ae-text-primary)]">http://localhost:8080</code> in dev)</li>
              <li>UI, <code className="bg-[var(--ae-bg-elevated)] text-[var(--ae-text-primary)] px-1 rounded">/api</code>, and <code className="bg-[var(--ae-bg-elevated)] text-[var(--ae-text-primary)] px-1 rounded">/rpc</code> share that origin - no separate daemon RPC port</li>
              <li>Run as service: <code className="text-[var(--ae-text-primary)]">cloudflared service install</code></li>
            </ol>
          </div>
        </DocsCardContent>
      </DocsCard>

      {/* DNS Configuration */}
      <DocsCard className="border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)]">
        <DocsCardHeader>
          <div className="flex items-center gap-2">
            <Globe strokeWidth={1.5} className="h-5 w-5 text-[var(--ae-text-secondary)]" />
            <DocsCardTitle className="text-[var(--ae-text-primary)]">DNS Configuration</DocsCardTitle>
          </div>
        </DocsCardHeader>
        <DocsCardContent className="space-y-4">
          <p className="text-[var(--ae-text-primary)]">
            Proper DNS setup enables users to connect using friendly domain names instead of IP addresses.
          </p>

          <div className="overflow-x-auto">
            <table className="w-full text-sm">
              <thead>
                <tr className="border-b border-[var(--ae-border-subtle)]">
                  <th className="text-left py-2 px-3 text-[var(--ae-text-secondary)]">Type</th>
                  <th className="text-left py-2 px-3 text-[var(--ae-text-secondary)]">Name</th>
                  <th className="text-left py-2 px-3 text-[var(--ae-text-secondary)]">Value</th>
                  <th className="text-left py-2 px-3 text-[var(--ae-text-secondary)]">Purpose</th>
                </tr>
              </thead>
              <tbody>
                <tr className="border-b border-[var(--ae-border-subtle)]">
                  <td className="py-2 px-3"><Tag tone="neutral" className="text-[var(--ae-text-secondary)]">A</Tag></td>
                  <td className="py-2 px-3 text-[var(--ae-text-primary)]">panel</td>
                  <td className="py-2 px-3 text-[var(--ae-text-secondary)]">YOUR_IP</td>
                  <td className="py-2 px-3 text-[var(--ae-text-secondary)]">Panel domain</td>
                </tr>
                <tr className="border-b border-[var(--ae-border-subtle)]">
                  <td className="py-2 px-3"><Tag tone="neutral" className="text-[var(--ae-text-secondary)]">SRV</Tag></td>
                  <td className="py-2 px-3 text-[var(--ae-text-primary)]">_minecraft._tcp.play</td>
                  <td className="py-2 px-3 text-[var(--ae-text-secondary)]">0 5 25565 node1.example.com</td>
                  <td className="py-2 px-3 text-[var(--ae-text-secondary)]">Java server</td>
                </tr>
                <tr className="border-b border-[var(--ae-border-subtle)]">
                  <td className="py-2 px-3"><Tag tone="neutral" className="text-[var(--ae-text-secondary)]">A</Tag></td>
                  <td className="py-2 px-3 text-[var(--ae-text-primary)]">node1</td>
                  <td className="py-2 px-3 text-[var(--ae-text-secondary)]">NODE_IP</td>
                  <td className="py-2 px-3 text-[var(--ae-text-secondary)]">Node domain</td>
                </tr>
                <tr>
                  <td className="py-2 px-3"><Tag tone="neutral" className="text-[var(--ae-status-live)]">CNAME</Tag></td>
                  <td className="py-2 px-3 text-[var(--ae-text-primary)]">mc</td>
                  <td className="py-2 px-3 text-[var(--ae-text-secondary)]">node1.example.com</td>
                  <td className="py-2 px-3 text-[var(--ae-text-secondary)]">Friendly alias</td>
                </tr>
              </tbody>
            </table>
          </div>

          <div className="p-3 rounded-lg bg-[var(--ae-bg-elevated)] border border-[var(--ae-border-subtle)]">
            <p className="text-sm text-[var(--ae-text-secondary)]">
              <strong className="text-[var(--ae-text-primary)]">SRV Records:</strong> Allow players to connect 
              using <code className="text-[var(--ae-status-live)]">play.example.com</code> instead of 
              <code className="text-[var(--ae-status-live)]">play.example.com:25565</code>
            </p>
          </div>
        </DocsCardContent>
      </DocsCard>

      {/* SSL/TLS */}
      <DocsCard className="border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)]">
        <DocsCardHeader>
          <div className="flex items-center gap-2">
            <Lock strokeWidth={1.5} className="h-5 w-5 text-[var(--ae-status-live)]" />
            <DocsCardTitle className="text-[var(--ae-text-primary)]">SSL/TLS Certificates</DocsCardTitle>
          </div>
        </DocsCardHeader>
        <DocsCardContent className="space-y-4">
          <div className="grid gap-4 md:grid-cols-2">
            <div className="p-4 rounded-lg bg-[var(--ae-bg-elevated)] border border-[var(--ae-border-subtle)]">
              <h4 className="font-semibold text-[var(--ae-text-primary)] mb-2">Let&apos;s Encrypt (Free)</h4>
                              <DocsCode lang="bash" code={`# Install certbot
sudo apt install certbot

# Standalone (stop web server first)
certbot certonly --standalone -d panel.example.com

# With Nginx
certbot --nginx -d panel.example.com

# Auto-renewal
certbot renew --dry-run`} />
            </div>

            <div className="p-4 rounded-lg bg-[var(--ae-bg-elevated)] border border-[var(--ae-border-subtle)]">
              <h4 className="font-semibold text-[var(--ae-text-primary)] mb-2">Self-Signed (Dev Only)</h4>
                              <DocsCode lang="bash" code={`# Generate self-signed cert
openssl req -x509 -nodes -days 365 \
  -newkey rsa:2048 \
  -keyout panel.key \
  -out panel.crt \
  -subj "/CN=panel.local"`} />
              <p className="mt-2 flex items-center gap-1.5 text-xs text-[var(--ae-status-warn)]">
                <AlertTriangle strokeWidth={1.5} className="h-3.5 w-3.5 shrink-0" aria-hidden="true" />
                <span>Browsers will show warnings for self-signed certificates</span>
              </p>
            </div>
          </div>
        </DocsCardContent>
      </DocsCard>

      {/* Game Server Proxies */}
      <DocsCard className="border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)]">
        <DocsCardHeader>
          <div className="flex items-center gap-2">
            <Server strokeWidth={1.5} className="h-5 w-5 text-[var(--ae-text-secondary)]" />
            <DocsCardTitle className="text-[var(--ae-text-primary)]">Minecraft Proxy Networks</DocsCardTitle>
          </div>
          <DocsCardDescription>Connect multiple servers under one domain</DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent className="space-y-4">
          <p className="text-[var(--ae-text-primary)]">
            Proxy software allows players to connect to a single address and be routed to different 
            backend servers based on configuration.
          </p>

          <div className="grid gap-3 md:grid-cols-3">
            {[
              { name: 'Velocity', desc: 'Modern, high-performance (recommended)', color: 'emerald' },
              { name: 'BungeeCord', desc: 'Original proxy, widely supported', color: 'amber' },
              { name: 'Waterfall', desc: 'BungeeCord fork with improvements', color: 'blue' },
            ].map((proxy) => (
              <div key={proxy.name} className={`p-3 rounded-lg bg-[var(--ae-bg-elevated)] border border-${proxy.color}-500/20`}>
                <span className={`font-medium text-${proxy.color}-400`}>{proxy.name}</span>
                <p className="text-sm text-[var(--ae-text-secondary)] mt-1">{proxy.desc}</p>
              </div>
            ))}
          </div>

          <div className="flex items-start gap-2 p-3 rounded-lg bg-[var(--ae-bg-elevated)] border border-[var(--ae-border-subtle)]">
            <CheckCircle2 strokeWidth={1.5} className="h-4 w-4 text-[var(--ae-status-live)] mt-0.5" />
            <p className="text-sm text-[var(--ae-text-secondary)]">
              <strong className="text-[var(--ae-status-live)]">Tip:</strong> Enable modern forwarding in Velocity 
              for better security. Set <code className="text-[var(--ae-status-live)]">player-info-forwarding-mode = &quot;modern&quot;</code>
            </p>
          </div>
        </DocsCardContent>
      </DocsCard>

      {/* Resources */}
      <DocsCard className="border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)]">
        <DocsCardHeader>
          <DocsCardTitle className="text-[var(--ae-text-primary)]">Additional Resources</DocsCardTitle>
        </DocsCardHeader>
        <DocsCardContent>
          <div className="grid gap-3 md:grid-cols-2">
            {[
              { name: 'Cloudflare Tunnel Docs', url: 'https://developers.cloudflare.com/cloudflare-one/connections/connect-networks/' },
              { name: 'Let\'s Encrypt', url: 'https://letsencrypt.org/getting-started/' },
              { name: 'Velocity Wiki', url: 'https://docs.papermc.io/velocity' },
              { name: 'Nginx Docs', url: 'https://nginx.org/en/docs/' },
            ].map((link) => (
              <a
                key={link.name}
                href={link.url}
                target="_blank"
                rel="noopener noreferrer"
                className="flex items-center gap-2 p-3 rounded-lg bg-[var(--ae-bg-elevated)] border border-[var(--ae-border-subtle)] hover:border-[var(--ae-border-control)] transition-[color,background-color,border-color] duration-[var(--ae-duration-fast)] ease-[var(--ae-ease)]"
              >
                <ExternalLink strokeWidth={1.5} className="h-4 w-4 text-[var(--ae-text-secondary)]" />
                <span className="text-[var(--ae-text-primary)]">{link.name}</span>
              </a>
            ))}
          </div>
        </DocsCardContent>
      </DocsCard>
    </div>
  )
}
