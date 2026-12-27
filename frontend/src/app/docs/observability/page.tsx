import {
  DocsCard,
  DocsCardContent,
  DocsCardDescription,
  DocsCardHeader,
  DocsCardTitle,
  DocsCode,
} from '@/components/docs'
import { Tag } from '@/ui'
import { Metadata } from 'next'
import Link from 'next/link'
import {
  Activity,
  AlertTriangle,
  BarChart3,
  Bell,
  CalendarClock,
  CheckCircle2,
  HeartPulse,
  LineChart,
  Lock,
  Webhook,
} from 'lucide-react'

export const metadata: Metadata = {
  title: 'Observability & Automation - Aelion Cloud',
  description:
    'Monitor fleet telemetry, VigilStrip alerts, Prometheus /metrics, HA leader locks, webhooks, and scheduled cron tasks',
}

const HA_LOCKS = [
  'Auto-scaler',
  'Reconciliation',
  'Schedules',
  'Plugin updates',
  'Metrics collector',
  'Backup scheduler',
  'Log pruner',
] as const

export default function ObservabilityPage() {
  return (
    <div className="space-y-8">
      <div>
        <div className="mb-2 flex items-center gap-3">
          <Activity strokeWidth={1.5} aria-hidden="true" className="h-8 w-8 text-[var(--ae-text-secondary)]" />
          <h1 className="text-3xl font-medium text-[var(--ae-text-primary)]">Observability &amp; Automation</h1>
        </div>
        <p className="text-[var(--ae-text-secondary)]">
          Track historical fleet telemetry, surface live incidents, scrape Prometheus metrics, inspect HA locks, and run cron schedules.
        </p>
      </div>

      <DocsCard>
        <DocsCardHeader>
          <DocsCardTitle className="flex items-center gap-2">
            <LineChart strokeWidth={1.5} aria-hidden="true" className="h-5 w-5 text-[var(--ae-status-live)]" />
            Historical fleet telemetry
          </DocsCardTitle>
          <DocsCardDescription>
            Built-in PostgreSQL time-series rollups on Overview, Server Metrics, and Node Metrics
          </DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent className="space-y-4">
          <p>
            The panel stores 1-minute samples and automatic hourly rollups across servers, nodes, and the full
            fleet. On the <strong className="font-medium text-[var(--ae-text-primary)]">Overview</strong> dashboard,
            the <strong className="font-medium text-[var(--ae-text-primary)]">Fleet telemetry</strong> stage switches
            between three views across{' '}
            <code className="rounded bg-[var(--ae-bg-elevated)] px-1 text-[var(--ae-text-primary)]">1h</code>,{' '}
            <code className="rounded bg-[var(--ae-bg-elevated)] px-1 text-[var(--ae-text-primary)]">24h</code>,{' '}
            <code className="rounded bg-[var(--ae-bg-elevated)] px-1 text-[var(--ae-text-primary)]">7d</code>, and{' '}
            <code className="rounded bg-[var(--ae-bg-elevated)] px-1 text-[var(--ae-text-primary)]">30d</code> windows:
          </p>
          <div className="grid gap-3 md:grid-cols-3">
            {[
              {
                title: 'Players & servers',
                desc: 'Active players vs running servers, peak player count, and baseline delta.',
              },
              {
                title: 'Memory & CPU',
                desc: 'Fleet memory utilization (percentage or GiB) alongside average and total CPU load.',
              },
              {
                title: 'TPS & MSPT',
                desc: 'Fleet-average TPS and millisecond-per-tick trends reported by Aelion Aero.',
              },
            ].map((item) => (
              <div
                key={item.title}
                className="rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-elevated)] p-3.5"
              >
                <p className="mb-1 font-medium text-[var(--ae-text-primary)]">{item.title}</p>
                <p className="text-sm text-[var(--ae-text-secondary)]">{item.desc}</p>
              </div>
            ))}
          </div>

          <div className="grid gap-3 text-xs md:grid-cols-3">
            {[
              ['GET /api/metrics/fleet', 'Aggregated players, running servers, CPU, memory, and average TPS/MSPT.'],
              ['GET /api/servers/:id/metrics', 'Per-server CPU, RAM, player count, TPS, and MSPT blended with live stream points.'],
              ['GET /api/nodes/:id/metrics', 'Per-node host CPU, memory, disk usage, server count, and active players.'],
            ].map(([route, desc]) => (
              <div
                key={route}
                className="rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-elevated)] p-3"
              >
                <p className="mb-1 font-mono text-[var(--ae-text-primary)]">{route}</p>
                <p className="text-[var(--ae-text-secondary)]">{desc}</p>
              </div>
            ))}
          </div>
        </DocsCardContent>
      </DocsCard>

      <DocsCard>
        <DocsCardHeader>
          <DocsCardTitle className="flex items-center gap-2">
            <AlertTriangle strokeWidth={1.5} aria-hidden="true" className="h-5 w-5 text-[var(--ae-status-warn)]" />
            Dashboard incident strip (VigilStrip)
          </DocsCardTitle>
          <DocsCardDescription>Live fault and warning summary at the top of Overview</DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent className="space-y-3">
          <p>
            <code className="rounded bg-[var(--ae-bg-elevated)] px-1 text-[var(--ae-text-primary)]">VigilStrip</code>{' '}
            stays quiet when the cluster is healthy and expands automatically whenever something needs attention:
          </p>
          <ul className="list-disc space-y-1.5 pl-5">
            <li>Crashed or errored servers with a direct <strong className="font-medium text-[var(--ae-text-primary)]">Inspect</strong> link.</li>
            <li>Offline, draining, maintenance, or locked daemon nodes.</li>
            <li>Tripped auto-scaler heal circuit breakers with one-click <strong className="font-medium text-[var(--ae-text-primary)]">Reset circuit</strong>.</li>
            <li>Active template rollouts, plugin JAR drift across servers, failed background jobs, and high memory or disk thresholds.</li>
          </ul>
        </DocsCardContent>
      </DocsCard>

      <DocsCard>
        <DocsCardHeader>
          <DocsCardTitle className="flex items-center gap-2">
            <BarChart3 strokeWidth={1.5} aria-hidden="true" className="h-5 w-5 text-[var(--ae-text-secondary)]" />
            Prometheus <code className="font-mono text-base">/metrics</code> endpoint
          </DocsCardTitle>
          <DocsCardDescription>Scrape live cluster metrics into Prometheus and Grafana</DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent className="space-y-3">
          <p>
            Enable the scrape endpoint by setting{' '}
            <code className="rounded bg-[var(--ae-bg-elevated)] px-1 text-[var(--ae-text-primary)]">
              METRICS_PROMETHEUS_ENABLED=true
            </code>
            . Authenticate scrapers using either a static{' '}
            <code className="rounded bg-[var(--ae-bg-elevated)] px-1 text-[var(--ae-text-primary)]">METRICS_TOKEN</code>{' '}
            bearer secret, or a scoped API key with the{' '}
            <code className="rounded bg-[var(--ae-bg-elevated)] px-1 text-[var(--ae-text-primary)]">
              system.metrics.read
            </code>{' '}
            permission (sent via <code className="rounded bg-[var(--ae-bg-elevated)] px-1 text-[var(--ae-text-primary)]">Authorization: Bearer ael_...</code> or{' '}
            <code className="rounded bg-[var(--ae-bg-elevated)] px-1 text-[var(--ae-text-primary)]">X-API-Key</code>).
          </p>
          <DocsCode
            lang="yaml"
            code={`scrape_configs:
  - job_name: aelion-cloud
    scrape_interval: 30s
    metrics_path: /metrics
    authorization:
      type: Bearer
      credentials: "<METRICS_TOKEN_OR_API_KEY>"
    static_configs:
      - targets: ["panel.example.com:443"]`}
          />
        </DocsCardContent>
      </DocsCard>

      <DocsCard>
        <DocsCardHeader>
          <DocsCardTitle className="flex items-center gap-2">
            <HeartPulse strokeWidth={1.5} aria-hidden="true" className="h-5 w-5 text-[var(--ae-text-secondary)]" />
            Administration health &amp; HA leader locks
          </DocsCardTitle>
          <DocsCardDescription>Inspect panel status, client errors, and Redis lease ownership</DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent className="space-y-4">
          <div className="grid gap-4 md:grid-cols-2">
            <div className="rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-elevated)] p-4">
              <h3 className="mb-1.5 font-medium text-[var(--ae-text-primary)]">
                Administration → Cluster → Overview
              </h3>
              <p className="text-sm text-[var(--ae-text-secondary)]">
                Shows backend uptime, host hardware, network interfaces, system and Go heap memory, PostgreSQL
                latency, and the <strong className="font-medium text-[var(--ae-text-primary)]">High availability and leader locks</strong> card.
              </p>
            </div>
            <div className="rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-elevated)] p-4">
              <h3 className="mb-1.5 font-medium text-[var(--ae-text-primary)]">
                Administration → Cluster → Health
              </h3>
              <p className="text-sm text-[var(--ae-text-secondary)]">
                Tracks browser client health score, 4xx and 5xx HTTP status breakdowns, top failing API
                endpoints, recent error events, and retention cleanup (7d, 30d, or 90d).
              </p>
            </div>
          </div>

          <div className="space-y-2">
            <p className="flex items-center gap-1.5 text-sm font-medium text-[var(--ae-text-primary)]">
              <Lock strokeWidth={1.5} aria-hidden="true" className="h-4 w-4 text-[var(--ae-status-live)]" />
              Singleton background loops coordinated by Redis leader locks
            </p>
            <div className="flex flex-wrap gap-1.5">
              {HA_LOCKS.map((lock) => (
                <Tag key={lock} tone="neutral">
                  {lock}
                </Tag>
              ))}
            </div>
            <p className="text-xs text-[var(--ae-text-muted)]">
              In single-node mode the lone panel owns every loop locally. With shared Redis in multi-panel HA,
              each lease runs on exactly one replica at a time.
            </p>
          </div>
        </DocsCardContent>
      </DocsCard>

      <DocsCard>
        <DocsCardHeader>
          <DocsCardTitle className="flex items-center gap-2">
            <Bell strokeWidth={1.5} aria-hidden="true" className="h-5 w-5 text-[var(--ae-status-warn)]" />
            Alerting &amp; notification webhooks
          </DocsCardTitle>
          <DocsCardDescription>
            Configure under Administration → Operations → Notifications
          </DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent className="space-y-4">
          <p>
            Route cluster events to Discord, Slack, or custom HTTP receivers via{' '}
            <strong className="font-medium text-[var(--ae-text-primary)]">
              Administration → Operations → Notifications
            </strong>{' '}
            or <code className="rounded bg-[var(--ae-bg-elevated)] px-1 text-[var(--ae-text-primary)]">/api/notifications/channels</code>.
            Each channel supports event filtering, minimum severity (<code className="rounded bg-[var(--ae-bg-elevated)] px-1 text-[var(--ae-text-primary)]">info</code>,{' '}
            <code className="rounded bg-[var(--ae-bg-elevated)] px-1 text-[var(--ae-text-primary)]">warning</code>,{' '}
            <code className="rounded bg-[var(--ae-bg-elevated)] px-1 text-[var(--ae-text-primary)]">critical</code>),
            per-resource cooldowns, and one-click test deliveries.
          </p>
          <div className="grid gap-3 md:grid-cols-3">
            {[
              {
                icon: Webhook,
                title: 'Discord & Slack',
                desc: 'Formatted embeds and cards for node disconnects, server crashes, circuit trips, and updates.',
              },
              {
                icon: CheckCircle2,
                title: 'HMAC signatures',
                desc: 'Generic HTTP webhooks sign JSON payloads with your shared secret so receivers can verify origin.',
              },
              {
                icon: Activity,
                title: 'Delivery log',
                desc: 'Inspect HTTP status codes, retry attempts, and error responses at /api/notifications/deliveries.',
              },
            ].map((item) => (
              <div
                key={item.title}
                className="rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-elevated)] p-3.5"
              >
                <div className="mb-1 flex items-center gap-2">
                  <item.icon
                    strokeWidth={1.5}
                    aria-hidden="true"
                    className="h-4 w-4 text-[var(--ae-status-live)]"
                  />
                  <span className="text-sm font-medium text-[var(--ae-text-primary)]">{item.title}</span>
                </div>
                <p className="text-xs text-[var(--ae-text-secondary)]">{item.desc}</p>
              </div>
            ))}
          </div>
        </DocsCardContent>
      </DocsCard>

      <DocsCard>
        <DocsCardHeader>
          <DocsCardTitle className="flex items-center gap-2">
            <CalendarClock strokeWidth={1.5} aria-hidden="true" className="h-5 w-5 text-[var(--ae-text-secondary)]" />
            Scheduled tasks &amp; cron engine
          </DocsCardTitle>
          <DocsCardDescription>
            Timezone-aware automation under Administration → Operations → Schedules
          </DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent className="space-y-4">
          <p>
            Define recurring 5-field cron tasks targeting a single server, a server group, tagged resources, or
            the entire fleet with an explicit IANA timezone (such as{' '}
            <code className="rounded bg-[var(--ae-bg-elevated)] px-1 text-[var(--ae-text-primary)]">UTC</code> or{' '}
            <code className="rounded bg-[var(--ae-bg-elevated)] px-1 text-[var(--ae-text-primary)]">Europe/Berlin</code>).
            Trigger ad-hoc runs with <code className="rounded bg-[var(--ae-bg-elevated)] px-1 text-[var(--ae-text-primary)]">POST /api/schedules/:id/run</code>{' '}
            and review run history at <code className="rounded bg-[var(--ae-bg-elevated)] px-1 text-[var(--ae-text-primary)]">GET /api/schedules/:id/runs</code>.
          </p>

          <div className="flex flex-wrap gap-2">
            {[
              'graceful_restart',
              'console_command',
              'snapshot',
              'template_rollout',
              'plugin_update_check',
            ].map((action) => (
              <Tag key={action} tone="mono">
                {action}
              </Tag>
            ))}
          </div>

          <DocsCode
            lang="json"
            code={`{
  "name": "Nightly Lobby Graceful Restart",
  "cronExpr": "0 4 * * *",
  "timezone": "UTC",
  "targetType": "group",
  "targetId": "<group-id>",
  "action": "graceful_restart",
  "payload": { "countdownSeconds": 30, "message": "Scheduled restart in 30s" },
  "enabled": true
}`}
          />

          <p className="text-xs text-[var(--ae-text-muted)]">
            See{' '}
            <Link
              href="/docs/architecture"
              className="text-[var(--ae-text-primary)] underline underline-offset-2"
            >
              System Architecture
            </Link>{' '}
            for details on how panel replicas coordinate background tasks.
          </p>
        </DocsCardContent>
      </DocsCard>
    </div>
  )
}
