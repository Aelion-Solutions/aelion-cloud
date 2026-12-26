import { Metadata } from 'next'
import { DocsCode } from '@/components/docs'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'
import { Badge } from '@/components/ui/badge'
import { 
  Plus,
  Server,
  Network,
  Key,
  CheckCircle2,
  AlertCircle,
  Shield,
  KeyRound
} from 'lucide-react'

export const metadata: Metadata = {
  title: 'Adding Nodes - Aelion Cloud',
  description: 'Learn how to add new nodes to Aelion Cloud',
}

export default function NodeSetupPage() {
  return (
    <div className="space-y-8">
      <div>
        <div className="flex items-center gap-3 mb-2">
          <Plus className="h-8 w-8 text-muted-foreground" />
          <h1 className="text-3xl font-bold text-foreground">Adding Nodes</h1>
        </div>
        <p className="text-muted-foreground">
          Step-by-step guide to adding new nodes to your panel
        </p>
      </div>

      {/* Prerequisites */}
      <Card className="border-border bg-card">
        <CardHeader>
          <CardTitle className="text-foreground">Prerequisites</CardTitle>
          <CardDescription>Requirements for the node machine</CardDescription>
        </CardHeader>
        <CardContent>
          <ul className="space-y-2 text-muted-foreground">
            {[
              'A server/VPS with a public IP or domain',
              'Linux (systemd) or Windows operating system',
              'Java 17+ for Minecraft server hosting',
              'Outbound network access from node to panel (HTTPS /rpc in production; same host and port as the panel on trusted networks)',
              'Sufficient resources for game servers',
            ].map((item, i) => (
              <li key={i} className="flex items-center gap-2">
                <CheckCircle2 className="h-4 w-4 text-emerald-600 dark:text-emerald-400" />
                {item}
              </li>
            ))}
          </ul>
        </CardContent>
      </Card>

      {/* Steps */}
      <div className="space-y-4">
        <h2 className="text-xl font-semibold text-foreground">Setup Steps</h2>

        {/* Step 1 */}
        <Card className="border-border bg-card">
          <CardHeader>
            <div className="flex items-center gap-3">
              <Badge className="h-8 w-8 flex items-center justify-center rounded-full bg-muted text-foreground">1</Badge>
              <div>
                <CardTitle className="text-foreground">Create Node in Panel</CardTitle>
                <CardDescription>Register the node in the admin panel</CardDescription>
              </div>
            </div>
          </CardHeader>
          <CardContent className="space-y-4">
            <p className="text-muted-foreground">
              Navigate to <strong className="text-foreground">Nodes</strong> in the admin sidebar and click{' '}
              <strong className="text-emerald-600 dark:text-emerald-400">Create Node</strong>.
            </p>
            <div className="grid gap-4 md:grid-cols-2">
              <div className="p-3 rounded-lg bg-muted/50 border border-border/60">
                <div className="flex items-center gap-2 mb-2">
                  <Server className="h-4 w-4 text-muted-foreground" />
                  <span className="font-medium text-foreground">Node Name</span>
                </div>
                <p className="text-sm text-muted-foreground">A friendly identifier (e.g., &quot;US-East-1&quot;)</p>
              </div>
              <div className="p-3 rounded-lg bg-muted/50 border border-border/60">
                <div className="flex items-center gap-2 mb-2">
                  <Network className="h-4 w-4 text-muted-foreground" />
                  <span className="font-medium text-foreground">FQDN / IP</span>
                </div>
                <p className="text-sm text-muted-foreground">Public address of the node</p>
              </div>
            </div>
          </CardContent>
        </Card>

        {/* Step 2 */}
        <Card className="border-border bg-card">
          <CardHeader>
            <div className="flex items-center gap-3">
              <Badge className="h-8 w-8 flex items-center justify-center rounded-full bg-muted text-foreground">2</Badge>
              <div>
                <CardTitle className="text-foreground">Generate Registration Token</CardTitle>
                <CardDescription>Get a one-time token for daemon registration</CardDescription>
              </div>
            </div>
          </CardHeader>
          <CardContent className="space-y-4">
            <p className="text-muted-foreground">
              After creating the node, click <strong className="text-foreground">Authentication</strong> 
              in the node menu, then generate a <strong className="text-emerald-600 dark:text-emerald-400">Registration Token</strong>.
            </p>
            <div className="p-3 rounded-lg bg-muted/50 border border-border/60">
              <div className="flex items-center gap-2 mb-2">
                <Key className="h-4 w-4 text-amber-600 dark:text-amber-400" />
                <span className="font-medium text-foreground">Registration Token</span>
              </div>
              <p className="text-sm text-muted-foreground">
                This is a one-time JWT token that expires after 1 hour (configurable). Copy it 
                and use it on the node machine to complete registration.
              </p>
            </div>
            <div className="flex items-start gap-2 p-3 rounded-lg bg-muted/60 border border-border">
              <Shield className="h-4 w-4 text-muted-foreground mt-0.5" />
              <p className="text-sm text-muted-foreground">
                <strong className="text-foreground">Security:</strong> The token can only be used once 
                and automatically invalidates after successful registration.
              </p>
            </div>
          </CardContent>
        </Card>

        {/* Step 3 */}
        <Card className="border-border bg-card">
          <CardHeader>
            <div className="flex items-center gap-3">
              <Badge className="h-8 w-8 flex items-center justify-center rounded-full bg-muted text-foreground">3</Badge>
              <div>
                <CardTitle className="text-foreground">Install Daemon on Node</CardTitle>
                <CardDescription>Set up the daemon service on the target machine</CardDescription>
              </div>
            </div>
          </CardHeader>
          <CardContent className="space-y-4">
            <p className="text-muted-foreground">
              Download and extract the daemon package to your node machine:
            </p>
            <ol className="space-y-2 text-muted-foreground list-decimal list-inside">
              <li>Download the daemon executable for your platform from the releases page</li>
              <li>Install the binary under <code className="bg-muted text-foreground px-2 py-0.5 rounded">/opt/aelion/bin</code> (Linux) or <code className="bg-muted text-foreground px-2 py-0.5 rounded">%ProgramFiles%\Aelion</code> (Windows). Data lives in <code className="bg-muted text-foreground px-2 py-0.5 rounded">/var/lib/aelion</code> or <code className="bg-muted text-foreground px-2 py-0.5 rounded">%ProgramData%\Aelion</code>, not next to the exe.</li>
              <li>Ensure the executable has proper permissions</li>
            </ol>
          </CardContent>
        </Card>

        {/* Step 4 */}
        <Card className="border-border bg-card">
          <CardHeader>
            <div className="flex items-center gap-3">
              <Badge className="h-8 w-8 flex items-center justify-center rounded-full bg-muted text-foreground">4</Badge>
              <div>
                <CardTitle className="text-foreground">Register Daemon with Panel</CardTitle>
                <CardDescription>Complete the secure registration process</CardDescription>
              </div>
            </div>
          </CardHeader>
          <CardContent className="space-y-4">
            <p className="text-muted-foreground">
              Use the daemon CLI to register with the panel using your registration token:
            </p>
                        <DocsCode lang="bash" code={`# Register the daemon with the panel
daemonctl register --token eyJhbGciOiJSUzI1NiIs...

# Or specify the panel URL explicitly
daemonctl register --token <token> --panel-url https://panel.example.com`} />
            <p className="text-muted-foreground text-sm">
              This command will:
            </p>
            <ul className="space-y-2 text-muted-foreground text-sm">
              <li className="flex items-center gap-2">
                <CheckCircle2 className="h-4 w-4 text-emerald-600 dark:text-emerald-400" />
                Generate an RSA-4096 key pair for the node
              </li>
              <li className="flex items-center gap-2">
                <CheckCircle2 className="h-4 w-4 text-emerald-600 dark:text-emerald-400" />
                Send the public key to the panel for verification
              </li>
              <li className="flex items-center gap-2">
                <CheckCircle2 className="h-4 w-4 text-emerald-600 dark:text-emerald-400" />
                Receive and store the panel&apos;s public key
              </li>
              <li className="flex items-center gap-2">
                <CheckCircle2 className="h-4 w-4 text-emerald-600 dark:text-emerald-400" />
                Save credentials to <code className="bg-muted text-foreground px-1.5 py-0.5 rounded">&lt;data-root&gt;/daemon/</code>
              </li>
            </ul>
          </CardContent>
        </Card>

        {/* Step 5 */}
        <Card className="border-border bg-card">
          <CardHeader>
            <div className="flex items-center gap-3">
              <Badge className="h-8 w-8 flex items-center justify-center rounded-full bg-muted text-foreground">5</Badge>
              <div>
                <CardTitle className="text-foreground">Start Daemon & Verify</CardTitle>
                <CardDescription>Launch the daemon and confirm connection</CardDescription>
              </div>
            </div>
          </CardHeader>
          <CardContent className="space-y-4">
            <p className="text-muted-foreground mb-2">
              Start the daemon by running the executable. For production deployments, 
              consider using a service manager (systemd on Linux, Windows Services, etc.).
            </p>
                        <DocsCode lang="bash" code={`# Start the daemon (after registration)
daemonctl start

# Or check connection status
daemonctl status`} />
            <p className="text-muted-foreground">
              Return to the panel - the node status should change from{' '}
              <Badge className="bg-muted text-amber-600 dark:text-amber-400 border-border">Pending</Badge> to{' '}
              <Badge className="bg-muted text-emerald-600 dark:text-emerald-400 border-border">Online</Badge>, and the 
              authentication status should show{' '}
              <Badge className="bg-muted text-emerald-600 dark:text-emerald-400 border-border">Authenticated</Badge>.
            </p>
          </CardContent>
        </Card>
      </div>

      {/* Troubleshooting */}
      <Card className="bg-muted/60 border-border">
        <CardHeader>
          <div className="flex items-center gap-2">
            <AlertCircle className="h-5 w-5 text-amber-600 dark:text-amber-400" />
            <CardTitle className="text-amber-600 dark:text-amber-400">Connection Issues?</CardTitle>
          </div>
        </CardHeader>
        <CardContent>
          <ul className="space-y-2 text-sm text-muted-foreground">
            <li><strong className="text-foreground">Token expired:</strong> Registration tokens expire after 1 hour - generate a new one</li>
            <li><strong className="text-foreground">Check firewall:</strong> Node must reach panel HTTPS in production, or the panel listener (80 or 8080) on trusted/private networks</li>
            <li><strong className="text-foreground">Verify panel URL:</strong> The panel URL must be reachable from the node</li>
            <li><strong className="text-foreground">Authentication failed:</strong> The token may have already been used - generate a new registration token</li>
            <li><strong className="text-foreground">Version rejected:</strong> The panel can require a minimum daemon version. By default it follows the current release version unless you override <code className="bg-muted text-foreground px-1.5 py-0.5 rounded">daemon.minVersion</code> in settings.</li>
            <li><strong className="text-foreground">Review daemon logs:</strong> Check daemon stdout/stderr or your service manager logs for connection errors</li>
            <li><strong className="text-foreground">SSL/TLS:</strong> If using HTTPS, ensure certificates are valid and trusted</li>
          </ul>
        </CardContent>
      </Card>

      {/* Key Management */}
      <Card className="bg-muted/60 border-border">
        <CardHeader>
          <div className="flex items-center gap-2">
            <KeyRound className="h-5 w-5 text-muted-foreground" />
            <CardTitle className="text-muted-foreground">Key Management</CardTitle>
          </div>
        </CardHeader>
        <CardContent className="space-y-4">
          <p className="text-muted-foreground">
            After registration, both the panel and daemon maintain RSA key pairs for secure communication.
          </p>
          <div className="grid gap-3 md:grid-cols-2">
            <div className="p-3 rounded-lg bg-muted/50 border border-border/60">
              <h4 className="font-medium text-foreground mb-1">Key Rotation</h4>
              <p className="text-sm text-muted-foreground">
                Keys should be rotated every 90 days. Use <code className="bg-muted text-foreground px-1 rounded">daemonctl rotate-keys</code>
              </p>
            </div>
            <div className="p-3 rounded-lg bg-muted/50 border border-border/60">
              <h4 className="font-medium text-foreground mb-1">Key Storage</h4>
              <p className="text-sm text-muted-foreground">
                Keys are stored in <code className="bg-muted text-foreground px-1 rounded">&lt;data-root&gt;/daemon/daemon-credentials.ae</code> with restricted permissions
              </p>
            </div>
          </div>
        </CardContent>
      </Card>
    </div>
  )
}
