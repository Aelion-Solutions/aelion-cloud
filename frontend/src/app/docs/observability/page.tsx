import { DocsCard, DocsCardContent, DocsCardDescription, DocsCardHeader, DocsCardTitle, DocsCode } from '@/components/docs'
import { Tag } from '@/ui'
import { Metadata } from 'next'
import Link from 'next/link'
import {
  Activity,
  BarChart3,
  Bell,
  CalendarClock,
  CheckCircle2,
  LineChart,
  Webhook,
} from 'lucide-react'

export const metadata: Metadata = {
  title: 'Observability & Automation - Aelion Cloud',
  description:
    'Configure alerting webhooks, historical fleet metrics, Prometheus scraping, and cron-based scheduled tasks',
}

export default function ObservabilityPage() {
  return (
    <div className="space-y-8">
      <div>
        <div className="flex items-center gap-3 mb-2">
          <Activity strokeWidth={1.5} className="h-8 w-8 text-[var(--ae-text-secondary)]" />
          <h1 className="text-3xl font-medium text-[var(--ae-text-primary)]">Observability &amp; Automation</h1>
        </div>
        <p className="text-[var(--ae-text-secondary)]">
          Alerting webhooks, historical time-series metrics, Prometheus scraping, and cron-based
          fleet automation
        </p>
      </div>

      {/* Alerting & Webhooks */}
      <DocsCard className="border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)]">
        <DocsCardHeader>
          <div className="flex items-center gap-2">
            <Bell strokeWidth={1.5} className="h-5 w-5 text-[var(--ae-status-warn)]" />
            <DocsCardTitle className="text-[var(--ae-text-primary)]">Alerting &amp; Notification Webhooks</DocsCardTitle>
          </div>
          <DocsCardDescription>
            Deliver cluster incidents to Discord, Slack, or custom HMAC-signed HTTP webhooks
          </DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent className="space-y-4">
          <p className="text-sm text-[var(--ae-text-secondary)]">
            Manage channels in <strong className="text-[var(--ae-text-primary)]">Admin → Notifications</strong>{' '}
            or through <code className="bg-[var(--ae-bg-elevated)] text-[var(--ae-text-primary)] px-1 rounded">/api/notifications/channels</code>.
            Each channel supports event filtering, minimum severity (<code className="bg-[var(--ae-bg-elevated)] text-[var(--ae-text-primary)] px-1 rounded">info</code>,{' '}
            <code className="bg-[var(--ae-bg-elevated)] text-[var(--ae-text-primary)] px-1 rounded">warning</code>,{' '}
            <code className="bg-[var(--ae-bg-elevated)] text-[var(--ae-text-primary)] px-1 rounded">critical</code>), per-resource
            cooldowns to suppress alert storms, and a one-click test delivery button.
          </p>
          <div className="grid gap-3 md:grid-cols-3">
            <div className="p-3 rounded-lg bg-[var(--ae-bg-elevated)] border border-[var(--ae-border-subtle)]">
              <div className="flex items-center gap-2 mb-1.5">
                <Webhook strokeWidth={1.5} className="h-4 w-4 text-[var(--ae-status-live)]" />
                <span className="font-medium text-[var(--ae-text-primary)] text-sm">Discord &amp; Slack</span>
              </div>
              <p className="text-xs text-[var(--ae-text-secondary)]">
                Native formatted embeds and block cards for node offline, server crash, group heal
                circuit open, and update alerts.
              </p>
            </div>
            <div className="p-3 rounded-lg bg-[var(--ae-bg-elevated)] border border-[var(--ae-border-subtle)]">
              <div className="flex items-center gap-2 mb-1.5">
                <CheckCircle2 strokeWidth={1.5} className="h-4 w-4 text-[var(--ae-status-live)]" />
                <span className="font-medium text-[var(--ae-text-primary)] text-sm">HMAC Signatures</span>
              </div>
              <p className="text-xs text-[var(--ae-text-secondary)]">
                Generic webhook channels sign JSON payloads with a shared secret so downstream
                receivers can verify authenticity.
              </p>
            </div>
            <div className="p-3 rounded-lg bg-[var(--ae-bg-elevated)] border border-[var(--ae-border-subtle)]">
              <div className="flex items-center gap-2 mb-1.5">
                <Activity strokeWidth={1.5} className="h-4 w-4 text-[var(--ae-text-secondary)]" />
                <span className="font-medium text-[var(--ae-text-primary)] text-sm">Delivery Audit Log</span>
              </div>
              <p className="text-xs text-[var(--ae-text-secondary)]">
                Inspect HTTP status codes, retries, and error payloads at{' '}
                <code className="bg-[var(--ae-bg-elevated)] text-[var(--ae-text-primary)] px-1 rounded">/api/notifications/deliveries</code>.
              </p>
            </div>
          </div>
        </DocsCardContent>
      </DocsCard>

      {/* Historical Metrics & Prometheus */}
      <DocsCard className="border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)]">
        <DocsCardHeader>
          <div className="flex items-center gap-2">
            <LineChart strokeWidth={1.5} className="h-5 w-5 text-[var(--ae-status-live)]" />
            <DocsCardTitle className="text-[var(--ae-text-primary)]">
              Historical Metrics &amp; Prometheus <code className="text-base">/metrics</code>
            </DocsCardTitle>
          </div>
          <DocsCardDescription>
            Built-in PostgreSQL time-series rollups alongside a Prometheus scrape endpoint
          </DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent className="space-y-4">
          <p className="text-sm text-[var(--ae-text-secondary)]">
            The panel records 1-minute samples and automatic hourly rollups across servers, nodes,
            and the entire fleet. Query ranges <code className="bg-[var(--ae-bg-elevated)] text-[var(--ae-text-primary)] px-1 rounded">1h</code>,{' '}
            <code className="bg-[var(--ae-bg-elevated)] text-[var(--ae-text-primary)] px-1 rounded">24h</code>,{' '}
            <code className="bg-[var(--ae-bg-elevated)] text-[var(--ae-text-primary)] px-1 rounded">7d</code>, and{' '}
            <code className="bg-[var(--ae-bg-elevated)] text-[var(--ae-text-primary)] px-1 rounded">30d</code> power the Dashboard
            Fleet Trends card, Server Metrics tab (including Aero TPS/MSPT), and Node Metrics panel.
          </p>

          <div className="grid gap-3 md:grid-cols-3 text-xs">
            <div className="p-3 rounded-lg bg-[var(--ae-bg-elevated)] border border-[var(--ae-border-subtle)]">
              <p className="font-mono text-[var(--ae-text-primary)] mb-1">GET /api/metrics/fleet</p>
              <p className="text-[var(--ae-text-secondary)]">
                Aggregated players, running servers, CPU, memory utilization, and fleet-average TPS/MSPT.
              </p>
            </div>
            <div className="p-3 rounded-lg bg-[var(--ae-bg-elevated)] border border-[var(--ae-border-subtle)]">
              <p className="font-mono text-[var(--ae-text-primary)] mb-1">GET /api/servers/:id/metrics</p>
              <p className="text-[var(--ae-text-secondary)]">
                Per-server CPU, RAM, player count, TPS, and MSPT blended with live stream updates.
              </p>
            </div>
            <div className="p-3 rounded-lg bg-[var(--ae-bg-elevated)] border border-[var(--ae-border-subtle)]">
              <p className="font-mono text-[var(--ae-text-primary)] mb-1">GET /api/nodes/:id/metrics</p>
              <p className="text-[var(--ae-text-secondary)]">
                Per-node host CPU, memory, disk usage, server count, and active player trends.
              </p>
            </div>
          </div>

          <div className="space-y-2">
            <div className="flex items-center gap-2">
              <BarChart3 strokeWidth={1.5} className="h-4 w-4 text-[var(--ae-text-secondary)]" />
              <h3 className="text-sm font-semibold text-[var(--ae-text-primary)]">Prometheus Scrape Example</h3>
            </div>
            <DocsCode
              lang="yaml"
              code={`scrape_configs:
  - job_name: aelion-cloud
    scrape_interval: 30s
    metrics_path: /metrics
    authorization:
      type: Bearer
      credentials: "<METRICS_BEARER_TOKEN_OR_API_KEY>"
    static_configs:
      - targets: ["panel.example.com:443"]`}
            />
          </div>
        </DocsCardContent>
      </DocsCard>

      {/* Scheduled Tasks / Cron */}
      <DocsCard className="border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)]">
        <DocsCardHeader>
          <div className="flex items-center gap-2">
            <CalendarClock strokeWidth={1.5} className="h-5 w-5 text-[var(--ae-text-secondary)]" />
            <DocsCardTitle className="text-[var(--ae-text-primary)]">Scheduled Tasks &amp; Cron Engine</DocsCardTitle>
          </div>
          <DocsCardDescription>
            Timezone-aware recurring jobs targeting individual servers, groups, tags, or the full fleet
          </DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent className="space-y-4">
          <p className="text-sm text-[var(--ae-text-secondary)]">
            Configure schedules in <strong className="text-[var(--ae-text-primary)]">Admin → Schedules</strong>{' '}
            or via <code className="bg-[var(--ae-bg-elevated)] text-[var(--ae-text-primary)] px-1 rounded">/api/schedules</code>.
            Every task uses standard 5-field cron syntax with an explicit IANA timezone (such as{' '}
            <code className="bg-[var(--ae-bg-elevated)] text-[var(--ae-text-primary)] px-1 rounded">UTC</code> or{' '}
            <code className="bg-[var(--ae-bg-elevated)] text-[var(--ae-text-primary)] px-1 rounded">Europe/Berlin</code>), supports
            on-demand manual runs (<code className="bg-[var(--ae-bg-elevated)] text-[var(--ae-text-primary)] px-1 rounded">POST /api/schedules/:id/run</code>),
            and records execution history (<code className="bg-[var(--ae-bg-elevated)] text-[var(--ae-text-primary)] px-1 rounded">GET /api/schedules/:id/runs</code>).
          </p>

          <div className="flex flex-wrap gap-2">
            {[
              'graceful_restart',
              'console_command',
              'snapshot',
              'template_rollout',
              'plugin_update_check',
            ].map((action) => (
              <Tag key={action} tone="neutral" className="font-mono text-xs">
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

          <p className="text-xs text-[var(--ae-text-secondary)]">
            In multi-panel HA deployments, the scheduler loop acquires a Redis leader lease so each
            cron window executes exactly once across all replicas. See{' '}
            <Link href="/docs/architecture" className="text-[var(--ae-text-primary)] underline-offset-2 hover:underline">
              System Architecture
            </Link>{' '}
            for HA lock details.
          </p>
        </DocsCardContent>
      </DocsCard>
    </div>
  )
}
