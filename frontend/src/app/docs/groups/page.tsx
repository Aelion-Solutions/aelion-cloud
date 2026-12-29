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
import type { Metadata } from 'next'
import Link from 'next/link'
import {
  Boxes,
  Compass,
  Network,
  PauseCircle,
  Scale,
  Shield,
} from 'lucide-react'

export const metadata: Metadata = {
  title: 'Game Server Groups - Aelion Cloud',
  description:
    'Organize declarative Minecraft server pools with static or dynamic scaling bounds, automatic Velocity/BungeeCord proxy registration, node placement rules, group ACLs, and graceful capacity draining.',
}

const GROUP_API_EXAMPLE = `# Create an auto-scaling game group registered under a Velocity proxy
curl -X POST "https://panel.example.com/api/groups" \\
  -H "X-API-Key: <your-api-key>" \\
  -H "Content-Type: application/json" \\
  -d '{
    "name": "skywars-arenas",
    "templateId": "<template-id>",
    "proxyServerId": "<velocity-proxy-id>",
    "proxyRole": "backend",
    "preferredNodes": ["<eu-node-1>"],
    "excludeNodes": ["<maintenance-node>"],
    "scaling": {
      "enabled": true,
      "minInstances": 2,
      "maxInstances": 8,
      "scaleUpThreshold": 75,
      "scaleDownThreshold": 25,
      "cooldownPeriod": 60
    }
  }'`

const DRAIN_EXAMPLE = `# Pause scaling first, then gracefully drain group capacity
curl -X POST "https://panel.example.com/api/groups/<group-id>/drain-capacity" \\
  -H "X-API-Key: <your-api-key>" \\
  -H "Content-Type: application/json" \\
  -d '{"kickMessage": "Server pool is cycling for maintenance"}'

# Cancel an active drain to keep remaining servers running
curl -X POST "https://panel.example.com/api/groups/<group-id>/drain-capacity/cancel" \\
  -H "X-API-Key: <your-api-key>"`

