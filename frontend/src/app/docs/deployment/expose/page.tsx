import { DocsCard, DocsCardContent, DocsCardDescription, DocsCardHeader, DocsCardTitle, DocsCode } from '@/components/docs'
import { Metadata } from 'next'
import Link from 'next/link'
import { 
  Globe,
  Shield,
  Lock,
  Server,
  AlertTriangle,
  CheckCircle2,
  Info,
  ExternalLink,
  Network,
  Key,
} from 'lucide-react'

export const metadata: Metadata = {
  title: 'Exposing to the Internet - Aelion Cloud',
  description: 'How to safely expose your Aelion Cloud instance to the internet',
}

export default function ExposeToInternetPage() {
  return (
    <div className="space-y-8">
      <div>
        <div className="flex items-center gap-3 mb-2">
          <Globe strokeWidth={1.5} className="h-8 w-8 text-[var(--ae-text-secondary)]" />
          <h1 className="text-3xl font-medium text-[var(--ae-text-primary)]">Exposing to the Internet</h1>
        </div>
        <p className="text-[var(--ae-text-secondary)]">
          Learn how to safely make your panel accessible from anywhere
        </p>
      </div>

      {/* Warning */}
      <DocsCard className="bg-[var(--ae-bg-elevated)] border-[var(--ae-border-subtle)]">
        <DocsCardHeader className="pb-3">
          <div className="flex items-center gap-2">
            <AlertTriangle strokeWidth={1.5} className="h-5 w-5 text-[var(--ae-status-warn)]" />
            <DocsCardTitle className="text-[var(--ae-status-warn)]">Before You Begin</DocsCardTitle>
          </div>
        </DocsCardHeader>
        <DocsCardContent className="space-y-3 text-sm text-[var(--ae-text-secondary)]">
          <p>
            Exposing any service to the internet introduces security risks. Make sure you:
          </p>
          <ul className="space-y-1 ml-4">
            <li className="flex items-start gap-2">
              <span className="text-[var(--ae-status-warn)]">•</span>
              Understand the basics of network security
            </li>
            <li className="flex items-start gap-2">
              <span className="text-[var(--ae-status-warn)]">•</span>
              Have a plan for keeping your system updated
            </li>
            <li className="flex items-start gap-2">
              <span className="text-[var(--ae-status-warn)]">•</span>
              Use strong, unique passwords for all accounts
            </li>
            <li className="flex items-start gap-2">
              <span className="text-[var(--ae-status-warn)]">•</span>
              Enable two-factor authentication (2FA)
            </li>
          </ul>
        </DocsCardContent>
      </DocsCard>

      {/* Overview */}
      <DocsCard className="border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)]">
        <DocsCardHeader>
          <DocsCardTitle className="text-[var(--ae-text-primary)]">Architecture Overview</DocsCardTitle>
          <DocsCardDescription>How traffic flows to your panel</DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent className="space-y-4">
                    <DocsCode lang="text" code={`Internet → Firewall → Reverse Proxy (optional Caddy) → Aelion panel
                                ↓
                         SSL/TLS Termination
                                ↓
                         aelion-panel :80 (h2c)
                         UI + /api + /rpc`} />
          <p className="text-[var(--ae-text-secondary)] text-sm">
            In production, daemons should connect to <code className="bg-[var(--ae-bg-elevated)] text-[var(--ae-text-primary)] px-1 rounded">https://panel.yourdomain.com/rpc</code>.
            Optional Caddy terminates TLS and reverse-proxies h2c to the single panel listener. The panel binary also serves HTTPS on 443 when TLS certificates are configured. See <code className="bg-[var(--ae-bg-elevated)] text-[var(--ae-text-primary)] px-1 rounded">docker/Caddyfile</code> and <code className="bg-[var(--ae-bg-elevated)] text-[var(--ae-text-primary)] px-1 rounded">docker/README.md</code> as the source of truth.
          </p>
        </DocsCardContent>
      </DocsCard>

      {/* Method 1: Reverse Proxy */}
      <DocsCard className="border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)]">
        <DocsCardHeader>
          <div className="flex items-center gap-2">
            <Network strokeWidth={1.5} className="h-5 w-5 text-[var(--ae-text-secondary)]" />
            <DocsCardTitle className="text-[var(--ae-text-primary)]">Option 1: Reverse Proxy (Recommended)</DocsCardTitle>
          </div>
          <DocsCardDescription>Most secure and flexible approach</DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent className="space-y-4">
          <div className="grid gap-3 md:grid-cols-2">
            {[
              { icon: Lock, title: 'SSL/TLS', desc: 'Automatic HTTPS encryption' },
              { icon: Shield, title: 'DDoS Protection', desc: 'Built-in rate limiting' },
              { icon: Server, title: 'Load Balancing', desc: 'Scale across multiple servers' },
              { icon: Key, title: 'Access Control', desc: 'Application auth, 2FA, and firewall rules' },
            ].map((item) => (
              <div key={item.title} className="p-3 rounded-lg bg-[var(--ae-bg-elevated)] border border-[var(--ae-border-subtle)]">
                <div className="flex items-center gap-2 mb-1">
                  <item.icon className="h-4 w-4 text-[var(--ae-text-secondary)]" />
                  <span className="font-medium text-[var(--ae-text-primary)]">{item.title}</span>
                </div>
                <p className="text-sm text-[var(--ae-text-secondary)]">{item.desc}</p>
              </div>
            ))}
          </div>

          <h4 className="font-medium text-[var(--ae-text-primary)] mt-4">Using Caddy (Easiest)</h4>
          <p className="text-sm text-[var(--ae-text-secondary)]">
            Caddy automatically obtains and renews SSL certificates. This mirrors the production routing in <code className="bg-[var(--ae-bg-elevated)] text-[var(--ae-text-primary)] px-1 rounded">docker/Caddyfile</code>:
          </p>
          <DocsCode
            lang="caddyfile"
            code={/* nosemgrep: javascript.lang.correctness.missing-template-string-indicator.missing-template-string-indicator */ `# Caddyfile
panel.yourdomain.com {
    reverse_proxy localhost:80 {
        transport http {
            versions h2c
        }
    }
}`}
          />

          <h4 className="font-medium text-[var(--ae-text-primary)] mt-4">Using nginx</h4>
          <p className="text-sm text-[var(--ae-text-secondary)]">
            Connect-RPC needs HTTP/2 to the panel. Use <code className="bg-[var(--ae-bg-elevated)] text-[var(--ae-text-primary)] px-1 rounded">grpc_pass</code> for <code className="bg-[var(--ae-bg-elevated)] text-[var(--ae-text-primary)] px-1 rounded">/rpc/</code> (regular <code className="bg-[var(--ae-bg-elevated)] text-[var(--ae-text-primary)] px-1 rounded">proxy_pass</code> is HTTP/1.1 only).
            Production Compose uses Caddy; treat nginx as an alternate example.
          </p>
                    <DocsCode lang="nginx" code={/* nosemgrep: javascript.lang.correctness.missing-template-string-indicator.missing-template-string-indicator */ `server {
    listen 443 ssl http2;
    server_name panel.yourdomain.com;

    ssl_certificate /etc/letsencrypt/live/panel.yourdomain.com/fullchain.pem;
    ssl_certificate_key /etc/letsencrypt/live/panel.yourdomain.com/privkey.pem;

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
        proxy_set_header Connection "upgrade";
        proxy_set_header Host $host;
        proxy_set_header X-Real-IP $remote_addr;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto $scheme;
    }
}`} />
        </DocsCardContent>
      </DocsCard>

      {/* Method 2: Cloudflare Tunnel */}
      <DocsCard className="border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)]">
        <DocsCardHeader>
          <div className="flex items-center gap-2">
            <Shield strokeWidth={1.5} className="h-5 w-5 text-[var(--ae-text-secondary)]" />
            <DocsCardTitle className="text-[var(--ae-text-primary)]">Option 2: Cloudflare Tunnel</DocsCardTitle>
          </div>
          <DocsCardDescription>Zero-trust access without port forwarding</DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent className="space-y-4">
          <p className="text-[var(--ae-text-secondary)] text-sm">
            Cloudflare Tunnels create an outbound-only connection, meaning you don&apos;t need to 
            open any ports on your firewall. This is ideal for home networks or restrictive environments.
          </p>
          <div className="flex items-start gap-2 p-3 rounded-lg bg-[var(--ae-bg-elevated)] border border-[var(--ae-border-subtle)]">
            <CheckCircle2 strokeWidth={1.5} className="h-4 w-4 text-[var(--ae-status-live)] mt-0.5" />
            <div className="text-sm text-[var(--ae-text-secondary)]">
              <strong className="text-[var(--ae-status-live)]">Benefits:</strong> Free tier available, 
              automatic SSL, DDoS protection, no exposed ports, works behind NAT/CGNAT.
            </div>
          </div>
                    <DocsCode lang="bash" code={`# Install and configure cloudflared
cloudflared tunnel create aelion-panel
cloudflared tunnel route dns aelion-panel panel.yourdomain.com
cloudflared tunnel run aelion-panel`} />
        </DocsCardContent>
      </DocsCard>

      {/* Security Checklist */}
      <DocsCard className="bg-[var(--ae-bg-elevated)] border-[var(--ae-border-subtle)]">
        <DocsCardHeader>
          <div className="flex items-center gap-2">
            <CheckCircle2 strokeWidth={1.5} className="h-5 w-5 text-[var(--ae-status-live)]" />
            <DocsCardTitle className="text-[var(--ae-text-primary)]">Security Checklist</DocsCardTitle>
          </div>
          <DocsCardDescription>Essential steps before going public</DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent>
          <ul className="space-y-2 text-sm text-[var(--ae-text-secondary)]">
            {[
              'Enable HTTPS with a valid SSL certificate',
              'Set strong passwords for all admin accounts',
              'Enable two-factor authentication (2FA)',
              'Configure firewall to only allow necessary ports',
              'Set up rate limiting to prevent brute force attacks',
              'Disable public registration (email verification is not enforced yet)',
              'Keep all software updated regularly',
              'Set up regular automated backups',
              'Monitor logs for suspicious activity',
              'Protect admin access with firewall rules, strong auth, and 2FA',
            ].map((item, i) => (
              <li key={i} className="flex items-center gap-2">
                <div className="h-4 w-4 rounded border border-[var(--ae-border-subtle)] flex items-center justify-center">
                  <span className="text-[10px] text-[var(--ae-status-live)]">{i + 1}</span>
                </div>
                {item}
              </li>
            ))}
          </ul>
        </DocsCardContent>
      </DocsCard>

      {/* Ports Reference */}
      <DocsCard className="border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)]">
        <DocsCardHeader>
          <DocsCardTitle className="text-[var(--ae-text-primary)]">Port Reference</DocsCardTitle>
          <DocsCardDescription>Which ports need to be accessible</DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent>
          <div className="overflow-x-auto">
            <table className="w-full text-sm">
              <thead>
                <tr className="border-b border-[var(--ae-border-subtle)]">
                  <th className="text-left py-2 px-4 text-[var(--ae-text-secondary)]">Port</th>
                  <th className="text-left py-2 px-4 text-[var(--ae-text-secondary)]">Service</th>
                  <th className="text-left py-2 px-4 text-[var(--ae-text-secondary)]">Public?</th>
                  <th className="text-left py-2 px-4 text-[var(--ae-text-secondary)]">Notes</th>
                </tr>
              </thead>
              <tbody>
                {[
                  { port: '443', service: 'HTTPS', public: 'Yes', notes: 'Panel TLS or reverse proxy' },
                  { port: '80', service: 'HTTP / h2c', public: 'Redirect or internal', notes: 'UI + /api + /rpc; redirect to 443 when TLS is configured' },
                  { port: '8080', service: 'Panel (dev)', public: 'No', notes: 'yarn dev:backend only' },
                  { port: '3000', service: 'Next.js HMR', public: 'No', notes: 'Development only' },
                  { port: '25565+', service: 'Game Servers', public: 'Yes', notes: 'For player connections' },
                ].map((item) => (
                  <tr key={item.port} className="border-b border-[var(--ae-border-subtle)]">
                    <td className="py-2 px-4 font-mono text-[var(--ae-status-warn)]">{item.port}</td>
                    <td className="py-2 px-4 text-[var(--ae-text-secondary)]">{item.service}</td>
                    <td className="py-2 px-4">
                      <span className={`text-xs px-1.5 py-0.5 rounded border ${
                        item.public === 'Yes' 
                          ? 'bg-[var(--ae-bg-elevated)] text-[var(--ae-status-live)] border-[var(--ae-border-subtle)]'
                          : item.public === 'No'
                          ? 'bg-[var(--ae-bg-elevated)] text-[var(--ae-status-fault)] border-[var(--ae-border-subtle)]'
                          : 'bg-[var(--ae-bg-elevated)] text-[var(--ae-status-warn)] border-[var(--ae-border-subtle)]'
                      }`}>
                        {item.public}
                      </span>
                    </td>
                    <td className="py-2 px-4 text-[var(--ae-text-secondary)]">{item.notes}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </DocsCardContent>
      </DocsCard>

      {/* Related Links */}
      <DocsCard className="bg-[var(--ae-bg-elevated)] border-[var(--ae-border-subtle)]">
        <DocsCardHeader>
          <div className="flex items-center gap-2">
            <Info strokeWidth={1.5} className="h-5 w-5 text-[var(--ae-text-primary)]" />
            <DocsCardTitle className="text-[var(--ae-text-secondary)]">Related Documentation</DocsCardTitle>
          </div>
        </DocsCardHeader>
        <DocsCardContent>
          <div className="flex flex-wrap gap-2">
            {[
              { href: '/docs/security', label: 'Security Best Practices' },
              { href: '/docs/deployment', label: 'Deployment Guide' },
              { href: '/docs/troubleshooting', label: 'Troubleshooting' },
            ].map((link) => (
              <Link
                key={link.href}
                href={link.href}
                className="inline-flex items-center gap-1 px-3 py-1.5 rounded-md bg-[var(--ae-bg-elevated)] text-sm text-[var(--ae-text-primary)] hover:text-[var(--ae-text-primary)] hover:bg-[var(--ae-bg-hover)] transition-[color,background-color,border-color] duration-[var(--ae-duration-fast)] ease-[var(--ae-ease)]"
              >
                {link.label}
                <ExternalLink strokeWidth={1.5} className="h-3 w-3" />
              </Link>
            ))}
          </div>
        </DocsCardContent>
      </DocsCard>
    </div>
  )
}
