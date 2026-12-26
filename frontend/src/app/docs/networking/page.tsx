import { Metadata } from 'next'
import { DocsCode } from '@/components/docs'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'
import { Badge } from '@/components/ui/badge'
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
          <Network className="h-8 w-8 text-muted-foreground" />
          <h1 className="text-3xl font-bold text-foreground">Networking Guide</h1>
        </div>
        <p className="text-muted-foreground">
          Configure ports, proxies, DNS, and secure connections
        </p>
      </div>

      {/* Port Requirements */}
      <Card className="border-border bg-card">
        <CardHeader>
          <div className="flex items-center gap-2">
            <Router className="h-5 w-5 text-amber-600 dark:text-amber-400" />
            <CardTitle className="text-foreground">Port Requirements</CardTitle>
          </div>
          <CardDescription>Ports used by Aelion Cloud components</CardDescription>
        </CardHeader>
        <CardContent className="space-y-4">
          <div className="overflow-x-auto">
            <table className="w-full text-sm">
              <thead>
                <tr className="border-b border-border">
                  <th className="text-left py-2 px-3 text-muted-foreground">Service</th>
                  <th className="text-left py-2 px-3 text-muted-foreground">Port</th>
                  <th className="text-left py-2 px-3 text-muted-foreground">Protocol</th>
                  <th className="text-left py-2 px-3 text-muted-foreground">Description</th>
                </tr>
              </thead>
              <tbody>
                <tr className="border-b border-border/60">
                  <td className="py-2 px-3 text-foreground">Panel</td>
                  <td className="py-2 px-3"><code className="text-emerald-600 dark:text-emerald-400">80 / 443</code></td>
                  <td className="py-2 px-3 text-muted-foreground">TCP</td>
                  <td className="py-2 px-3 text-muted-foreground">UI, REST /api, and Connect-RPC /rpc (browsers and daemons)</td>
                </tr>
                <tr className="border-b border-border/60">
                  <td className="py-2 px-3 text-foreground">Panel (dev)</td>
                  <td className="py-2 px-3"><code className="text-emerald-600 dark:text-emerald-400">8080</code></td>
                  <td className="py-2 px-3 text-muted-foreground">TCP</td>
                  <td className="py-2 px-3 text-muted-foreground">yarn dev:backend - Next.js on :3000 rewrites here</td>
                </tr>
                <tr className="border-b border-border/60">
                  <td className="py-2 px-3 text-foreground">Minecraft (Java)</td>
                  <td className="py-2 px-3"><code className="text-emerald-600 dark:text-emerald-400">25565+</code></td>
                  <td className="py-2 px-3 text-muted-foreground">TCP</td>
                  <td className="py-2 px-3 text-muted-foreground">Game servers (configurable)</td>
                </tr>
              </tbody>
            </table>
          </div>

          <div className="flex items-start gap-2 p-3 rounded-lg bg-muted/60 border border-border">
            <AlertTriangle className="h-4 w-4 text-amber-600 dark:text-amber-400 mt-0.5" />
            <p className="text-sm text-muted-foreground">
              <strong className="text-amber-600 dark:text-amber-400">Security:</strong> In production, daemons should connect to <code className="bg-muted text-foreground px-1 rounded">https://panel.example.com/rpc</code> on the same origin as the dashboard. Optional Caddy terminates TLS and reverse-proxies h2c to the panel on port 80.
            </p>
          </div>
        </CardContent>
      </Card>

      {/* Firewall Configuration */}
      <Card className="border-border bg-card">
        <CardHeader>
          <div className="flex items-center gap-2">
            <Shield className="h-5 w-5 text-amber-600 dark:text-amber-400" />
            <CardTitle className="text-foreground">Firewall Configuration</CardTitle>
          </div>
        </CardHeader>
        <CardContent className="space-y-4">
          <div className="grid gap-4 md:grid-cols-2">
            {/* UFW */}
            <div className="p-4 rounded-lg bg-muted/50 border border-border">
              <h4 className="font-semibold text-foreground mb-3">UFW (Ubuntu/Debian)</h4>
                              <DocsCode lang="bash" code={`# Panel server
sudo ufw allow 80/tcp      # HTTP
sudo ufw allow 443/tcp     # HTTPS

# Node server - outbound to panel HTTPS; game ports inbound for players
sudo ufw allow out to PANEL_IP port 443
sudo ufw allow 25565:25600/tcp   # Game ports`} />
            </div>

            {/* firewalld */}
            <div className="p-4 rounded-lg bg-muted/50 border border-border">
              <h4 className="font-semibold text-foreground mb-3">firewalld (CentOS/RHEL)</h4>
                              <DocsCode lang="bash" code={`# Panel server
firewall-cmd --permanent --add-service=http
firewall-cmd --permanent --add-service=https

# Node server
firewall-cmd --permanent --add-port=25565-25600/tcp
firewall-cmd --reload`} />
            </div>
          </div>
        </CardContent>
      </Card>

      {/* Reverse Proxy */}
      <Card className="border-border bg-card">
        <CardHeader>
          <div className="flex items-center gap-2">
            <Server className="h-5 w-5 text-muted-foreground" />
            <CardTitle className="text-foreground">Reverse Proxy Setup</CardTitle>
          </div>
          <CardDescription>Recommended for production deployments</CardDescription>
        </CardHeader>
        <CardContent className="space-y-4">
          <p className="text-foreground/90">
            A reverse proxy handles SSL termination, load balancing, and provides an additional 
            security layer between users and your application. In production, use <code className="bg-muted text-foreground px-1 rounded">https://panel.example.com/rpc</code> for daemon connections; the repo&apos;s <code className="bg-muted text-foreground px-1 rounded">docker/Caddyfile</code> is the routing source of truth.
          </p>

          {/* Nginx */}
          <div className="p-4 rounded-lg bg-muted/50 border border-border">
            <div className="flex items-center gap-2 mb-3">
              <Badge className="bg-muted text-emerald-600 dark:text-emerald-400 border-border">Recommended</Badge>
              <span className="font-semibold text-foreground">Nginx Configuration</span>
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
          <div className="p-4 rounded-lg bg-muted/50 border border-border">
            <span className="font-semibold text-foreground">Caddy (Auto SSL)</span>
                          <DocsCode lang="caddyfile" code={/* nosemgrep: javascript.lang.correctness.missing-template-string-indicator.missing-template-string-indicator */ `panel.example.com {
    reverse_proxy localhost:80 {
        transport http {
            versions h2c
        }
    }
}`} />
          </div>
        </CardContent>
      </Card>

      {/* Cloudflare Tunnel */}
      <Card className="bg-muted/60 border-border">
        <CardHeader>
          <div className="flex items-center gap-2">
            <Cloud className="h-5 w-5 text-muted-foreground" />
            <CardTitle className="text-muted-foreground">Cloudflare Tunnel</CardTitle>
          </div>
          <CardDescription>Zero Trust access without port forwarding</CardDescription>
        </CardHeader>
        <CardContent className="space-y-4">
          <p className="text-foreground/90">
            Cloudflare Tunnel creates an encrypted tunnel from your server to Cloudflare&apos;s edge, 
            eliminating the need to expose ports to the internet.
          </p>

          <div className="grid gap-3 md:grid-cols-2">
            <div className="p-3 rounded-lg bg-muted/50 border border-border">
              <CheckCircle2 className="h-5 w-5 text-emerald-600 dark:text-emerald-400 mb-2" />
              <span className="font-medium text-foreground block">Benefits</span>
              <ul className="text-sm text-muted-foreground mt-1 space-y-1">
                <li>• No open inbound ports</li>
                <li>• Free automatic SSL</li>
                <li>• DDoS protection</li>
                <li>• Works behind NAT/CGNAT</li>
              </ul>
            </div>
            <div className="p-3 rounded-lg bg-muted/50 border border-border">
              <AlertTriangle className="h-5 w-5 text-amber-600 dark:text-amber-400 mb-2" />
              <span className="font-medium text-foreground block">Limitations</span>
              <ul className="text-sm text-muted-foreground mt-1 space-y-1">
                <li>• Web panel only (HTTP/HTTPS)</li>
                <li>• Minecraft servers need separate solution</li>
                <li>• Adds latency (~10-50ms)</li>
              </ul>
            </div>
          </div>

          <div className="p-4 rounded-lg bg-muted/50 border border-border">
            <h4 className="font-semibold text-foreground mb-3">Setup Steps</h4>
            <ol className="list-decimal list-inside text-sm text-muted-foreground space-y-2">
              <li>Install cloudflared: <code className="text-foreground/90">curl -L https://github.com/cloudflare/cloudflared/releases/latest/download/cloudflared-linux-amd64 -o /usr/local/bin/cloudflared</code></li>
              <li>Login: <code className="text-foreground/90">cloudflared tunnel login</code></li>
              <li>Create tunnel: <code className="text-foreground/90">cloudflared tunnel create aelion-panel</code></li>
              <li>Point the tunnel at the panel listener (<code className="text-foreground/90">http://localhost:80</code> in production, or <code className="text-foreground/90">http://localhost:8080</code> in dev)</li>
              <li>UI, <code className="bg-muted text-foreground px-1 rounded">/api</code>, and <code className="bg-muted text-foreground px-1 rounded">/rpc</code> share that origin - no separate daemon RPC port</li>
              <li>Run as service: <code className="text-foreground/90">cloudflared service install</code></li>
            </ol>
          </div>
        </CardContent>
      </Card>

      {/* DNS Configuration */}
      <Card className="border-border bg-card">
        <CardHeader>
          <div className="flex items-center gap-2">
            <Globe className="h-5 w-5 text-muted-foreground" />
            <CardTitle className="text-foreground">DNS Configuration</CardTitle>
          </div>
        </CardHeader>
        <CardContent className="space-y-4">
          <p className="text-foreground/90">
            Proper DNS setup enables users to connect using friendly domain names instead of IP addresses.
          </p>

          <div className="overflow-x-auto">
            <table className="w-full text-sm">
              <thead>
                <tr className="border-b border-border">
                  <th className="text-left py-2 px-3 text-muted-foreground">Type</th>
                  <th className="text-left py-2 px-3 text-muted-foreground">Name</th>
                  <th className="text-left py-2 px-3 text-muted-foreground">Value</th>
                  <th className="text-left py-2 px-3 text-muted-foreground">Purpose</th>
                </tr>
              </thead>
              <tbody>
                <tr className="border-b border-border/60">
                  <td className="py-2 px-3"><Badge variant="outline" className="text-muted-foreground">A</Badge></td>
                  <td className="py-2 px-3 text-foreground">panel</td>
                  <td className="py-2 px-3 text-muted-foreground">YOUR_IP</td>
                  <td className="py-2 px-3 text-muted-foreground">Panel domain</td>
                </tr>
                <tr className="border-b border-border/60">
                  <td className="py-2 px-3"><Badge variant="outline" className="text-muted-foreground">SRV</Badge></td>
                  <td className="py-2 px-3 text-foreground">_minecraft._tcp.play</td>
                  <td className="py-2 px-3 text-muted-foreground">0 5 25565 node1.example.com</td>
                  <td className="py-2 px-3 text-muted-foreground">Java server</td>
                </tr>
                <tr className="border-b border-border/60">
                  <td className="py-2 px-3"><Badge variant="outline" className="text-muted-foreground">A</Badge></td>
                  <td className="py-2 px-3 text-foreground">node1</td>
                  <td className="py-2 px-3 text-muted-foreground">NODE_IP</td>
                  <td className="py-2 px-3 text-muted-foreground">Node domain</td>
                </tr>
                <tr>
                  <td className="py-2 px-3"><Badge variant="outline" className="text-emerald-600 dark:text-emerald-400">CNAME</Badge></td>
                  <td className="py-2 px-3 text-foreground">mc</td>
                  <td className="py-2 px-3 text-muted-foreground">node1.example.com</td>
                  <td className="py-2 px-3 text-muted-foreground">Friendly alias</td>
                </tr>
              </tbody>
            </table>
          </div>

          <div className="p-3 rounded-lg bg-muted/60 border border-border">
            <p className="text-sm text-muted-foreground">
              <strong className="text-foreground">SRV Records:</strong> Allow players to connect 
              using <code className="text-emerald-600 dark:text-emerald-400">play.example.com</code> instead of 
              <code className="text-emerald-600 dark:text-emerald-400">play.example.com:25565</code>
            </p>
          </div>
        </CardContent>
      </Card>

      {/* SSL/TLS */}
      <Card className="border-border bg-card">
        <CardHeader>
          <div className="flex items-center gap-2">
            <Lock className="h-5 w-5 text-emerald-600 dark:text-emerald-400" />
            <CardTitle className="text-foreground">SSL/TLS Certificates</CardTitle>
          </div>
        </CardHeader>
        <CardContent className="space-y-4">
          <div className="grid gap-4 md:grid-cols-2">
            <div className="p-4 rounded-lg bg-muted/50 border border-border">
              <h4 className="font-semibold text-foreground mb-2">Let&apos;s Encrypt (Free)</h4>
                              <DocsCode lang="bash" code={`# Install certbot
sudo apt install certbot

# Standalone (stop web server first)
certbot certonly --standalone -d panel.example.com

# With Nginx
certbot --nginx -d panel.example.com

# Auto-renewal
certbot renew --dry-run`} />
            </div>

            <div className="p-4 rounded-lg bg-muted/50 border border-border">
              <h4 className="font-semibold text-foreground mb-2">Self-Signed (Dev Only)</h4>
                              <DocsCode lang="bash" code={`# Generate self-signed cert
openssl req -x509 -nodes -days 365 \
  -newkey rsa:2048 \
  -keyout panel.key \
  -out panel.crt \
  -subj "/CN=panel.local"`} />
              <p className="text-xs text-muted-foreground mt-2">
                ⚠️ Browsers will show warnings for self-signed certificates
              </p>
            </div>
          </div>
        </CardContent>
      </Card>

      {/* Game Server Proxies */}
      <Card className="border-border bg-card">
        <CardHeader>
          <div className="flex items-center gap-2">
            <Server className="h-5 w-5 text-muted-foreground" />
            <CardTitle className="text-foreground">Minecraft Proxy Networks</CardTitle>
          </div>
          <CardDescription>Connect multiple servers under one domain</CardDescription>
        </CardHeader>
        <CardContent className="space-y-4">
          <p className="text-foreground/90">
            Proxy software allows players to connect to a single address and be routed to different 
            backend servers based on configuration.
          </p>

          <div className="grid gap-3 md:grid-cols-3">
            {[
              { name: 'Velocity', desc: 'Modern, high-performance (recommended)', color: 'emerald' },
              { name: 'BungeeCord', desc: 'Original proxy, widely supported', color: 'amber' },
              { name: 'Waterfall', desc: 'BungeeCord fork with improvements', color: 'blue' },
            ].map((proxy) => (
              <div key={proxy.name} className={`p-3 rounded-lg bg-muted/50 border border-${proxy.color}-500/20`}>
                <span className={`font-medium text-${proxy.color}-400`}>{proxy.name}</span>
                <p className="text-sm text-muted-foreground mt-1">{proxy.desc}</p>
              </div>
            ))}
          </div>

          <div className="flex items-start gap-2 p-3 rounded-lg bg-muted/60 border border-border">
            <CheckCircle2 className="h-4 w-4 text-emerald-600 dark:text-emerald-400 mt-0.5" />
            <p className="text-sm text-muted-foreground">
              <strong className="text-emerald-600 dark:text-emerald-400">Tip:</strong> Enable modern forwarding in Velocity 
              for better security. Set <code className="text-emerald-600 dark:text-emerald-400">player-info-forwarding-mode = &quot;modern&quot;</code>
            </p>
          </div>
        </CardContent>
      </Card>

      {/* Resources */}
      <Card className="border-border bg-card">
        <CardHeader>
          <CardTitle className="text-foreground">Additional Resources</CardTitle>
        </CardHeader>
        <CardContent>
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
                className="flex items-center gap-2 p-3 rounded-lg bg-muted/50 border border-border hover:border-foreground/25 transition-colors"
              >
                <ExternalLink className="h-4 w-4 text-muted-foreground" />
                <span className="text-foreground">{link.name}</span>
              </a>
            ))}
          </div>
        </CardContent>
      </Card>
    </div>
  )
}
