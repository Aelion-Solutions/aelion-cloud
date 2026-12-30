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
  AlertCircle,
  KeyRound,
  Plus,
  Shield,
} from 'lucide-react'

export const metadata: Metadata = {
  title: 'Adding Nodes - Aelion Cloud',
  description: 'Register, rotate keys, revoke, and migrate aelion-daemon nodes',
}

const REG_ERRORS = [
  { code: 'INVALID_TOKEN', cause: 'Token expired (default 1h via node.registrationTokenExpiry), already consumed, or malformed.', fix: 'Generate a new registration token from the node Authentication menu.' },
  { code: 'INVALID_KEY', cause: 'Public key is not valid PKIX PEM or shorter than 2048-bit RSA.', fix: 'Regenerate credentials with daemonctl register --force (generates RSA-4096).' },
  { code: 'Fingerprint conflict', cause: 'Another node already owns the same RSA public key fingerprint.', fix: 'Never copy daemon-credentials.ae across machines; register each host individually.' },
  { code: 'Version rejected', cause: 'Daemon version is lower than the panel daemon.minVersion setting.', fix: 'Upgrade the daemon binary with sudo /opt/aelion/bin/daemonctl upgrade.' },
  { code: 'Node locked', cause: 'Repeated failed authentication attempts triggered temporary lockout.', fix: 'Inspect GET /api/nodes/:id/auth-status (lockedUntil) and re-register or wait for lockout expiry.' },
] as const

