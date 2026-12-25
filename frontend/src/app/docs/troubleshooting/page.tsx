import { Metadata } from 'next'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { 
  AlertCircle,
  Server,
  Database,
  Wifi,
  Terminal,
  HardDrive,
  RefreshCw,
  CheckCircle2
} from 'lucide-react'

export const metadata: Metadata = {
  title: 'Troubleshooting - Aelion Cloud',
  description: 'Common issues and solutions for Aelion Cloud',
}

export default function TroubleshootingPage() {
  return (
    <div className="space-y-8">
      <div>
        <div className="flex items-center gap-3 mb-2">
          <AlertCircle className="h-8 w-8 text-amber-600 dark:text-amber-400" />
          <h1 className="text-3xl font-bold text-foreground">Troubleshooting</h1>
        </div>
        <p className="text-muted-foreground">
          Common issues and their solutions
        </p>
      </div>

      {/* Connection Issues */}
      <Card className="border-border bg-card">
        <CardHeader>
          <div className="flex items-center gap-2">
            <Wifi className="h-5 w-5 text-destructive" />
            <CardTitle className="text-foreground">Connection Issues</CardTitle>
          </div>
        </CardHeader>
        <CardContent className="space-y-4">
          <div className="p-4 rounded-lg bg-muted/50 border border-border/60">
            <h4 className="font-medium text-foreground mb-2">&quot;Server Unreachable&quot; Error</h4>
            <p className="text-sm text-muted-foreground mb-3">
              The dashboard cannot reach the panel API.
            </p>
            <ul className="space-y-1 text-sm text-muted-foreground">
              <li className="flex items-start gap-2">
                <CheckCircle2 className="h-4 w-4 text-emerald-600 dark:text-emerald-400 mt-0.5 shrink-0" />
                Verify the panel is running (production 80/443; local dev :8080)
              </li>
              <li className="flex items-start gap-2">
                <CheckCircle2 className="h-4 w-4 text-emerald-600 dark:text-emerald-400 mt-0.5 shrink-0" />
                Ensure firewall allows traffic on the panel port
              </li>
              <li className="flex items-start gap-2">
                <CheckCircle2 className="h-4 w-4 text-emerald-600 dark:text-emerald-400 mt-0.5 shrink-0" />
                If using HTTPS, verify SSL certificates are valid
              </li>
            </ul>
          </div>

          <div className="p-4 rounded-lg bg-muted/50 border border-border/60">
            <h4 className="font-medium text-foreground mb-2">Node Shows Offline</h4>
            <p className="text-sm text-muted-foreground mb-3">
              A node appears offline in the panel.
            </p>
            <ul className="space-y-1 text-sm text-muted-foreground">
              <li className="flex items-start gap-2">
                <CheckCircle2 className="h-4 w-4 text-emerald-600 dark:text-emerald-400 mt-0.5 shrink-0" />
                Check that the daemon is running on the node
              </li>
              <li className="flex items-start gap-2">
                <CheckCircle2 className="h-4 w-4 text-emerald-600 dark:text-emerald-400 mt-0.5 shrink-0" />
                Verify the node&apos;s FQDN/IP is correct and reachable
              </li>
              <li className="flex items-start gap-2">
                <CheckCircle2 className="h-4 w-4 text-emerald-600 dark:text-emerald-400 mt-0.5 shrink-0" />
                Ensure the daemon is properly registered (check <code className="bg-muted text-foreground px-1 rounded">data/daemon/daemon-credentials.ae</code> or run <code className="bg-muted text-foreground px-1 rounded">daemonctl status</code>)
              </li>
              <li className="flex items-start gap-2">
                <CheckCircle2 className="h-4 w-4 text-emerald-600 dark:text-emerald-400 mt-0.5 shrink-0" />
                Try rotating keys if authentication fails: <code className="bg-muted text-foreground px-1 rounded">daemonctl rotate-keys</code>
              </li>
              <li className="flex items-start gap-2">
                <CheckCircle2 className="h-4 w-4 text-emerald-600 dark:text-emerald-400 mt-0.5 shrink-0" />
                Review daemon logs for connection errors
              </li>
            </ul>
          </div>

          <div className="p-4 rounded-lg bg-muted/50 border border-border/60">
            <h4 className="font-medium text-foreground mb-2">Connect-RPC /rpc Disconnections</h4>
            <p className="text-sm text-muted-foreground mb-3">
              Console or real-time features keep disconnecting.
            </p>
            <ul className="space-y-1 text-sm text-muted-foreground">
              <li className="flex items-start gap-2">
                <CheckCircle2 className="h-4 w-4 text-emerald-600 dark:text-emerald-400 mt-0.5 shrink-0" />
                If using a reverse proxy, ensure the /rpc endpoint is proxied correctly (HTTP/2 supported)
              </li>
              <li className="flex items-start gap-2">
                <CheckCircle2 className="h-4 w-4 text-emerald-600 dark:text-emerald-400 mt-0.5 shrink-0" />
                Check for proxy timeout settings (increase if needed)
              </li>
              <li className="flex items-start gap-2">
                <CheckCircle2 className="h-4 w-4 text-emerald-600 dark:text-emerald-400 mt-0.5 shrink-0" />
                Verify network stability between client and server
              </li>
            </ul>
          </div>
        </CardContent>
      </Card>

      {/* Server Issues */}
      <Card className="border-border bg-card">
        <CardHeader>
          <div className="flex items-center gap-2">
            <Server className="h-5 w-5 text-muted-foreground" />
            <CardTitle className="text-foreground">Game Server Issues</CardTitle>
          </div>
        </CardHeader>
        <CardContent className="space-y-4">
          <div className="p-4 rounded-lg bg-muted/50 border border-border/60">
            <h4 className="font-medium text-foreground mb-2">Server Won&apos;t Start</h4>
            <ul className="space-y-1 text-sm text-muted-foreground">
              <li className="flex items-start gap-2">
                <CheckCircle2 className="h-4 w-4 text-emerald-600 dark:text-emerald-400 mt-0.5 shrink-0" />
                Check that Java is installed on the node (java -version)
              </li>
              <li className="flex items-start gap-2">
                <CheckCircle2 className="h-4 w-4 text-emerald-600 dark:text-emerald-400 mt-0.5 shrink-0" />
                Verify the EULA has been accepted (eula=true)
              </li>
              <li className="flex items-start gap-2">
                <CheckCircle2 className="h-4 w-4 text-emerald-600 dark:text-emerald-400 mt-0.5 shrink-0" />
                Check server logs for error messages
              </li>
              <li className="flex items-start gap-2">
                <CheckCircle2 className="h-4 w-4 text-emerald-600 dark:text-emerald-400 mt-0.5 shrink-0" />
                Ensure the port is not already in use
              </li>
              <li className="flex items-start gap-2">
                <CheckCircle2 className="h-4 w-4 text-emerald-600 dark:text-emerald-400 mt-0.5 shrink-0" />
                Verify sufficient memory is allocated
              </li>
            </ul>
          </div>

          <div className="p-4 rounded-lg bg-muted/50 border border-border/60">
            <h4 className="font-medium text-foreground mb-2">Server Crashes on Startup</h4>
            <ul className="space-y-1 text-sm text-muted-foreground">
              <li className="flex items-start gap-2">
                <CheckCircle2 className="h-4 w-4 text-emerald-600 dark:text-emerald-400 mt-0.5 shrink-0" />
                Check for incompatible mods or plugins
              </li>
              <li className="flex items-start gap-2">
                <CheckCircle2 className="h-4 w-4 text-emerald-600 dark:text-emerald-400 mt-0.5 shrink-0" />
                Verify Java version matches server requirements
              </li>
              <li className="flex items-start gap-2">
                <CheckCircle2 className="h-4 w-4 text-emerald-600 dark:text-emerald-400 mt-0.5 shrink-0" />
                Review crash reports in the logs folder
              </li>
              <li className="flex items-start gap-2">
                <CheckCircle2 className="h-4 w-4 text-emerald-600 dark:text-emerald-400 mt-0.5 shrink-0" />
                Try increasing allocated RAM
              </li>
            </ul>
          </div>

          <div className="p-4 rounded-lg bg-muted/50 border border-border/60">
            <h4 className="font-medium text-foreground mb-2">Players Can&apos;t Connect</h4>
            <ul className="space-y-1 text-sm text-muted-foreground">
              <li className="flex items-start gap-2">
                <CheckCircle2 className="h-4 w-4 text-emerald-600 dark:text-emerald-400 mt-0.5 shrink-0" />
                Verify the server is showing as online
              </li>
              <li className="flex items-start gap-2">
                <CheckCircle2 className="h-4 w-4 text-emerald-600 dark:text-emerald-400 mt-0.5 shrink-0" />
                Check firewall allows traffic on the game port
              </li>
              <li className="flex items-start gap-2">
                <CheckCircle2 className="h-4 w-4 text-emerald-600 dark:text-emerald-400 mt-0.5 shrink-0" />
                Ensure server-ip in server.properties is blank or correct
              </li>
              <li className="flex items-start gap-2">
                <CheckCircle2 className="h-4 w-4 text-emerald-600 dark:text-emerald-400 mt-0.5 shrink-0" />
                If whitelist is enabled, ensure players are added
              </li>
            </ul>
          </div>
        </CardContent>
      </Card>

      {/* Database Issues */}
      <Card className="border-border bg-card">
        <CardHeader>
          <div className="flex items-center gap-2">
            <Database className="h-5 w-5 text-emerald-600 dark:text-emerald-400" />
            <CardTitle className="text-foreground">Database Issues</CardTitle>
          </div>
        </CardHeader>
        <CardContent className="space-y-4">
          <div className="p-4 rounded-lg bg-muted/50 border border-border/60">
            <h4 className="font-medium text-foreground mb-2">Database Connection Failed</h4>
            <ul className="space-y-1 text-sm text-muted-foreground">
              <li className="flex items-start gap-2">
                <CheckCircle2 className="h-4 w-4 text-emerald-600 dark:text-emerald-400 mt-0.5 shrink-0" />
                Check DATABASE_URL is correctly configured
              </li>
              <li className="flex items-start gap-2">
                <CheckCircle2 className="h-4 w-4 text-emerald-600 dark:text-emerald-400 mt-0.5 shrink-0" />
                Verify PostgreSQL is running and DATABASE_URL is correct
              </li>
              <li className="flex items-start gap-2">
                <CheckCircle2 className="h-4 w-4 text-emerald-600 dark:text-emerald-400 mt-0.5 shrink-0" />
                Check network connectivity between backend and database host
              </li>
            </ul>
          </div>
        </CardContent>
      </Card>

      {/* Performance Issues */}
      <Card className="border-border bg-card">
        <CardHeader>
          <div className="flex items-center gap-2">
            <HardDrive className="h-5 w-5 text-amber-600 dark:text-amber-400" />
            <CardTitle className="text-foreground">Performance Issues</CardTitle>
          </div>
        </CardHeader>
        <CardContent className="space-y-4">
          <div className="p-4 rounded-lg bg-muted/50 border border-border/60">
            <h4 className="font-medium text-foreground mb-2">Panel is Slow</h4>
            <ul className="space-y-1 text-sm text-muted-foreground">
              <li className="flex items-start gap-2">
                <CheckCircle2 className="h-4 w-4 text-emerald-600 dark:text-emerald-400 mt-0.5 shrink-0" />
                Check server resource usage (CPU, RAM)
              </li>
              <li className="flex items-start gap-2">
                <CheckCircle2 className="h-4 w-4 text-emerald-600 dark:text-emerald-400 mt-0.5 shrink-0" />
                Ensure the server has sufficient memory available
              </li>
              <li className="flex items-start gap-2">
                <CheckCircle2 className="h-4 w-4 text-emerald-600 dark:text-emerald-400 mt-0.5 shrink-0" />
                Consider using an SSD for better I/O performance
              </li>
            </ul>
          </div>
        </CardContent>
      </Card>

      {/* General Steps */}
      <Card className="border-border bg-card">
        <CardHeader>
          <div className="flex items-center gap-2">
            <RefreshCw className="h-5 w-5 text-muted-foreground" />
            <CardTitle className="text-foreground">General Troubleshooting Steps</CardTitle>
          </div>
        </CardHeader>
        <CardContent>
          <ol className="space-y-2 text-sm text-muted-foreground list-decimal list-inside">
            <li>Check the relevant logs (backend, daemon, or game server)</li>
            <li>Verify all services are running</li>
            <li>Clear browser cache and cookies</li>
            <li>Restart affected services</li>
            <li>Check for recent configuration changes</li>
            <li>Verify network connectivity between components</li>
            <li>Ensure all dependencies are up to date</li>
          </ol>
        </CardContent>
      </Card>

      {/* View Logs */}
      <Card className="border-border bg-card">
        <CardHeader>
          <div className="flex items-center gap-2">
            <Terminal className="h-5 w-5 text-muted-foreground" />
            <CardTitle className="text-foreground">Viewing Logs</CardTitle>
          </div>
        </CardHeader>
        <CardContent>
          <p className="text-sm text-muted-foreground mb-4">
            Logs are stored in the installation directories. Check the following locations:
          </p>
          <ul className="space-y-2 text-sm text-muted-foreground mb-4">
            <li className="flex items-start gap-2">
              <CheckCircle2 className="h-4 w-4 text-emerald-600 dark:text-emerald-400 mt-0.5 shrink-0" />
              <span><strong>Backend logs:</strong> <code className="bg-muted text-foreground px-1.5 py-0.5 rounded">backend/logs/</code> directory</span>
            </li>
            <li className="flex items-start gap-2">
              <CheckCircle2 className="h-4 w-4 text-emerald-600 dark:text-emerald-400 mt-0.5 shrink-0" />
              <span><strong>Daemon logs:</strong> <code className="bg-muted text-foreground px-1.5 py-0.5 rounded">daemon/logs/</code> directory</span>
            </li>
            <li className="flex items-start gap-2">
              <CheckCircle2 className="h-4 w-4 text-emerald-600 dark:text-emerald-400 mt-0.5 shrink-0" />
              <span><strong>Game server logs:</strong> <code className="bg-muted text-foreground px-1.5 py-0.5 rounded">servers/[server-name]/logs/</code> directory</span>
            </li>
          </ul>
          <p className="text-sm text-muted-foreground">
            For verbose output, you can run services with the <code className="bg-muted text-foreground px-1.5 py-0.5 rounded">--debug</code> flag.
          </p>
        </CardContent>
      </Card>
    </div>
  )
}
