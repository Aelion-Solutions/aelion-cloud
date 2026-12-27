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
import { Metadata } from 'next'
import Link from 'next/link'
import {
  AlertCircle,
  ArrowRight,
  FolderKey,
  RotateCcw,
  Settings,
  Terminal,
} from 'lucide-react'

export const metadata: Metadata = {
  title: 'Daemon Configuration - Aelion Cloud',
  description: 'aelion-daemon architecture, systemd unit, daemonctl CLI, environment variables, and diagnostics',
}

const DAEMON_ENV_VARS = [
  { name: 'AELION_PANEL_URL', defaultValue: '-', description: 'Panel origin used at registration (also passed via --panel-url).' },
  { name: 'AELION_RPC_URL', defaultValue: '(derived)', description: 'Optional explicit Connect-RPC endpoint override (for example https://panel.example.com/rpc).' },
  { name: 'AELION_RPC_HTTP2_PORT', defaultValue: '-', description: 'Rare HTTP-only port override; omit to reuse the panel origin port.' },
  { name: 'AELION_RPC_TLS_CA', defaultValue: '-', description: 'Custom CA bundle path for self-signed or private PKI panel certificates.' },
  { name: 'AELION_DATA_DIR', defaultValue: 'FHS / XDG', description: 'Compact root override (<dir>/{daemon,servers,logs}). Linux service defaults to /var/lib/aelion.' },
  { name: 'SERVERS_PATH', defaultValue: '/var/lib/aelion/servers', description: 'Directory containing game server working directories.' },
  { name: 'LOG_LEVEL', defaultValue: 'info (prod)', description: 'Log verbosity: debug, info, warn, error.' },
  { name: 'CONSOLE_BUFFER_SIZE / CONSOLE_FLUSH_INTERVAL', defaultValue: '1000 / 100ms', description: 'Console line buffer and batch flush interval (also controllable via Remote Config).' },
  { name: 'AELION_SFTP_ENABLED / AELION_SFTP_PORT', defaultValue: 'false / 2222', description: 'Opt-in per-node SFTP server for file access.' },
  { name: 'AELION_PUBLIC_IP', defaultValue: '-', description: 'Public IP or DNS hostname advertised to SFTP clients.' },
] as const

const DIAGNOSTICS = [
  { symptom: 'Connection refused / timeout', fix: 'Verify outbound TCP to panel :443 (or :80/:8080 on private networks) and confirm panel URL with daemonctl status.' },
  { symptom: 'Authentication failed or revoked', fix: 'Keys were rotated, revoked, or corrupted. Generate a fresh registration token in the panel and run daemonctl register --force.' },
  { symptom: 'Version rejected on connect', fix: 'Daemon is older than panel setting daemon.minVersion. Run sudo /opt/aelion/bin/daemonctl upgrade.' },
  { symptom: 'Permission denied on servers or credentials', fix: 'Check ownership on /var/lib/aelion/daemon and /var/lib/aelion/servers, and verify SELinux bin_t context on /opt/aelion/bin.' },
  { symptom: 'Telemetry drops under heavy console spam', fix: 'Daemon egress prioritizes control events over telemetry and drops oldest telemetry events when saturated; tune CONSOLE_FLUSH_INTERVAL or quiet noisy plugins.' },
] as const

