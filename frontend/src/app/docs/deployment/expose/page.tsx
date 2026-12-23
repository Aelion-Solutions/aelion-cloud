import { Metadata } from 'next'
import { DocsCode } from '@/components/docs'
import Link from 'next/link'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'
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
          <Globe className="h-8 w-8 text-slate-400" />
          <h1 className="text-3xl font-bold text-white">Exposing to the Internet</h1>
        </div>
        <p className="text-slate-400">
          Learn how to safely make your panel accessible from anywhere
        </p>
      </div>

      {/* Warning */}
      <Card className="bg-slate-800/60 border-slate-600">
        <CardHeader className="pb-3">
          <div className="flex items-center gap-2">
            <AlertTriangle className="h-5 w-5 text-amber-400" />
            <CardTitle className="text-amber-400">Before You Begin</CardTitle>
          </div>
        </CardHeader>
        <CardContent className="space-y-3 text-sm text-slate-400">
          <p>
            Exposing any service to the internet introduces security risks. Make sure you:
          </p>
          <ul className="space-y-1 ml-4">
            <li className="flex items-start gap-2">
              <span className="text-amber-400">•</span>
              Understand the basics of network security
            </li>
            <li className="flex items-start gap-2">
              <span className="text-amber-400">•</span>
              Have a plan for keeping your system updated
            </li>
            <li className="flex items-start gap-2">
              <span className="text-amber-400">•</span>
              Use strong, unique passwords for all accounts
            </li>
            <li className="flex items-start gap-2">
              <span className="text-amber-400">•</span>
              Enable two-factor authentication (2FA)
            </li>
          </ul>
        </CardContent>
      </Card>

      {/* Overview */}
      <Card className="border-slate-700 bg-slate-800/50">
        <CardHeader>
          <CardTitle className="text-white">Architecture Overview</CardTitle>
          <CardDescription>How traffic flows to your panel</CardDescription>
        </CardHeader>
        <CardContent className="space-y-4">
                    <DocsCode lang="text" code={`Internet → Firewall → Reverse Proxy (optional Caddy) → Aelion panel
                                ↓
                         SSL/TLS Termination
                                ↓
                         aelion-panel :80 (h2c)
                         UI + /api + /rpc`} />
          <p className="text-slate-400 text-sm">
            In production, daemons should connect to <code className="bg-slate-800 px-1 rounded">https://panel.yourdomain.com/rpc</code>.
            Optional Caddy terminates TLS and reverse-proxies h2c to the single panel listener. The panel binary also serves HTTPS on 443 when TLS certificates are configured. See <code className="bg-slate-800 px-1 rounded">docker/Caddyfile</code> and <code className="bg-slate-800 px-1 rounded">docker/README.md</code> as the source of truth.
          </p>
        </CardContent>
      </Card>

      {/* Method 1: Reverse Proxy */}
      <Card className="border-slate-700 bg-slate-800/50">
        <CardHeader>
          <div className="flex items-center gap-2">
            <Network className="h-5 w-5 text-slate-400" />
            <CardTitle className="text-white">Option 1: Reverse Proxy (Recommended)</CardTitle>
          </div>
          <CardDescription>Most secure and flexible approach</CardDescription>
        </CardHeader>
        <CardContent className="space-y-4">
          <div className="grid gap-3 md:grid-cols-2">
            {[
              { icon: Lock, title: 'SSL/TLS', desc: 'Automatic HTTPS encryption' },
              { icon: Shield, title: 'DDoS Protection', desc: 'Built-in rate limiting' },
              { icon: Server, title: 'Load Balancing', desc: 'Scale across multiple servers' },
              { icon: Key, title: 'Access Control', desc: 'Application auth, 2FA, and firewall rules' },
            ].map((item) => (
              <div key={item.title} className="p-3 rounded-lg bg-slate-900/50 border border-slate-700/50">
                <div className="flex items-center gap-2 mb-1">
                  <item.icon className="h-4 w-4 text-slate-400" />
                  <span className="font-medium text-white">{item.title}</span>
                </div>
                <p className="text-sm text-slate-400">{item.desc}</p>
              </div>
            ))}
          </div>

          <h4 className="font-medium text-white mt-4">Using Caddy (Easiest)</h4>
          <p className="text-sm text-slate-400">
            Caddy automatically obtains and renews SSL certificates. This mirrors the production routing in <code className="bg-slate-800 px-1 rounded">docker/Caddyfile</code>:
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

          <h4 className="font-medium text-white mt-4">Using nginx</h4>
          <p className="text-sm text-slate-400">
            Connect-RPC needs HTTP/2 to the panel. Use <code className="bg-slate-800 px-1 rounded">grpc_pass</code> for <code className="bg-slate-800 px-1 rounded">/rpc/</code> (regular <code className="bg-slate-800 px-1 rounded">proxy_pass</code> is HTTP/1.1 only).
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
        </CardContent>
      </Card>

      {/* Method 2: Cloudflare Tunnel */}
      <Card className="border-slate-700 bg-slate-800/50">
        <CardHeader>
          <div className="flex items-center gap-2">
            <Shield className="h-5 w-5 text-slate-400" />
            <CardTitle className="text-white">Option 2: Cloudflare Tunnel</CardTitle>
          </div>
          <CardDescription>Zero-trust access without port forwarding</CardDescription>
        </CardHeader>
        <CardContent className="space-y-4">
          <p className="text-slate-400 text-sm">
            Cloudflare Tunnels create an outbound-only connection, meaning you don&apos;t need to 
            open any ports on your firewall. This is ideal for home networks or restrictive environments.
          </p>
          <div className="flex items-start gap-2 p-3 rounded-lg bg-slate-800/60 border border-slate-600">
            <CheckCircle2 className="h-4 w-4 text-emerald-400 mt-0.5" />
            <div className="text-sm text-slate-400">
              <strong className="text-emerald-400">Benefits:</strong> Free tier available, 
              automatic SSL, DDoS protection, no exposed ports, works behind NAT/CGNAT.
            </div>
          </div>
                    <DocsCode lang="bash" code={`# Install and configure cloudflared
cloudflared tunnel create aelion-panel
cloudflared tunnel route dns aelion-panel panel.yourdomain.com
cloudflared tunnel run aelion-panel`} />
        </CardContent>
      </Card>

      {/* Security Checklist */}
      <Card className="bg-slate-800/60 border-slate-600">
        <CardHeader>
          <div className="flex items-center gap-2">
            <CheckCircle2 className="h-5 w-5 text-emerald-400" />
            <CardTitle className="text-white">Security Checklist</CardTitle>
          </div>
          <CardDescription>Essential steps before going public</CardDescription>
        </CardHeader>
        <CardContent>
          <ul className="space-y-2 text-sm text-slate-400">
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
                <div className="h-4 w-4 rounded border border-slate-600 flex items-center justify-center">
                  <span className="text-[10px] text-emerald-400">{i + 1}</span>
                </div>
                {item}
              </li>
            ))}
          </ul>
        </CardContent>
      </Card>

      {/* Ports Reference */}
      <Card className="border-slate-700 bg-slate-800/50">
        <CardHeader>
          <CardTitle className="text-white">Port Reference</CardTitle>
          <CardDescription>Which ports need to be accessible</CardDescription>
        </CardHeader>
        <CardContent>
          <div className="overflow-x-auto">
            <table className="w-full text-sm">
              <thead>
                <tr className="border-b border-slate-700">
                  <th className="text-left py-2 px-4 text-slate-400">Port</th>
                  <th className="text-left py-2 px-4 text-slate-400">Service</th>
                  <th className="text-left py-2 px-4 text-slate-400">Public?</th>
                  <th className="text-left py-2 px-4 text-slate-400">Notes</th>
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
                  <tr key={item.port} className="border-b border-slate-700/50">
                    <td className="py-2 px-4 font-mono text-amber-400">{item.port}</td>
                    <td className="py-2 px-4 text-slate-400">{item.service}</td>
                    <td className="py-2 px-4">
                      <span className={`text-xs px-1.5 py-0.5 rounded border ${
                        item.public === 'Yes' 
                          ? 'bg-slate-700/50 text-emerald-400 border-slate-600'
                          : item.public === 'No'
                          ? 'bg-slate-700/50 text-red-400 border-slate-600'
                          : 'bg-slate-700/50 text-amber-400 border-slate-600'
                      }`}>
                        {item.public}
                      </span>
                    </td>
                    <td className="py-2 px-4 text-slate-500">{item.notes}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </CardContent>
      </Card>

      {/* Related Links */}
      <Card className="bg-slate-800/60 border-slate-600">
        <CardHeader>
          <div className="flex items-center gap-2">
            <Info className="h-5 w-5 text-slate-300" />
            <CardTitle className="text-slate-400">Related Documentation</CardTitle>
          </div>
        </CardHeader>
        <CardContent>
          <div className="flex flex-wrap gap-2">
            {[
              { href: '/docs/security', label: 'Security Best Practices' },
              { href: '/docs/deployment', label: 'Deployment Guide' },
              { href: '/docs/troubleshooting', label: 'Troubleshooting' },
            ].map((link) => (
              <Link
                key={link.href}
                href={link.href}
                className="inline-flex items-center gap-1 px-3 py-1.5 rounded-md bg-slate-800 text-sm text-slate-300 hover:text-white hover:bg-slate-700 transition-colors"
              >
                {link.label}
                <ExternalLink className="h-3 w-3" />
              </Link>
            ))}
          </div>
        </CardContent>
      </Card>
    </div>
  )
}
