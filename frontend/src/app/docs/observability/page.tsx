import { Metadata } from 'next'
import Link from 'next/link'
import { DocsCode } from '@/components/docs'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'
import { Badge } from '@/components/ui/badge'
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
          <Activity className="h-8 w-8 text-muted-foreground" />
          <h1 className="text-3xl font-bold text-foreground">Observability &amp; Automation</h1>
        </div>
        <p className="text-muted-foreground">
          Alerting webhooks, historical time-series metrics, Prometheus scraping, and cron-based
          fleet automation
        </p>
      </div>

      {/* Alerting & Webhooks */}
      <Card className="border-border bg-card">
        <CardHeader>
          <div className="flex items-center gap-2">
            <Bell className="h-5 w-5 text-amber-600 dark:text-amber-400" />
            <CardTitle className="text-foreground">Alerting &amp; Notification Webhooks</CardTitle>
          </div>
          <CardDescription>
            Deliver cluster incidents to Discord, Slack, or custom HMAC-signed HTTP webhooks
          </CardDescription>
        </CardHeader>
        <CardContent className="space-y-4">
          <p className="text-sm text-muted-foreground">
            Manage channels in <strong className="text-foreground">Admin → Notifications</strong>{' '}
            or through <code className="bg-muted text-foreground px-1 rounded">/api/notifications/channels</code>.
            Each channel supports event filtering, minimum severity (<code className="bg-muted text-foreground px-1 rounded">info</code>,{' '}
            <code className="bg-muted text-foreground px-1 rounded">warning</code>,{' '}
            <code className="bg-muted text-foreground px-1 rounded">critical</code>), per-resource
            cooldowns to suppress alert storms, and a one-click test delivery button.
          </p>
          <div className="grid gap-3 md:grid-cols-3">
            <div className="p-3 rounded-lg bg-muted/50 border border-border">
              <div className="flex items-center gap-2 mb-1.5">
                <Webhook className="h-4 w-4 text-emerald-600 dark:text-emerald-400" />
                <span className="font-medium text-foreground text-sm">Discord &amp; Slack</span>
              </div>
              <p className="text-xs text-muted-foreground">
                Native formatted embeds and block cards for node offline, server crash, group heal
                circuit open, and update alerts.
              </p>
            </div>
            <div className="p-3 rounded-lg bg-muted/50 border border-border">
              <div className="flex items-center gap-2 mb-1.5">
                <CheckCircle2 className="h-4 w-4 text-emerald-600 dark:text-emerald-400" />
                <span className="font-medium text-foreground text-sm">HMAC Signatures</span>
              </div>
              <p className="text-xs text-muted-foreground">
                Generic webhook channels sign JSON payloads with a shared secret so downstream
                receivers can verify authenticity.
              </p>
            </div>
            <div className="p-3 rounded-lg bg-muted/50 border border-border">
              <div className="flex items-center gap-2 mb-1.5">
                <Activity className="h-4 w-4 text-muted-foreground" />
                <span className="font-medium text-foreground text-sm">Delivery Audit Log</span>
              </div>
              <p className="text-xs text-muted-foreground">
                Inspect HTTP status codes, retries, and error payloads at{' '}
                <code className="bg-muted text-foreground px-1 rounded">/api/notifications/deliveries</code>.
              </p>
            </div>
          </div>
        </CardContent>
      </Card>

      {/* Historical Metrics & Prometheus */}
      <Card className="border-border bg-card">
        <CardHeader>
          <div className="flex items-center gap-2">
            <LineChart className="h-5 w-5 text-emerald-600 dark:text-emerald-400" />
            <CardTitle className="text-foreground">
              Historical Metrics &amp; Prometheus <code className="text-base">/metrics</code>
            </CardTitle>
          </div>
          <CardDescription>
            Built-in PostgreSQL time-series rollups alongside a Prometheus scrape endpoint
          </CardDescription>
        </CardHeader>
        <CardContent className="space-y-4">
          <p className="text-sm text-muted-foreground">
            The panel records 1-minute samples and automatic hourly rollups across servers, nodes,
            and the entire fleet. Query ranges <code className="bg-muted text-foreground px-1 rounded">1h</code>,{' '}
            <code className="bg-muted text-foreground px-1 rounded">24h</code>,{' '}
            <code className="bg-muted text-foreground px-1 rounded">7d</code>, and{' '}
            <code className="bg-muted text-foreground px-1 rounded">30d</code> power the Dashboard
            Fleet Trends card, Server Metrics tab (including Aero TPS/MSPT), and Node Metrics panel.
          </p>

          <div className="grid gap-3 md:grid-cols-3 text-xs">
            <div className="p-3 rounded-lg bg-muted/50 border border-border">
              <p className="font-mono text-foreground mb-1">GET /api/metrics/fleet</p>
              <p className="text-muted-foreground">
                Aggregated players, running servers, CPU, memory utilization, and fleet-average TPS/MSPT.
              </p>
            </div>
            <div className="p-3 rounded-lg bg-muted/50 border border-border">
              <p className="font-mono text-foreground mb-1">GET /api/servers/:id/metrics</p>
              <p className="text-muted-foreground">
                Per-server CPU, RAM, player count, TPS, and MSPT blended with live stream updates.
              </p>
            </div>
            <div className="p-3 rounded-lg bg-muted/50 border border-border">
              <p className="font-mono text-foreground mb-1">GET /api/nodes/:id/metrics</p>
              <p className="text-muted-foreground">
                Per-node host CPU, memory, disk usage, server count, and active player trends.
              </p>
            </div>
          </div>

          <div className="space-y-2">
            <div className="flex items-center gap-2">
              <BarChart3 className="h-4 w-4 text-muted-foreground" />
              <h3 className="text-sm font-semibold text-foreground">Prometheus Scrape Example</h3>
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
        </CardContent>
      </Card>

      {/* Scheduled Tasks / Cron */}
      <Card className="border-border bg-card">
        <CardHeader>
          <div className="flex items-center gap-2">
            <CalendarClock className="h-5 w-5 text-muted-foreground" />
            <CardTitle className="text-foreground">Scheduled Tasks &amp; Cron Engine</CardTitle>
          </div>
          <CardDescription>
            Timezone-aware recurring jobs targeting individual servers, groups, tags, or the full fleet
          </CardDescription>
        </CardHeader>
        <CardContent className="space-y-4">
          <p className="text-sm text-muted-foreground">
            Configure schedules in <strong className="text-foreground">Admin → Schedules</strong>{' '}
            or via <code className="bg-muted text-foreground px-1 rounded">/api/schedules</code>.
            Every task uses standard 5-field cron syntax with an explicit IANA timezone (such as{' '}
            <code className="bg-muted text-foreground px-1 rounded">UTC</code> or{' '}
            <code className="bg-muted text-foreground px-1 rounded">Europe/Berlin</code>), supports
            on-demand manual runs (<code className="bg-muted text-foreground px-1 rounded">POST /api/schedules/:id/run</code>),
            and records execution history (<code className="bg-muted text-foreground px-1 rounded">GET /api/schedules/:id/runs</code>).
          </p>

          <div className="flex flex-wrap gap-2">
            {[
              'graceful_restart',
              'console_command',
              'snapshot',
              'template_rollout',
              'plugin_update_check',
            ].map((action) => (
              <Badge key={action} variant="outline" className="font-mono text-xs">
                {action}
              </Badge>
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

          <p className="text-xs text-muted-foreground">
            In multi-panel HA deployments, the scheduler loop acquires a Redis leader lease so each
            cron window executes exactly once across all replicas. See{' '}
            <Link href="/docs/architecture" className="text-foreground underline-offset-2 hover:underline">
              System Architecture
            </Link>{' '}
            for HA lock details.
          </p>
        </CardContent>
      </Card>
    </div>
  )
}
