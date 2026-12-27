import { DocsCard, DocsCardContent, DocsCardDescription, DocsCardHeader, DocsCardTitle, DocsCode } from '@/components/docs'
import { Tag } from '@/ui'
import { Metadata } from 'next'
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
          <Plus strokeWidth={1.5} className="h-8 w-8 text-[var(--ae-text-secondary)]" />
          <h1 className="text-3xl font-medium text-[var(--ae-text-primary)]">Adding Nodes</h1>
        </div>
        <p className="text-[var(--ae-text-secondary)]">
          Step-by-step guide to adding new nodes to your panel
        </p>
      </div>

      {/* Prerequisites */}
      <DocsCard className="border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)]">
        <DocsCardHeader>
          <DocsCardTitle className="text-[var(--ae-text-primary)]">Prerequisites</DocsCardTitle>
          <DocsCardDescription>Requirements for the node machine</DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent>
          <ul className="space-y-2 text-[var(--ae-text-secondary)]">
            {[
              'A server/VPS with a public IP or domain',
              'Linux (systemd) or Windows operating system',
              'Java 17+ for Minecraft server hosting',
              'Outbound network access from node to panel (HTTPS /rpc in production; same host and port as the panel on trusted networks)',
              'Sufficient resources for game servers',
            ].map((item, i) => (
              <li key={i} className="flex items-center gap-2">
                <CheckCircle2 strokeWidth={1.5} className="h-4 w-4 text-[var(--ae-status-live)]" />
                {item}
              </li>
            ))}
          </ul>
        </DocsCardContent>
      </DocsCard>

      {/* Steps */}
      <div className="space-y-4">
        <h2 className="text-xl font-semibold text-[var(--ae-text-primary)]">Setup Steps</h2>

        {/* Step 1 */}
        <DocsCard className="border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)]">
          <DocsCardHeader>
            <div className="flex items-center gap-3">
              <Tag className="h-8 w-8 flex items-center justify-center rounded-full bg-[var(--ae-bg-elevated)] text-[var(--ae-text-primary)]">1</Tag>
              <div>
                <DocsCardTitle className="text-[var(--ae-text-primary)]">Create Node in Panel</DocsCardTitle>
                <DocsCardDescription>Register the node in the admin panel</DocsCardDescription>
              </div>
            </div>
          </DocsCardHeader>
          <DocsCardContent className="space-y-4">
            <p className="text-[var(--ae-text-secondary)]">
              Navigate to <strong className="text-[var(--ae-text-primary)]">Nodes</strong> in the admin sidebar and click{' '}
              <strong className="text-[var(--ae-status-live)]">Create Node</strong>.
            </p>
            <div className="grid gap-4 md:grid-cols-2">
              <div className="p-3 rounded-lg bg-[var(--ae-bg-elevated)] border border-[var(--ae-border-subtle)]">
                <div className="flex items-center gap-2 mb-2">
                  <Server strokeWidth={1.5} className="h-4 w-4 text-[var(--ae-text-secondary)]" />
                  <span className="font-medium text-[var(--ae-text-primary)]">Node Name</span>
                </div>
                <p className="text-sm text-[var(--ae-text-secondary)]">A friendly identifier (e.g., &quot;US-East-1&quot;)</p>
              </div>
              <div className="p-3 rounded-lg bg-[var(--ae-bg-elevated)] border border-[var(--ae-border-subtle)]">
                <div className="flex items-center gap-2 mb-2">
                  <Network strokeWidth={1.5} className="h-4 w-4 text-[var(--ae-text-secondary)]" />
                  <span className="font-medium text-[var(--ae-text-primary)]">FQDN / IP</span>
                </div>
                <p className="text-sm text-[var(--ae-text-secondary)]">Public address of the node</p>
              </div>
            </div>
          </DocsCardContent>
        </DocsCard>

        {/* Step 2 */}
        <DocsCard className="border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)]">
          <DocsCardHeader>
            <div className="flex items-center gap-3">
              <Tag className="h-8 w-8 flex items-center justify-center rounded-full bg-[var(--ae-bg-elevated)] text-[var(--ae-text-primary)]">2</Tag>
              <div>
                <DocsCardTitle className="text-[var(--ae-text-primary)]">Generate Registration Token</DocsCardTitle>
                <DocsCardDescription>Get a one-time token for daemon registration</DocsCardDescription>
              </div>
            </div>
          </DocsCardHeader>
          <DocsCardContent className="space-y-4">
            <p className="text-[var(--ae-text-secondary)]">
              After creating the node, click <strong className="text-[var(--ae-text-primary)]">Authentication</strong> 
              in the node menu, then generate a <strong className="text-[var(--ae-status-live)]">Registration Token</strong>.
            </p>
            <div className="p-3 rounded-lg bg-[var(--ae-bg-elevated)] border border-[var(--ae-border-subtle)]">
              <div className="flex items-center gap-2 mb-2">
                <Key strokeWidth={1.5} className="h-4 w-4 text-[var(--ae-status-warn)]" />
                <span className="font-medium text-[var(--ae-text-primary)]">Registration Token</span>
              </div>
              <p className="text-sm text-[var(--ae-text-secondary)]">
                This is a one-time JWT token that expires after 1 hour (configurable). Copy it 
                and use it on the node machine to complete registration.
              </p>
            </div>
            <div className="flex items-start gap-2 p-3 rounded-lg bg-[var(--ae-bg-elevated)] border border-[var(--ae-border-subtle)]">
              <Shield strokeWidth={1.5} className="h-4 w-4 text-[var(--ae-text-secondary)] mt-0.5" />
              <p className="text-sm text-[var(--ae-text-secondary)]">
                <strong className="text-[var(--ae-text-primary)]">Security:</strong> The token can only be used once 
                and automatically invalidates after successful registration.
              </p>
            </div>
          </DocsCardContent>
        </DocsCard>

        {/* Step 3 */}
        <DocsCard className="border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)]">
          <DocsCardHeader>
            <div className="flex items-center gap-3">
              <Tag className="h-8 w-8 flex items-center justify-center rounded-full bg-[var(--ae-bg-elevated)] text-[var(--ae-text-primary)]">3</Tag>
              <div>
                <DocsCardTitle className="text-[var(--ae-text-primary)]">Install Daemon on Node</DocsCardTitle>
                <DocsCardDescription>Set up the daemon service on the target machine</DocsCardDescription>
              </div>
            </div>
          </DocsCardHeader>
          <DocsCardContent className="space-y-4">
            <p className="text-[var(--ae-text-secondary)]">
              Download and extract the daemon package to your node machine:
            </p>
            <ol className="space-y-2 text-[var(--ae-text-secondary)] list-decimal list-inside">
              <li>Download the daemon executable for your platform from the releases page</li>
              <li>Install the binary under <code className="bg-[var(--ae-bg-elevated)] text-[var(--ae-text-primary)] px-2 py-0.5 rounded">/opt/aelion/bin</code> (Linux) or <code className="bg-[var(--ae-bg-elevated)] text-[var(--ae-text-primary)] px-2 py-0.5 rounded">%ProgramFiles%\Aelion</code> (Windows). Data lives in <code className="bg-[var(--ae-bg-elevated)] text-[var(--ae-text-primary)] px-2 py-0.5 rounded">/var/lib/aelion</code> or <code className="bg-[var(--ae-bg-elevated)] text-[var(--ae-text-primary)] px-2 py-0.5 rounded">%ProgramData%\Aelion</code>, not next to the exe.</li>
              <li>Ensure the executable has proper permissions</li>
            </ol>
          </DocsCardContent>
        </DocsCard>

        {/* Step 4 */}
        <DocsCard className="border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)]">
          <DocsCardHeader>
            <div className="flex items-center gap-3">
              <Tag className="h-8 w-8 flex items-center justify-center rounded-full bg-[var(--ae-bg-elevated)] text-[var(--ae-text-primary)]">4</Tag>
              <div>
                <DocsCardTitle className="text-[var(--ae-text-primary)]">Register Daemon with Panel</DocsCardTitle>
                <DocsCardDescription>Complete the secure registration process</DocsCardDescription>
              </div>
            </div>
          </DocsCardHeader>
          <DocsCardContent className="space-y-4">
            <p className="text-[var(--ae-text-secondary)]">
              Use the daemon CLI to register with the panel using your registration token:
            </p>
                        <DocsCode lang="bash" code={`# Register the daemon with the panel
daemonctl register --token eyJhbGciOiJSUzI1NiIs...

# Or specify the panel URL explicitly
daemonctl register --token <token> --panel-url https://panel.example.com`} />
            <p className="text-[var(--ae-text-secondary)] text-sm">
              This command will:
            </p>
            <ul className="space-y-2 text-[var(--ae-text-secondary)] text-sm">
              <li className="flex items-center gap-2">
                <CheckCircle2 strokeWidth={1.5} className="h-4 w-4 text-[var(--ae-status-live)]" />
                Generate an RSA-4096 key pair for the node
              </li>
              <li className="flex items-center gap-2">
                <CheckCircle2 strokeWidth={1.5} className="h-4 w-4 text-[var(--ae-status-live)]" />
                Send the public key to the panel for verification
              </li>
              <li className="flex items-center gap-2">
                <CheckCircle2 strokeWidth={1.5} className="h-4 w-4 text-[var(--ae-status-live)]" />
                Receive and store the panel&apos;s public key
              </li>
              <li className="flex items-center gap-2">
                <CheckCircle2 strokeWidth={1.5} className="h-4 w-4 text-[var(--ae-status-live)]" />
                Save credentials to <code className="bg-[var(--ae-bg-elevated)] text-[var(--ae-text-primary)] px-1.5 py-0.5 rounded">&lt;data-root&gt;/daemon/</code>
              </li>
            </ul>
          </DocsCardContent>
        </DocsCard>

        {/* Step 5 */}
        <DocsCard className="border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)]">
          <DocsCardHeader>
            <div className="flex items-center gap-3">
              <Tag className="h-8 w-8 flex items-center justify-center rounded-full bg-[var(--ae-bg-elevated)] text-[var(--ae-text-primary)]">5</Tag>
              <div>
                <DocsCardTitle className="text-[var(--ae-text-primary)]">Start Daemon & Verify</DocsCardTitle>
                <DocsCardDescription>Launch the daemon and confirm connection</DocsCardDescription>
              </div>
            </div>
          </DocsCardHeader>
          <DocsCardContent className="space-y-4">
            <p className="text-[var(--ae-text-secondary)] mb-2">
              Start the daemon by running the executable. For production deployments, 
              consider using a service manager (systemd on Linux, Windows Services, etc.).
            </p>
                        <DocsCode lang="bash" code={`# Start the daemon (after registration)
daemonctl start

# Or check connection status
daemonctl status`} />
            <p className="text-[var(--ae-text-secondary)]">
              Return to the panel - the node status should change from{' '}
              <Tag className="bg-[var(--ae-bg-elevated)] text-[var(--ae-status-warn)] border-[var(--ae-border-subtle)]">Pending</Tag> to{' '}
              <Tag className="bg-[var(--ae-bg-elevated)] text-[var(--ae-status-live)] border-[var(--ae-border-subtle)]">Online</Tag>, and the 
              authentication status should show{' '}
              <Tag className="bg-[var(--ae-bg-elevated)] text-[var(--ae-status-live)] border-[var(--ae-border-subtle)]">Authenticated</Tag>.
            </p>
          </DocsCardContent>
        </DocsCard>
      </div>

      {/* Troubleshooting */}
      <DocsCard className="bg-[var(--ae-bg-elevated)] border-[var(--ae-border-subtle)]">
        <DocsCardHeader>
          <div className="flex items-center gap-2">
            <AlertCircle strokeWidth={1.5} className="h-5 w-5 text-[var(--ae-status-warn)]" />
            <DocsCardTitle className="text-[var(--ae-status-warn)]">Connection Issues?</DocsCardTitle>
          </div>
        </DocsCardHeader>
        <DocsCardContent>
          <ul className="space-y-2 text-sm text-[var(--ae-text-secondary)]">
            <li><strong className="text-[var(--ae-text-primary)]">Token expired:</strong> Registration tokens expire after 1 hour - generate a new one</li>
            <li><strong className="text-[var(--ae-text-primary)]">Check firewall:</strong> Node must reach panel HTTPS in production, or the panel listener (80 or 8080) on trusted/private networks</li>
            <li><strong className="text-[var(--ae-text-primary)]">Verify panel URL:</strong> The panel URL must be reachable from the node</li>
            <li><strong className="text-[var(--ae-text-primary)]">Authentication failed:</strong> The token may have already been used - generate a new registration token</li>
            <li><strong className="text-[var(--ae-text-primary)]">Version rejected:</strong> The panel can require a minimum daemon version. By default it follows the current release version unless you override <code className="bg-[var(--ae-bg-elevated)] text-[var(--ae-text-primary)] px-1.5 py-0.5 rounded">daemon.minVersion</code> in settings.</li>
            <li><strong className="text-[var(--ae-text-primary)]">Review daemon logs:</strong> Check daemon stdout/stderr or your service manager logs for connection errors</li>
            <li><strong className="text-[var(--ae-text-primary)]">SSL/TLS:</strong> If using HTTPS, ensure certificates are valid and trusted</li>
          </ul>
        </DocsCardContent>
      </DocsCard>

      {/* Key Management */}
      <DocsCard className="bg-[var(--ae-bg-elevated)] border-[var(--ae-border-subtle)]">
        <DocsCardHeader>
          <div className="flex items-center gap-2">
            <KeyRound strokeWidth={1.5} className="h-5 w-5 text-[var(--ae-text-secondary)]" />
            <DocsCardTitle className="text-[var(--ae-text-secondary)]">Key Management</DocsCardTitle>
          </div>
        </DocsCardHeader>
        <DocsCardContent className="space-y-4">
          <p className="text-[var(--ae-text-secondary)]">
            After registration, both the panel and daemon maintain RSA key pairs for secure communication.
          </p>
          <div className="grid gap-3 md:grid-cols-2">
            <div className="p-3 rounded-lg bg-[var(--ae-bg-elevated)] border border-[var(--ae-border-subtle)]">
              <h4 className="font-medium text-[var(--ae-text-primary)] mb-1">Key Rotation</h4>
              <p className="text-sm text-[var(--ae-text-secondary)]">
                Keys should be rotated every 90 days. Use <code className="bg-[var(--ae-bg-elevated)] text-[var(--ae-text-primary)] px-1 rounded">daemonctl rotate-keys</code>
              </p>
            </div>
            <div className="p-3 rounded-lg bg-[var(--ae-bg-elevated)] border border-[var(--ae-border-subtle)]">
              <h4 className="font-medium text-[var(--ae-text-primary)] mb-1">Key Storage</h4>
              <p className="text-sm text-[var(--ae-text-secondary)]">
                Keys are stored in <code className="bg-[var(--ae-bg-elevated)] text-[var(--ae-text-primary)] px-1 rounded">&lt;data-root&gt;/daemon/daemon-credentials.ae</code> with restricted permissions
              </p>
            </div>
          </div>
        </DocsCardContent>
      </DocsCard>
    </div>
  )
}
