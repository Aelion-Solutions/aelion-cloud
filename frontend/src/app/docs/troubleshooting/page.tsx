import {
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
import {
  AlertCircle,
  Database,
  HardDrive,
  Network,
  RefreshCw,
  ShieldAlert,
  Terminal,
  Wifi,
} from 'lucide-react'

export const metadata: Metadata = {
  title: 'Troubleshooting - Aelion Cloud',
  description: 'Operator diagnostic playbook for Connect-RPC streams, heal circuit breakers, template drift, daemon auth, memory, and DB/Redis',
}

const QUICK_TRIAGE = [
  { symptom: 'Console drops after 60s', area: 'Reverse proxy', check: 'Raise Nginx grpc_read_timeout / proxy_read_timeout to 3600s and ensure /rpc/ uses grpc_pass (HTTP/2).' },
  { symptom: 'Group stuck in ERROR, stops healing', area: 'Heal circuit breaker', check: '3+ heals in 10 minutes tripped the breaker. Fix crash cause, then click Reset circuit on the group.' },
  { symptom: 'Template shows drifted or sync failed', area: 'Templates', check: 'Check daemon disk space, checksum mismatch logs, and re-run template sync or gradual rollout.' },
  { symptom: 'Daemon fails registration or stays offline', area: 'Node auth', check: 'Verify 1h token expiry, RSA keypair uniqueness, daemon.minVersion, clock sync, and outbound :443.' },
  { symptom: 'Server creation blocked: insufficient memory', area: 'Booked capacity', check: 'Compare booked memory (total - reserved - allocated) vs host MemAvailable; check overallocation flags.' },
  { symptom: 'Panel exits on startup', area: 'DB / Redis / TLS', check: 'Read the panel log. In production it needs DATABASE_URL, REDIS_URL, both JWT secrets, TWO_FACTOR_ENCRYPTION_KEY, and one of TLS_CERT, TRUST_PROXY or DAEMON_RPC_ALLOW_CLEARTEXT.' },
] as const

export default function TroubleshootingPage() {
  return (
    <div className="space-y-8">
      <div>
        <div className="mb-2 flex items-center gap-3">
          <AlertCircle strokeWidth={1.5} className="h-8 w-8 text-[var(--ae-status-warn)]" aria-hidden="true" />
          <h1 className="text-3xl font-medium text-[var(--ae-text-primary)]">Troubleshooting</h1>
        </div>
        <p className="text-[var(--ae-text-secondary)]">
          Diagnostic runbook for stream disconnects, tripped heal circuit breakers, template drift, daemon auth, ports, memory accounting, and database/Redis faults.
        </p>
      </div>

      {/* Rapid Triage Matrix */}
      <DocsCard>
        <DocsCardHeader>
          <DocsCardTitle>Rapid Triage Matrix</DocsCardTitle>
        </DocsCardHeader>
        <DocsCardContent>
          <DocsTable>
            <DocsTableHeader>
              <DocsTableRow>
                <DocsTableHead>Symptom</DocsTableHead>
                <DocsTableHead>Subsystem</DocsTableHead>
                <DocsTableHead>First Action</DocsTableHead>
              </DocsTableRow>
            </DocsTableHeader>
            <DocsTableBody>
              {QUICK_TRIAGE.map((row) => (
                <DocsTableRow key={row.symptom}>
                  <DocsTableCell className="font-medium text-[var(--ae-text-primary)]">{row.symptom}</DocsTableCell>
                  <DocsTableCell><Tag tone="neutral">{row.area}</Tag></DocsTableCell>
                  <DocsTableCell>{row.check}</DocsTableCell>
                </DocsTableRow>
              ))}
            </DocsTableBody>
          </DocsTable>
        </DocsCardContent>
      </DocsCard>

      {/* 1. Console & Connect-RPC Stream Disconnects */}
      <DocsCard>
        <DocsCardHeader>
          <div className="flex items-center gap-2">
            <Wifi strokeWidth={1.5} className="h-5 w-5 text-[var(--ae-status-fault)]" aria-hidden="true" />
            <DocsCardTitle>1. Console Stream and Connect-RPC Disconnects</DocsCardTitle>
          </div>
          <DocsCardDescription>Live console freezes, frequent reconnect banners, or flapping daemon sessions</DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent className="space-y-3 text-sm text-[var(--ae-text-secondary)]">
          <ul className="list-disc space-y-1.5 pl-5">
            <li>
              <strong className="font-medium text-[var(--ae-text-primary)]">HTTP/1.1 proxy downgrade:</strong>{' '}
              Bidirectional Connect-RPC on <code className="text-[var(--ae-text-primary)]">/rpc/</code> requires HTTP/2 upstream.
              Use <code className="text-[var(--ae-text-primary)]">versions h2c</code> in Caddy or <code className="text-[var(--ae-text-primary)]">grpc_pass</code> in Nginx; standard HTTP/1.1 <code className="text-[var(--ae-text-primary)]">proxy_pass</code> breaks streaming RPCs.
            </li>
            <li>
              <strong className="font-medium text-[var(--ae-text-primary)]">60-second idle timeouts:</strong>{' '}
              Nginx defaults <code className="text-[var(--ae-text-primary)]">grpc_read_timeout</code> and <code className="text-[var(--ae-text-primary)]">proxy_read_timeout</code> to 60s. Raise both to <code className="text-[var(--ae-text-primary)]">3600s</code> and set <code className="text-[var(--ae-text-primary)]">proxy_buffering off</code>.
            </li>
            <li>
              <strong className="font-medium text-[var(--ae-text-primary)]">Telemetry queue drops:</strong>{' '}
              If panel logs report <code className="text-[var(--ae-text-primary)]">Daemon telemetry queue full; dropping oldest telemetry event</code>, a server plugin is flooding stdout. Quiet the plugin or raise <code className="text-[var(--ae-text-primary)]">Flush Interval</code> in Remote Config &rarr; Performance.
            </li>
            <li>
              <strong className="font-medium text-[var(--ae-text-primary)]">Redis pub/sub interruption:</strong>{' '}
              Multi-replica panels fan out console events via Redis. Verify Redis latency and connectivity with <code className="text-[var(--ae-text-primary)]">redis-cli ping</code>.
            </li>
          </ul>
        </DocsCardContent>
      </DocsCard>

      {/* 2. Open Crash / Heal Circuit Breakers */}
      <DocsCard>
        <DocsCardHeader>
          <div className="flex items-center gap-2">
            <ShieldAlert strokeWidth={1.5} className="h-5 w-5 text-[var(--ae-status-warn)]" aria-hidden="true" />
            <DocsCardTitle>2. Open Group Crash / Heal Circuit Breakers</DocsCardTitle>
          </div>
          <DocsCardDescription>Auto-scaler halted replacement loops after repeated crashes</DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent className="space-y-3 text-sm text-[var(--ae-text-secondary)]">
          <p>
            To prevent crash-loop storms, a server group&apos;s auto-scaler opens its heal circuit breaker when replacement heals exceed{' '}
            <code className="text-[var(--ae-text-primary)]">healCircuitMaxHeals</code> (default <code className="text-[var(--ae-text-primary)]">3</code>) inside{' '}
            <code className="text-[var(--ae-text-primary)]">healCircuitWindowSec</code> (default <code className="text-[var(--ae-text-primary)]">600s</code>).
            The group status moves to <Tag tone="fault">ERROR</Tag> and logs{' '}
            <code className="text-[var(--ae-text-primary)]">Heal circuit breaker tripped</code>.
          </p>
          <ol className="list-decimal space-y-1.5 pl-5">
            <li>Inspect the latest failed server&apos;s logs (<code className="text-[var(--ae-text-primary)]">logs/latest.log</code> and <code className="text-[var(--ae-text-primary)]">crash-reports/</code>) for bad plugins, incompatible Java version, or missing EULA.</li>
            <li>Fix the broken template or plugin configuration and sync the template to nodes.</li>
            <li>Open the group detail view and click <strong className="font-medium text-[var(--ae-text-primary)]">Reset circuit</strong> (or clear <code className="text-[var(--ae-text-primary)]">healCircuitOpen</code> via the group API) to resume automatic healing and scaling.</li>
          </ol>
        </DocsCardContent>
      </DocsCard>

      {/* 3. Template Drift & Sync Failures */}
      <DocsCard>
        <DocsCardHeader>
          <div className="flex items-center gap-2">
            <RefreshCw strokeWidth={1.5} className="h-5 w-5 text-[var(--ae-text-secondary)]" aria-hidden="true" />
            <DocsCardTitle>3. Template Drift and Sync Failures</DocsCardTitle>
          </div>
          <DocsCardDescription>Checksum mismatches, stale group instances, or interrupted archive transfers</DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent className="space-y-3 text-sm text-[var(--ae-text-secondary)]">
          <ul className="list-disc space-y-1.5 pl-5">
            <li>
              <strong className="font-medium text-[var(--ae-text-primary)]">Checksum mismatch on sync:</strong>{' '}
              The daemon stages archive extractions atomically and verifies the SHA256 manifest before swapping, so a failed sync never corrupts the previous cached template. Check available disk space in <code className="text-[var(--ae-text-primary)]">/var/lib/aelion</code> and proxy body-size/timeout limits on large templates.
            </li>
            <li>
              <strong className="font-medium text-[var(--ae-text-primary)]">Running servers show revision drift:</strong>{' '}
              Updating a template does not forcibly kill running instances. Open the template&apos;s Drift view and trigger a gradual rollout (surges replacements and drains players) or restart standalone servers during a maintenance window.
            </li>
            <li>
              <strong className="font-medium text-[var(--ae-text-primary)]">Node missed a sync while offline:</strong>{' '}
              Once the node reconnects, trigger a manual sync from the template sync status dialog; the panel compares checksums and transfers only out-of-date nodes.
            </li>
          </ul>
        </DocsCardContent>
      </DocsCard>

      {/* 4. Daemon Registration & Auth Failures */}
      <DocsCard>
        <DocsCardHeader>
          <div className="flex items-center gap-2">
            <ShieldAlert strokeWidth={1.5} className="h-5 w-5 text-[var(--ae-text-secondary)]" aria-hidden="true" />
            <DocsCardTitle>4. Daemon Registration and Auth Failures</DocsCardTitle>
          </div>
        </DocsCardHeader>
        <DocsCardContent className="space-y-3 text-sm text-[var(--ae-text-secondary)]">
          <ul className="list-disc space-y-1.5 pl-5">
            <li>
              <strong className="font-medium text-[var(--ae-text-primary)]">Expired or consumed token (<code className="text-[var(--ae-text-primary)]">INVALID_TOKEN</code>):</strong>{' '}
              Registration tokens are single-use and default to 1 hour. Generate a fresh token and re-run <code className="text-[var(--ae-text-primary)]">daemonctl register --force</code>.
            </li>
            <li>
              <strong className="font-medium text-[var(--ae-text-primary)]">Cloned VM fingerprint conflict:</strong>{' '}
              Each node requires a unique RSA keypair. Run <code className="text-[var(--ae-text-primary)]">daemonctl unregister</code> before templating a VM image, or remove <code className="text-[var(--ae-text-primary)]">daemon-credentials.ae</code> and re-register.
            </li>
            <li>
              <strong className="font-medium text-[var(--ae-text-primary)]">Minimum daemon version rejection:</strong>{' '}
              Upgrade outdated nodes with <code className="text-[var(--ae-text-primary)]">sudo /opt/aelion/bin/daemonctl upgrade</code> or adjust <code className="text-[var(--ae-text-primary)]">daemon.minVersion</code> in settings.
            </li>
            <li>
              <strong className="font-medium text-[var(--ae-text-primary)]">SELinux ExecStart denial (status=203/EXEC):</strong>{' '}
              On RHEL/Rocky/Fedora, label binaries with <code className="text-[var(--ae-text-primary)]">sudo semanage fcontext -a -t bin_t &apos;/opt/aelion/bin(/.*)?&apos; &amp;&amp; sudo restorecon -Rv /opt/aelion/bin</code>.
            </li>
          </ul>
        </DocsCardContent>
      </DocsCard>

      {/* 5. Port & Firewall Mismatches */}
      <DocsCard>
        <DocsCardHeader>
          <div className="flex items-center gap-2">
            <Network strokeWidth={1.5} className="h-5 w-5 text-[var(--ae-text-secondary)]" aria-hidden="true" />
            <DocsCardTitle>5. Port and Firewall Mismatches</DocsCardTitle>
          </div>
        </DocsCardHeader>
        <DocsCardContent className="space-y-3 text-sm text-[var(--ae-text-secondary)]">
          <ul className="list-disc space-y-1.5 pl-5">
            <li>
              <strong className="font-medium text-[var(--ae-text-primary)]">Panel refuses to start in production:</strong>{' '}
              <code className="text-[var(--ae-text-primary)]">AELION_ENV=production</code> blocks cleartext startup unless <code className="text-[var(--ae-text-primary)]">TLS_CERT</code>/<code className="text-[var(--ae-text-primary)]">TLS_KEY</code>, <code className="text-[var(--ae-text-primary)]">TRUST_PROXY=true</code>, or <code className="text-[var(--ae-text-primary)]">DAEMON_RPC_ALLOW_CLEARTEXT=true</code> is set.
            </li>
            <li>
              <strong className="font-medium text-[var(--ae-text-primary)]">Game server fails to bind port:</strong>{' '}
              Verify another process is not holding the port (<code className="text-[var(--ae-text-primary)]">ss -tulpn | grep 25565</code>) and leave <code className="text-[var(--ae-text-primary)]">server-ip</code> blank in <code className="text-[var(--ae-text-primary)]">server.properties</code> unless binding a specific NIC.
            </li>
            <li>
              <strong className="font-medium text-[var(--ae-text-primary)]">Players cannot join or SFTP times out:</strong>{' '}
              Confirm inbound TCP rules on the game/proxy port (25565+) and SFTP port (2222 when <code className="text-[var(--ae-text-primary)]">AELION_SFTP_ENABLED=true</code>), and confirm <code className="text-[var(--ae-text-primary)]">AELION_PUBLIC_IP</code> matches the node&apos;s public address.
            </li>
          </ul>
        </DocsCardContent>
      </DocsCard>

      {/* 6. Memory Over-Allocation & MemAvailable */}
      <DocsCard>
        <DocsCardHeader>
          <div className="flex items-center gap-2">
            <HardDrive strokeWidth={1.5} className="h-5 w-5 text-[var(--ae-status-warn)]" aria-hidden="true" />
            <DocsCardTitle>6. Memory Over-Allocation and MemAvailable Mismatches</DocsCardTitle>
          </div>
        </DocsCardHeader>
        <DocsCardContent className="space-y-3 text-sm text-[var(--ae-text-secondary)]">
          <ul className="list-disc space-y-1.5 pl-5">
            <li>
              <strong className="font-medium text-[var(--ae-text-primary)]">Placement fails even when free OS RAM looks high:</strong>{' '}
              Server creation enforces booked capacity (<code className="text-[var(--ae-text-primary)]">totalMemoryMb - reservedMemoryMb - allocatedMemoryMb</code>), not instantaneous RSS. Stopped servers do not consume RAM until started, but allocated ceilings prevent oversubscription unless <code className="text-[var(--ae-text-primary)]">allowMemoryOverallocation</code> is enabled on the node.
            </li>
            <li>
              <strong className="font-medium text-[var(--ae-text-primary)]">Linux MemAvailable vs MemFree:</strong>{' '}
              The daemon reports <code className="text-[var(--ae-text-primary)]">MemAvailable</code> from <code className="text-[var(--ae-text-primary)]">/proc/meminfo</code> so reclaimable page cache is counted as usable. If <code className="text-[var(--ae-text-primary)]">MemAvailable</code> drops sharply below booked headroom, check for non-Aelion host processes or hypervisor memory ballooning.
            </li>
            <li>
              <strong className="font-medium text-[var(--ae-text-primary)]">Linux OOM killer terminates Java (exit code 137):</strong>{' '}
              Reserve 10–15% of host RAM via <code className="text-[var(--ae-text-primary)]">reservedMemoryMb</code> to account for JVM metaspace, direct buffers, native threads, and OS overhead above <code className="text-[var(--ae-text-primary)]">-Xmx</code>. Check <code className="text-[var(--ae-text-primary)]">dmesg -T | grep -i oom</code>.
            </li>
          </ul>
        </DocsCardContent>
      </DocsCard>

      {/* 7. Database & Redis Connectivity */}
      <DocsCard>
        <DocsCardHeader>
          <div className="flex items-center gap-2">
            <Database strokeWidth={1.5} className="h-5 w-5 text-[var(--ae-status-live)]" aria-hidden="true" />
            <DocsCardTitle>7. PostgreSQL and Redis Connectivity</DocsCardTitle>
          </div>
        </DocsCardHeader>
        <DocsCardContent className="space-y-3 text-sm text-[var(--ae-text-secondary)]">
          <ul className="list-disc space-y-1.5 pl-5">
            <li>
              <strong className="font-medium text-[var(--ae-text-primary)]">PostgreSQL connection or migration errors:</strong>{' '}
              Test credentials directly with <code className="text-[var(--ae-text-primary)]">psql &quot;$DATABASE_URL&quot; -c &quot;SELECT 1;&quot;</code>. Verify PostgreSQL is version 14+ and the configured role owns schema migration privileges.
            </li>
            <li>
              <strong className="font-medium text-[var(--ae-text-primary)]">Redis authentication or timeout errors:</strong>{' '}
              Redis is mandatory for sessions, console fan-out, Aero cache, and HA leader leases. Verify <code className="text-[var(--ae-text-primary)]">REDIS_URL</code> password/TLS scheme (<code className="text-[var(--ae-text-primary)]">redis://</code> vs <code className="text-[var(--ae-text-primary)]">rediss://</code>) and confirm <code className="text-[var(--ae-text-primary)]">GET /api/system/health</code> reports healthy database, Redis, and active HA locks.
            </li>
          </ul>
        </DocsCardContent>
      </DocsCard>

      {/* 8. Log Inspection Commands */}
      <DocsCard>
        <DocsCardHeader>
          <div className="flex items-center gap-2">
            <Terminal strokeWidth={1.5} className="h-5 w-5 text-[var(--ae-text-secondary)]" aria-hidden="true" />
            <DocsCardTitle>8. Diagnostic Command Cheat Sheet</DocsCardTitle>
          </div>
        </DocsCardHeader>
        <DocsCardContent>
          <DocsCode
            lang="bash"
            code={`# Panel service, health, and HA leader locks
sudo systemctl status aelion-panel
sudo journalctl -u aelion-panel -n 100 --no-pager
curl -fsS http://127.0.0.1/api/health

# Daemon service, RPC connectivity, and registration state
sudo systemctl status aelion-daemon
sudo journalctl -u aelion-daemon -n 100 --no-pager
/opt/aelion/bin/daemonctl status
/opt/aelion/bin/daemonctl health

# Host memory (MemAvailable), OOM events, and listening sockets
grep -E 'MemTotal|MemAvailable|SwapFree' /proc/meminfo
dmesg -T | grep -i -E 'oom|killed process' | tail -n 20
ss -tulpn | grep -E ':(80|443|2222|2556[0-9])'`}
          />
        </DocsCardContent>
      </DocsCard>
    </div>
  )
}