export default function NodeSetupPage() {
  return (
    <div className="space-y-8">
      <div>
        <div className="mb-2 flex items-center gap-3">
          <Plus strokeWidth={1.5} className="h-8 w-8 text-[var(--ae-text-secondary)]" aria-hidden="true" />
          <h1 className="text-3xl font-medium text-[var(--ae-text-primary)]">Node Setup and Authentication</h1>
        </div>
        <p className="text-[var(--ae-text-secondary)]">
          Provision a new node host, complete one-time JWT registration, and manage key rotation, revocation, and machine migration.
        </p>
      </div>

      {/* Prerequisites */}
      <DocsCard>
        <DocsCardHeader>
          <DocsCardTitle>Host Prerequisites</DocsCardTitle>
        </DocsCardHeader>
        <DocsCardContent>
          <ul className="list-disc space-y-1.5 pl-5 text-sm text-[var(--ae-text-secondary)]">
            <li>Linux (systemd, x86_64 or arm64) or Windows host with reachable IP or FQDN for player traffic.</li>
            <li>Java 25. The install command adds it where the system offers it, and the daemon Docker image has it. Current Velocity and Minecraft versions need it. Install Java 17 or 21 next to it for older versions.</li>
            <li>Outbound TCP access from the node to the panel origin (<code className="text-[var(--ae-text-primary)]">https://panel.example.com</code> over port 443, or private network HTTP port). If the panel is behind CGNAT, connect both over a{' '}
              <Link href="/docs/deployment/expose#vpn" className="text-[var(--ae-text-primary)] underline underline-offset-2">VPN</Link>.</li>
            <li>Inbound TCP ports open for Minecraft game servers (<code className="text-[var(--ae-text-primary)]">25565+</code>) and optional SFTP (<code className="text-[var(--ae-text-primary)]">2222</code>).</li>
          </ul>
        </DocsCardContent>
      </DocsCard>

      {/* Step-by-Step Setup */}
      <DocsCard>
        <DocsCardHeader>
          <DocsCardTitle>Registration Runbook</DocsCardTitle>
          <DocsCardDescription>Two steps on Linux, by hand on other systems</DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent className="space-y-5 text-sm text-[var(--ae-text-secondary)]">
          <div className="space-y-2">
            <div className="flex items-center gap-2">
              <Tag tone="mono">Step 1</Tag>
              <span className="font-medium text-[var(--ae-text-primary)]">Create the node record in the panel</span>
            </div>
            <p>
              Open <strong className="font-medium text-[var(--ae-text-primary)]">Nodes</strong> &rarr;{' '}
              <strong className="font-medium text-[var(--ae-text-primary)]">Add node</strong>. Enter a unique name, the IP address
              or hostname of the machine. Proxies reach the servers on this node through that address.
            </p>
          </div>

          <div className="space-y-2">
            <div className="flex items-center gap-2">
              <Tag tone="mono">Step 2</Tag>
              <span className="font-medium text-[var(--ae-text-primary)]">Run the shown command on the machine</span>
            </div>
            <p>
              The next step of the dialog shows a command that is already filled in. It installs the daemon and Java,
              registers the node and starts it. After a few seconds the node is online. To get a new command later, open the node&apos;s <strong className="font-medium text-[var(--ae-text-primary)]">Authentication</strong> dialog
              (<code className="text-[var(--ae-text-primary)]">POST /api/nodes/:id/registration-token</code>).
              Tokens are single-use HS256 JWTs stored as SHA-256 hashes in PostgreSQL and expire after 1 hour by default (<code className="text-[var(--ae-text-primary)]">node.registrationTokenExpiry</code>).
            </p>
          </div>

          <div className="space-y-2">
            <div className="flex items-center gap-2">
              <Tag tone="mono">By hand 1</Tag>
              <span className="font-medium text-[var(--ae-text-primary)]">Install only aelion-daemon and daemonctl</span>
            </div>
            <DocsCode
              lang="bash"
              code={`curl -fsSL https://raw.githubusercontent.com/Aelion-Solutions/aelion-cloud/devel/scripts/install.sh -o install.sh
chmod +x install.sh
sudo ./install.sh --component daemon --channel nightly --install-service`}
            />
          </div>

          <div className="space-y-2">
            <div className="flex items-center gap-2">
              <Tag tone="mono">By hand 2</Tag>
              <span className="font-medium text-[var(--ae-text-primary)]">Register the host and exchange RSA keys</span>
            </div>
            <DocsCode
              lang="bash"
              code={`# Generates RSA-4096 keypair, submits public key, stores panel public key in daemon-credentials.ae
sudo /opt/aelion/bin/daemonctl register \\
  --token "<REGISTRATION_TOKEN>" \\
  --panel-url "https://panel.example.com"`}
            />
          </div>

          <div className="space-y-2">
            <div className="flex items-center gap-2">
              <Tag tone="mono">By hand 3</Tag>
              <span className="font-medium text-[var(--ae-text-primary)]">Start the systemd service and verify</span>
            </div>
            <DocsCode
              lang="bash"
              code={`sudo systemctl enable --now aelion-daemon
sudo /opt/aelion/bin/daemonctl status
sudo /opt/aelion/bin/daemonctl health`}
            />
            <p>
              In the dashboard, the node transitions from <Tag tone="warn">Pending</Tag> to <Tag tone="live">Online</Tag> and populates live CPU, <code className="text-[var(--ae-text-primary)]">MemAvailable</code>, disk, and Java inventory automatically.
            </p>
          </div>
        </DocsCardContent>
      </DocsCard>

      {/* Rotation, Revocation, Migration */}
      <DocsCard>
        <DocsCardHeader>
          <div className="flex items-center gap-2">
            <KeyRound strokeWidth={1.5} className="h-5 w-5 text-[var(--ae-text-secondary)]" aria-hidden="true" />
            <DocsCardTitle>Key Rotation, Auth Revocation, and Machine Migration</DocsCardTitle>
          </div>
        </DocsCardHeader>
        <DocsCardContent className="space-y-4 text-sm text-[var(--ae-text-secondary)]">
          <div className="grid gap-3 md:grid-cols-3">
            <div className="rounded-[var(--ae-radius-md)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-elevated)] p-3.5">
              <p className="mb-1 font-medium text-[var(--ae-text-primary)]">Key Rotation (every 90 days)</p>
              <p className="text-xs">
                Run <code className="text-[var(--ae-text-primary)]">daemonctl rotate-keys</code> on the node while it is connected. Running servers stay up. This does not happen on its own: the panel revokes a node 7 days after its rotation was due, and you then have to register it again.
              </p>
            </div>
            <div className="rounded-[var(--ae-radius-md)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-elevated)] p-3.5">
              <p className="mb-1 font-medium text-[var(--ae-text-primary)]">Auth Revocation</p>
              <p className="text-xs">
                Use <strong className="font-medium text-[var(--ae-text-primary)]">Revoke</strong> (<code className="text-[var(--ae-text-primary)]">POST /api/nodes/:id/revoke</code>) to invalidate a compromised host&apos;s keypair, reset registration status, and terminate its active session immediately.
              </p>
            </div>
            <div className="rounded-[var(--ae-radius-md)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-elevated)] p-3.5">
              <p className="mb-1 font-medium text-[var(--ae-text-primary)]">Machine Migration</p>
              <p className="text-xs">
                Use <code className="text-[var(--ae-text-primary)]">POST /api/nodes/:id/migrate</code> to rotate the panel&apos;s per-node keypair, disconnect the old host, and issue a 24-hour registration token for the replacement machine.
              </p>
            </div>
          </div>

          <DocsAlert tone="neutral">
            <Shield strokeWidth={1.5} aria-hidden="true" />
            <DocsAlertTitle>Credential file hygiene</DocsAlertTitle>
            <DocsAlertDescription>
              Keep <code className="text-[var(--ae-text-primary)]">/var/lib/aelion/daemon/daemon/daemon-credentials.ae</code> readable only by the daemon service user (<code className="text-[var(--ae-text-primary)]">0600</code>). Never clone VM images containing an already-registered credentials file without running <code className="text-[var(--ae-text-primary)]">daemonctl unregister</code> first.
            </DocsAlertDescription>
          </DocsAlert>
        </DocsCardContent>
      </DocsCard>

      {/* Registration Failures */}
      <DocsCard>
        <DocsCardHeader>
          <div className="flex items-center gap-2">
            <AlertCircle strokeWidth={1.5} className="h-5 w-5 text-[var(--ae-status-warn)]" aria-hidden="true" />
            <DocsCardTitle>Registration Failure Reference</DocsCardTitle>
          </div>
        </DocsCardHeader>
        <DocsCardContent>
          <DocsTable>
            <DocsTableHeader>
              <DocsTableRow>
                <DocsTableHead>Condition</DocsTableHead>
                <DocsTableHead>Cause</DocsTableHead>
                <DocsTableHead>Resolution</DocsTableHead>
              </DocsTableRow>
            </DocsTableHeader>
            <DocsTableBody>
              {REG_ERRORS.map((row) => (
                <DocsTableRow key={row.code}>
                  <DocsTableCell className="font-mono text-xs text-[var(--ae-text-primary)]">{row.code}</DocsTableCell>
                  <DocsTableCell>{row.cause}</DocsTableCell>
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
