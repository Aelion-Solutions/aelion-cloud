import { Metadata } from 'next'
import { DocsCode } from '@/components/docs'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'
import { Badge } from '@/components/ui/badge'
import { 
  Package,
  Server,
  Monitor,
  HardDrive,
  Globe,
  Shield,
  Terminal,
  FileCode,
  CheckCircle2,
  AlertCircle
} from 'lucide-react'

export const metadata: Metadata = {
  title: 'Deployment - Aelion Cloud',
  description: 'Learn how to deploy Aelion Cloud in various environments',
}

export default function DeploymentPage() {
  return (
    <div className="space-y-8">
      <div>
        <div className="flex items-center gap-3 mb-2">
          <Package className="h-8 w-8 text-muted-foreground" />
          <h1 className="text-3xl font-bold text-foreground">Deployment Guide</h1>
        </div>
        <p className="text-muted-foreground">
          How to deploy Aelion Cloud in production environments
        </p>
      </div>

      {/* Release Package */}
      <Card className="border-border bg-card">
        <CardHeader>
          <CardTitle className="text-foreground">Runtime Components</CardTitle>
          <CardDescription>What runs in an Aelion Cloud deployment</CardDescription>
        </CardHeader>
        <CardContent className="space-y-4">
          <p className="text-foreground/90">
            Aelion Cloud ships two binaries: `aelion-panel` (embedded dashboard + API + daemon RPC)
            on the panel host, and `aelion-daemon` on game-server nodes. Docker images match those binaries.
          </p>
          
          <div className="grid gap-3 md:grid-cols-2">
            <div className="p-4 rounded-lg bg-muted/50 border border-border">
              <div className="flex items-center gap-2 mb-2">
                <Server className="h-4 w-4 text-muted-foreground" />
                <span className="font-medium text-foreground">Backend (Go)</span>
              </div>
              <p className="text-sm text-muted-foreground">
                chi REST API, Connect-RPC (panel + daemon) on one listener, River jobs, sqlc/Postgres, required Redis. Embedded static UI.
              </p>
            </div>
            <div className="p-4 rounded-lg bg-muted/50 border border-border">
              <div className="flex items-center gap-2 mb-2">
                <Monitor className="h-4 w-4 text-emerald-600 dark:text-emerald-400" />
                <span className="font-medium text-foreground">Web UI (Frontend)</span>
              </div>
              <p className="text-sm text-muted-foreground">
                Static Next.js export embedded in `aelion-panel`. Product ports are 80/443. `yarn dev:ui` on :3000 is HMR only (no product SSR).
              </p>
            </div>
            <div className="p-4 rounded-lg bg-muted/50 border border-border">
              <div className="flex items-center gap-2 mb-2">
                <HardDrive className="h-4 w-4 text-muted-foreground" />
                <span className="font-medium text-foreground">aelion-daemon</span>
              </div>
              <p className="text-sm text-muted-foreground">
                Node agent executable. Deploy on each machine that will host game servers.
              </p>
            </div>
            <div className="p-4 rounded-lg bg-muted/50 border border-border">
              <div className="flex items-center gap-2 mb-2">
                <FileCode className="h-4 w-4 text-amber-600 dark:text-amber-400" />
                <span className="font-medium text-foreground">Configuration Files</span>
              </div>
              <p className="text-sm text-muted-foreground">
                Sample .env files and configuration templates for both components.
              </p>
            </div>
          </div>
        </CardContent>
      </Card>

      {/* Deployment Options */}
      <Card className="border-border bg-card">
        <CardHeader>
          <CardTitle className="text-foreground">Deployment Options</CardTitle>
          <CardDescription>Choose the approach that fits your infrastructure</CardDescription>
        </CardHeader>
        <CardContent className="space-y-6">
          {/* Standalone */}
          <div className="p-4 rounded-lg bg-muted/50 border border-border">
            <div className="flex items-center gap-2 mb-3">
              <Badge className="bg-muted text-emerald-600 dark:text-emerald-400 border-border">Development</Badge>
              <h4 className="font-semibold text-foreground">From Source</h4>
            </div>
            <p className="text-muted-foreground mb-3">
              Run the panel and optional UI HMR separately. Requires PostgreSQL and Redis.
            </p>
            <DocsCode lang="bash" code={`yarn dev:ui      # http://localhost:3000 (HMR only)
yarn dev:panel   # http://localhost:8080 (UI + /api + /rpc)`} />
          </div>

          <div className="p-4 rounded-lg bg-muted/50 border border-border">
            <h4 className="font-semibold text-foreground mb-3">Node/Yarn Panel</h4>
            <p className="text-muted-foreground mb-3">
              Build the panel with `yarn build:panel` and run `aelion-panel`. Configure PostgreSQL via DATABASE_URL before starting.
            </p>
            <DocsCode lang="bash" code={`cp .env.example .env
# Edit DATABASE_URL and secrets

yarn install
yarn build:panel
./backend/bin/aelion-panel          # :8080 in development
# aelion-panel install               # systemd / Windows service`} />
          </div>

          {/* Reverse Proxy */}
          <div className="p-4 rounded-lg bg-muted/50 border border-border">
            <h4 className="font-semibold text-foreground mb-3">With Reverse Proxy (Production)</h4>
            <p className="text-muted-foreground mb-3">
              For production environments, place a reverse proxy (Caddy, nginx, Traefik) in front
              of the panel for SSL termination and additional security. The production Docker Caddyfile routes API and RPC paths to the correct backend ports.
            </p>
                        <DocsCode
              lang="nginx"
              code={/* nosemgrep: javascript.lang.correctness.missing-template-string-indicator.missing-template-string-indicator */ `# Minimal nginx panel routes (Connect-RPC needs HTTP/2)
server {
    listen 443 ssl http2;
    server_name panel.yourdomain.com;
    
    ssl_certificate /path/to/cert.pem;
    ssl_certificate_key /path/to/key.pem;

    location /rpc/ {
        grpc_pass grpc://127.0.0.1:80;
        grpc_set_header Host $host;
    }

    location / {
        proxy_pass http://127.0.0.1:80;
        proxy_http_version 1.1;
        proxy_set_header Upgrade $http_upgrade;
        proxy_set_header Connection "upgrade";
        proxy_set_header Host $host;
        proxy_set_header X-Real-IP $remote_addr;
    }
}`}
            />
            <ul className="mt-3 space-y-1 text-sm text-muted-foreground">
              <li className="flex items-center gap-2">
                <CheckCircle2 className="h-4 w-4 text-emerald-600 dark:text-emerald-400" />
                <span>SSL/TLS encryption</span>
              </li>
              <li className="flex items-center gap-2">
                <CheckCircle2 className="h-4 w-4 text-emerald-600 dark:text-emerald-400" />
                <span>Better security with additional headers</span>
              </li>
              <li className="flex items-center gap-2">
                <CheckCircle2 className="h-4 w-4 text-emerald-600 dark:text-emerald-400" />
                <span>Load balancing capabilities</span>
              </li>
            </ul>
          </div>

          {/* Docker */}
          <div className="p-4 rounded-lg bg-muted/50 border border-border">
            <h4 className="font-semibold text-foreground mb-3">Docker</h4>
            <p className="text-muted-foreground mb-3">
              Official images: <code className="bg-muted text-foreground px-1 rounded">aelion-cloud/panel</code> and{' '}
              <code className="bg-muted text-foreground px-1 rounded">aelion-cloud/daemon</code> (node agent).
              See the <a href="/docs/deployment/docker" className="text-foreground/90 underline-offset-2 hover:text-foreground hover:underline">Docker deployment guide</a> for compose files and ports.
            </p>
          </div>

          {/* Multi-Panel HA */}
          <div className="p-4 rounded-lg bg-muted/50 border border-border">
            <div className="flex items-center gap-2 mb-2">
              <Badge className="bg-muted text-emerald-600 dark:text-emerald-400 border-border">High Availability</Badge>
              <h4 className="font-semibold text-foreground">Multi-Panel Replicas</h4>
            </div>
            <p className="text-sm text-muted-foreground">
              When running multiple <code className="bg-muted text-foreground px-1 rounded">aelion-panel</code>{' '}
              instances behind Nginx, Caddy, or a cloud load balancer, point every replica at the
              same PostgreSQL database and Redis server. Redis leader leases automatically prevent
              duplicate autoscaling, cron executions, or backup jobs, and{' '}
              <code className="bg-muted text-foreground px-1 rounded">GET /api/system/health</code>{' '}
              reports each replica&apos;s <code className="bg-muted text-foreground px-1 rounded">instanceId</code>{' '}
              and <code className="bg-muted text-foreground px-1 rounded">activeLocks</code>.
            </p>
          </div>

          {/* Upgrading */}
          <div className="p-4 rounded-lg bg-muted/50 border border-border">
            <h4 className="font-semibold text-foreground mb-3">Upgrading &amp; Signed Releases</h4>
            <p className="text-muted-foreground mb-3">
              Upgrade bare-metal hosts with{' '}
              <code className="bg-muted text-foreground px-1 rounded">aelion-panel upgrade</code>,{' '}
              <code className="bg-muted text-foreground px-1 rounded">daemonctl upgrade</code>, or{' '}
              <code className="bg-muted text-foreground px-1 rounded">scripts/install.sh --upgrade</code>{' '}
              with Ed25519 signature verification, SELinux context preservation, and automatic health-check rollback.
              See the <a href="/docs/deployment/upgrading" className="text-foreground/90 underline-offset-2 hover:text-foreground hover:underline">Upgrading guide</a> for full instructions and pre-upgrade PostgreSQL backup steps.
            </p>
          </div>
        </CardContent>
      </Card>

      {/* Service Management */}
      <Card className="border-border bg-card">
        <CardHeader>
          <div className="flex items-center gap-3">
            <Terminal className="h-6 w-6 text-muted-foreground" />
            <div>
              <CardTitle className="text-foreground">Service Management</CardTitle>
              <CardDescription>Running Aelion Cloud as a system service</CardDescription>
            </div>
          </div>
        </CardHeader>
        <CardContent className="space-y-4">
          <p className="text-foreground/90">
            For production use, configure Aelion Cloud to run as a system service for automatic 
            startup and process management.
          </p>

          {/* Linux systemd */}
          <div className="p-4 rounded-lg bg-muted/50 border border-border">
            <h4 className="font-medium text-foreground mb-3">Linux panel (systemd)</h4>
            <p className="text-sm text-muted-foreground mb-3">
              Put the binary in <code className="bg-muted text-foreground px-1 rounded">/opt/aelion/bin</code>. Config, data, and
              logs use FHS (<code className="bg-muted text-foreground px-1 rounded">/etc/aelion</code>,{' '}
              <code className="bg-muted text-foreground px-1 rounded">/var/lib/aelion</code>,{' '}
              <code className="bg-muted text-foreground px-1 rounded">/var/log/aelion</code>). Prefer{' '}
              <code className="bg-muted text-foreground px-1 rounded">aelion-panel install</code> over a hand-written unit.
            </p>
                        <DocsCode lang="bash" code={`sudo install -D -m 755 aelion-panel /opt/aelion/bin/aelion-panel
sudo /opt/aelion/bin/aelion-panel install
sudo systemctl enable --now aelion-panel
sudo systemctl status aelion-panel`} />
          </div>

          <div className="p-4 rounded-lg bg-muted/50 border border-border">
            <h4 className="font-medium text-foreground mb-3">Linux node (systemd + AEmon)</h4>
                        <DocsCode lang="bash" code={`sudo install -D -m 755 aelion-daemon /opt/aelion/bin/aelion-daemon
sudo /opt/aelion/bin/aelion-daemon install
sudo systemctl enable --now aelion-daemon`} />
          </div>

          {/* Windows */}
          <div className="p-4 rounded-lg bg-muted/50 border border-border">
            <h4 className="font-medium text-foreground mb-3">Windows service</h4>
            <p className="text-muted-foreground mb-3">
              Install the exe under <code className="bg-muted text-foreground px-1 rounded">%ProgramFiles%\Aelion</code>.
              Service data uses <code className="bg-muted text-foreground px-1 rounded">%ProgramData%\Aelion</code> (not Program Files).
            </p>
                        <DocsCode lang="bash" code={`aelion-panel.exe install
sc start aelion-panel

aelion-daemon.exe install
sc start aelion-daemon`} />
          </div>
        </CardContent>
      </Card>

      {/* Network Configuration */}
      <Card className="border-border bg-card">
        <CardHeader>
          <div className="flex items-center gap-3">
            <Globe className="h-6 w-6 text-muted-foreground" />
            <div>
              <CardTitle className="text-foreground">Network Configuration</CardTitle>
              <CardDescription>Firewall and port settings</CardDescription>
            </div>
          </div>
        </CardHeader>
        <CardContent>
          <div className="overflow-x-auto">
            <table className="w-full text-sm">
              <thead>
                <tr className="border-b border-border">
                  <th className="text-left py-2 px-3 text-muted-foreground">Port</th>
                  <th className="text-left py-2 px-3 text-muted-foreground">Component</th>
                  <th className="text-left py-2 px-3 text-muted-foreground">Exposure</th>
                  <th className="text-left py-2 px-3 text-muted-foreground">Notes</th>
                </tr>
              </thead>
              <tbody>
                <tr className="border-b border-border/60">
                  <td className="py-2 px-3 text-foreground font-mono">80 / 443</td>
                  <td className="py-2 px-3 text-muted-foreground">Panel</td>
                  <td className="py-2 px-3">
                    <Badge className="bg-muted text-muted-foreground border-border">Public</Badge>
                  </td>
                  <td className="py-2 px-3 text-muted-foreground">UI, /api, and /rpc (or via reverse proxy)</td>
                </tr>
                <tr className="border-b border-border/60">
                  <td className="py-2 px-3 text-foreground font-mono">8080</td>
                  <td className="py-2 px-3 text-muted-foreground">Panel (dev)</td>
                  <td className="py-2 px-3">
                    <Badge className="bg-muted text-muted-foreground border-border">Internal</Badge>
                  </td>
                  <td className="py-2 px-3 text-muted-foreground">yarn dev:backend</td>
                </tr>
                <tr className="border-b border-border/60">
                  <td className="py-2 px-3 text-foreground font-mono">3000</td>
                  <td className="py-2 px-3 text-muted-foreground">Next.js HMR</td>
                  <td className="py-2 px-3">
                    <Badge className="bg-muted text-muted-foreground border-border">Dev only</Badge>
                  </td>
                  <td className="py-2 px-3 text-muted-foreground">Not a production port</td>
                </tr>
                <tr>
                  <td className="py-2 px-3 text-foreground font-mono">25565+</td>
                  <td className="py-2 px-3 text-muted-foreground">Game Servers</td>
                  <td className="py-2 px-3">
                    <Badge className="bg-muted text-emerald-600 dark:text-emerald-400 border-border">Public</Badge>
                  </td>
                  <td className="py-2 px-3 text-muted-foreground">Player connections</td>
                </tr>
              </tbody>
            </table>
          </div>
        </CardContent>
      </Card>

      {/* Security Checklist */}
      <Card className="bg-muted/60 border-border">
        <CardHeader>
          <div className="flex items-center gap-2">
            <Shield className="h-5 w-5 text-amber-600 dark:text-amber-400" />
            <CardTitle className="text-amber-600 dark:text-amber-400">Production Security Checklist</CardTitle>
          </div>
        </CardHeader>
        <CardContent>
          <ul className="space-y-2 text-sm text-muted-foreground">
            <li className="flex items-center gap-2">
              <AlertCircle className="h-4 w-4 text-amber-600 dark:text-amber-400" />
              <span>Use HTTPS in production (reverse proxy with SSL)</span>
            </li>
            <li className="flex items-center gap-2">
              <AlertCircle className="h-4 w-4 text-amber-600 dark:text-amber-400" />
              <span>Set strong JWT_SECRET (minimum 32 random characters)</span>
            </li>
            <li className="flex items-center gap-2">
              <AlertCircle className="h-4 w-4 text-amber-600 dark:text-amber-400" />
              <span>Keep panel port internal or behind VPN</span>
            </li>
            <li className="flex items-center gap-2">
              <AlertCircle className="h-4 w-4 text-amber-600 dark:text-amber-400" />
              <span>Use unique daemon tokens for each node</span>
            </li>
            <li className="flex items-center gap-2">
              <AlertCircle className="h-4 w-4 text-amber-600 dark:text-amber-400" />
              <span>Regular backups of the data directory</span>
            </li>
            <li className="flex items-center gap-2">
              <AlertCircle className="h-4 w-4 text-amber-600 dark:text-amber-400" />
              <span>Keep the panel and daemons updated</span>
            </li>
          </ul>
        </CardContent>
      </Card>
    </div>
  )
}
