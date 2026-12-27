import { DocsCard, DocsCardContent, DocsCardDescription, DocsCardHeader, DocsCardTitle, DocsCode } from '@/components/docs'
import { Tag } from '@/ui'
import { Metadata } from 'next'
import Link from 'next/link'
import {
  ArrowUpCircle,
  Database,
  ShieldCheck,
  Terminal,
  Container,
  RotateCcw,
  AlertTriangle,
  CheckCircle2,
  ArrowLeft,
} from 'lucide-react'

export const metadata: Metadata = {
  title: 'Upgrading - Aelion Cloud',
  description: 'Safely upgrade Aelion Cloud panel, daemon, and Docker stacks with cryptographic verification and rollback',
}

export default function UpgradingPage() {
  return (
    <div className="space-y-8">
      <div>
        <div className="flex items-center gap-3 mb-2">
          <ArrowUpCircle strokeWidth={1.5} className="h-8 w-8 text-[var(--ae-text-secondary)]" />
          <h1 className="text-3xl font-medium text-[var(--ae-text-primary)]">Upgrading Aelion Cloud</h1>
        </div>
        <p className="text-[var(--ae-text-secondary)]">
          Verified upgrade procedures for bare-metal binaries, the official installer script, and Docker Compose stacks
        </p>
      </div>

      {/* Pre-upgrade PostgreSQL Backup */}
      <DocsCard className="bg-[var(--ae-bg-elevated)] border-[var(--ae-border-subtle)]">
        <DocsCardHeader>
          <div className="flex items-center gap-2">
            <Database strokeWidth={1.5} className="h-5 w-5 text-[var(--ae-status-warn)]" />
            <DocsCardTitle className="text-[var(--ae-status-warn)]">1. Back Up PostgreSQL Before Upgrading</DocsCardTitle>
          </div>
          <DocsCardDescription>
            Always take a database snapshot before upgrading aelion-panel
          </DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent className="space-y-4">
          <p className="text-sm text-[var(--ae-text-primary)]">
            <code className="bg-[var(--ae-bg-elevated)] text-[var(--ae-text-primary)] px-1 rounded">aelion-panel</code> applies Goose SQL and River queue migrations automatically at startup.
            Binary rollbacks restore the previous executable, but schema migrations are forward-only — keep a fresh{' '}
            <code className="bg-[var(--ae-bg-elevated)] text-[var(--ae-text-primary)] px-1 rounded">pg_dump</code> archive so you can downgrade cleanly if needed.
          </p>
          <DocsCode
            lang="bash"
            code={`# Bare-metal host (using DATABASE_URL from /etc/aelion/panel.env)
set -a && source /etc/aelion/panel.env && set +a
BACKUP_FILE="/var/backups/aelion-db-$(date +%Y%m%d-%H%M%S).dump"
pg_dump --format=custom --no-owner --file="$BACKUP_FILE" "$DATABASE_URL"

# Verify the dump archive is readable
pg_restore --list "$BACKUP_FILE" >/dev/null && echo "Backup verified: $BACKUP_FILE"`}
          />
          <DocsCode
            lang="bash"
            code={`# Docker Compose stack
docker compose -f docker/docker-compose.prod.yml exec -T postgres \
  pg_dump -U aelion -d aelion --format=custom \
  > "aelion-db-$(date +%Y%m%d-%H%M%S).dump"`}
          />
        </DocsCardContent>
      </DocsCard>

      {/* Release Channels & Cryptographic Verification */}
      <DocsCard className="border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)]">
        <DocsCardHeader>
          <div className="flex items-center gap-2">
            <ShieldCheck strokeWidth={1.5} className="h-5 w-5 text-[var(--ae-status-live)]" />
            <DocsCardTitle className="text-[var(--ae-text-primary)]">2. Release Channels &amp; Signature Verification</DocsCardTitle>
          </div>
          <DocsCardDescription>How Aelion Cloud verifies release integrity</DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent className="space-y-4">
          <div className="overflow-x-auto">
            <table className="w-full text-sm">
              <thead>
                <tr className="border-b border-[var(--ae-border-subtle)]">
                  <th className="text-left py-2 px-3 text-[var(--ae-text-secondary)]">Channel</th>
                  <th className="text-left py-2 px-3 text-[var(--ae-text-secondary)]">Tag Pattern</th>
                  <th className="text-left py-2 px-3 text-[var(--ae-text-secondary)]">Docker Tag</th>
                  <th className="text-left py-2 px-3 text-[var(--ae-text-secondary)]">Recommended For</th>
                </tr>
              </thead>
              <tbody>
                <tr className="border-b border-[var(--ae-border-subtle)]">
                  <td className="py-2 px-3 font-mono text-[var(--ae-text-primary)]">stable</td>
                  <td className="py-2 px-3 font-mono text-[var(--ae-text-primary)]">vX.Y.Z</td>
                  <td className="py-2 px-3 font-mono text-[var(--ae-text-primary)]">latest / X.Y.Z</td>
                  <td className="py-2 px-3 text-[var(--ae-text-secondary)]">Production hosts</td>
                </tr>
                <tr className="border-b border-[var(--ae-border-subtle)]">
                  <td className="py-2 px-3 font-mono text-[var(--ae-text-primary)]">rc</td>
                  <td className="py-2 px-3 font-mono text-[var(--ae-text-primary)]">vX.Y.Z-rc.N</td>
                  <td className="py-2 px-3 font-mono text-[var(--ae-text-primary)]">rc</td>
                  <td className="py-2 px-3 text-[var(--ae-text-secondary)]">Staging / pre-release testing</td>
                </tr>
                <tr>
                  <td className="py-2 px-3 font-mono text-[var(--ae-text-primary)]">nightly</td>
                  <td className="py-2 px-3 font-mono text-[var(--ae-text-primary)]">vX.Y.Z-nightly.N</td>
                  <td className="py-2 px-3 font-mono text-[var(--ae-text-primary)]">nightly</td>
                  <td className="py-2 px-3 text-[var(--ae-text-secondary)]">Development / early adopters</td>
                </tr>
              </tbody>
            </table>
          </div>

          <ul className="space-y-2 text-sm text-[var(--ae-text-secondary)]">
            <li className="flex items-start gap-2">
              <CheckCircle2 strokeWidth={1.5} className="h-4 w-4 text-[var(--ae-status-live)] mt-0.5 shrink-0" />
              <span>
                Every release ships <code className="bg-[var(--ae-bg-elevated)] text-[var(--ae-text-primary)] px-1 rounded">SHA256SUMS</code>, an Ed25519 signature{' '}
                <code className="bg-[var(--ae-bg-elevated)] text-[var(--ae-text-primary)] px-1 rounded">SHA256SUMS.sig</code>, and GitHub SLSA build provenance attestations.
              </span>
            </li>
            <li className="flex items-start gap-2">
              <CheckCircle2 strokeWidth={1.5} className="h-4 w-4 text-[var(--ae-status-live)] mt-0.5 shrink-0" />
              <span>
                The built-in upgrader fails closed on missing or invalid Ed25519 signatures unless{' '}
                <code className="bg-[var(--ae-bg-elevated)] text-[var(--ae-text-primary)] px-1 rounded">--allow-unsigned</code> is explicitly passed, and always enforces SHA256 checksums.
              </span>
            </li>
            <li className="flex items-start gap-2">
              <CheckCircle2 strokeWidth={1.5} className="h-4 w-4 text-[var(--ae-status-live)] mt-0.5 shrink-0" />
              <span>
                Administrators with <code className="bg-[var(--ae-bg-elevated)] text-[var(--ae-text-primary)] px-1 rounded">settings.read</code> can query{' '}
                <code className="bg-[var(--ae-bg-elevated)] text-[var(--ae-text-primary)] px-1 rounded">GET /api/system/update-status</code> for a read-only, 1-hour cached update check (never auto-mutates).
              </span>
            </li>
          </ul>
        </DocsCardContent>
      </DocsCard>

      {/* Bare-Metal Built-in Self-Upgrade */}
      <DocsCard className="border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)]">
        <DocsCardHeader>
          <div className="flex items-center gap-2">
            <Terminal strokeWidth={1.5} className="h-5 w-5 text-[var(--ae-text-secondary)]" />
            <DocsCardTitle className="text-[var(--ae-text-primary)]">3. Bare-Metal Upgrade (Built-in CLI)</DocsCardTitle>
          </div>
          <DocsCardDescription>
            Atomic binary replacement with SELinux restorecon and automatic health-check rollback
          </DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent className="space-y-6">
          <div className="space-y-3">
            <div className="flex items-center gap-2">
              <Tag className="bg-[var(--ae-bg-elevated)] text-[var(--ae-status-live)] border-[var(--ae-border-subtle)]">Panel</Tag>
              <h4 className="font-semibold text-[var(--ae-text-primary)]">Upgrading aelion-panel</h4>
            </div>
            <DocsCode
              lang="bash"
              code={`# Check whether a newer release is available (no changes made)
/opt/aelion/bin/aelion-panel upgrade --check

# Verify download, Ed25519 signature, and SHA256 without replacing the binary
sudo /opt/aelion/bin/aelion-panel upgrade --channel stable --dry-run

# Perform signed upgrade (backs up .bak, runs restorecon, restarts systemd, polls /api/health)
sudo /opt/aelion/bin/aelion-panel upgrade --channel stable

# Pin a specific tag or custom health endpoint
sudo /opt/aelion/bin/aelion-panel upgrade --version v0.8.0 --health-url http://127.0.0.1:8080/api/health`}
            />
          </div>

          <div className="space-y-3">
            <div className="flex items-center gap-2">
              <Tag className="bg-[var(--ae-bg-elevated)] text-[var(--ae-status-active)] border-[var(--ae-border-subtle)]">Daemon</Tag>
              <h4 className="font-semibold text-[var(--ae-text-primary)]">Upgrading aelion-daemon &amp; daemonctl</h4>
            </div>
            <p className="text-sm text-[var(--ae-text-secondary)]">
              <code className="bg-[var(--ae-bg-elevated)] text-[var(--ae-text-primary)] px-1 rounded">daemonctl upgrade</code> replaces both{' '}
              <code className="bg-[var(--ae-bg-elevated)] text-[var(--ae-text-primary)] px-1 rounded">aelion-daemon</code> and{' '}
              <code className="bg-[var(--ae-bg-elevated)] text-[var(--ae-text-primary)] px-1 rounded">daemonctl</code> atomically from the signed{' '}
              <code className="bg-[var(--ae-bg-elevated)] text-[var(--ae-text-primary)] px-1 rounded">aelion-daemon</code> release archive and rolls both back if health verification fails.
            </p>
            <DocsCode
              lang="bash"
              code={`# Check for daemon updates
/opt/aelion/bin/daemonctl upgrade --check

# Upgrade both aelion-daemon and daemonctl on the stable channel
sudo /opt/aelion/bin/daemonctl upgrade --channel stable

# Upgrade without restarting the service yet
sudo /opt/aelion/bin/daemonctl upgrade --channel rc --no-restart`}
            />
          </div>
        </DocsCardContent>
      </DocsCard>

      {/* Remote Fleet Updates via Panel UI & API */}
      <DocsCard className="border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)]">
        <DocsCardHeader>
          <div className="flex items-center gap-2">
            <ArrowUpCircle strokeWidth={1.5} className="h-5 w-5 text-[var(--ae-status-live)]" />
            <DocsCardTitle className="text-[var(--ae-text-primary)]">4. Remote Fleet Updates (Panel UI &amp; API)</DocsCardTitle>
          </div>
          <DocsCardDescription>
            Check versions and trigger signed panel and node daemon upgrades directly from Admin → Updates
          </DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent className="space-y-4">
          <p className="text-sm text-[var(--ae-text-secondary)]">
            Superadmins with <code className="bg-[var(--ae-bg-elevated)] text-[var(--ae-text-primary)] px-1 rounded">system.update</code>{' '}
            can orchestrate fleet-wide updates without SSH access. Navigate to{' '}
            <strong className="text-[var(--ae-text-primary)]">Admin → Updates</strong> to view current vs. latest
            versions across the panel and every connected node, dry-run releases, or trigger node
            updates with optional automatic cordon-and-drain (<code className="bg-[var(--ae-bg-elevated)] text-[var(--ae-text-primary)] px-1 rounded">drainFirst: true</code>).
          </p>
          <DocsCode
            lang="bash"
            code={`# Inspect panel and node update availability
curl -H "Authorization: Bearer <TOKEN>" \\
  "https://panel.example.com/api/system/update-status?channel=stable"

# Trigger a panel self-upgrade (supports dryRun: true)
curl -X POST -H "Authorization: Bearer <TOKEN>" -H "Content-Type: application/json" \\
  -d '{"channel":"stable","dryRun":true}' \\
  "https://panel.example.com/api/system/update"

# Trigger a remote daemon upgrade on a node with automatic drain first
curl -X POST -H "Authorization: Bearer <TOKEN>" -H "Content-Type: application/json" \\
  -d '{"channel":"stable","drainFirst":true}' \\
  "https://panel.example.com/api/nodes/<node-id>/update"`}
          />
        </DocsCardContent>
      </DocsCard>

      {/* Official install.sh Script */}
      <DocsCard className="border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)]">
        <DocsCardHeader>
          <DocsCardTitle className="text-[var(--ae-text-primary)]">5. Official Installer &amp; Upgrader Script (install.sh)</DocsCardTitle>
          <DocsCardDescription>
            Automated installation and upgrades on Linux hosts (including Rocky Linux / RHEL with SELinux)
          </DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent className="space-y-4">
          <DocsCode
            lang="bash"
            code={`# Download and inspect the script first
curl -fsSL https://raw.githubusercontent.com/Aelion-Solutions/aelion-cloud/master/scripts/install.sh -o install.sh
chmod +x install.sh

# Upgrade the panel with Ed25519 + SHA256 verification and automatic health-check rollback
sudo ./install.sh --component panel --channel stable --upgrade --pubkey "<RELEASE_PUBLIC_KEY_BASE64>"

# Upgrade a daemon node (updates both aelion-daemon and daemonctl)
sudo ./install.sh --component daemon --channel stable --upgrade --pubkey "<RELEASE_PUBLIC_KEY_BASE64>"

# Upgrade both components on an all-in-one host to a pinned tag
sudo ./install.sh --component all --version v0.8.0 --upgrade --pubkey "<RELEASE_PUBLIC_KEY_BASE64>"`}
          />
          <div className="p-3 rounded-lg bg-[var(--ae-bg-elevated)] border border-[var(--ae-border-subtle)] text-sm text-[var(--ae-text-secondary)]">
            <strong className="text-[var(--ae-text-primary)]">SELinux hosts (Rocky Linux / RHEL / Fedora):</strong>{' '}
            Both the Go upgrader and <code className="bg-[var(--ae-bg-elevated)] text-[var(--ae-text-primary)] px-1 rounded">install.sh</code> run{' '}
            <code className="bg-[var(--ae-bg-elevated)] text-[var(--ae-text-primary)] px-1 rounded">restorecon -F</code> after replacing binaries.
            On first-time setup, register the persistent file context once:
            <div className="mt-2">
              <DocsCode
                lang="bash"
                code={`sudo semanage fcontext -a -t bin_t '/opt/aelion/bin(/.*)?'
sudo restorecon -Rv /opt/aelion/bin`}
              />
            </div>
          </div>
        </DocsCardContent>
      </DocsCard>

      {/* Docker Upgrade & Cosign / Attestation Verification */}
      <DocsCard className="border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)]">
        <DocsCardHeader>
          <div className="flex items-center gap-2">
            <Container strokeWidth={1.5} className="h-5 w-5 text-[var(--ae-text-secondary)]" />
            <DocsCardTitle className="text-[var(--ae-text-primary)]">6. Docker Compose Upgrade &amp; Provenance Verification</DocsCardTitle>
          </div>
          <DocsCardDescription>
            Verify published GHCR image provenance with Sigstore / Cosign or GitHub CLI before pulling
          </DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent className="space-y-4">
          <p className="text-sm text-[var(--ae-text-secondary)]">
            Official images published to{' '}
            <code className="bg-[var(--ae-bg-elevated)] text-[var(--ae-text-primary)] px-1 rounded">ghcr.io/aelion-solutions/aelion-cloud/panel</code> and{' '}
            <code className="bg-[var(--ae-bg-elevated)] text-[var(--ae-text-primary)] px-1 rounded">ghcr.io/aelion-solutions/aelion-cloud/daemon</code> include
            SLSA provenance and SBOM attestations.
          </p>
          <DocsCode
            lang="bash"
            code={`# Verify release archive build provenance (Sigstore / GitHub Attestations)
gh attestation verify aelion-panel-v0.8.0-linux-amd64.tar.gz \
  --owner Aelion-Solutions

# Verify GHCR container image provenance with cosign (Sigstore)
cosign verify-attestation \
  --type slsaprovenance \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com \
  --certificate-identity-regexp '^https://github.com/Aelion-Solutions/aelion-cloud/' \
  ghcr.io/aelion-solutions/aelion-cloud/panel:v0.8.0`}
          />
          <DocsCode
            lang="bash"
            code={`# Pull verified images and recreate containers with minimal downtime
docker compose -f docker/docker-compose.prod.yml pull
docker compose -f docker/docker-compose.prod.yml up -d

# Confirm health after rollout
curl -fsS http://127.0.0.1/api/health
docker compose -f docker/docker-compose.prod.yml ps`}
          />
        </DocsCardContent>
      </DocsCard>

      {/* Manual Rollback */}
      <DocsCard className="bg-[var(--ae-bg-elevated)] border-[var(--ae-border-subtle)]">
        <DocsCardHeader>
          <div className="flex items-center gap-2">
            <RotateCcw strokeWidth={1.5} className="h-5 w-5 text-[var(--ae-text-primary)]" />
            <DocsCardTitle className="text-[var(--ae-text-primary)]">7. Manual Rollback</DocsCardTitle>
          </div>
          <DocsCardDescription>
            Restore the preserved .bak binary and PostgreSQL dump if you ever need to downgrade manually
          </DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent className="space-y-4">
          <div className="flex items-start gap-2 p-3 rounded-lg bg-[var(--ae-bg-elevated)] border border-[var(--ae-border-subtle)] text-sm text-[var(--ae-text-secondary)]">
            <AlertTriangle strokeWidth={1.5} className="h-4 w-4 text-[var(--ae-status-warn)] mt-0.5 shrink-0" />
            <span>
              If an upgrade fails its 15-second post-restart health check, both{' '}
              <code className="bg-[var(--ae-bg-elevated)] text-[var(--ae-text-primary)] px-1 rounded">aelion-panel upgrade</code> and{' '}
              <code className="bg-[var(--ae-bg-elevated)] text-[var(--ae-text-primary)] px-1 rounded">daemonctl upgrade</code> roll back automatically.
              Use the commands below only for manual downgrades after a successful start.
            </span>
          </div>
          <DocsCode
            lang="bash"
            code={`# Restore previous panel binary
sudo systemctl stop aelion-panel
sudo cp -p /opt/aelion/bin/aelion-panel.bak /opt/aelion/bin/aelion-panel
sudo restorecon -F /opt/aelion/bin/aelion-panel 2>/dev/null || true

# (Optional) Restore pre-upgrade PostgreSQL snapshot if schema changed
pg_restore --clean --if-exists --no-owner --dbname="$DATABASE_URL" "$BACKUP_FILE"

sudo systemctl start aelion-panel
curl -fsS http://127.0.0.1/api/health`}
          />
        </DocsCardContent>
      </DocsCard>

      {/* Navigation Footer */}
      <DocsCard className="bg-[var(--ae-bg-elevated)] border-[var(--ae-border-subtle)]">
        <DocsCardContent className="pt-6">
          <div className="flex items-center justify-between">
            <Link href="/docs/deployment" className="flex items-center gap-1 text-[var(--ae-text-secondary)] hover:text-[var(--ae-text-primary)] text-sm">
              <ArrowLeft strokeWidth={1.5} className="h-4 w-4" /> Deployment overview
            </Link>
            <Link href="/docs/deployment/docker" className="text-[var(--ae-text-secondary)] hover:text-[var(--ae-text-primary)] text-sm">
              Docker deployment guide
            </Link>
          </div>
        </DocsCardContent>
      </DocsCard>
    </div>
  )
}