export default function GroupsDocsPage() {
  return (
    <div className="space-y-8">
      <div>
        <div className="mb-2 flex items-center gap-3">
          <Boxes
            strokeWidth={1.5}
            aria-hidden="true"
            className="h-8 w-8 text-[var(--ae-text-secondary)]"
          />
          <h1 className="text-3xl font-medium text-[var(--ae-text-primary)]">
            Game Server Groups
          </h1>
        </div>
        <p className="text-[var(--ae-text-secondary)]">
          Manage fleets of identical lobbies, minigame arenas, or proxy backends declaratively from a
          single template instead of maintaining servers one by one.
        </p>
      </div>

      <DocsCard>
        <DocsCardHeader>
          <div className="flex items-center gap-2">
            <Boxes
              strokeWidth={1.5}
              aria-hidden="true"
              className="h-5 w-5 text-[var(--ae-text-secondary)]"
            />
            <DocsCardTitle>Declarative groups vs standalone servers</DocsCardTitle>
          </div>
          <DocsCardDescription>
            Pick the right model for each workload in your network
          </DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent className="space-y-4">
          <DocsTable>
            <DocsTableHeader>
              <DocsTableRow>
                <DocsTableHead>Characteristic</DocsTableHead>
                <DocsTableHead>Server group</DocsTableHead>
                <DocsTableHead>Standalone server</DocsTableHead>
              </DocsTableRow>
            </DocsTableHeader>
            <DocsTableBody>
              <DocsTableRow>
                <DocsTableCell className="text-[var(--ae-text-primary)]">Best for</DocsTableCell>
                <DocsTableCell>
                  Lobbies, hubs, bedwars/skywars arenas, stateless game modes
                </DocsTableCell>
                <DocsTableCell>
                  SMP/Survival worlds, proxies (Velocity/BungeeCord), persistent creative servers
                </DocsTableCell>
              </DocsTableRow>
              <DocsTableRow>
                <DocsTableCell className="text-[var(--ae-text-primary)]">
                  Storage model
                </DocsTableCell>
                <DocsTableCell>
                  Ephemeral instances stamped from a{' '}
                  <Link
                    href="/docs/templates"
                    className="text-[var(--ae-text-primary)] underline-offset-2 hover:underline"
                  >
                    template
                  </Link>
                  ; instance directories are discarded on scale-down or rollout.
                </DocsTableCell>
                <DocsTableCell>
                  Durable working directory preserved across restarts and snapshots.
                </DocsTableCell>
              </DocsTableRow>
              <DocsTableRow>
                <DocsTableCell className="text-[var(--ae-text-primary)]">Scaling</DocsTableCell>
                <DocsTableCell>
                  Static fixed pool or dynamic auto-scaling between{' '}
                  <code className="font-mono text-xs">minInstances</code> and{' '}
                  <code className="font-mono text-xs">maxInstances</code>.
                </DocsTableCell>
                <DocsTableCell>Single manually managed instance.</DocsTableCell>
              </DocsTableRow>
              <DocsTableRow>
                <DocsTableCell className="text-[var(--ae-text-primary)]">Updates</DocsTableCell>
                <DocsTableCell>
                  Gradual zero-downtime or full template rollouts across the whole pool.
                </DocsTableCell>
                <DocsTableCell>Direct file edits, plugin updates, and manual restarts.</DocsTableCell>
              </DocsTableRow>
            </DocsTableBody>
          </DocsTable>
        </DocsCardContent>
      </DocsCard>

      <DocsCard>
        <DocsCardHeader>
          <div className="flex items-center gap-2">
            <Scale
              strokeWidth={1.5}
              aria-hidden="true"
              className="h-5 w-5 text-[var(--ae-status-live)]"
            />
            <DocsCardTitle>Static vs dynamic scaling bounds</DocsCardTitle>
          </div>
          <DocsCardDescription>
            Control minimum baseline capacity and upper resource ceilings
          </DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent className="space-y-4">
          <ul className="list-inside list-disc space-y-1.5">
            <li>
              <strong className="text-[var(--ae-text-primary)]">Static pool (scaling disabled):</strong>{' '}
              Set <code className="rounded bg-[var(--ae-bg-elevated)] px-1 text-[var(--ae-text-primary)]">scaling.enabled = false</code>{' '}
              to keep a predictable count of instances or add servers manually. Full rollouts still
              reprovision <code className="rounded bg-[var(--ae-bg-elevated)] px-1 text-[var(--ae-text-primary)]">minInstances</code>{' '}
              fresh servers.
            </li>
            <li>
              <strong className="text-[var(--ae-text-primary)]">Dynamic scaling (scaling enabled):</strong>{' '}
              Configure <code className="rounded bg-[var(--ae-bg-elevated)] px-1 text-[var(--ae-text-primary)]">minInstances</code>{' '}
              and <code className="rounded bg-[var(--ae-bg-elevated)] px-1 text-[var(--ae-text-primary)]">maxInstances</code>{' '}
              plus utilization thresholds and cooldowns. Setting{' '}
              <code className="rounded bg-[var(--ae-bg-elevated)] px-1 text-[var(--ae-text-primary)]">minInstances = maxInstances</code>{' '}
              maintains a self-healing fixed-size pool.
            </li>
            <li>
              <strong className="text-[var(--ae-text-primary)]">Releasing static members:</strong>{' '}
              Groups containing manually attached static servers cannot enable autoscaling until
              those servers are released via{' '}
              <code className="rounded bg-[var(--ae-bg-elevated)] px-1 text-[var(--ae-text-primary)]">
                POST /api/groups/{'{id}'}/release-servers
              </code>
              . Releasing also pauses scaling and ends a running template rollout, so the group
              stays empty.
            </li>
          </ul>
          <p className="text-xs text-[var(--ae-text-muted)]">
            For threshold math, cooldown tuning, and the heal circuit breaker, see the{' '}
            <Link
              href="/docs/auto-scaling"
              className="text-[var(--ae-text-primary)] underline-offset-2 hover:underline"
            >
              Auto-Scaling Guide
            </Link>
            .
          </p>
        </DocsCardContent>
      </DocsCard>

      <DocsCard>
        <DocsCardHeader>
          <div className="flex items-center gap-2">
            <Network
              strokeWidth={1.5}
              aria-hidden="true"
              className="h-5 w-5 text-[var(--ae-text-secondary)]"
            />
            <DocsCardTitle>Automatic proxy registration</DocsCardTitle>
          </div>
          <DocsCardDescription>
            Wire ephemeral group servers into Velocity or BungeeCord automatically
          </DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent className="space-y-4">
          <p>
            In the group create or edit dialog, choose a parent{' '}
            <strong className="text-[var(--ae-text-primary)]">Proxy server</strong> (Velocity or
            BungeeCord) and a <strong className="text-[var(--ae-text-primary)]">Proxy role</strong>.
            Whenever the group provisions or removes an instance, the panel updates the proxy backend
            registry automatically.
          </p>
          <DocsTable>
            <DocsTableHeader>
              <DocsTableRow>
                <DocsTableHead>Proxy role</DocsTableHead>
                <DocsTableHead>Routing behavior</DocsTableHead>
              </DocsTableRow>
            </DocsTableHeader>
            <DocsTableBody>
              <DocsTableRow>
                <DocsTableCell className="font-mono text-xs text-[var(--ae-text-primary)]">
                  lobby
                </DocsTableCell>
                <DocsTableCell>
                  Added to the proxy backend list and try-order as a first-join / fallback hub
                  (default for new groups).
                </DocsTableCell>
              </DocsTableRow>
              <DocsTableRow>
                <DocsTableCell className="font-mono text-xs text-[var(--ae-text-primary)]">
                  backend
                </DocsTableCell>
                <DocsTableCell>
                  Registered as a reachable game server without placing it in the default initial
                  login try-list.
                </DocsTableCell>
              </DocsTableRow>
              <DocsTableRow>
                <DocsTableCell className="font-mono text-xs text-[var(--ae-text-primary)]">
                  try
                </DocsTableCell>
                <DocsTableCell>
                  Included in the proxy try-list order when players join without a target server.
                </DocsTableCell>
              </DocsTableRow>
            </DocsTableBody>
          </DocsTable>
        </DocsCardContent>
      </DocsCard>

      <DocsCard>
        <DocsCardHeader>
          <div className="flex items-center gap-2">
            <Compass
              strokeWidth={1.5}
              aria-hidden="true"
              className="h-5 w-5 text-[var(--ae-text-secondary)]"
            />
            <DocsCardTitle>Node placement constraints</DocsCardTitle>
          </div>
          <DocsCardDescription>
            Steer where group instances land across multi-node clusters
          </DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent className="space-y-4">
          <div className="grid gap-3 md:grid-cols-2">
            <div className="rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-elevated)] p-3.5">
              <p className="mb-1 text-sm font-medium text-[var(--ae-text-primary)]">
                Preferred nodes
              </p>
              <p className="text-xs leading-relaxed text-[var(--ae-text-secondary)]">
                Soft placement affinity (<code className="font-mono">preferredNodes</code>). Scale-up
                picks these nodes first whenever they are online, uncordoned, and have available RAM
                and ports, falling back to other eligible nodes if full.
              </p>
            </div>
            <div className="rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-elevated)] p-3.5">
              <p className="mb-1 text-sm font-medium text-[var(--ae-text-primary)]">
                Excluded nodes
              </p>
              <p className="text-xs leading-relaxed text-[var(--ae-text-secondary)]">
                Hard anti-affinity (<code className="font-mono">excludeNodes</code>). The scheduler
                never provisions servers for this group on excluded nodes. Combined with template{' '}
                <code className="font-mono">allowedNodeIds</code> and node maintenance cordon state.
              </p>
            </div>
          </div>
          <DocsCode lang="bash" code={GROUP_API_EXAMPLE} />
        </DocsCardContent>
      </DocsCard>

      <DocsCard>
        <DocsCardHeader>
          <div className="flex items-center gap-2">
            <Shield
              strokeWidth={1.5}
              aria-hidden="true"
              className="h-5 w-5 text-[var(--ae-text-secondary)]"
            />
            <DocsCardTitle>Group-scoped access control</DocsCardTitle>
          </div>
          <DocsCardDescription>
            Delegate a whole fleet slice with one ACL entry
          </DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent className="space-y-4">
          <p>
            Open <strong className="text-[var(--ae-text-primary)]">Group access</strong> on any
            group to grant users <code className="font-mono text-xs">viewer</code>,{' '}
            <code className="font-mono text-xs">operator</code>, or{' '}
            <code className="font-mono text-xs">owner</code> access. Members automatically inherit
            that level on every server provisioned inside the group, including newly scaled
            instances.
          </p>
          <ul className="list-inside list-disc space-y-1.5">
            <li>
              <strong className="text-[var(--ae-text-primary)]">Viewer:</strong> Inspect the group,
              its servers, consoles, and online players.
            </li>
            <li>
              <strong className="text-[var(--ae-text-primary)]">Operator:</strong> Edit group
              settings, start or cancel rollouts, drain capacity, reset the heal circuit, and control
              child servers.
            </li>
            <li>
              <strong className="text-[var(--ae-text-primary)]">Owner:</strong> Manage group ACL
              members and delete the group. Transfer ownership to another user before removing the
              current owner.
            </li>
          </ul>
        </DocsCardContent>
      </DocsCard>

      <DocsCard>
        <DocsCardHeader>
          <div className="flex items-center gap-2">
            <PauseCircle
              strokeWidth={1.5}
              aria-hidden="true"
              className="h-5 w-5 text-[var(--ae-status-warn)]"
            />
            <DocsCardTitle>Graceful capacity draining</DocsCardTitle>
          </div>
          <DocsCardDescription>
            Empty and remove ephemeral group instances cleanly during maintenance
          </DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent className="space-y-4">
          <ol className="list-inside list-decimal space-y-1.5">
            <li>Pause scaling on the group so new servers are not provisioned while draining.</li>
            <li>
              Start <strong className="text-[var(--ae-text-primary)]">Drain capacity</strong> from
              the group menu or API.
            </li>
            <li>
              Game groups transfer online players to an available same-owner lobby when present;
              lobby groups disconnect players with your optional{' '}
              <code className="font-mono text-xs">kickMessage</code>.
            </li>
            <li>
              Draining instances stop accepting new joins, then stop and delete once empty. Cancel at
              any time to leave remaining instances online.
            </li>
            <li>
              If players cannot be moved from one server, the other servers still drain, and the
              group card shows what the drain is waiting for.
            </li>
          </ol>
          <DocsCode lang="bash" code={DRAIN_EXAMPLE} />
        </DocsCardContent>
      </DocsCard>

      <DocsAlert tone="neutral">
        <Boxes strokeWidth={1.5} aria-hidden="true" />
        <DocsAlertTitle>Resuming after a drain</DocsAlertTitle>
        <DocsAlertDescription>
          Auto-scaling stays paused until the capacity drain finishes or is explicitly cancelled.
          Once clear, resume scaling to bring the pool back up to{' '}
          <code className="font-mono text-xs">minInstances</code>.
        </DocsAlertDescription>
      </DocsAlert>
    </div>
  )
}
