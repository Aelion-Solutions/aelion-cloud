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
  ArrowRight,
  Container,
  Globe,
  HardDrive,
  Package,
  Server,
  Shield,
  Terminal,
} from 'lucide-react'

export const metadata: Metadata = {
  title: 'Deployment - Aelion Cloud',
  description: 'Production deployment runbook for Aelion Cloud panel and daemon hosts',
}

const FHS_PATHS = [
  { role: 'Binaries', linux: '/opt/aelion/bin', windows: '%ProgramFiles%\\Aelion' },
  { role: 'Environment files', linux: '/etc/aelion/panel.env, /etc/aelion/daemon.env', windows: '%ProgramData%\\Aelion\\panel\\.env' },
  { role: 'State and server data', linux: '/var/lib/aelion/panel, /var/lib/aelion/daemon (servers in its servers folder)', windows: '%ProgramData%\\Aelion' },
  { role: 'Logs', linux: '/var/log/aelion/panel, /var/lib/aelion/daemon/logs', windows: '%ProgramData%\\Aelion\\panel\\logs' },
] as const

const CORE_ENV_VARS = [
  { name: 'AELION_ENV', required: 'Yes', defaultValue: 'development', notes: 'Set to production on live hosts (switches default PORT to 80 and enforces TLS/proxy rules).' },
  { name: 'DATABASE_URL', required: 'Yes', defaultValue: '-', notes: 'PostgreSQL 15+ connection URI (also hosts River background job queues).' },
  { name: 'AUTO_HTTPS', required: 'No', defaultValue: 'false', notes: 'The panel serves HTTPS itself: with a Let\'s Encrypt certificate for AUTO_HTTPS_HOSTS, self-signed for other addresses. Set by the install command.' },
  { name: 'AUTO_HTTPS_HOSTS', required: 'No', defaultValue: '-', notes: 'Public domains or IPs of the panel. Ports 80 and 443 must be reachable from the internet.' },
  { name: 'ACME_EMAIL', required: 'No', defaultValue: '-', notes: 'Contact address for Let\'s Encrypt.' },
  { name: 'ACME_CA', required: 'No', defaultValue: '-', notes: 'Directory URL of another ACME certificate authority.' },
  { name: 'REDIS_URL', required: 'Yes', defaultValue: '-', notes: 'Redis connection URI for sessions, pub/sub console fan-out, and HA leader locks.' },
  { name: 'JWT_SECRET / JWT_REFRESH_SECRET', required: 'Yes', defaultValue: '-', notes: 'Independent random strings (minimum 32 bytes each).' },
  { name: 'TWO_FACTOR_ENCRYPTION_KEY', required: 'Yes', defaultValue: '-', notes: '64 hex characters (openssl rand -hex 32). Encrypts two-factor secrets, so keep a copy. Use the same value on all panels.' },
  { name: 'PORT', required: 'No', defaultValue: '80 (prod) / 8080 (dev)', notes: 'Unified HTTP/h2c listener for embedded UI, REST /api, and Connect-RPC /rpc.' },
  { name: 'TRUST_PROXY', required: 'Proxy only', defaultValue: 'false', notes: 'Set true behind Caddy, Nginx, or a TLS load balancer.' },
  { name: 'AELION_PUBLIC_URL', required: 'Recommended', defaultValue: '-', notes: 'Public HTTPS origin advertised for links, OAuth/callbacks, and node setup snippets.' },
  { name: 'TLS_CERT / TLS_KEY', required: 'Direct TLS', defaultValue: '-', notes: 'Enables native HTTPS on HTTPS_PORT (default 443) and redirects PORT to HTTPS.' },
] as const

