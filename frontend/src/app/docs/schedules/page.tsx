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
import type { Metadata } from 'next'
import Link from 'next/link'
import {
  Bell,
  CalendarClock,
  Lock,
  Play,
  ShieldCheck,
  Webhook,
} from 'lucide-react'

export const metadata: Metadata = {
  title: 'Schedules & Alerting Notifications - Aelion Cloud',
  description:
    'Automate timezone-aware cron restarts, commands, snapshots, and rollouts with HA leader locking, and route cluster incidents to Discord, Slack, or HMAC-signed HTTP webhooks.',
}

const SCHEDULE_API_EXAMPLE = `# Create a nightly graceful restart for a server group at 04:00 Europe/Berlin
curl -X POST "https://panel.example.com/api/schedules" \\
  -H "X-API-Key: <your-api-key>" \\
  -H "Content-Type: application/json" \\
  -d '{
    "name": "Nightly Lobby Restart",
    "cronExpr": "0 4 * * *",
    "timezone": "Europe/Berlin",
    "targetType": "group",
    "targetId": "<group-id>",
    "action": "graceful_restart",
    "payload": {
      "countdownSeconds": 30,
      "message": "Scheduled maintenance restart in 30 seconds"
    },
    "enabled": true
  }'

# Run a schedule immediately and inspect recent execution history
curl -X POST -H "X-API-Key: <your-api-key>" \\
  "https://panel.example.com/api/schedules/<schedule-id>/run"
curl -H "X-API-Key: <your-api-key>" \\
  "https://panel.example.com/api/schedules/<schedule-id>/runs?limit=25"`

const WEBHOOK_CHANNEL_EXAMPLE = `# Register an HMAC-signed generic webhook channel and send a test alert
curl -X POST "https://panel.example.com/api/notifications/channels" \\
  -H "X-API-Key: <your-api-key>" \\
  -H "Content-Type: application/json" \\
  -d '{
    "name": "Pager Bridge",
    "type": "webhook",
    "url": "https://alerts.example.com/aelion",
    "secret": "<shared-hmac-secret>",
    "events": ["node.offline", "server.crashed", "server.crash_loop_open", "backup.failed"],
    "minSeverity": "warning",
    "cooldownSec": 60,
    "enabled": true
  }'

curl -X POST -H "X-API-Key: <your-api-key>" \\
  "https://panel.example.com/api/notifications/channels/<channel-id>/test"`

const SCHEDULE_ACTIONS = [
  {
    action: 'graceful_restart',
    desc: 'Broadcasts a countdown warning, optionally transfers players to transferGroupId, then restarts matching servers.',
  },
  {
    action: 'console_command',
    desc: 'Executes a Minecraft console command (for example save-all or say) on every targeted running server.',
  },
  {
    action: 'snapshot',
    desc: 'Creates a server backup snapshot with an optional description label.',
  },
  {
    action: 'template_rollout',
    desc: 'Triggers a gradual or full template rollout on targeted server groups.',
  },
  {
    action: 'plugin_update_check',
    desc: 'Checks configured plugin sources for newer releases and optionally prefetches updates (autoPrefetch).',
  },
] as const

const ALERT_EVENT_GROUPS = [
  {
    group: 'Nodes',
    events: ['node.offline', 'node.online', 'node.resource_threshold'],
  },
  {
    group: 'Servers',
    events: ['server.crashed', 'server.crash_loop_open'],
  },
  {
    group: 'Groups',
    events: [
      'group.capacity_degraded',
      'group.heal_circuit_open',
      'group.rollout_completed',
      'group.rollout_failed',
    ],
  },
  {
    group: 'Backups',
    events: ['backup.failed', 'backup.offsite_failed'],
  },
  {
    group: 'Updates',
    events: ['plugin.update_available', 'system.update_available'],
  },
] as const

