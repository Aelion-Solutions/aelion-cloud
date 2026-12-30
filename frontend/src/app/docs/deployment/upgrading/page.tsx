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
  AlertTriangle,
  ArrowLeft,
  ArrowUpCircle,
  Container,
  Database,
  RotateCcw,
  ShieldCheck,
  Terminal,
} from 'lucide-react'

export const metadata: Metadata = {
  title: 'Upgrading - Aelion Cloud',
  description: 'Signed self-updater, fleet remote node upgrades, SELinux restorecon, and rollback runbook',
}

const CHANNELS = [
  { channel: 'stable', tag: 'vX.Y.Z', docker: 'latest / X.Y.Z', target: 'Production hosts' },
  { channel: 'rc', tag: 'vX.Y.Z-rc.N', docker: 'rc', target: 'Staging and pre-release validation' },
  { channel: 'nightly', tag: 'vX.Y.Z-nightly.N', docker: 'nightly', target: 'Development and early testing' },
] as const

export default function UpgradingPage() {
  return (
    <div className="space-y-8">
      <div>
        <div className="mb-2 flex items-center gap-3">
          <ArrowUpCircle strokeWidth={1.5} className="h-8 w-8 text-[var(--ae-text-secondary)]" aria-hidden="true" />
          <h1 className="text-3xl font-medium text-[var(--ae-text-primary)]">Upgrading</h1>
        </div>
        <p className="text-[var(--ae-text-secondary)]">
          Signed binary self-upgrades, fleet remote node rollouts, Docker Compose updates, and rollback steps.
        </p>
      </div>

      {/* Zero-Impact Panel Upgrades */}
      <DocsAlert tone="live">
        <ShieldCheck strokeWidth={1.5} aria-hidden="true" />
        <DocsAlertTitle>Panel-only upgrades do not interrupt running game servers</DocsAlertTitle>
        <DocsAlertDescription>
          Minecraft processes are owned by <code className="text-[var(--ae-text-primary)]">aelion-daemon</code> on each node, not by{' '}
          <code className="text-[var(--ae-text-primary)]">aelion-panel</code>. Upgrading and restarting the panel only pauses web UI/API access for a few seconds;
          connected daemons keep every game server online and automatically reconnect their Connect-RPC sessions once the panel comes back.
          Daemon upgrades restart <code className="text-[var(--ae-text-primary)]">aelion-daemon</code>, so drain nodes first (<code className="text-[var(--ae-text-primary)]">drainFirst: true</code>) when upgrading daemons in production.
        </DocsAlertDescription>
      </DocsAlert>

      <DocsAlert tone="warn">
        <DocsAlertTitle>Nodes report their real memory after 0.8.0-nightly.5</DocsAlertTitle>
        <DocsAlertDescription>
          Older daemons reported a fixed value, usually 8192 MB. After the upgrade, a node whose servers have more memory assigned than the machine
          has keeps them running, but new servers and group members no longer fit on it. Give the servers less memory, or set{' '}
          <code className="text-[var(--ae-text-primary)]">NODE_MEMORY</code> (in MB) for the daemon to keep the old value.
        </DocsAlertDescription>
      </DocsAlert>

      {/* 1. Database Backup */}
      <DocsCard>
        <DocsCardHeader>
          <div className="flex items-center gap-2">
            <Database strokeWidth={1.5} className="h-5 w-5 text-[var(--ae-status-warn)]" aria-hidden="true" />
            <DocsCardTitle>1. Back Up PostgreSQL First</DocsCardTitle>
          </div>
          <DocsCardDescription>Goose SQL and River migrations run automatically at panel startup and are forward-only</DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent className="space-y-4">
          <p className="text-sm text-[var(--ae-text-secondary)]">
            Binary rollback restores the previous executable, not database schema changes. Create and verify a{' '}
            <code className="text-[var(--ae-text-primary)]">pg_dump</code> snapshot before every panel upgrade.
          </p>
          <DocsCode
            lang="bash"
            filename="Bare-metal PostgreSQL snapshot"
            code={`set -a && source /etc/aelion/panel.env && set +a
BACKUP_FILE="/var/backups/aelion-db-$(date +%Y%m%d-%H%M%S).dump"
pg_dump --format=custom --no-owner --file="$BACKUP_FILE" "$DATABASE_URL"
pg_restore --list "$BACKUP_FILE" >/dev/null && echo "Verified: $BACKUP_FILE"`}
          />
          <DocsCode
            lang="bash"
            filename="Docker Compose PostgreSQL snapshot"
            code={`docker compose -f docker/docker-compose.prod.yml exec -T postgres \\
  pg_dump -U aelion -d aelion --format=custom \\
  > "aelion-db-$(date +%Y%m%d-%H%M%S).dump"`}
          />
        </DocsCardContent>
      </DocsCard>

      {/* 2. Release Channels & Verification */}
      <DocsCard>
        <DocsCardHeader>
          <div className="flex items-center gap-2">
            <ShieldCheck strokeWidth={1.5} className="h-5 w-5 text-[var(--ae-status-live)]" aria-hidden="true" />
            <DocsCardTitle>2. Release Channels and Cryptographic Verification</DocsCardTitle>
          </div>
          <DocsCardDescription>Fail-closed Ed25519 signature and SHA256 verification</DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent className="space-y-4">
          <DocsTable>
            <DocsTableHeader>
              <DocsTableRow>
                <DocsTableHead>Channel</DocsTableHead>
                <DocsTableHead>Git Tag Pattern</DocsTableHead>
                <DocsTableHead>Docker Tag</DocsTableHead>
                <DocsTableHead>Intended Use</DocsTableHead>
              </DocsTableRow>
            </DocsTableHeader>
            <DocsTableBody>
              {CHANNELS.map((row) => (
                <DocsTableRow key={row.channel}>
                  <DocsTableCell className="font-mono text-xs text-[var(--ae-text-primary)]">{row.channel}</DocsTableCell>
                  <DocsTableCell className="font-mono text-xs">{row.tag}</DocsTableCell>
                  <DocsTableCell className="font-mono text-xs">{row.docker}</DocsTableCell>
                  <DocsTableCell>{row.target}</DocsTableCell>
                </DocsTableRow>
              ))}
            </DocsTableBody>
          </DocsTable>

          <ul className="list-disc space-y-1.5 pl-5 text-sm text-[var(--ae-text-secondary)]">
            <li>
              Every release publishes <code className="text-[var(--ae-text-primary)]">SHA256SUMS</code>, an Ed25519 signature{' '}
              <code className="text-[var(--ae-text-primary)]">SHA256SUMS.sig</code>, and GitHub SLSA provenance attestations.
            </li>
            <li>
              The built-in updater verifies the Ed25519 signature with its compiled-in public key and validates the archive SHA256 before staging any binary.
              Missing or invalid signatures abort immediately unless <code className="text-[var(--ae-text-primary)]">--allow-unsigned</code> is explicitly supplied (SHA256 remains mandatory).
            </li>
            <li>
              <code className="text-[var(--ae-text-primary)]">GET /api/system/update-status</code> (requires <code className="text-[var(--ae-text-primary)]">settings.read</code>) returns a 1-hour cached version matrix for the panel and every registered node without mutating hosts.
            </li>
          </ul>
        </DocsCardContent>
      </DocsCard>

      {/* 3. Built-in Signed Self-Updater */}
      <DocsCard>
        <DocsCardHeader>
          <div className="flex items-center gap-2">
            <Terminal strokeWidth={1.5} className="h-5 w-5 text-[var(--ae-text-secondary)]" aria-hidden="true" />
            <DocsCardTitle>3. Built-In Signed Self-Updater (Bare Metal)</DocsCardTitle>
          </div>
          <DocsCardDescription>Atomic binary swap, .bak retention, restorecon, and 15-second health-check rollback</DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent className="space-y-5">
          <div className="space-y-2">
            <div className="flex items-center gap-2">
              <Tag tone="live">Panel</Tag>
              <span className="font-medium text-[var(--ae-text-primary)]">aelion-panel upgrade</span>
            </div>
            <DocsCode
              lang="bash"
              code={`# Check for a newer release without modifying disk
/opt/aelion/bin/aelion-panel upgrade --check

# Download and verify Ed25519 signature + SHA256 only
sudo /opt/aelion/bin/aelion-panel upgrade --channel nightly --dry-run

# Atomic upgrade: backup .bak, restorecon -F, restart systemd, poll /api/health (15s timeout)
sudo /opt/aelion/bin/aelion-panel upgrade --channel nightly

# Pin a specific version or override the local health probe URL
sudo /opt/aelion/bin/aelion-panel upgrade --version v0.8.0-nightly.4 --health-url http://127.0.0.1:8080/api/health`}
            />
          </div>

          <div className="space-y-2">
            <div className="flex items-center gap-2">
              <Tag tone="active">Daemon</Tag>
              <span className="font-medium text-[var(--ae-text-primary)]">daemonctl upgrade</span>
            </div>
            <p className="text-sm text-[var(--ae-text-secondary)]">
              Replaces both <code className="text-[var(--ae-text-primary)]">aelion-daemon</code> and{' '}
              <code className="text-[var(--ae-text-primary)]">daemonctl</code> atomically from the signed daemon archive. If the post-restart health probe fails, both binaries roll back together.
            </p>
            <DocsCode
              lang="bash"
              code={`# Check for daemon updates
/opt/aelion/bin/daemonctl upgrade --check

# Upgrade both binaries and restart aelion-daemon
sudo /opt/aelion/bin/daemonctl upgrade --channel nightly

# Stage binaries without restarting the service yet
sudo /opt/aelion/bin/daemonctl upgrade --channel rc --no-restart`}
            />
          </div>
        </DocsCardContent>
      </DocsCard>

      {/* 4. Fleet Remote Node Updater */}
      <DocsCard>
        <DocsCardHeader>
          <div className="flex items-center gap-2">
            <ArrowUpCircle strokeWidth={1.5} className="h-5 w-5 text-[var(--ae-status-live)]" aria-hidden="true" />
            <DocsCardTitle>4. Fleet Remote Updates (UI and API)</DocsCardTitle>
          </div>
          <DocsCardDescription>Orchestrate panel and node daemon upgrades from Administration &rarr; Updates</DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent className="space-y-4">
          <p className="text-sm text-[var(--ae-text-secondary)]">
            Users with <code className="text-[var(--ae-text-primary)]">system.update</code> permission can trigger signed upgrades without SSH.
            When <code className="text-[var(--ae-text-primary)]">drainFirst: true</code> is passed on a node update, the panel cordons the node,
            evacuates group-managed servers onto healthy peers, dispatches the signed daemon upgrade over Connect-RPC, and automatically undrains the node once the daemon reconnects on the new version (up to 5 minutes).
            If group servers cannot be moved, for example because no other node has room, the node is not updated and they keep running.
          </p>
          <p className="text-sm text-[var(--ae-text-secondary)]">
            Custom server software that prints no startup message counts as started once it answers a status ping on its port, so keep{' '}
            <code className="text-[var(--ae-text-primary)]">enable-status</code> on. Nodes on an older daemon version cannot detect this.
            Update them without <code className="text-[var(--ae-text-primary)]">drainFirst</code> if they run such servers in groups.
          </p>
          <DocsCode
            lang="bash"
            code={`# Inspect panel and per-node daemon versions
curl -H "Authorization: Bearer <TOKEN>" \\
  "https://panel.example.com/api/system/update-status?channel=nightly"

# Dry-run or apply panel self-upgrade (defers systemd restart 500ms so response completes)
curl -X POST -H "Authorization: Bearer <TOKEN>" -H "Content-Type: application/json" \\
  -d '{"channel":"nightly","dryRun":true}' \\
  "https://panel.example.com/api/system/update"

# Trigger remote daemon upgrade with automatic drain and post-reconnect undrain
curl -X POST -H "Authorization: Bearer <TOKEN>" -H "Content-Type: application/json" \\
  -d '{"channel":"nightly","drainFirst":true}' \\
  "https://panel.example.com/api/nodes/<node-id>/update"`}
          />
        </DocsCardContent>
      </DocsCard>

      {/* 5. install.sh & SELinux */}
      <DocsCard>
        <DocsCardHeader>
          <DocsCardTitle>5. Installer Script and SELinux (RHEL / Rocky / Fedora)</DocsCardTitle>
          <DocsCardDescription>Scripted upgrades and mandatory SELinux bin_t context labeling</DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent className="space-y-4">
          <DocsCode
            lang="bash"
            code={`# Upgrade panel, daemon, or both via scripts/install.sh
sudo ./install.sh --component panel --channel nightly --upgrade
sudo ./install.sh --component daemon --channel nightly --upgrade
sudo ./install.sh --component all --version v0.8.0-nightly.4 --upgrade`}
          />

          <DocsAlert tone="warn">
            <AlertTriangle strokeWidth={1.5} aria-hidden="true" />
            <DocsAlertTitle>SELinux enforcing hosts (RHEL, Rocky Linux, AlmaLinux, Fedora)</DocsAlertTitle>
            <DocsAlertDescription className="space-y-2">
              <p>
                systemd cannot execute binaries under <code className="text-[var(--ae-text-primary)]">/opt/aelion/bin</code> if they inherit{' '}
                <code className="text-[var(--ae-text-primary)]">usr_t</code> or <code className="text-[var(--ae-text-primary)]">var_t</code> instead of{' '}
                <code className="text-[var(--ae-text-primary)]">bin_t</code>. Register the persistent file context once on initial setup; both the Go updater and{' '}
                <code className="text-[var(--ae-text-primary)]">install.sh</code> automatically invoke{' '}
                <code className="text-[var(--ae-text-primary)]">restorecon -F</code> after every binary swap.
              </p>
              <DocsCode
                lang="bash"
                code={`sudo semanage fcontext -a -t bin_t '/opt/aelion/bin(/.*)?'
sudo restorecon -Rv /opt/aelion/bin`}
              />
            </DocsAlertDescription>
          </DocsAlert>
        </DocsCardContent>
      </DocsCard>

      {/* 6. Docker Compose & Provenance */}
      <DocsCard>
        <DocsCardHeader>
          <div className="flex items-center gap-2">
            <Container strokeWidth={1.5} className="h-5 w-5 text-[var(--ae-text-secondary)]" aria-hidden="true" />
            <DocsCardTitle>6. Docker Compose Upgrades and Attestation Verification</DocsCardTitle>
          </div>
        </DocsCardHeader>
        <DocsCardContent className="space-y-4">
          <p className="text-sm text-[var(--ae-text-secondary)]">
            The compose files now stop with an error if <code className="text-[var(--ae-text-primary)]">TWO_FACTOR_ENCRYPTION_KEY</code> is missing in{' '}
            the <code className="text-[var(--ae-text-primary)]">.env</code> next to them. If you already set this key somewhere else, for example in an override file, copy the same value.
            A new value breaks existing two-factor logins. Only if you never had one, add a new key:
          </p>
          <DocsCode
            lang="bash"
            code={`printf '\\nTWO_FACTOR_ENCRYPTION_KEY=%s\\n' "$(openssl rand -hex 32)" >> docker/.env`}
          />
          <DocsCode
            lang="bash"
            code={`# Verify release archive SLSA attestation with GitHub CLI
gh attestation verify aelion-panel-v0.8.0-linux-amd64.tar.gz --owner Aelion-Solutions

# Verify GHCR image SLSA provenance with cosign
cosign verify-attestation \\
  --type slsaprovenance \\
  --certificate-oidc-issuer https://token.actions.githubusercontent.com \\
  --certificate-identity-regexp '^https://github.com/Aelion-Solutions/aelion-cloud/' \\
  ghcr.io/aelion-solutions/aelion-cloud/panel:v0.8.0

# Pull updated images and recreate services
docker compose -f docker/docker-compose.prod.yml pull
docker compose -f docker/docker-compose.prod.yml up -d
curl -fsS http://127.0.0.1/api/health`}
          />
        </DocsCardContent>
      </DocsCard>

      {/* 7. Manual Rollback */}
      <DocsCard className="bg-[var(--ae-bg-elevated)]">
        <DocsCardHeader>
          <div className="flex items-center gap-2">
            <RotateCcw strokeWidth={1.5} className="h-5 w-5 text-[var(--ae-text-primary)]" aria-hidden="true" />
            <DocsCardTitle>7. Manual Rollback</DocsCardTitle>
          </div>
          <DocsCardDescription>Only needed for downgrades after an upgrade already passed its startup health check</DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent className="space-y-4">
          <DocsCode
            lang="bash"
            code={`sudo systemctl stop aelion-panel
sudo cp -p /opt/aelion/bin/aelion-panel.bak /opt/aelion/bin/aelion-panel
sudo restorecon -F /opt/aelion/bin/aelion-panel 2>/dev/null || true

# Restore pre-upgrade PostgreSQL snapshot if schema migrations ran
pg_restore --clean --if-exists --no-owner --dbname="$DATABASE_URL" "$BACKUP_FILE"

sudo systemctl start aelion-panel
curl -fsS http://127.0.0.1/api/health`}
          />
        </DocsCardContent>
      </DocsCard>

      {/* Navigation Footer */}
      <DocsCard className="bg-[var(--ae-bg-elevated)]">
        <DocsCardContent className="pt-5">
          <div className="flex items-center justify-between text-sm">
            <Link
              href="/docs/deployment"
              className="inline-flex items-center gap-1 text-[var(--ae-text-secondary)] transition-[color] duration-[var(--ae-duration-fast)] ease-[var(--ae-ease)] hover:text-[var(--ae-text-primary)]"
            >
              <ArrowLeft strokeWidth={1.5} className="h-4 w-4" aria-hidden="true" /> Deployment overview
            </Link>
            <Link
              href="/docs/deployment/docker"
              className="text-[var(--ae-text-secondary)] transition-[color] duration-[var(--ae-duration-fast)] ease-[var(--ae-ease)] hover:text-[var(--ae-text-primary)]"
            >
              Docker deployment
            </Link>
          </div>
        </DocsCardContent>
      </DocsCard>
    </div>
  )
}