export default function DeploymentPage() {
  return (
    <div className="space-y-8">
      <div>
        <div className="mb-2 flex items-center gap-3">
          <Package strokeWidth={1.5} className="h-8 w-8 text-[var(--ae-text-secondary)]" aria-hidden="true" />
          <h1 className="text-3xl font-medium text-[var(--ae-text-primary)]">Deployment</h1>
        </div>
        <p className="text-[var(--ae-text-secondary)]">
          Install and run Aelion Cloud on bare-metal Linux (systemd), Windows services, or Docker Compose.
        </p>
      </div>

      {/* Runtime Components */}
      <DocsCard>
        <DocsCardHeader>
          <DocsCardTitle>Runtime Components</DocsCardTitle>
          <DocsCardDescription>Two Go binaries cover the entire control plane and node fleet</DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent className="space-y-4">
          <div className="grid gap-3 md:grid-cols-2">
            <div className="rounded-[var(--ae-radius-md)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-elevated)] p-4">
              <div className="mb-2 flex items-center gap-2">
                <Server strokeWidth={1.5} className="h-4 w-4 text-[var(--ae-text-secondary)]" aria-hidden="true" />
                <span className="font-medium text-[var(--ae-text-primary)]">aelion-panel</span>
                <Tag tone="mono">Control Plane</Tag>
              </div>
              <p className="text-sm text-[var(--ae-text-secondary)]">
                Single Go binary embedding the static Next.js dashboard, chi REST API (<code className="text-[var(--ae-text-primary)]">/api</code>),
                Connect-RPC server (<code className="text-[var(--ae-text-primary)]">/rpc</code>) for browsers and daemons, and River job workers.
                Requires PostgreSQL 15+ and Redis. No Node.js runtime is required in production.
              </p>
            </div>
            <div className="rounded-[var(--ae-radius-md)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-elevated)] p-4">
              <div className="mb-2 flex items-center gap-2">
                <HardDrive strokeWidth={1.5} className="h-4 w-4 text-[var(--ae-status-live)]" aria-hidden="true" />
                <span className="font-medium text-[var(--ae-text-primary)]">aelion-daemon + daemonctl</span>
                <Tag tone="mono">Node Agent</Tag>
              </div>
              <p className="text-sm text-[var(--ae-text-secondary)]">
                Outbound-only Go agent deployed on each game-server host. Supervises Java server
                processes, streams console output and host telemetry over Connect-RPC, syncs
                templates, and serves optional SFTP access.
              </p>
            </div>
          </div>
        </DocsCardContent>
      </DocsCard>

      {/* Bare-Metal Linux & Systemd */}
      <DocsCard>
        <DocsCardHeader>
          <div className="flex items-center gap-2">
            <Terminal strokeWidth={1.5} className="h-5 w-5 text-[var(--ae-text-secondary)]" aria-hidden="true" />
            <DocsCardTitle>Bare-Metal Linux (systemd)</DocsCardTitle>
          </div>
          <DocsCardDescription>
            Automated installer with --install-service or direct binary registration with sd_notify watchdog
          </DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent className="space-y-4">
          <p className="text-sm text-[var(--ae-text-secondary)]">
            One command sets up the panel with its own PostgreSQL and Redis. Options change what it does:
          </p>
          <DocsCode
            lang="bash"
            filename="Panel in one command"
            code={`# Everything on this machine
curl -fsSL https://raw.githubusercontent.com/Aelion-Solutions/aelion-cloud/devel/scripts/install.sh | sudo bash

# With a domain and a free Let's Encrypt certificate
curl -fsSL https://raw.githubusercontent.com/Aelion-Solutions/aelion-cloud/devel/scripts/install.sh | sudo bash -s -- --host panel.example.com

# With your own database and Redis
curl -fsSL https://raw.githubusercontent.com/Aelion-Solutions/aelion-cloud/devel/scripts/install.sh | sudo bash -s -- \\
  --database-url "postgresql://aelion:PASSWORD@db.example.com:5432/aelion" \\
  --redis-url "redis://:PASSWORD@redis.example.com:6379"

# Other ports, for example next to a web server
curl -fsSL https://raw.githubusercontent.com/Aelion-Solutions/aelion-cloud/devel/scripts/install.sh | sudo bash -s -- --port 8080 --https-port 8443

# Questions in the terminal
curl -fsSL https://raw.githubusercontent.com/Aelion-Solutions/aelion-cloud/devel/scripts/install.sh | sudo bash -s -- --guided`}
          />
          <p className="text-sm text-[var(--ae-text-secondary)]">
            To do each step yourself instead, use <code className="text-[var(--ae-text-primary)]">scripts/install.sh</code> to verify Ed25519 release signatures,
            install binaries into <code className="text-[var(--ae-text-primary)]">/opt/aelion/bin</code>, create starter env files under{' '}
            <code className="text-[var(--ae-text-primary)]">/etc/aelion/</code>, register the systemd unit, and optionally start the service.
          </p>
          <p className="text-sm text-[var(--ae-text-secondary)]">
            The panel needs a PostgreSQL 15+ database and Redis. If you don&apos;t have them yet, install both on the same
            machine. Ubuntu 22.04 only has PostgreSQL 14, use a newer release or Docker there.
          </p>
          <DocsCode
            lang="bash"
            filename="Debian 12+ and Ubuntu 24.04+"
            code={`sudo apt install postgresql redis-server`}
          />
          <DocsCode
            lang="bash"
            filename="Rocky, AlmaLinux and RHEL 10 (Valkey replaces Redis there)"
            code={`sudo dnf install postgresql-server valkey
sudo postgresql-setup --initdb
sudo sed -i -E '/^host/s/ident$/scram-sha-256/' /var/lib/pgsql/data/pg_hba.conf
sudo systemctl enable --now postgresql valkey`}
          />
          <DocsCode
            lang="bash"
            filename="All systems"
            code={`# Create the user and the database, choose a password of letters and numbers
sudo -u postgres createuser --pwprompt aelion
sudo -u postgres createdb --owner aelion aelion

# In /etc/aelion/panel.env, after the panel is installed:
# DATABASE_URL=postgresql://aelion:YOUR_PASSWORD@127.0.0.1:5432/aelion
# REDIS_URL=redis://127.0.0.1:6379`}
          />
          <DocsCode
            lang="bash"
            filename="Install panel or daemon via scripts/install.sh"
            code={`# Download and inspect the installer
curl -fsSL https://raw.githubusercontent.com/Aelion-Solutions/aelion-cloud/devel/scripts/install.sh -o install.sh
chmod +x install.sh

# Install panel binary, generate /etc/aelion/panel.env, and register systemd unit
sudo ./install.sh --component panel --channel nightly --install-service

# Edit /etc/aelion/panel.env: passwords in DATABASE_URL and REDIS_URL, and how the panel is reached
sudo systemctl enable --now aelion-panel

# Or install and start immediately when /etc/aelion/panel.env is already populated
sudo ./install.sh --component panel --channel nightly --install-service --start

# On dedicated game-server hosts, install aelion-daemon + daemonctl
sudo ./install.sh --component daemon --channel nightly --install-service`}
          />

          <p className="text-sm text-[var(--ae-text-secondary)]">
            Both binaries also ship built-in service registration (<code className="text-[var(--ae-text-primary)]">install</code> /{' '}
            <code className="text-[var(--ae-text-primary)]">uninstall</code>) that writes the official systemd unit instead of a hand-written file:
          </p>
          <DocsCode
            lang="bash"
            code={`sudo install -D -m 755 aelion-panel /opt/aelion/bin/aelion-panel
sudo /opt/aelion/bin/aelion-panel install
sudo systemctl enable --now aelion-panel

sudo install -D -m 755 aelion-daemon /opt/aelion/bin/aelion-daemon
sudo /opt/aelion/bin/aelion-daemon install
sudo systemctl enable --now aelion-daemon`}
          />

          <DocsCode
            lang="properties"
            filename="Generated /etc/systemd/system/aelion-panel.service"
            code={`[Unit]
Description=Aelion Cloud panel (dashboard, API, and daemon RPC)
After=network-online.target
Wants=network-online.target

[Service]
Type=notify
NotifyAccess=main
ExecStart=/opt/aelion/bin/aelion-panel service
WorkingDirectory=/var/lib/aelion/panel
WatchdogSec=30s
TimeoutStartSec=60s
TimeoutStopSec=30
Restart=on-failure
RestartSec=5s
AmbientCapabilities=CAP_NET_BIND_SERVICE
CapabilityBoundingSet=CAP_NET_BIND_SERVICE
NoNewPrivileges=true
Environment=AELION_SYSTEM=1
EnvironmentFile=-/etc/aelion/panel.env
LimitNOFILE=1048576

[Install]
WantedBy=multi-user.target`}
          />

          <DocsAlert tone="neutral">
            <Terminal strokeWidth={1.5} aria-hidden="true" />
            <DocsAlertTitle>systemd Type=notify and WatchdogSec=30s</DocsAlertTitle>
            <DocsAlertDescription>
              Both <code className="text-[var(--ae-text-primary)]">aelion-panel</code> and <code className="text-[var(--ae-text-primary)]">aelion-daemon</code> emit{' '}
              <code className="text-[var(--ae-text-primary)]">sd_notify</code> readiness (<code className="text-[var(--ae-text-primary)]">READY=1</code>) and periodic{' '}
              <code className="text-[var(--ae-text-primary)]">WATCHDOG=1</code> pings. If the event loop stalls for more than 30 seconds, systemd restarts the unit automatically.
              The daemon unit uses <code className="text-[var(--ae-text-primary)]">TimeoutStopSec=90</code> so running Minecraft servers finish saving before shutdown.
            </DocsAlertDescription>
          </DocsAlert>
        </DocsCardContent>
      </DocsCard>

      {/* Windows & FHS Layout */}
      <DocsCard>
        <DocsCardHeader>
          <DocsCardTitle>Host Directory Layout and Windows Services</DocsCardTitle>
          <DocsCardDescription>
            Standard FHS paths on Linux and ProgramData on Windows (override with AELION_DATA_DIR)
          </DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent className="space-y-4">
          <DocsTable>
            <DocsTableHeader>
              <DocsTableRow>
                <DocsTableHead>Role</DocsTableHead>
                <DocsTableHead>Linux (systemd)</DocsTableHead>
                <DocsTableHead>Windows (SCM)</DocsTableHead>
              </DocsTableRow>
            </DocsTableHeader>
            <DocsTableBody>
              {FHS_PATHS.map((row) => (
                <DocsTableRow key={row.role}>
                  <DocsTableCell className="font-medium text-[var(--ae-text-primary)]">{row.role}</DocsTableCell>
                  <DocsTableCell className="font-mono text-xs text-[var(--ae-text-primary)]">{row.linux}</DocsTableCell>
                  <DocsTableCell className="font-mono text-xs text-[var(--ae-text-secondary)]">{row.windows}</DocsTableCell>
                </DocsTableRow>
              ))}
            </DocsTableBody>
          </DocsTable>

          <DocsCode
            lang="bash"
            filename="Windows Service Control Manager (elevated PowerShell)"
            code={`& "$env:ProgramFiles\\Aelion\\aelion-panel.exe" install
sc.exe start aelion-panel

& "$env:ProgramFiles\\Aelion\\aelion-daemon.exe" install
sc.exe start aelion-daemon`}
          />
        </DocsCardContent>
      </DocsCard>

      {/* Core Environment Variables */}
      <DocsCard>
        <DocsCardHeader>
          <DocsCardTitle>Panel Environment Variables</DocsCardTitle>
          <DocsCardDescription>Set in /etc/aelion/panel.env on Linux or container environment in Docker</DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent>
          <DocsTable>
            <DocsTableHeader>
              <DocsTableRow>
                <DocsTableHead>Variable</DocsTableHead>
                <DocsTableHead>Required</DocsTableHead>
                <DocsTableHead>Default</DocsTableHead>
                <DocsTableHead>Notes</DocsTableHead>
              </DocsTableRow>
            </DocsTableHeader>
            <DocsTableBody>
              {CORE_ENV_VARS.map((item) => (
                <DocsTableRow key={item.name}>
                  <DocsTableCell className="font-mono text-xs text-[var(--ae-text-primary)]">{item.name}</DocsTableCell>
                  <DocsTableCell>
                    <Tag tone={item.required === 'Yes' ? 'warn' : 'neutral'}>{item.required}</Tag>
                  </DocsTableCell>
                  <DocsTableCell className="font-mono text-xs">{item.defaultValue}</DocsTableCell>
                  <DocsTableCell>{item.notes}</DocsTableCell>
                </DocsTableRow>
              ))}
            </DocsTableBody>
          </DocsTable>
        </DocsCardContent>
      </DocsCard>

      {/* Multi-Panel High Availability */}
      <DocsCard>
        <DocsCardHeader>
          <div className="flex items-center gap-2">
            <Shield strokeWidth={1.5} className="h-5 w-5 text-[var(--ae-status-live)]" aria-hidden="true" />
            <DocsCardTitle>High Availability (Multi-Panel Replicas)</DocsCardTitle>
          </div>
          <DocsCardDescription>Horizontal panel replicas sharing PostgreSQL and Redis</DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent className="space-y-3 text-sm text-[var(--ae-text-secondary)]">
          <p>
            Run multiple <code className="text-[var(--ae-text-primary)]">aelion-panel</code> instances behind a reverse proxy or load balancer
            by pointing every replica at the same <code className="text-[var(--ae-text-primary)]">DATABASE_URL</code>,{' '}
            <code className="text-[var(--ae-text-primary)]">REDIS_URL</code>, and identical JWT and two-factor secrets.
          </p>
          <ul className="list-disc space-y-1.5 pl-5">
            <li>
              Leader locks in Redis make sure that each background loop runs on only one replica (see <Link href="/docs/architecture" className="text-[var(--ae-text-primary)] underline underline-offset-2">Architecture</Link>).
            </li>
            <li>
              Query <code className="text-[var(--ae-text-primary)]">GET /api/system/health</code> to inspect each replica&apos;s{' '}
              <code className="text-[var(--ae-text-primary)]">instanceId</code> and <code className="text-[var(--ae-text-primary)]">activeLocks</code>.
            </li>
            <li>
              A node connects to one replica. The other replicas reach it through Redis with encrypted messages, so
              every replica can control all servers. This only works if{' '}
              <code className="text-[var(--ae-text-primary)]">JWT_SECRET</code> is the same everywhere. Files over
              about 4 MB can only be transferred through the replica that holds the node&apos;s connection.
            </li>
            <li>
              Give all replicas the same template files, for example on a shared volume. A node downloads templates
              from the replica it is connected to.
            </li>
            <li>
              Live events, such as console output, only reach browsers that are connected to the same replica as the
              node.
            </li>
            <li>
              Keep the clocks of all replicas in sync (NTP). They compare node heartbeats stored by each other.
            </li>
            <li>
              Keep HTTP/2 enabled end-to-end between the load balancer and replicas so Connect-RPC daemon sessions stay alive.
            </li>
          </ul>
        </DocsCardContent>
      </DocsCard>

      {/* Ports Summary */}
      <DocsCard>
        <DocsCardHeader>
          <DocsCardTitle>Ports</DocsCardTitle>
        </DocsCardHeader>
        <DocsCardContent className="space-y-3 text-sm text-[var(--ae-text-secondary)]">
          <p>
            The <Link href="/docs/networking" className="text-[var(--ae-text-primary)] underline underline-offset-2">Networking guide</Link>{' '}
            lists all ports and firewall rules.
          </p>
        </DocsCardContent>
      </DocsCard>

      {/* Next Guides */}
      <div className="grid gap-4 md:grid-cols-3">
        {[
          {
            href: '/docs/deployment/docker',
            icon: Container,
            title: 'Docker Compose',
            desc: 'Official GHCR images, compose stacks, and daemon containers.',
          },
          {
            href: '/docs/deployment/expose',
            icon: Globe,
            title: 'Reverse Proxy & TLS',
            desc: 'Caddy h2c, Nginx grpc_pass timeouts, native TLS, and Cloudflare Tunnel.',
          },
          {
            href: '/docs/deployment/upgrading',
            icon: Package,
            title: 'Safe Upgrading',
            desc: 'Signed self-updater, fleet remote updates, SELinux restorecon, and rollbacks.',
          },
        ].map((item) => (
          <Link key={item.href} href={item.href} className="group block">
            <DocsCard className="h-full transition-[color,background-color,border-color] duration-[var(--ae-duration-fast)] ease-[var(--ae-ease)] hover:border-[var(--ae-border-control)]">
              <DocsCardHeader>
                <div className="flex items-center justify-between">
                  <item.icon strokeWidth={1.5} className="h-5 w-5 text-[var(--ae-text-secondary)]" aria-hidden="true" />
                  <ArrowRight
                    strokeWidth={1.5}
                    className="h-4 w-4 text-[var(--ae-text-muted)] transition-[color] duration-[var(--ae-duration-fast)] ease-[var(--ae-ease)] group-hover:text-[var(--ae-text-primary)]"
                    aria-hidden="true"
                  />
                </div>
                <DocsCardTitle>{item.title}</DocsCardTitle>
                <DocsCardDescription>{item.desc}</DocsCardDescription>
              </DocsCardHeader>
            </DocsCard>
          </Link>
        ))}
      </div>
    </div>
  )
}
