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
  Shield,
} from 'lucide-react'

export const metadata: Metadata = {
  title: 'Exposing to the Internet - Aelion Cloud',
  description: 'Reverse proxy, HTTP/2 h2c, Connect-RPC streaming timeouts, native TLS, and Cloudflare Tunnel setup',
}

const PORT_MATRIX = [
  { port: '443 / TCP', service: 'HTTPS (Proxy or native TLS)', publicFlag: 'Yes', notes: 'Public dashboard, REST /api, and Connect-RPC /rpc.' },
  { port: '80 / TCP', service: 'HTTP redirect / ACME', publicFlag: 'Redirect', notes: 'Redirects to HTTPS when public; internal h2c upstream when behind a proxy.' },
  { port: '25565+ / TCP', service: 'Minecraft servers / proxies', publicFlag: 'Yes (nodes)', notes: 'Direct player traffic on daemon hosts.' },
  { port: '2222 / TCP', service: 'Daemon SFTP', publicFlag: 'Optional', notes: 'Expose only when AELION_SFTP_ENABLED=true.' },
  { port: '5432, 6379', service: 'PostgreSQL, Redis', publicFlag: 'No', notes: 'Bind to loopback or private network only.' },
] as const

const CHECKLIST = [
  'Terminate TLS 1.2+ with valid certificates (Caddy ACME, Certbot, or native TLS_CERT/TLS_KEY).',
  'Set TRUST_PROXY=true in /etc/aelion/panel.env whenever a reverse proxy terminates TLS.',
  'Set AELION_PUBLIC_URL=https://panel.example.com so daemon registration commands and redirects use the public origin.',
  'Keep public user registration disabled (NEXT_PUBLIC_FEATURE_REGISTRATION=false) and require TOTP 2FA for administrator accounts.',
  'Restrict PostgreSQL (5432) and Redis (6379) to loopback or an internal VPC/Docker network.',
  'Verify Connect-RPC /rpc streams survive idle periods (disable proxy buffering and raise read/send timeouts to 3600s).',
] as const

