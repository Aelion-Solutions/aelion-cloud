import { DocsAlert, DocsAlertDescription, DocsAlertTitle, DocsCard, DocsCardContent, DocsCardDescription, DocsCardHeader, DocsCardTitle, DocsCode } from '@/components/docs'
import { Metadata } from 'next'
import { AlertCircle, CheckCircle2, Clock, Layers, Pause, Scale, Server, TrendingUp, Users } from 'lucide-react'

export const metadata: Metadata = {
  title: 'Auto-Scaling Guide - Aelion Cloud',
  description: 'Configure server group auto-scaling',
}

const SCALING_CONFIG_EXAMPLE = [
  '{',
  '  "minInstances": 1,',
  '  "maxInstances": 6,',
  '  "scalingMetric": "utilization",',
  '  "scaleUpThreshold": 75,',
  '  "scaleDownThreshold": 25,',
  '  "evaluationPeriod": 60,',
  '  "cooldownPeriod": 60,',
  '  "minNonEmpty": 0',
  '}',
].join('\n')

export default function AutoScalingPage() {
  return (
    <div className="space-y-8">
      <div>
        <div className="flex items-center gap-3 mb-2">
          <Scale strokeWidth={1.5} className="h-8 w-8 text-[var(--ae-text-secondary)]" />
          <h1 className="text-3xl font-medium text-[var(--ae-text-primary)]">Auto-Scaling</h1>
        </div>
        <p className="text-[var(--ae-text-secondary)]">
          Scale server groups with player utilization thresholds, cooldowns, and optional schedules.
        </p>
      </div>

      <DocsCard className="border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)]">
        <DocsCardHeader>
          <DocsCardTitle className="flex items-center gap-2 text-[var(--ae-text-primary)]">
            <Layers strokeWidth={1.5} className="h-5 w-5 text-[var(--ae-text-secondary)]" />
            Server groups
          </DocsCardTitle>
          <DocsCardDescription className="text-[var(--ae-text-secondary)]">Auto-scaling belongs to groups</DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent className="space-y-4 text-[var(--ae-text-secondary)]">
          <p>
            Server groups can create temporary group-managed servers from a template. These servers are
            intended for elastic capacity and should not be treated as durable storage.
          </p>
          <ul className="list-disc list-inside space-y-2">
            <li>Set minimum and maximum instance counts.</li>
            <li>Choose the template used for new instances.</li>
            <li>Configure scaling only after the template has been tested.</li>
          </ul>
        </DocsCardContent>
      </DocsCard>

      <DocsCard className="bg-[var(--ae-bg-elevated)] border-[var(--ae-border-subtle)]">
        <DocsCardHeader>
          <DocsCardTitle className="flex items-center gap-2 text-[var(--ae-text-secondary)]">
            <TrendingUp strokeWidth={1.5} className="h-5 w-5 text-[var(--ae-text-secondary)]" />
            Scaling policy
          </DocsCardTitle>
          <DocsCardDescription className="text-[var(--ae-text-secondary)]">Current shipped inputs</DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent className="space-y-4">
          <div className="grid gap-4 md:grid-cols-2">
            {[
              { title: 'Scale up threshold', desc: 'Player utilization percentage that can trigger adding instances.' },
              { title: 'Scale down threshold', desc: 'Lower utilization percentage that can trigger removing idle capacity.' },
              { title: 'Evaluation period', desc: 'Seconds of sustained threshold breach before a scaling decision.' },
              { title: 'Cooldown period', desc: 'Minimum seconds between scaling actions to reduce thrashing.' },
              { title: 'Minimum non-empty servers', desc: 'Optional minimum count of servers that should have players.' },
              { title: 'TIME_BASED schedule', desc: 'Optional schedule metric for planned time windows.' },
            ].map((item) => (
              <div key={item.title} className="p-4 rounded-lg bg-[var(--ae-bg-elevated)] border border-[var(--ae-border-subtle)]">
                <div className="flex items-center gap-2 mb-2">
                  <CheckCircle2 strokeWidth={1.5} className="h-4 w-4 text-[var(--ae-status-live)]" />
                  <span className="font-medium text-[var(--ae-text-primary)]">{item.title}</span>
                </div>
                <p className="text-sm text-[var(--ae-text-secondary)]">{item.desc}</p>
              </div>
            ))}
          </div>
        </DocsCardContent>
      </DocsCard>

      <div className="grid gap-6 md:grid-cols-2">
        <DocsCard className="bg-[var(--ae-bg-elevated)] border-[var(--ae-border-subtle)]">
          <DocsCardHeader>
            <DocsCardTitle className="flex items-center gap-2 text-[var(--ae-text-primary)]">
              <Users strokeWidth={1.5} className="h-5 w-5 text-[var(--ae-status-live)]" />
              Scale up
            </DocsCardTitle>
          </DocsCardHeader>
          <DocsCardContent>
            <ol className="list-decimal list-inside text-sm text-[var(--ae-text-secondary)] space-y-2">
              <li>The group&apos;s player utilization exceeds the configured threshold.</li>
              <li>The scaler checks min/max limits and cooldown state.</li>
              <li>A new group-managed server is created from the group template when allowed.</li>
              <li>The cooldown period starts after the action.</li>
            </ol>
          </DocsCardContent>
        </DocsCard>

        <DocsCard className="bg-[var(--ae-bg-elevated)] border-[var(--ae-border-subtle)]">
          <DocsCardHeader>
            <DocsCardTitle className="flex items-center gap-2 text-[var(--ae-status-warn)]">
              <Clock strokeWidth={1.5} className="h-5 w-5 text-[var(--ae-status-warn)]" />
              Scale down
            </DocsCardTitle>
          </DocsCardHeader>
          <DocsCardContent>
            <ol className="list-decimal list-inside text-sm text-[var(--ae-text-secondary)] space-y-2">
              <li>Utilization falls below the configured threshold.</li>
              <li>The scaler respects minimum instance and cooldown settings.</li>
              <li>An eligible group-managed server is removed from the pool.</li>
              <li>Durable servers and standalone server data are not used as disposable capacity.</li>
            </ol>
          </DocsCardContent>
        </DocsCard>
      </div>

      <DocsCard className="border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)]">
        <DocsCardHeader>
          <DocsCardTitle className="flex items-center gap-2 text-[var(--ae-text-primary)]">
            <Pause strokeWidth={1.5} className="h-5 w-5 text-[var(--ae-text-secondary)]" />
            Pause and drain capacity
          </DocsCardTitle>
          <DocsCardDescription className="text-[var(--ae-text-secondary)]">
            Tear down ephemeral group servers
          </DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent className="space-y-3 text-[var(--ae-text-secondary)] text-sm">
          <ol className="list-decimal list-inside space-y-2">
            <li>Pause scaling on the group so the autoscaler stops creating capacity.</li>
            <li>Start <span className="text-[var(--ae-text-primary)]">Drain capacity</span> from the group card or actions menu.</li>
            <li>
              Online players are cleared actively: lobby groups kick with a configurable message;
              other groups transfer to a joinable same-owner lobby when one exists.
            </li>
            <li>Group-managed servers stop accepting new players, then stop and delete as they empty.</li>
            <li>Cancel the drain anytime to leave remaining servers running.</li>
          </ol>
          <p>
            Resume is blocked while a drain is active. Finish or cancel the drain before turning scaling back on.
          </p>
        </DocsCardContent>
      </DocsCard>

      <DocsCard className="border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)]">
        <DocsCardHeader>
          <DocsCardTitle className="flex items-center gap-2 text-[var(--ae-text-primary)]">
            <Layers strokeWidth={1.5} className="h-5 w-5 text-[var(--ae-text-secondary)]" />
            Gradual template rollouts &amp; heal circuit breaker
          </DocsCardTitle>
          <DocsCardDescription className="text-[var(--ae-text-secondary)]">
            Zero-downtime template updates and crash-loop protection
          </DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent className="space-y-4 text-sm text-[var(--ae-text-secondary)]">
          <div className="grid gap-4 md:grid-cols-2">
            <div className="p-4 rounded-lg bg-[var(--ae-bg-elevated)] border border-[var(--ae-border-subtle)]">
              <p className="font-medium text-[var(--ae-text-primary)] mb-1.5">Gradual &amp; cancellable rollouts</p>
              <p>
                When a group&apos;s template changes, launch a <strong className="text-[var(--ae-text-primary)]">Gradual Rollout</strong>{' '}
                to replace instances in waves as players drain instead of restarting the entire pool
                at once. You can halt an in-progress rollout anytime via{' '}
                <code className="bg-[var(--ae-bg-elevated)] text-[var(--ae-text-primary)] px-1 rounded">POST /api/groups/:id/template-rollout/cancel</code>{' '}
                or the Cancel Rollout control on the Groups page.
              </p>
            </div>
            <div className="p-4 rounded-lg bg-[var(--ae-bg-elevated)] border border-[var(--ae-border-subtle)]">
              <p className="font-medium text-[var(--ae-text-primary)] mb-1.5">Heal circuit breaker</p>
              <p>
                If newly provisioned instances crash repeatedly (for example due to a broken plugin
                config), the autoscaler trips the group&apos;s <strong className="text-[var(--ae-text-primary)]">heal circuit breaker</strong>{' '}
                to prevent infinite replacement loops. After fixing the template, clear the breaker
                from the Dashboard incident strip, the Groups page, or{' '}
                <code className="bg-[var(--ae-bg-elevated)] text-[var(--ae-text-primary)] px-1 rounded">POST /api/groups/:id/heal-circuit/reset</code>.
              </p>
            </div>
          </div>
        </DocsCardContent>
      </DocsCard>

      <DocsCard className="border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)]">
        <DocsCardHeader>
          <DocsCardTitle className="text-[var(--ae-text-primary)]">Example configuration shape</DocsCardTitle>
          <DocsCardDescription className="text-[var(--ae-text-secondary)]">Representative group scaling fields</DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent>
          <DocsCode lang="json" code={SCALING_CONFIG_EXAMPLE} />
        </DocsCardContent>
      </DocsCard>

      <DocsAlert className="bg-[var(--ae-bg-elevated)] border-[var(--ae-border-subtle)]">
        <AlertCircle strokeWidth={1.5} className="h-4 w-4 text-[var(--ae-text-primary)]" />
        <DocsAlertTitle className="text-[var(--ae-text-secondary)]">Scope note</DocsAlertTitle>
        <DocsAlertDescription className="text-[var(--ae-text-secondary)]">
          The current scaler is not four independent peer metric engines. Avoid assuming CPU or memory
          engines unless they appear in the shipped UI/API. Player distribution (including lowest ping
          with balance fallback) is configured on the group.
        </DocsAlertDescription>
      </DocsAlert>

      <DocsCard className="border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)]">
        <DocsCardHeader>
          <DocsCardTitle className="flex items-center gap-2 text-[var(--ae-text-primary)]">
            <Server strokeWidth={1.5} className="h-5 w-5 text-[var(--ae-text-secondary)]" />
            Best practices
          </DocsCardTitle>
        </DocsCardHeader>
        <DocsCardContent>
          <ul className="space-y-2 text-sm text-[var(--ae-text-secondary)]">
            <li>- Keep group-managed instances stateless; put reusable files in templates.</li>
            <li>- Use conservative thresholds until you observe real player patterns.</li>
            <li>- Set a max instance count to cap resource usage.</li>
            <li>- Use TIME_BASED schedules for known peak periods instead of relying only on reactive scaling.</li>
          </ul>
        </DocsCardContent>
      </DocsCard>
    </div>
  )
}
