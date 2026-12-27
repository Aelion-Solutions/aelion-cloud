import { DocsCard, DocsCardContent, DocsCardDescription, DocsCardHeader, DocsCardTitle, DocsCode } from '@/components/docs'
import { Metadata } from 'next'
import { 
  Settings,
  Terminal,
  FileText,
  AlertCircle,
  Info,
  RotateCcw,
  Activity,
  Shield,
  Key,
  FolderKey
} from 'lucide-react'

export const metadata: Metadata = {
  title: 'Daemon Configuration - Aelion Cloud',
  description: 'Configure and manage the Aelion daemon service',
}

export default function DaemonConfigPage() {
  return (
    <div className="space-y-8">
      <div>
        <div className="flex items-center gap-3 mb-2">
          <Settings strokeWidth={1.5} className="h-8 w-8 text-[var(--ae-text-secondary)]" />
          <h1 className="text-3xl font-medium text-[var(--ae-text-primary)]">Daemon Configuration</h1>
        </div>
        <p className="text-[var(--ae-text-secondary)]">
          Configure and manage the daemon service running on your nodes
        </p>
      </div>

      {/* What is the Daemon */}
      <DocsCard className="border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)]">
        <DocsCardHeader>
          <DocsCardTitle className="text-[var(--ae-text-primary)]">What is the Daemon?</DocsCardTitle>
          <DocsCardDescription>Understanding the node agent</DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent className="space-y-4">
          <p className="text-[var(--ae-text-secondary)]">
            The Aelion Daemon is a lightweight <strong className="text-[var(--ae-text-primary)]">outbound-only client</strong> that runs on each node machine.
            It does not listen on any API port - it connects to the panel backend for commands and streams events back.
            Authentication uses RSA key-based challenge-response.
          </p>
          <p className="text-[var(--ae-text-secondary)] text-sm">
            After a node connects, the daemon also reports its detected CPU, memory, disk, OS,
            hostname, and runtime details back to the panel so node capacity and system info stay current.
          </p>
          <ul className="grid gap-2 md:grid-cols-2 text-sm text-[var(--ae-text-secondary)]">
            <li className="flex items-center gap-2">
              <Activity strokeWidth={1.5} className="h-4 w-4 text-[var(--ae-status-live)]" /> Starting/stopping servers
            </li>
            <li className="flex items-center gap-2">
              <Terminal strokeWidth={1.5} className="h-4 w-4 text-[var(--ae-text-secondary)]" /> Console streaming
            </li>
            <li className="flex items-center gap-2">
              <FileText strokeWidth={1.5} className="h-4 w-4 text-[var(--ae-status-warn)]" /> File management
            </li>
            <li className="flex items-center gap-2">
              <Activity strokeWidth={1.5} className="h-4 w-4 text-[var(--ae-text-secondary)]" /> Resource monitoring
            </li>
            <li className="flex items-center gap-2">
              <Shield strokeWidth={1.5} className="h-4 w-4 text-[var(--ae-text-secondary)]" /> Secure authentication
            </li>
            <li className="flex items-center gap-2">
              <Key strokeWidth={1.5} className="h-4 w-4 text-[var(--ae-status-warn)]" /> Key management
            </li>
          </ul>
        </DocsCardContent>
      </DocsCard>

      {/* Configuration Options */}
      <DocsCard className="border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)]">
        <DocsCardHeader>
          <DocsCardTitle className="text-[var(--ae-text-primary)]">Configuration Options</DocsCardTitle>
          <DocsCardDescription>Environment variables for the daemon (optional overrides)</DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent>
          <p className="text-[var(--ae-text-secondary)] mb-4 text-sm">
            Most configuration is handled automatically during registration. These environment 
            variables can override defaults if needed:
          </p>
          <div className="overflow-x-auto">
            <table className="w-full text-sm">
              <thead>
                <tr className="border-b border-[var(--ae-border-subtle)]">
                  <th className="text-left py-2 px-4 text-[var(--ae-text-secondary)]">Variable</th>
                  <th className="text-left py-2 px-4 text-[var(--ae-text-secondary)]">Default</th>
                  <th className="text-left py-2 px-4 text-[var(--ae-text-secondary)]">Description</th>
                </tr>
              </thead>
              <tbody>
                {[
                  { var: 'AELION_PANEL_URL / --panel-url', default: '-', desc: 'Panel origin (set at register)' },
                  { var: 'AELION_RPC_HTTP2_PORT', default: '-', desc: 'Rare HTTP-only override; omit to use the same host and port as AELION_PANEL_URL' },
                  { var: 'AELION_RPC_URL', default: '-', desc: 'Optional full RPC base override' },
                  { var: 'AELION_DATA_DIR', default: '<repo>/data', desc: 'Data root (daemon state under <root>/daemon/)' },
                  { var: 'SERVERS_PATH', default: '<repo>/data/servers', desc: 'Directory for server files' },
                  { var: 'LOG_LEVEL', default: 'debug', desc: 'Logging verbosity (debug, info, warn, error)' },
                  { var: 'AELION_SFTP_ENABLED', default: 'false', desc: 'Opt-in SFTP listener' },
                  { var: 'AELION_SFTP_PORT', default: '2222', desc: 'SFTP listen port' },
                  { var: 'AELION_PUBLIC_IP', default: '-', desc: 'Address advertised to SFTP clients' },
                ].map((item) => (
                  <tr key={item.var} className="border-b border-[var(--ae-border-subtle)]">
                    <td className="py-2 px-4 font-mono text-[var(--ae-status-warn)]">{item.var}</td>
                    <td className="py-2 px-4 text-[var(--ae-text-secondary)]">{item.default}</td>
                    <td className="py-2 px-4 text-[var(--ae-text-secondary)]">{item.desc}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
          <div className="mt-4 flex items-start gap-2 p-3 rounded-lg bg-[var(--ae-bg-elevated)] border border-[var(--ae-border-subtle)]">
            <Info strokeWidth={1.5} className="h-4 w-4 text-[var(--ae-text-primary)] mt-0.5" />
            <p className="text-sm text-[var(--ae-text-secondary)]">
              <strong className="text-[var(--ae-text-primary)]">Note:</strong> NODE_ID and panel connection details
              are stored automatically in <code className="bg-[var(--ae-bg-elevated)] text-[var(--ae-text-primary)] px-1 rounded">&lt;data-root&gt;/daemon/daemon-credentials.ae</code>
              after registration. No SECRET_KEY is needed - authentication uses RSA keys.
            </p>
          </div>
        </DocsCardContent>
      </DocsCard>

      {/* File Structure */}
      <DocsCard className="border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)]">
        <DocsCardHeader>
          <div className="flex items-center gap-2">
            <FolderKey strokeWidth={1.5} className="h-5 w-5 text-[var(--ae-text-secondary)]" />
            <DocsCardTitle className="text-[var(--ae-text-primary)]">Configuration Files</DocsCardTitle>
          </div>
          <DocsCardDescription>Files created during registration</DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent>
                    <DocsCode lang="text" code={`<AELION_DATA_DIR>/daemon/
├── daemon-credentials.ae    # Node ID, backend URL, RSA keys (PEM)
├── remote-config.json       # Cached remote config from panel
└── daemon.pid               # Process ID when running`} />
        </DocsCardContent>
      </DocsCard>

      {/* CLI Commands */}
      <DocsCard className="border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)]">
        <DocsCardHeader>
          <div className="flex items-center gap-2">
            <Terminal strokeWidth={1.5} className="h-5 w-5 text-[var(--ae-status-live)]" />
            <DocsCardTitle className="text-[var(--ae-text-primary)]">Daemon CLI Commands</DocsCardTitle>
          </div>
        </DocsCardHeader>
        <DocsCardContent>
                    <DocsCode lang="bash" code={`# Register a new node with the panel
daemonctl register --token <jwt-token> [--panel-url <url>] [--force]

# Show node info and registration status
daemonctl status

# Health check (exit 0 when RPC connected; used by Docker)
daemonctl health

# Rotate authentication keys
daemonctl rotate-keys

# Background lifecycle (bare metal)
daemonctl start
daemonctl stop
daemonctl restart
daemonctl logs --follow

# Foreground / direct binary
aelion-daemon`} />
        </DocsCardContent>
      </DocsCard>

      {/* Example Configuration */}
      <DocsCard className="border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)]">
        <DocsCardHeader>
          <div className="flex items-center gap-2">
            <FileText strokeWidth={1.5} className="h-5 w-5 text-[var(--ae-text-secondary)]" />
            <DocsCardTitle className="text-[var(--ae-text-primary)]">Example .env File (Optional)</DocsCardTitle>
          </div>
        </DocsCardHeader>
        <DocsCardContent>
          <p className="text-[var(--ae-text-secondary)] mb-4 text-sm">
            Environment variables are optional - most settings are auto-configured during registration:
          </p>
                    <DocsCode lang="env" code={`# Aelion Daemon Configuration (Optional Overrides)
# ================================================

# Panel connection (usually set by register)
# AELION_RPC_HTTP2_PORT=

# File System
SERVERS_PATH=/var/lib/aelion/servers

# Logging
LOG_LEVEL=info

# Note: NODE_ID, BACKEND_URL, and authentication keys
# are stored in <data-root>/daemon/ after registration.
# No SECRET_KEY needed - uses RSA key authentication.`} />
        </DocsCardContent>
      </DocsCard>

      {/* Service Management */}
      <DocsCard className="border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)]">
        <DocsCardHeader>
          <DocsCardTitle className="text-[var(--ae-text-primary)]">Service Management</DocsCardTitle>
          <DocsCardDescription>Managing the Go daemon with systemd or daemonctl</DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent className="space-y-4">
          {/* Systemd */}
          <div className="p-4 rounded-lg bg-[var(--ae-bg-elevated)] border border-[var(--ae-border-subtle)]">
            <h4 className="font-medium text-[var(--ae-text-primary)] mb-3">Using Systemd</h4>
            <p className="text-sm text-[var(--ae-text-secondary)] mb-3">
              Linux production is a systemd service. Put the binary in{' '}
              <code className="bg-[var(--ae-bg-elevated)] text-[var(--ae-text-primary)] px-1 rounded">/opt/aelion/bin</code>; data and logs use{' '}
              <code className="bg-[var(--ae-bg-elevated)] text-[var(--ae-text-primary)] px-1 rounded">/var/lib/aelion</code> and{' '}
              <code className="bg-[var(--ae-bg-elevated)] text-[var(--ae-text-primary)] px-1 rounded">/var/log/aelion/daemon</code>.
            </p>
                        <DocsCode lang="bash" code={`sudo /opt/aelion/bin/aelion-daemon install
sudo systemctl enable --now aelion-daemon
sudo systemctl status aelion-daemon`} />
          </div>
        </DocsCardContent>
      </DocsCard>

      {/* Logs */}
      <DocsCard className="border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)]">
        <DocsCardHeader>
          <div className="flex items-center gap-2">
            <Terminal strokeWidth={1.5} className="h-5 w-5 text-[var(--ae-status-live)]" />
            <DocsCardTitle className="text-[var(--ae-text-primary)]">Viewing Logs</DocsCardTitle>
          </div>
        </DocsCardHeader>
        <DocsCardContent>
          <p className="text-[var(--ae-text-secondary)] mb-4">
            Daemon logs are essential for troubleshooting. Access them via systemd or daemonctl:
          </p>
                    <DocsCode lang="bash" code={`# Systemd
journalctl -u aelion-daemon -f

# File logs
tail -f /var/log/aelion/daemon/daemon.log

# daemonctl
daemonctl logs --follow`} />
        </DocsCardContent>
      </DocsCard>

      {/* Updating */}
      <DocsCard className="border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)]">
        <DocsCardHeader>
          <div className="flex items-center gap-2">
            <RotateCcw strokeWidth={1.5} className="h-5 w-5 text-[var(--ae-text-secondary)]" />
            <DocsCardTitle className="text-[var(--ae-text-primary)]">Updating the Daemon</DocsCardTitle>
          </div>
        </DocsCardHeader>
        <DocsCardContent className="space-y-4">
          <p className="text-[var(--ae-text-secondary)]">
            To update the daemon to a new version:
          </p>
          <ol className="space-y-2 text-[var(--ae-text-secondary)] list-decimal list-inside">
            <li>Stop the running daemon service</li>
            <li>Download the latest daemon release for your platform</li>
            <li>Replace the existing executable with the new one</li>
            <li>Start the daemon service</li>
          </ol>
          <p className="text-sm text-[var(--ae-text-secondary)]">
            Note: Your configuration files will be preserved during updates.
          </p>
        </DocsCardContent>
      </DocsCard>

      {/* Tips */}
      <DocsCard className="bg-[var(--ae-bg-elevated)] border-[var(--ae-border-subtle)]">
        <DocsCardHeader>
          <div className="flex items-center gap-2">
            <Info strokeWidth={1.5} className="h-5 w-5 text-[var(--ae-text-primary)]" />
            <DocsCardTitle className="text-[var(--ae-text-secondary)]">Tips</DocsCardTitle>
          </div>
        </DocsCardHeader>
        <DocsCardContent>
          <ul className="space-y-2 text-sm text-[var(--ae-text-secondary)]">
            <li>• Create a dedicated user for running the daemon (avoid running as root)</li>
            <li>• Use absolute paths in configuration for reliability</li>
            <li>• Set appropriate file permissions on the servers directory</li>
            <li>• Configure log rotation to prevent disk space issues</li>
          </ul>
        </DocsCardContent>
      </DocsCard>

      {/* Troubleshooting */}
      <DocsCard className="bg-[var(--ae-bg-elevated)] border-[var(--ae-border-subtle)]">
        <DocsCardHeader>
          <div className="flex items-center gap-2">
            <AlertCircle strokeWidth={1.5} className="h-5 w-5 text-[var(--ae-status-warn)]" />
            <DocsCardTitle className="text-[var(--ae-status-warn)]">Troubleshooting</DocsCardTitle>
          </div>
        </DocsCardHeader>
        <DocsCardContent>
          <ul className="space-y-2 text-sm text-[var(--ae-text-secondary)]">
            <li><strong className="text-[var(--ae-text-primary)]">Connection refused:</strong> Check that the port is not blocked by firewall</li>
            <li><strong className="text-[var(--ae-text-primary)]">Authentication failed:</strong> Keys may be corrupted - try re-registering with a new token</li>
            <li><strong className="text-[var(--ae-text-primary)]">Panel unreachable:</strong> Verify the panel URL in <code className="bg-[var(--ae-bg-elevated)] text-[var(--ae-text-primary)] px-1 rounded">daemon-credentials.ae</code> or run <code className="bg-[var(--ae-bg-elevated)] text-[var(--ae-text-primary)] px-1 rounded">daemonctl status</code></li>
            <li><strong className="text-[var(--ae-text-primary)]">Permission denied:</strong> Check file ownership on <code className="bg-[var(--ae-bg-elevated)] text-[var(--ae-text-primary)] px-1 rounded">&lt;data-root&gt;/daemon/</code></li>
            <li><strong className="text-[var(--ae-text-primary)]">Out of memory:</strong> Increase system swap or reduce server memory limits</li>
            <li><strong className="text-[var(--ae-text-primary)]">Key rotation failed:</strong> Ensure the panel is reachable and try again</li>
          </ul>
        </DocsCardContent>
      </DocsCard>
    </div>
  )
}
