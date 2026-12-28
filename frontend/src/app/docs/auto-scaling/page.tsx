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
} from '@/components/docs'
import { Metadata } from 'next'
import Link from 'next/link'
import {
  AlertCircle,
  CheckCircle2,
  Clock,
  Layers,
  Lock,
  Pause,
  Scale,
  Server,
  ShieldAlert,
  TrendingUp,
  Users,
} from 'lucide-react'

export const metadata: Metadata = {
  title: 'Auto-Scaling Guide - Aelion Cloud',
  description: 'Configure server group bounds, thresholds, gradual rollouts, circuit breakers, and HA locks',
}

const SCALING_CONFIG_EXAMPLE = `{
  "minInstances": 1,
  "maxInstances": 6,
  "scalingMetric": "utilization",
  "scaleUpThreshold": 75,
  "scaleDownThreshold": 25,
  "evaluationPeriod": 60,
  "cooldownPeriod": 60,
  "minNonEmpty": 0
}`

export default function AutoScalingPage() {
  return (
    <div className="space-y-8">
      <div>
        <div className="mb-2 flex items-center gap-3">
          <Scale strokeWidth={1.5} aria-hidden="true" className="h-8 w-8 text-[var(--ae-text-secondary)]" />
          <h1 className="text-3xl font-medium text-[var(--ae-text-primary)]">Auto-Scaling</h1>
        </div>
        <p className="text-[var(--ae-text-secondary)]">
          Automatically add or remove ephemeral Minecraft servers in a Server Group based on player load or schedules.
        </p>
      </div>

      <DocsCard>
        <DocsCardHeader>
          <DocsCardTitle className="flex items-center gap-2">
            <Layers strokeWidth={1.5} aria-hidden="true" className="h-5 w-5 text-[var(--ae-text-secondary)]" />
            How server groups scale
          </DocsCardTitle>
          <DocsCardDescription>Configure under Groups in the top navigation bar</DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent className="space-y-3">
          <p>
            Auto-scaling lives on <strong className="font-medium text-[var(--ae-text-primary)]">Server Groups</strong>.
            Each group provisions disposable instances from a shared template so you can absorb player spikes
            without manually spinning up servers.
          </p>
          <ul className="list-disc space-y-1.5 pl-5">
            <li>Set minimum and maximum instance bounds to guarantee baseline capacity and cap host spend.</li>
            <li>Attach a tested template before turning scaling on.</li>
            <li>Treat group-managed instances as stateless; keep persistent configs and worlds in templates or external databases.</li>
          </ul>
        </DocsCardContent>
      </DocsCard>

      <DocsCard>
        <DocsCardHeader>
          <DocsCardTitle className="flex items-center gap-2">
            <TrendingUp strokeWidth={1.5} aria-hidden="true" className="h-5 w-5 text-[var(--ae-text-secondary)]" />
            Scaling policy inputs
          </DocsCardTitle>
          <DocsCardDescription>Controls used by the autoscaler loop</DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent>
          <div className="grid gap-4 md:grid-cols-2">
            {[
              {
                title: 'Min & max instances',
                desc: 'Hard floor and ceiling for how many group-managed servers can run at once.',
              },
              {
                title: 'Scale up threshold',
                desc: 'Player utilization percentage that triggers provisioning new instances.',
              },
              {
                title: 'Scale down threshold',
                desc: 'Lower utilization percentage that triggers removing idle capacity.',
              },
              {
                title: 'Evaluation period',
                desc: 'How many seconds a threshold breach must persist before scaling acts.',
              },
              {
                title: 'Cooldown period',
                desc: 'Minimum wait in seconds between consecutive scaling actions to avoid thrashing.',
              },
              {
                title: 'Minimum non-empty & TIME_BASED',
                desc: 'Optionally keep a floor of populated servers or pre-scale on planned time windows.',
              },
            ].map((item) => (
              <div
                key={item.title}
                className="rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-elevated)] p-4"
              >
                <div className="mb-1.5 flex items-center gap-2">
                  <CheckCircle2
                    strokeWidth={1.5}
                    aria-hidden="true"
                    className="h-4 w-4 text-[var(--ae-status-live)]"
                  />
                  <span className="font-medium text-[var(--ae-text-primary)]">{item.title}</span>
                </div>
                <p className="text-sm text-[var(--ae-text-secondary)]">{item.desc}</p>
              </div>
            ))}
          </div>
        </DocsCardContent>
      </DocsCard>

      <div className="grid gap-4 md:grid-cols-2">
        <DocsCard>
          <DocsCardHeader>
            <DocsCardTitle className="flex items-center gap-2">
              <Users strokeWidth={1.5} aria-hidden="true" className="h-5 w-5 text-[var(--ae-status-live)]" />
              Scaling up
            </DocsCardTitle>
          </DocsCardHeader>
          <DocsCardContent>
            <ol className="list-decimal space-y-1.5 pl-5">
              <li>Group player utilization stays above the scale-up threshold for the evaluation period.</li>
              <li>The autoscaler checks max bounds, cooldown state, and the heal circuit breaker.</li>
              <li>A new group-managed instance provisions from the group template on an eligible node.</li>
              <li>The cooldown timer begins immediately after the action.</li>
            </ol>
          </DocsCardContent>
        </DocsCard>

        <DocsCard>
          <DocsCardHeader>
            <DocsCardTitle className="flex items-center gap-2">
              <Clock strokeWidth={1.5} aria-hidden="true" className="h-5 w-5 text-[var(--ae-status-warn)]" />
              Scaling down
            </DocsCardTitle>
          </DocsCardHeader>
          <DocsCardContent>
            <ol className="list-decimal space-y-1.5 pl-5">
              <li>Utilization stays below the scale-down threshold for the evaluation period.</li>
              <li>The autoscaler respects minimum instances and cooldown timing.</li>
              <li>An eligible idle group-managed instance is drained and removed.</li>
              <li>Standalone servers are never touched by group scale-down.</li>
            </ol>
          </DocsCardContent>
        </DocsCard>
      </div>

      <DocsCard>
        <DocsCardHeader>
          <DocsCardTitle className="flex items-center gap-2">
            <ShieldAlert strokeWidth={1.5} aria-hidden="true" className="h-5 w-5 text-[var(--ae-status-warn)]" />
            Gradual rollouts &amp; crash circuit breaker
          </DocsCardTitle>
          <DocsCardDescription>Safe template updates and crash-loop protection</DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent>
          <div className="grid gap-4 md:grid-cols-2">
            <div className="rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-elevated)] p-4">
              <h3 className="mb-1.5 font-medium text-[var(--ae-text-primary)]">Gradual template rollouts</h3>
              <p className="text-sm text-[var(--ae-text-secondary)]">
                After editing a template, start a <strong className="font-medium text-[var(--ae-text-primary)]">Gradual rollout</strong> to
                replace instances in batches as players drain rather than restarting every server at once.
                Cancel an active rollout anytime from the Groups page or via{' '}
                <code className="rounded bg-[var(--ae-bg-surface)] px-1 text-[var(--ae-text-primary)]">
                  POST /api/groups/:id/template-rollout/cancel
                </code>
                .
              </p>
            </div>
            <div className="rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-elevated)] p-4">
              <h3 className="mb-1.5 font-medium text-[var(--ae-text-primary)]">Heal circuit breaker</h3>
              <p className="text-sm text-[var(--ae-text-secondary)]">
                If new instances keep crashing (for example after a bad plugin update), the autoscaler trips
                the group&apos;s circuit breaker to stop endless replacement loops. Fix the template, then
                click <strong className="font-medium text-[var(--ae-text-primary)]">Reset circuit</strong> in the
                Dashboard incident strip (<code className="rounded bg-[var(--ae-bg-surface)] px-1 text-[var(--ae-text-primary)]">VigilStrip</code>),
                on the Groups page, or call{' '}
                <code className="rounded bg-[var(--ae-bg-surface)] px-1 text-[var(--ae-text-primary)]">
                  POST /api/groups/:id/heal-circuit/reset
                </code>
                .
              </p>
            </div>
            <div className="rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-elevated)] p-4">
              <h3 className="mb-1.5 font-medium text-[var(--ae-text-primary)]">Offline nodes</h3>
              <p className="text-sm text-[var(--ae-text-secondary)]">
                When a node loses its connection or the panel restarts, its instances keep counting for
                90 seconds, because they usually keep running. If the node is still offline after that, the
                autoscaler replaces them on another node.
              </p>
            </div>
          </div>
        </DocsCardContent>
      </DocsCard>

      <DocsCard>
        <DocsCardHeader>
          <DocsCardTitle className="flex items-center gap-2">
            <Pause strokeWidth={1.5} aria-hidden="true" className="h-5 w-5 text-[var(--ae-text-secondary)]" />
            Pause and drain capacity
          </DocsCardTitle>
          <DocsCardDescription>Cleanly empty a group before maintenance</DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent className="space-y-3">
          <ol className="list-decimal space-y-1.5 pl-5">
            <li>Pause scaling on the group so the autoscaler stops provisioning replacements.</li>
            <li>Choose <strong className="font-medium text-[var(--ae-text-primary)]">Drain capacity</strong> from the group card or actions menu.</li>
            <li>Online players are cleared: lobby groups kick with a configurable message, while game groups transfer players to a joinable same-owner lobby when available.</li>
            <li>Draining instances stop accepting new joins, then stop and delete once empty.</li>
            <li>Cancel the drain anytime to keep remaining instances running. Resume stays blocked until the drain finishes or is cancelled.</li>
          </ol>
        </DocsCardContent>
      </DocsCard>

      <DocsCard>
        <DocsCardHeader>
          <DocsCardTitle className="flex items-center gap-2">
            <Lock strokeWidth={1.5} aria-hidden="true" className="h-5 w-5 text-[var(--ae-text-secondary)]" />
            High availability &amp; Redis leader locks
          </DocsCardTitle>
          <DocsCardDescription>Preventing duplicate scaling in multi-panel deployments</DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent className="space-y-3">
          <p>
            When multiple panel replicas share a Redis instance, singleton background loops — including{' '}
            <strong className="font-medium text-[var(--ae-text-primary)]">Auto-scaler</strong> and{' '}
            <strong className="font-medium text-[var(--ae-text-primary)]">Reconciliation</strong> — acquire
            distributed Redis leader leases so only one replica evaluates scaling and reconciles capacity
            at a time.
          </p>
          <p>
            Instances on nodes connected to another replica count toward the group, but only the replica
            that holds a node&apos;s connection can stop them. When another replica takes over the
            autoscaler, nodes get 90 seconds to reconnect before their instances are replaced.
          </p>
          <p>
            You can inspect which replica currently holds each leader lock under{' '}
            <strong className="font-medium text-[var(--ae-text-primary)]">
              Administration → Cluster → Overview
            </strong>
            . See{' '}
            <Link
              href="/docs/observability"
              className="text-[var(--ae-text-primary)] underline underline-offset-2"
            >
              Observability &amp; Automation
            </Link>{' '}
            for the full list of HA locks.
          </p>
        </DocsCardContent>
      </DocsCard>

      <DocsCard>
        <DocsCardHeader>
          <DocsCardTitle>Example scaling configuration</DocsCardTitle>
          <DocsCardDescription>Representative group scaling fields</DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent>
          <DocsCode lang="json" code={SCALING_CONFIG_EXAMPLE} />
        </DocsCardContent>
      </DocsCard>

      <DocsAlert tone="neutral">
        <AlertCircle strokeWidth={1.5} aria-hidden="true" className="h-4 w-4" />
        <DocsAlertTitle>Scope note</DocsAlertTitle>
        <DocsAlertDescription>
          Auto-scaling evaluates player utilization and optional <code className="rounded bg-[var(--ae-bg-surface)] px-1 text-[var(--ae-text-primary)]">TIME_BASED</code> schedules
          rather than independent CPU or memory metric engines. Player routing (including lowest ping with
          balanced fallback) is configured directly on the group.
        </DocsAlertDescription>
      </DocsAlert>

      <DocsCard>
        <DocsCardHeader>
          <DocsCardTitle className="flex items-center gap-2">
            <Server strokeWidth={1.5} aria-hidden="true" className="h-5 w-5 text-[var(--ae-text-secondary)]" />
            Practical guidelines
          </DocsCardTitle>
        </DocsCardHeader>
        <DocsCardContent>
          <ul className="list-disc space-y-1.5 pl-5">
            <li>Start with conservative thresholds and tune them after watching real player traffic.</li>
            <li>Always set a realistic max instance limit so a traffic spike cannot exhaust host RAM.</li>
            <li>Use <code className="rounded bg-[var(--ae-bg-elevated)] px-1 text-[var(--ae-text-primary)]">TIME_BASED</code> schedules to warm up capacity ahead of scheduled events.</li>
          </ul>
        </DocsCardContent>
      </DocsCard>
    </div>
  )
}
