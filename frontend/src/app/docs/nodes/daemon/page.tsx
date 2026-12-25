import { Metadata } from 'next'
import { DocsCode } from '@/components/docs'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'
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
          <Settings className="h-8 w-8 text-muted-foreground" />
          <h1 className="text-3xl font-bold text-foreground">Daemon Configuration</h1>
        </div>
        <p className="text-muted-foreground">
          Configure and manage the daemon service running on your nodes
        </p>
      </div>

      {/* What is the Daemon */}
      <Card className="border-border bg-card">
        <CardHeader>
          <CardTitle className="text-foreground">What is the Daemon?</CardTitle>
          <CardDescription>Understanding the node agent</CardDescription>
        </CardHeader>
        <CardContent className="space-y-4">
          <p className="text-muted-foreground">
            The Aelion Daemon is a lightweight <strong className="text-foreground">outbound-only client</strong> that runs on each node machine.
            It does not listen on any API port - it connects to the panel backend for commands and streams events back.
            Authentication uses RSA key-based challenge-response.
          </p>
          <p className="text-muted-foreground text-sm">
            After a node connects, the daemon also reports its detected CPU, memory, disk, OS,
            hostname, and runtime details back to the panel so node capacity and system info stay current.
          </p>
          <ul className="grid gap-2 md:grid-cols-2 text-sm text-muted-foreground">
            <li className="flex items-center gap-2">
              <Activity className="h-4 w-4 text-emerald-600 dark:text-emerald-400" /> Starting/stopping servers
            </li>
            <li className="flex items-center gap-2">
              <Terminal className="h-4 w-4 text-muted-foreground" /> Console streaming
            </li>
            <li className="flex items-center gap-2">
              <FileText className="h-4 w-4 text-amber-600 dark:text-amber-400" /> File management
            </li>
            <li className="flex items-center gap-2">
              <Activity className="h-4 w-4 text-muted-foreground" /> Resource monitoring
            </li>
            <li className="flex items-center gap-2">
              <Shield className="h-4 w-4 text-muted-foreground" /> Secure authentication
            </li>
            <li className="flex items-center gap-2">
              <Key className="h-4 w-4 text-amber-600 dark:text-amber-400" /> Key management
            </li>
          </ul>
        </CardContent>
      </Card>

      {/* Configuration Options */}
      <Card className="border-border bg-card">
        <CardHeader>
          <CardTitle className="text-foreground">Configuration Options</CardTitle>
          <CardDescription>Environment variables for the daemon (optional overrides)</CardDescription>
        </CardHeader>
        <CardContent>
          <p className="text-muted-foreground mb-4 text-sm">
            Most configuration is handled automatically during registration. These environment 
            variables can override defaults if needed:
          </p>
          <div className="overflow-x-auto">
            <table className="w-full text-sm">
              <thead>
                <tr className="border-b border-border">
                  <th className="text-left py-2 px-4 text-muted-foreground">Variable</th>
                  <th className="text-left py-2 px-4 text-muted-foreground">Default</th>
                  <th className="text-left py-2 px-4 text-muted-foreground">Description</th>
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
                  <tr key={item.var} className="border-b border-border/60">
                    <td className="py-2 px-4 font-mono text-amber-600 dark:text-amber-400">{item.var}</td>
                    <td className="py-2 px-4 text-muted-foreground">{item.default}</td>
                    <td className="py-2 px-4 text-muted-foreground">{item.desc}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
          <div className="mt-4 flex items-start gap-2 p-3 rounded-lg bg-muted/60 border border-border">
            <Info className="h-4 w-4 text-foreground/90 mt-0.5" />
            <p className="text-sm text-muted-foreground">
              <strong className="text-foreground">Note:</strong> NODE_ID and panel connection details
              are stored automatically in <code className="bg-muted text-foreground px-1 rounded">&lt;data-root&gt;/daemon/daemon-credentials.ae</code>
              after registration. No SECRET_KEY is needed - authentication uses RSA keys.
            </p>
          </div>
        </CardContent>
      </Card>

      {/* File Structure */}
      <Card className="border-border bg-card">
        <CardHeader>
          <div className="flex items-center gap-2">
            <FolderKey className="h-5 w-5 text-muted-foreground" />
            <CardTitle className="text-foreground">Configuration Files</CardTitle>
          </div>
          <CardDescription>Files created during registration</CardDescription>
        </CardHeader>
        <CardContent>
                    <DocsCode lang="text" code={`<AELION_DATA_DIR>/daemon/
├── daemon-credentials.ae    # Node ID, backend URL, RSA keys (PEM)
├── remote-config.json       # Cached remote config from panel
└── daemon.pid               # Process ID when running`} />
        </CardContent>
      </Card>

      {/* CLI Commands */}
      <Card className="border-border bg-card">
        <CardHeader>
          <div className="flex items-center gap-2">
            <Terminal className="h-5 w-5 text-emerald-600 dark:text-emerald-400" />
            <CardTitle className="text-foreground">Daemon CLI Commands</CardTitle>
          </div>
        </CardHeader>
        <CardContent>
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
        </CardContent>
      </Card>

      {/* Example Configuration */}
      <Card className="border-border bg-card">
        <CardHeader>
          <div className="flex items-center gap-2">
            <FileText className="h-5 w-5 text-muted-foreground" />
            <CardTitle className="text-foreground">Example .env File (Optional)</CardTitle>
          </div>
        </CardHeader>
        <CardContent>
          <p className="text-muted-foreground mb-4 text-sm">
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
        </CardContent>
      </Card>

      {/* Service Management */}
      <Card className="border-border bg-card">
        <CardHeader>
          <CardTitle className="text-foreground">Service Management</CardTitle>
          <CardDescription>Managing the Go daemon with systemd or daemonctl</CardDescription>
        </CardHeader>
        <CardContent className="space-y-4">
          {/* Systemd */}
          <div className="p-4 rounded-lg bg-muted/50 border border-border/60">
            <h4 className="font-medium text-foreground mb-3">Using Systemd</h4>
            <p className="text-sm text-muted-foreground mb-3">
              Linux production is a systemd service. Put the binary in{' '}
              <code className="bg-muted text-foreground px-1 rounded">/opt/aelion/bin</code>; data and logs use{' '}
              <code className="bg-muted text-foreground px-1 rounded">/var/lib/aelion</code> and{' '}
              <code className="bg-muted text-foreground px-1 rounded">/var/log/aelion/daemon</code>.
            </p>
                        <DocsCode lang="bash" code={`sudo /opt/aelion/bin/aelion-daemon install
sudo systemctl enable --now aelion-daemon
sudo systemctl status aelion-daemon`} />
          </div>
        </CardContent>
      </Card>

      {/* Logs */}
      <Card className="border-border bg-card">
        <CardHeader>
          <div className="flex items-center gap-2">
            <Terminal className="h-5 w-5 text-emerald-600 dark:text-emerald-400" />
            <CardTitle className="text-foreground">Viewing Logs</CardTitle>
          </div>
        </CardHeader>
        <CardContent>
          <p className="text-muted-foreground mb-4">
            Daemon logs are essential for troubleshooting. Access them via systemd or daemonctl:
          </p>
                    <DocsCode lang="bash" code={`# Systemd
journalctl -u aelion-daemon -f

# File logs
tail -f /var/log/aelion/daemon/daemon.log

# daemonctl
daemonctl logs --follow`} />
        </CardContent>
      </Card>

      {/* Updating */}
      <Card className="border-border bg-card">
        <CardHeader>
          <div className="flex items-center gap-2">
            <RotateCcw className="h-5 w-5 text-muted-foreground" />
            <CardTitle className="text-foreground">Updating the Daemon</CardTitle>
          </div>
        </CardHeader>
        <CardContent className="space-y-4">
          <p className="text-muted-foreground">
            To update the daemon to a new version:
          </p>
          <ol className="space-y-2 text-muted-foreground list-decimal list-inside">
            <li>Stop the running daemon service</li>
            <li>Download the latest daemon release for your platform</li>
            <li>Replace the existing executable with the new one</li>
            <li>Start the daemon service</li>
          </ol>
          <p className="text-sm text-muted-foreground">
            Note: Your configuration files will be preserved during updates.
          </p>
        </CardContent>
      </Card>

      {/* Tips */}
      <Card className="bg-muted/60 border-border">
        <CardHeader>
          <div className="flex items-center gap-2">
            <Info className="h-5 w-5 text-foreground/90" />
            <CardTitle className="text-muted-foreground">Tips</CardTitle>
          </div>
        </CardHeader>
        <CardContent>
          <ul className="space-y-2 text-sm text-muted-foreground">
            <li>• Create a dedicated user for running the daemon (avoid running as root)</li>
            <li>• Use absolute paths in configuration for reliability</li>
            <li>• Set appropriate file permissions on the servers directory</li>
            <li>• Configure log rotation to prevent disk space issues</li>
          </ul>
        </CardContent>
      </Card>

      {/* Troubleshooting */}
      <Card className="bg-muted/60 border-border">
        <CardHeader>
          <div className="flex items-center gap-2">
            <AlertCircle className="h-5 w-5 text-amber-600 dark:text-amber-400" />
            <CardTitle className="text-amber-600 dark:text-amber-400">Troubleshooting</CardTitle>
          </div>
        </CardHeader>
        <CardContent>
          <ul className="space-y-2 text-sm text-muted-foreground">
            <li><strong className="text-foreground">Connection refused:</strong> Check that the port is not blocked by firewall</li>
            <li><strong className="text-foreground">Authentication failed:</strong> Keys may be corrupted - try re-registering with a new token</li>
            <li><strong className="text-foreground">Panel unreachable:</strong> Verify the panel URL in <code className="bg-muted text-foreground px-1 rounded">daemon-credentials.ae</code> or run <code className="bg-muted text-foreground px-1 rounded">daemonctl status</code></li>
            <li><strong className="text-foreground">Permission denied:</strong> Check file ownership on <code className="bg-muted text-foreground px-1 rounded">&lt;data-root&gt;/daemon/</code></li>
            <li><strong className="text-foreground">Out of memory:</strong> Increase system swap or reduce server memory limits</li>
            <li><strong className="text-foreground">Key rotation failed:</strong> Ensure the panel is reachable and try again</li>
          </ul>
        </CardContent>
      </Card>
    </div>
  )
}