export default function SchedulesDocsPage() {
  return (
    <div className="space-y-8">
      <div>
        <div className="mb-2 flex items-center gap-3">
          <CalendarClock
            strokeWidth={1.5}
            aria-hidden="true"
            className="h-8 w-8 text-[var(--ae-text-secondary)]"
          />
          <h1 className="text-3xl font-medium text-[var(--ae-text-primary)]">
            Schedules &amp; Alerting Notifications
          </h1>
        </div>
        <p className="text-[var(--ae-text-secondary)]">
          Run recurring maintenance across servers, groups, tags, or the entire fleet, and deliver
          real-time operational alerts to Discord, Slack, or custom webhooks.
        </p>
      </div>

      <DocsCard>
        <DocsCardHeader>
          <div className="flex items-center gap-2">
            <CalendarClock
              strokeWidth={1.5}
              aria-hidden="true"
              className="h-5 w-5 text-[var(--ae-text-secondary)]"
            />
            <DocsCardTitle>Cron-based server &amp; fleet schedules</DocsCardTitle>
          </div>
          <DocsCardDescription>
            Manage tasks in Admin → Schedules or through /api/schedules
          </DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent className="space-y-4">
          <p>
            Every scheduled task uses standard 5-field cron syntax (
            <code className="rounded bg-[var(--ae-bg-elevated)] px-1 text-[var(--ae-text-primary)]">
              minute hour day month weekday
            </code>
            ) paired with an explicit IANA timezone such as{' '}
            <code className="rounded bg-[var(--ae-bg-elevated)] px-1 text-[var(--ae-text-primary)]">
              UTC
            </code>
            ,{' '}
            <code className="rounded bg-[var(--ae-bg-elevated)] px-1 text-[var(--ae-text-primary)]">
              America/New_York
            </code>
            , or{' '}
            <code className="rounded bg-[var(--ae-bg-elevated)] px-1 text-[var(--ae-text-primary)]">
              Europe/Berlin
            </code>
            . Quick presets cover hourly (<code className="font-mono text-xs">0 * * * *</code>),
            every 6 hours (<code className="font-mono text-xs">0 */6 * * *</code>), daily at 04:00 (
            <code className="font-mono text-xs">0 4 * * *</code>), and weekly on Sunday at 04:00 (
            <code className="font-mono text-xs">0 4 * * 0</code>).
          </p>

          <div className="grid gap-3 md:grid-cols-2">
            <div className="rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-elevated)] p-3.5">
              <p className="mb-1 text-sm font-medium text-[var(--ae-text-primary)]">Target scopes</p>
              <ul className="list-inside list-disc space-y-1 text-xs text-[var(--ae-text-secondary)]">
                <li>
                  <code className="font-mono text-[var(--ae-text-primary)]">server</code> — a single
                  server by ID
                </li>
                <li>
                  <code className="font-mono text-[var(--ae-text-primary)]">group</code> — all
                  servers in a server group
                </li>
                <li>
                  <code className="font-mono text-[var(--ae-text-primary)]">tag</code> — servers
                  matching a tag
                </li>
                <li>
                  <code className="font-mono text-[var(--ae-text-primary)]">fleet</code> — every
                  eligible server across the cluster
                </li>
              </ul>
            </div>
            <div className="rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-elevated)] p-3.5">
              <div className="mb-1 flex items-center gap-1.5">
                <Play
                  strokeWidth={1.5}
                  aria-hidden="true"
                  className="h-3.5 w-3.5 text-[var(--ae-status-live)]"
                />
                <p className="text-sm font-medium text-[var(--ae-text-primary)]">
                  Manual runs &amp; history
                </p>
              </div>
              <p className="text-xs leading-relaxed text-[var(--ae-text-secondary)]">
                Trigger any task on demand with{' '}
                <code className="font-mono text-[var(--ae-text-primary)]">Run now</code> to verify
                payloads before waiting for the next cron window. Expand any schedule row to review
                timestamps, duration, and per-target succeeded/failed counts.
              </p>
            </div>
          </div>

          <DocsTable>
            <DocsTableHeader>
              <DocsTableRow>
                <DocsTableHead>Action</DocsTableHead>
                <DocsTableHead>Behavior</DocsTableHead>
              </DocsTableRow>
            </DocsTableHeader>
            <DocsTableBody>
              {SCHEDULE_ACTIONS.map((item) => (
                <DocsTableRow key={item.action}>
                  <DocsTableCell className="font-mono text-xs text-[var(--ae-text-primary)]">
                    {item.action}
                  </DocsTableCell>
                  <DocsTableCell>{item.desc}</DocsTableCell>
                </DocsTableRow>
              ))}
            </DocsTableBody>
          </DocsTable>

          <DocsCode lang="bash" code={SCHEDULE_API_EXAMPLE} />
        </DocsCardContent>
      </DocsCard>

      <DocsCard>
        <DocsCardHeader>
          <div className="flex items-center gap-2">
            <Lock
              strokeWidth={1.5}
              aria-hidden="true"
              className="h-5 w-5 text-[var(--ae-status-live)]"
            />
            <DocsCardTitle>High-availability scheduler locking</DocsCardTitle>
          </div>
          <DocsCardDescription>
            Exactly-once cron execution across multi-panel replicas
          </DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent className="space-y-3">
          <p>
            When running multiple panel instances behind a load balancer, the scheduler loop acquires
            a distributed Redis leader lease (<code className="font-mono text-xs">Schedules</code>{' '}
            lock) before polling due jobs. Inside PostgreSQL, due tasks are claimed using{' '}
            <code className="rounded bg-[var(--ae-bg-elevated)] px-1 text-[var(--ae-text-primary)]">
              FOR UPDATE SKIP LOCKED
            </code>{' '}
            and have their{' '}
            <code className="rounded bg-[var(--ae-bg-elevated)] px-1 text-[var(--ae-text-primary)]">
              next_run_at
            </code>{' '}
            advanced in the same transaction so failover never double-fires a restart or snapshot.
          </p>
          <p className="text-xs text-[var(--ae-text-muted)]">
            See{' '}
            <Link
              href="/docs/architecture"
              className="text-[var(--ae-text-primary)] underline-offset-2 hover:underline"
            >
              Architecture
            </Link>{' '}
            for full multi-panel HA leader election details.
          </p>
        </DocsCardContent>
      </DocsCard>

      <DocsCard>
        <DocsCardHeader>
          <div className="flex items-center gap-2">
            <Bell
              strokeWidth={1.5}
              aria-hidden="true"
              className="h-5 w-5 text-[var(--ae-status-warn)]"
            />
            <DocsCardTitle>Outbound alerting &amp; webhooks</DocsCardTitle>
          </div>
          <DocsCardDescription>
            Configure channels in Admin → Notifications or through /api/notifications/channels
          </DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent className="space-y-4">
          <div className="grid gap-3 md:grid-cols-3">
            <div className="rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-elevated)] p-3.5">
              <div className="mb-1 flex items-center gap-1.5">
                <Webhook
                  strokeWidth={1.5}
                  aria-hidden="true"
                  className="h-3.5 w-3.5 text-[var(--ae-text-secondary)]"
                />
                <p className="text-sm font-medium text-[var(--ae-text-primary)]">Discord</p>
              </div>
              <p className="text-xs leading-relaxed text-[var(--ae-text-secondary)]">
                Sends severity-colored rich embeds directly to a Discord channel webhook URL.
              </p>
            </div>
            <div className="rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-elevated)] p-3.5">
              <div className="mb-1 flex items-center gap-1.5">
                <Webhook
                  strokeWidth={1.5}
                  aria-hidden="true"
                  className="h-3.5 w-3.5 text-[var(--ae-status-live)]"
                />
                <p className="text-sm font-medium text-[var(--ae-text-primary)]">Slack</p>
              </div>
              <p className="text-xs leading-relaxed text-[var(--ae-text-secondary)]">
                Delivers formatted Slack webhook blocks with resource metadata and severity tags.
              </p>
            </div>
            <div className="rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-elevated)] p-3.5">
              <div className="mb-1 flex items-center gap-1.5">
                <ShieldCheck
                  strokeWidth={1.5}
                  aria-hidden="true"
                  className="h-3.5 w-3.5 text-[var(--ae-text-secondary)]"
                />
                <p className="text-sm font-medium text-[var(--ae-text-primary)]">
                  Generic HTTP webhook
                </p>
              </div>
              <p className="text-xs leading-relaxed text-[var(--ae-text-secondary)]">
                Posts JSON with <code className="font-mono">X-Aelion-Event</code>,{' '}
                <code className="font-mono">X-Aelion-Delivery-Id</code>, and optional HMAC-SHA256{' '}
                <code className="font-mono">X-Aelion-Signature-256</code>.
              </p>
            </div>
          </div>

          <p>
            Webhook URLs and signing secrets are encrypted at rest and masked in API responses. Each
            channel filters by subscribed events, minimum severity (
            <code className="font-mono text-xs">info</code>,{' '}
            <code className="font-mono text-xs">warning</code>, or{' '}
            <code className="font-mono text-xs">critical</code>), and a per-resource cooldown in
            seconds to prevent alert storms.
          </p>

          <DocsTable>
            <DocsTableHeader>
              <DocsTableRow>
                <DocsTableHead>Category</DocsTableHead>
                <DocsTableHead>Subscribed event keys</DocsTableHead>
              </DocsTableRow>
            </DocsTableHeader>
            <DocsTableBody>
              {ALERT_EVENT_GROUPS.map((row) => (
                <DocsTableRow key={row.group}>
                  <DocsTableCell className="text-[var(--ae-text-primary)]">{row.group}</DocsTableCell>
                  <DocsTableCell>
                    <div className="flex flex-wrap gap-1.5">
                      {row.events.map((ev) => (
                        <Tag key={ev} tone="mono">
                          {ev}
                        </Tag>
                      ))}
                    </div>
                  </DocsTableCell>
                </DocsTableRow>
              ))}
            </DocsTableBody>
          </DocsTable>

          <p>
            Use <strong className="text-[var(--ae-text-primary)]">Test</strong> on any channel to
            verify connectivity immediately, and inspect HTTP status codes or error responses in the
            recent deliveries log (<code className="font-mono text-xs">GET /api/notifications/deliveries</code>).
          </p>

          <DocsCode lang="bash" code={WEBHOOK_CHANNEL_EXAMPLE} />
        </DocsCardContent>
      </DocsCard>

      <DocsAlert tone="neutral">
        <ShieldCheck strokeWidth={1.5} aria-hidden="true" />
        <DocsAlertTitle>Required permissions &amp; metrics integration</DocsAlertTitle>
        <DocsAlertDescription>
          Viewing schedules, run history, notification channels, and deliveries requires{' '}
          <code className="font-mono text-xs">settings.read</code>. Creating, editing, deleting,
          running, or testing them requires{' '}
          <code className="font-mono text-xs">settings.update</code>. For Prometheus{' '}
          <code className="font-mono text-xs">/metrics</code> scraping and historical time-series
          charts, see{' '}
          <Link
            href="/docs/observability"
            className="text-[var(--ae-text-primary)] underline-offset-2 hover:underline"
          >
            Observability &amp; Cron
          </Link>
          .
        </DocsAlertDescription>
      </DocsAlert>
    </div>
  )
}