export default function DaemonConfigPage() {
  return (
    <div className="space-y-8">
      <div>
        <div className="mb-2 flex items-center gap-3">
          <Settings strokeWidth={1.5} className="h-8 w-8 text-[var(--ae-text-secondary)]" aria-hidden="true" />
          <h1 className="text-3xl font-medium text-[var(--ae-text-primary)]">Daemon Reference</h1>
        </div>
        <p className="text-[var(--ae-text-secondary)]">
          Architecture, systemd unit, CLI commands, and host overrides for <code className="text-[var(--ae-text-primary)]">aelion-daemon</code> and <code className="text-[var(--ae-text-primary)]">daemonctl</code>.
        </p>
      </div>

      {/* Architecture */}
      <DocsCard>
        <DocsCardHeader>
          <DocsCardTitle>How aelion-daemon Operates</DocsCardTitle>
          <DocsCardDescription>Outbound-only node agent supervising Minecraft JVM processes</DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent className="space-y-3 text-sm text-[var(--ae-text-secondary)]">
          <p>
            <code className="text-[var(--ae-text-primary)]">aelion-daemon</code> listens on no external control port.
            On startup it loads credentials from <code className="text-[var(--ae-text-primary)]">daemon-credentials.ae</code>, authenticates via RSA
            challenge-response against the panel&apos;s <code className="text-[var(--ae-text-primary)]">/rpc</code> endpoint, reports host hardware
            (CPU cores, Linux <code className="text-[var(--ae-text-primary)]">/proc/meminfo</code> <code className="text-[var(--ae-text-primary)]">MemAvailable</code>, disk capacity, OS, and Java runtimes),
            and listens for lifecycle, file, template sync, snapshot, and upgrade commands.
          </p>
          <p>
            The outbound RPC multiplexer splits traffic into separate control and telemetry queues: lifecycle commands and status transitions always take priority over console batches and stats frames so high console volume never stalls server stop/start controls.
          </p>

          <div className="rounded-[var(--ae-radius-md)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-elevated)] p-4">
            <p className="mb-2 font-medium text-[var(--ae-text-primary)]">5-Step RSA Authentication Flow</p>
            <ol className="list-decimal space-y-1.5 pl-5 text-sm text-[var(--ae-text-secondary)]">
              <li><strong className="font-medium text-[var(--ae-text-primary)]">Local key generation:</strong> The daemon generates a 4096-bit RSA key pair on the node; the private key never leaves the host.</li>
              <li><strong className="font-medium text-[var(--ae-text-primary)]">Registration token:</strong> An administrator issues a single-use JWT registration token from the panel.</li>
              <li><strong className="font-medium text-[var(--ae-text-primary)]">Public key exchange:</strong> <code className="text-[var(--ae-text-primary)]">daemonctl register</code> submits the node public key and stores the panel&apos;s public key in <code className="text-[var(--ae-text-primary)]">daemon-credentials.ae</code>.</li>
              <li><strong className="font-medium text-[var(--ae-text-primary)]">Challenge-response signing:</strong> Every Connect-RPC reconnect verifies both sides with signed RSA challenges rather than static shared secrets.</li>
              <li><strong className="font-medium text-[var(--ae-text-primary)]">Key rotation:</strong> Keys rotate automatically on schedule or on demand via <code className="text-[var(--ae-text-primary)]">daemonctl rotate-keys</code> (90-day recommended cycle) without stopping running servers.</li>
            </ol>
          </div>
        </DocsCardContent>
      </DocsCard>

      {/* Directory Layout */}
      <DocsCard>
        <DocsCardHeader>
          <div className="flex items-center gap-2">
            <FolderKey strokeWidth={1.5} className="h-5 w-5 text-[var(--ae-text-secondary)]" aria-hidden="true" />
            <DocsCardTitle>On-Disk State</DocsCardTitle>
          </div>
          <DocsCardDescription>Default Linux systemd paths under /var/lib/aelion</DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent>
          <DocsCode
            lang="text"
            code={`/etc/aelion/daemon.env                 # Optional environment overrides (EnvironmentFile)
/opt/aelion/bin/aelion-daemon          # Daemon executable
/opt/aelion/bin/daemonctl              # Companion control & upgrade CLI
/var/lib/aelion/daemon/
├── daemon-credentials.ae              # Node ID, panel URL, RSA keypair (0600)
├── remote-config.json                 # Cached NodeRemoteConfig pushed by panel
└── daemon.pid                         # Active PID lock file
/var/lib/aelion/servers/               # Per-server working directories and worlds
/var/log/aelion/daemon/                # Rotating daemon log files`}
          />
        </DocsCardContent>
      </DocsCard>

      {/* CLI Commands */}
      <DocsCard>
        <DocsCardHeader>
          <div className="flex items-center gap-2">
            <Terminal strokeWidth={1.5} className="h-5 w-5 text-[var(--ae-status-live)]" aria-hidden="true" />
            <DocsCardTitle>CLI Commands (daemonctl and aelion-daemon)</DocsCardTitle>
          </div>
        </DocsCardHeader>
        <DocsCardContent>
          <DocsCode
            lang="bash"
            code={`# Register with a one-time panel token
daemonctl register --token <jwt-token> --panel-url https://panel.example.com

# Inspect registration state, key rotation window, and RPC connectivity
daemonctl status
daemonctl health                       # Exit 0 when RPC session is connected

# Rotate node RSA keys (online) or remove local registration
daemonctl rotate-keys
daemonctl unregister

# Signed self-upgrade of both aelion-daemon and daemonctl
sudo /opt/aelion/bin/daemonctl upgrade --check
sudo /opt/aelion/bin/daemonctl upgrade --channel stable

# Install or remove the OS service (systemd / Windows SCM)
sudo /opt/aelion/bin/aelion-daemon install
sudo /opt/aelion/bin/aelion-daemon uninstall

# Logs and local foreground control
journalctl -u aelion-daemon -f
daemonctl logs --follow`}
          />
        </DocsCardContent>
      </DocsCard>

      {/* Systemd Unit */}
      <DocsCard>
        <DocsCardHeader>
          <DocsCardTitle>Systemd Unit Behavior</DocsCardTitle>
          <DocsCardDescription>Installed by aelion-daemon install or scripts/install.sh --component daemon --install-service</DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent className="space-y-4">
          <DocsCode
            lang="properties"
            filename="/etc/systemd/system/aelion-daemon.service"
            code={`[Unit]
Description=Aelion Cloud node agent (Minecraft process host)
After=network-online.target aelion-panel.service
Wants=network-online.target

[Service]
Type=notify
NotifyAccess=main
ExecStart=/opt/aelion/bin/aelion-daemon service
WorkingDirectory=/var/lib/aelion/daemon
WatchdogSec=30s
TimeoutStartSec=60s
TimeoutStopSec=90
Restart=on-failure
RestartSec=5s
Environment=AELION_SYSTEM=1
EnvironmentFile=-/etc/aelion/daemon.env
LimitNOFILE=1048576

[Install]
WantedBy=multi-user.target`}
          />
          <DocsAlert tone="neutral">
            <RotateCcw strokeWidth={1.5} aria-hidden="true" />
            <DocsAlertTitle>Prefer signed upgrades over manual binary swaps</DocsAlertTitle>
            <DocsAlertDescription>
              Use <code className="text-[var(--ae-text-primary)]">daemonctl upgrade</code> or{' '}
              <strong className="font-medium text-[var(--ae-text-primary)]">Administration &rarr; Updates</strong> with{' '}
              <code className="text-[var(--ae-text-primary)]">drainFirst: true</code>. Both verify Ed25519 signatures, preserve{' '}
              <code className="text-[var(--ae-text-primary)]">.bak</code> backups, run <code className="text-[var(--ae-text-primary)]">restorecon -F</code>,
              and roll back automatically if the upgraded daemon fails health checks.
            </DocsAlertDescription>
          </DocsAlert>
        </DocsCardContent>
      </DocsCard>

      {/* Environment Overrides */}
      <DocsCard>
        <DocsCardHeader>
          <DocsCardTitle>Environment Overrides (/etc/aelion/daemon.env)</DocsCardTitle>
          <DocsCardDescription>Most runtime settings can be managed centrally via Remote Configuration</DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent className="space-y-4">
          <DocsTable>
            <DocsTableHeader>
              <DocsTableRow>
                <DocsTableHead>Variable</DocsTableHead>
                <DocsTableHead>Default</DocsTableHead>
                <DocsTableHead>Description</DocsTableHead>
              </DocsTableRow>
            </DocsTableHeader>
            <DocsTableBody>
              {DAEMON_ENV_VARS.map((item) => (
                <DocsTableRow key={item.name}>
                  <DocsTableCell className="font-mono text-xs text-[var(--ae-text-primary)]">{item.name}</DocsTableCell>
                  <DocsTableCell className="font-mono text-xs">{item.defaultValue}</DocsTableCell>
                  <DocsTableCell>{item.description}</DocsTableCell>
                </DocsTableRow>
              ))}
            </DocsTableBody>
          </DocsTable>

          <p className="text-sm text-[var(--ae-text-secondary)]">
            For threshold, snapshot, heartbeat, console buffer, and feature flag tuning without editing host files, use{' '}
            <Link
              href="/docs/nodes/remote-config"
              className="inline-flex items-center gap-1 text-[var(--ae-text-primary)] underline underline-offset-2"
            >
              Remote Configuration <ArrowRight strokeWidth={1.5} className="h-3.5 w-3.5" aria-hidden="true" />
            </Link>
          </p>
        </DocsCardContent>
      </DocsCard>

      {/* Diagnostics */}
      <DocsCard>
        <DocsCardHeader>
          <div className="flex items-center gap-2">
            <AlertCircle strokeWidth={1.5} className="h-5 w-5 text-[var(--ae-status-warn)]" aria-hidden="true" />
            <DocsCardTitle>Quick Diagnostics</DocsCardTitle>
          </div>
        </DocsCardHeader>
        <DocsCardContent>
          <DocsTable>
            <DocsTableHeader>
              <DocsTableRow>
                <DocsTableHead>Symptom</DocsTableHead>
                <DocsTableHead>Action</DocsTableHead>
              </DocsTableRow>
            </DocsTableHeader>
            <DocsTableBody>
              {DIAGNOSTICS.map((row) => (
                <DocsTableRow key={row.symptom}>
                  <DocsTableCell className="font-medium text-[var(--ae-text-primary)]">{row.symptom}</DocsTableCell>
                  <DocsTableCell>{row.fix}</DocsTableCell>
                </DocsTableRow>
              ))}
            </DocsTableBody>
          </DocsTable>
        </DocsCardContent>
      </DocsCard>
    </div>
  )
}
