import { Metadata } from 'next'
import Link from 'next/link'
import { DocsCode } from '@/components/docs'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'
import { Badge } from '@/components/ui/badge'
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
          <ArrowUpCircle className="h-8 w-8 text-muted-foreground" />
          <h1 className="text-3xl font-bold text-foreground">Upgrading Aelion Cloud</h1>
        </div>
        <p className="text-muted-foreground">
          Verified upgrade procedures for bare-metal binaries, the official installer script, and Docker Compose stacks
        </p>
      </div>

      {/* Pre-upgrade PostgreSQL Backup */}
      <Card className="bg-muted/60 border-border">
        <CardHeader>
          <div className="flex items-center gap-2">
            <Database className="h-5 w-5 text-amber-600 dark:text-amber-400" />
            <CardTitle className="text-amber-600 dark:text-amber-400">1. Back Up PostgreSQL Before Upgrading</CardTitle>
          </div>
          <CardDescription>
            Always take a database snapshot before upgrading aelion-panel
          </CardDescription>
        </CardHeader>
        <CardContent className="space-y-4">
          <p className="text-sm text-foreground/90">
            <code className="bg-muted text-foreground px-1 rounded">aelion-panel</code> applies Goose SQL and River queue migrations automatically at startup.
            Binary rollbacks restore the previous executable, but schema migrations are forward-only — keep a fresh{' '}
            <code className="bg-muted text-foreground px-1 rounded">pg_dump</code> archive so you can downgrade cleanly if needed.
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
        </CardContent>
      </Card>

      {/* Release Channels & Cryptographic Verification */}
      <Card className="border-border bg-card">
        <CardHeader>
          <div className="flex items-center gap-2">
            <ShieldCheck className="h-5 w-5 text-emerald-600 dark:text-emerald-400" />
            <CardTitle className="text-foreground">2. Release Channels &amp; Signature Verification</CardTitle>
          </div>
          <CardDescription>How Aelion Cloud verifies release integrity</CardDescription>
        </CardHeader>
        <CardContent className="space-y-4">
          <div className="overflow-x-auto">
            <table className="w-full text-sm">
              <thead>
                <tr className="border-b border-border">
                  <th className="text-left py-2 px-3 text-muted-foreground">Channel</th>
                  <th className="text-left py-2 px-3 text-muted-foreground">Tag Pattern</th>
                  <th className="text-left py-2 px-3 text-muted-foreground">Docker Tag</th>
                  <th className="text-left py-2 px-3 text-muted-foreground">Recommended For</th>
                </tr>
              </thead>
              <tbody>
                <tr className="border-b border-border/60">
                  <td className="py-2 px-3 font-mono text-foreground">stable</td>
                  <td className="py-2 px-3 font-mono text-foreground/90">vX.Y.Z</td>
                  <td className="py-2 px-3 font-mono text-foreground/90">latest / X.Y.Z</td>
                  <td className="py-2 px-3 text-muted-foreground">Production hosts</td>
                </tr>
                <tr className="border-b border-border/60">
                  <td className="py-2 px-3 font-mono text-foreground">rc</td>
                  <td className="py-2 px-3 font-mono text-foreground/90">vX.Y.Z-rc.N</td>
                  <td className="py-2 px-3 font-mono text-foreground/90">rc</td>
                  <td className="py-2 px-3 text-muted-foreground">Staging / pre-release testing</td>
                </tr>
                <tr>
                  <td className="py-2 px-3 font-mono text-foreground">nightly</td>
                  <td className="py-2 px-3 font-mono text-foreground/90">vX.Y.Z-nightly.N</td>
                  <td className="py-2 px-3 font-mono text-foreground/90">nightly</td>
                  <td className="py-2 px-3 text-muted-foreground">Development / early adopters</td>
                </tr>
              </tbody>
            </table>
          </div>

          <ul className="space-y-2 text-sm text-muted-foreground">
            <li className="flex items-start gap-2">
              <CheckCircle2 className="h-4 w-4 text-emerald-600 dark:text-emerald-400 mt-0.5 shrink-0" />
              <span>
                Every release ships <code className="bg-muted text-foreground px-1 rounded">SHA256SUMS</code>, an Ed25519 signature{' '}
                <code className="bg-muted text-foreground px-1 rounded">SHA256SUMS.sig</code>, and GitHub SLSA build provenance attestations.
              </span>
            </li>
            <li className="flex items-start gap-2">
              <CheckCircle2 className="h-4 w-4 text-emerald-600 dark:text-emerald-400 mt-0.5 shrink-0" />
              <span>
                The built-in upgrader fails closed on missing or invalid Ed25519 signatures unless{' '}
                <code className="bg-muted text-foreground px-1 rounded">--allow-unsigned</code> is explicitly passed, and always enforces SHA256 checksums.
              </span>
            </li>
            <li className="flex items-start gap-2">
              <CheckCircle2 className="h-4 w-4 text-emerald-600 dark:text-emerald-400 mt-0.5 shrink-0" />
              <span>
                Administrators with <code className="bg-muted text-foreground px-1 rounded">settings.read</code> can query{' '}
                <code className="bg-muted text-foreground px-1 rounded">GET /api/system/update-status</code> for a read-only, 1-hour cached update check (never auto-mutates).
              </span>
            </li>
          </ul>
        </CardContent>
      </Card>

      {/* Bare-Metal Built-in Self-Upgrade */}
      <Card className="border-border bg-card">
        <CardHeader>
          <div className="flex items-center gap-2">
            <Terminal className="h-5 w-5 text-muted-foreground" />
            <CardTitle className="text-foreground">3. Bare-Metal Upgrade (Built-in CLI)</CardTitle>
          </div>
          <CardDescription>
            Atomic binary replacement with SELinux restorecon and automatic health-check rollback
          </CardDescription>
        </CardHeader>
        <CardContent className="space-y-6">
          <div className="space-y-3">
            <div className="flex items-center gap-2">
              <Badge className="bg-muted text-emerald-600 dark:text-emerald-400 border-border">Panel</Badge>
              <h4 className="font-semibold text-foreground">Upgrading aelion-panel</h4>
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
              <Badge className="bg-muted text-sky-600 dark:text-sky-400 border-border">Daemon</Badge>
              <h4 className="font-semibold text-foreground">Upgrading aelion-daemon &amp; daemonctl</h4>
            </div>
            <p className="text-sm text-muted-foreground">
              <code className="bg-muted text-foreground px-1 rounded">daemonctl upgrade</code> replaces both{' '}
              <code className="bg-muted text-foreground px-1 rounded">aelion-daemon</code> and{' '}
              <code className="bg-muted text-foreground px-1 rounded">daemonctl</code> atomically from the signed{' '}
              <code className="bg-muted text-foreground px-1 rounded">aelion-daemon</code> release archive and rolls both back if health verification fails.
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
        </CardContent>
      </Card>

      {/* Remote Fleet Updates via Panel UI & API */}
      <Card className="border-border bg-card">
        <CardHeader>
          <div className="flex items-center gap-2">
            <ArrowUpCircle className="h-5 w-5 text-emerald-600 dark:text-emerald-400" />
            <CardTitle className="text-foreground">4. Remote Fleet Updates (Panel UI &amp; API)</CardTitle>
          </div>
          <CardDescription>
            Check versions and trigger signed panel and node daemon upgrades directly from Admin → Updates
          </CardDescription>
        </CardHeader>
        <CardContent className="space-y-4">
          <p className="text-sm text-muted-foreground">
            Superadmins with <code className="bg-muted text-foreground px-1 rounded">system.update</code>{' '}
            can orchestrate fleet-wide updates without SSH access. Navigate to{' '}
            <strong className="text-foreground">Admin → Updates</strong> to view current vs. latest
            versions across the panel and every connected node, dry-run releases, or trigger node
            updates with optional automatic cordon-and-drain (<code className="bg-muted text-foreground px-1 rounded">drainFirst: true</code>).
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
        </CardContent>
      </Card>

      {/* Official install.sh Script */}
      <Card className="border-border bg-card">
        <CardHeader>
          <CardTitle className="text-foreground">5. Official Installer &amp; Upgrader Script (install.sh)</CardTitle>
          <CardDescription>
            Automated installation and upgrades on Linux hosts (including Rocky Linux / RHEL with SELinux)
          </CardDescription>
        </CardHeader>
        <CardContent className="space-y-4">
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
          <div className="p-3 rounded-lg bg-muted/50 border border-border text-sm text-muted-foreground">
            <strong className="text-foreground">SELinux hosts (Rocky Linux / RHEL / Fedora):</strong>{' '}
            Both the Go upgrader and <code className="bg-muted text-foreground px-1 rounded">install.sh</code> run{' '}
            <code className="bg-muted text-foreground px-1 rounded">restorecon -F</code> after replacing binaries.
            On first-time setup, register the persistent file context once:
            <div className="mt-2">
              <DocsCode
                lang="bash"
                code={`sudo semanage fcontext -a -t bin_t '/opt/aelion/bin(/.*)?'
sudo restorecon -Rv /opt/aelion/bin`}
              />
            </div>
          </div>
        </CardContent>
      </Card>

      {/* Docker Upgrade & Cosign / Attestation Verification */}
      <Card className="border-border bg-card">
        <CardHeader>
          <div className="flex items-center gap-2">
            <Container className="h-5 w-5 text-muted-foreground" />
            <CardTitle className="text-foreground">6. Docker Compose Upgrade &amp; Provenance Verification</CardTitle>
          </div>
          <CardDescription>
            Verify published GHCR image provenance with Sigstore / Cosign or GitHub CLI before pulling
          </CardDescription>
        </CardHeader>
        <CardContent className="space-y-4">
          <p className="text-sm text-muted-foreground">
            Official images published to{' '}
            <code className="bg-muted text-foreground px-1 rounded">ghcr.io/aelion-solutions/aelion-cloud/panel</code> and{' '}
            <code className="bg-muted text-foreground px-1 rounded">ghcr.io/aelion-solutions/aelion-cloud/daemon</code> include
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
        </CardContent>
      </Card>

      {/* Manual Rollback */}
      <Card className="bg-muted/60 border-border">
        <CardHeader>
          <div className="flex items-center gap-2">
            <RotateCcw className="h-5 w-5 text-foreground/90" />
            <CardTitle className="text-foreground">7. Manual Rollback</CardTitle>
          </div>
          <CardDescription>
            Restore the preserved .bak binary and PostgreSQL dump if you ever need to downgrade manually
          </CardDescription>
        </CardHeader>
        <CardContent className="space-y-4">
          <div className="flex items-start gap-2 p-3 rounded-lg bg-muted/60 border border-border text-sm text-muted-foreground">
            <AlertTriangle className="h-4 w-4 text-amber-600 dark:text-amber-400 mt-0.5 shrink-0" />
            <span>
              If an upgrade fails its 15-second post-restart health check, both{' '}
              <code className="bg-muted text-foreground px-1 rounded">aelion-panel upgrade</code> and{' '}
              <code className="bg-muted text-foreground px-1 rounded">daemonctl upgrade</code> roll back automatically.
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
        </CardContent>
      </Card>

      {/* Navigation Footer */}
      <Card className="bg-muted/60 border-border">
        <CardContent className="pt-6">
          <div className="flex items-center justify-between">
            <Link href="/docs/deployment" className="flex items-center gap-1 text-muted-foreground hover:text-foreground text-sm">
              <ArrowLeft className="h-4 w-4" /> Deployment overview
            </Link>
            <Link href="/docs/deployment/docker" className="text-muted-foreground hover:text-foreground text-sm">
              Docker deployment guide
            </Link>
          </div>
        </CardContent>
      </Card>
    </div>
  )
}