export default function ExposeToInternetPage() {
  return (
    <div className="space-y-8">
      <div>
        <div className="mb-2 flex items-center gap-3">
          <Globe strokeWidth={1.5} className="h-8 w-8 text-[var(--ae-text-secondary)]" aria-hidden="true" />
          <h1 className="text-3xl font-medium text-[var(--ae-text-primary)]">Exposing to the Internet</h1>
        </div>
        <p className="text-[var(--ae-text-secondary)]">
          Terminate TLS and forward HTTP/2 Connect-RPC streams cleanly using Caddy, Nginx, native panel TLS, or Cloudflare Tunnel.
        </p>
      </div>

      {/* Traffic Flow */}
      <DocsCard>
        <DocsCardHeader>
          <DocsCardTitle>Single-Origin Architecture</DocsCardTitle>
          <DocsCardDescription>UI, REST /api, and Connect-RPC /rpc share one listener</DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent className="space-y-4">
          <DocsCode
            lang="text"
            code={`Browsers + Daemons (HTTPS / HTTP/2 on :443)
          │
          ▼
Reverse Proxy (Caddy / Nginx) ── TLS termination
          │  HTTP/2 cleartext (h2c) to 127.0.0.1:80
          ▼
    aelion-panel (:80)
    ├── /       Embedded static dashboard
    ├── /api/*  REST endpoints & SSE
    └── /rpc/*  Connect-RPC (daemon sessions + console streams)`}
          />
          <DocsAlert tone="warn">
            <AlertTriangle strokeWidth={1.5} aria-hidden="true" />
            <DocsAlertTitle>Production cleartext guard</DocsAlertTitle>
            <DocsAlertDescription>
              When <code className="text-[var(--ae-text-primary)]">AELION_ENV=production</code>,{' '}
              <code className="text-[var(--ae-text-primary)]">aelion-panel</code> refuses to start in cleartext unless at least one of these is set:{' '}
              <code className="text-[var(--ae-text-primary)]">TLS_CERT</code> + <code className="text-[var(--ae-text-primary)]">TLS_KEY</code>,{' '}
              <code className="text-[var(--ae-text-primary)]">TRUST_PROXY=true</code> (behind a TLS proxy), or{' '}
              <code className="text-[var(--ae-text-primary)]">DAEMON_RPC_ALLOW_CLEARTEXT=true</code> (isolated private networks only).
            </DocsAlertDescription>
          </DocsAlert>
        </DocsCardContent>
      </DocsCard>

      {/* Caddy */}
      <DocsCard>
        <DocsCardHeader>
          <div className="flex items-center gap-2">
            <Network strokeWidth={1.5} className="h-5 w-5 text-[var(--ae-status-live)]" aria-hidden="true" />
            <DocsCardTitle>Option 1: Caddy (Recommended)</DocsCardTitle>
            <Tag tone="live">Reference Stack</Tag>
          </div>
          <DocsCardDescription>Automatic ACME certificates and native h2c upstream transport matching docker/Caddyfile</DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent className="space-y-4">
          <p className="text-sm text-[var(--ae-text-secondary)]">
            Caddy speaks HTTP/2 cleartext (<code className="text-[var(--ae-text-primary)]">h2c</code>) upstream with a single{' '}
            <code className="text-[var(--ae-text-primary)]">reverse_proxy</code> block, handling both browser requests and long-lived Connect-RPC daemon streams without splitting locations.
          </p>
          <DocsCode
            lang="caddyfile"
            filename="/etc/caddy/Caddyfile"
            code={/* nosemgrep: javascript.lang.correctness.missing-template-string-indicator.missing-template-string-indicator */ `{
    email admin@example.com
}

panel.example.com {
    encode gzip zstd

    header {
        X-Frame-Options "DENY"
        X-Content-Type-Options "nosniff"
        Referrer-Policy "strict-origin-when-cross-origin"
        -Server
    }

    reverse_proxy 127.0.0.1:80 {
        transport http {
            versions h2c
        }
        flush_interval -1
        header_up Host {host}
        header_up X-Real-IP {remote_host}
        header_up X-Forwarded-For {remote_host}
        header_up X-Forwarded-Proto {scheme}
    }
}`}
          />
        </DocsCardContent>
      </DocsCard>

      {/* Nginx */}
      <DocsCard>
        <DocsCardHeader>
          <div className="flex items-center gap-2">
            <Network strokeWidth={1.5} className="h-5 w-5 text-[var(--ae-text-secondary)]" aria-hidden="true" />
            <DocsCardTitle>Option 2: Nginx</DocsCardTitle>
          </div>
          <DocsCardDescription>Separate gRPC/h2c upstream for /rpc/ with explicit streaming timeouts</DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent className="space-y-4">
          <p className="text-sm text-[var(--ae-text-secondary)]">
            Nginx&apos;s standard <code className="text-[var(--ae-text-primary)]">proxy_pass</code> only speaks HTTP/1.1 upstream.
            Route <code className="text-[var(--ae-text-primary)]">/rpc/</code> through <code className="text-[var(--ae-text-primary)]">grpc_pass</code> (HTTP/2 h2c)
            and raise read/send timeouts to prevent Nginx from dropping idle daemon or console streams after 60 seconds.
          </p>
          <DocsCode
            lang="nginx"
            filename="/etc/nginx/sites-available/aelion-panel.conf"
            code={/* nosemgrep: javascript.lang.correctness.missing-template-string-indicator.missing-template-string-indicator */ `server {
    listen 80;
    server_name panel.example.com;
    return 301 https://$host$request_uri;
}

server {
    listen 443 ssl;
    http2 on;
    server_name panel.example.com;

    ssl_certificate /etc/letsencrypt/live/panel.example.com/fullchain.pem;
    ssl_certificate_key /etc/letsencrypt/live/panel.example.com/privkey.pem;

    # Connect-RPC bidirectional daemon sessions and live console streams (HTTP/2 h2c)
    location /rpc/ {
        grpc_pass grpc://127.0.0.1:80;
        grpc_read_timeout 3600s;
        grpc_send_timeout 3600s;
        grpc_socket_keepalive on;
        grpc_set_header Host $host;
        grpc_set_header X-Real-IP $remote_addr;
        grpc_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        grpc_set_header X-Forwarded-Proto $scheme;
    }

    # Dashboard UI, REST /api, and WebSocket/SSE streams
    location / {
        proxy_pass http://127.0.0.1:80;
        proxy_http_version 1.1;
        proxy_buffering off;
        proxy_read_timeout 3600s;
        proxy_send_timeout 3600s;
        proxy_set_header Upgrade $http_upgrade;
        proxy_set_header Connection "upgrade";
        proxy_set_header Host $host;
        proxy_set_header X-Real-IP $remote_addr;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto $scheme;
    }
}`}
          />
        </DocsCardContent>
      </DocsCard>

      {/* Native TLS & Cloudflare Tunnel */}
      <div className="grid gap-4 md:grid-cols-2">
        <DocsCard>
          <DocsCardHeader>
            <div className="flex items-center gap-2">
              <Lock strokeWidth={1.5} className="h-5 w-5 text-[var(--ae-text-secondary)]" aria-hidden="true" />
              <DocsCardTitle>Option 3: Native Panel TLS</DocsCardTitle>
            </div>
            <DocsCardDescription>Direct HTTPS without an external reverse proxy</DocsCardDescription>
          </DocsCardHeader>
          <DocsCardContent className="space-y-3 text-sm text-[var(--ae-text-secondary)]">
            <p>
              Set <code className="text-[var(--ae-text-primary)]">TLS_CERT</code> and <code className="text-[var(--ae-text-primary)]">TLS_KEY</code> in{' '}
              <code className="text-[var(--ae-text-primary)]">/etc/aelion/panel.env</code>. The panel binds HTTPS/HTTP2 on{' '}
              <code className="text-[var(--ae-text-primary)]">HTTPS_PORT</code> (443) and redirects <code className="text-[var(--ae-text-primary)]">PORT</code> (80) to HTTPS.
            </p>
            <DocsCode
              lang="env"
              code={`AELION_ENV=production
PORT=80
HTTPS_PORT=443
TLS_CERT=/etc/letsencrypt/live/panel.example.com/fullchain.pem
TLS_KEY=/etc/letsencrypt/live/panel.example.com/privkey.pem
AELION_PUBLIC_URL=https://panel.example.com`}
            />
          </DocsCardContent>
        </DocsCard>

        <DocsCard>
          <DocsCardHeader>
            <div className="flex items-center gap-2">
              <Shield strokeWidth={1.5} className="h-5 w-5 text-[var(--ae-text-secondary)]" aria-hidden="true" />
              <DocsCardTitle>Option 4: Cloudflare Tunnel</DocsCardTitle>
            </div>
            <DocsCardDescription>Outbound-only HTTPS exposure behind NAT/CGNAT</DocsCardDescription>
          </DocsCardHeader>
          <DocsCardContent className="space-y-3 text-sm text-[var(--ae-text-secondary)]">
            <p>
              Point <code className="text-[var(--ae-text-primary)]">cloudflared</code> at <code className="text-[var(--ae-text-primary)]">http://127.0.0.1:80</code> with HTTP/2 origin
              protocol enabled (<code className="text-[var(--ae-text-primary)]">http2Origin: true</code>) and set <code className="text-[var(--ae-text-primary)]">TRUST_PROXY=true</code>.
            </p>
            <DocsCode
              lang="bash"
              code={`cloudflared tunnel create aelion-panel
cloudflared tunnel route dns aelion-panel panel.example.com
cloudflared tunnel run --protocol http2 aelion-panel`}
            />
            <p className="text-xs text-[var(--ae-text-muted)]">
              Cloudflare Tunnel proxies HTTP/HTTPS only; Minecraft player ports (25565+) still require direct TCP reachability on node hosts.
            </p>
          </DocsCardContent>
        </DocsCard>
      </div>

      {/* Option 5: Private Network / VPN */}
      <DocsCard>
        <DocsCardHeader>
          <div className="flex items-center gap-2">
            <Shield strokeWidth={1.5} className="h-5 w-5 text-[var(--ae-status-live)]" aria-hidden="true" />
            <DocsCardTitle>Option 5: Private Network or VPN (No Public Panel Exposure)</DocsCardTitle>
          </div>
          <DocsCardDescription>Keep the dashboard and /rpc reachable only over WireGuard, Tailscale, or a private LAN</DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent className="space-y-3 text-sm text-[var(--ae-text-secondary)]">
          <p>
            If only a small operator team manages your fleet, you do not need to expose the panel to the public internet at all.
            Bind or firewall ports 80/443 to your WireGuard, Tailscale, or private management VLAN interface while keeping game ports (25565+) public on Minecraft proxy nodes.
          </p>
          <ul className="list-disc space-y-1.5 pl-5">
            <li>Connect both operator browsers and remote daemons over the VPN mesh (TLS recommended, or <code className="text-[var(--ae-text-primary)]">DAEMON_RPC_ALLOW_CLEARTEXT=true</code> strictly inside an encrypted VPN).</li>
            <li>Keep host firewalls restrictive (default-deny inbound on the management interface) and still require TOTP 2FA on administrator accounts.</li>
          </ul>
        </DocsCardContent>
      </DocsCard>

      {/* Port Exposure Matrix */}
      <DocsCard>
        <DocsCardHeader>
          <DocsCardTitle>External Port Reference</DocsCardTitle>
        </DocsCardHeader>
        <DocsCardContent>
          <DocsTable>
            <DocsTableHeader>
              <DocsTableRow>
                <DocsTableHead>Port</DocsTableHead>
                <DocsTableHead>Service</DocsTableHead>
                <DocsTableHead>Expose Publicly</DocsTableHead>
                <DocsTableHead>Notes</DocsTableHead>
              </DocsTableRow>
            </DocsTableHeader>
            <DocsTableBody>
              {PORT_MATRIX.map((row) => (
                <DocsTableRow key={row.port}>
                  <DocsTableCell className="font-mono text-xs text-[var(--ae-text-primary)]">{row.port}</DocsTableCell>
                  <DocsTableCell className="font-medium text-[var(--ae-text-primary)]">{row.service}</DocsTableCell>
                  <DocsTableCell>
                    <Tag tone={row.publicFlag === 'No' ? 'fault' : row.publicFlag === 'Yes' ? 'live' : 'warn'}>
                      {row.publicFlag}
                    </Tag>
                  </DocsTableCell>
                  <DocsTableCell>{row.notes}</DocsTableCell>
                </DocsTableRow>
              ))}
            </DocsTableBody>
          </DocsTable>
        </DocsCardContent>
      </DocsCard>

      {/* Security Checklist */}
      <DocsCard className="bg-[var(--ae-bg-elevated)]">
        <DocsCardHeader>
          <DocsCardTitle>Pre-Exposure Verification Checklist</DocsCardTitle>
        </DocsCardHeader>
        <DocsCardContent>
          <ol className="list-decimal space-y-2 pl-5 text-sm text-[var(--ae-text-secondary)]">
            {CHECKLIST.map((item) => (
              <li key={item}>{item}</li>
            ))}
          </ol>
          <div className="mt-4 flex flex-wrap gap-4 border-t border-[var(--ae-border-subtle)] pt-4 text-sm">
            <Link
              href="/docs/networking"
              className="inline-flex items-center gap-1 text-[var(--ae-text-secondary)] transition-[color] duration-[var(--ae-duration-fast)] ease-[var(--ae-ease)] hover:text-[var(--ae-text-primary)]"
            >
              Networking &amp; Firewalls <ArrowRight strokeWidth={1.5} className="h-4 w-4" aria-hidden="true" />
            </Link>
            <Link
              href="/docs/security"
              className="inline-flex items-center gap-1 text-[var(--ae-text-secondary)] transition-[color] duration-[var(--ae-duration-fast)] ease-[var(--ae-ease)] hover:text-[var(--ae-text-primary)]"
            >
              Security Reference <ArrowRight strokeWidth={1.5} className="h-4 w-4" aria-hidden="true" />
            </Link>
          </div>
        </DocsCardContent>
      </DocsCard>
    </div>
  )
}
