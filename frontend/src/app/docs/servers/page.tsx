import {
  DocsAlert,
  DocsAlertDescription,
  DocsAlertTitle,
  DocsCard,
  DocsCardContent,
  DocsCardDescription,
  DocsCardHeader,
  DocsCardTitle,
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
  ArrowRight,
  FolderOpen,
  Info,
  Layers,
  Lock,
  LogOut,
  OctagonX,
  Package,
  Play,
  Plus,
  RotateCcw,
  Server,
  Square,
  Terminal,
} from 'lucide-react'

export const metadata: Metadata = {
  title: 'Server Management - Aelion Cloud',
  description: 'Create, control, and configure Minecraft servers in Aelion Cloud',
}

const SERVER_TABS = [
  ['Console', 'Live Connect-RPC log stream, ANSI color output, log filters, online player strip, and Broadcast dialog.'],
  ['Files', 'Browse, upload, extract ZIP archives, and edit text configs in the built-in Monaco editor drawer.'],
  ['Config', 'Form editors for server.properties, ops, whitelist, bans, and Velocity or BungeeCord proxy configs.'],
  ['Metrics', 'Live CPU, memory, player count, boot duration, and historical charts (including TPS and MSPT with Aelion Aero).'],
  ['Proxy', 'Visible on proxies and servers behind a proxy. Manages backend registration and proxy roles.'],
  ['Snapshots', 'Create manual snapshots, set recurring schedules, configure S3/MinIO offsite uploads, and restore files.'],
  ['Activity', 'Per-server lifecycle events and operator audit history.'],
  ['Access', 'Grant direct viewer, operator, or owner access, and view inherited Server Group permissions.'],
  ['Advanced', 'Configure JVM arguments and lifecycle switches (auto-start, daemon boot start, restart on crash).'],
] as const

export default function ServersOverviewPage() {
  return (
    <div className="space-y-8">
      <div>
        <div className="mb-2 flex items-center gap-3">
          <Server strokeWidth={1.5} aria-hidden="true" className="h-8 w-8 text-[var(--ae-text-secondary)]" />
          <h1 className="text-3xl font-medium text-[var(--ae-text-primary)]">Server Management</h1>
        </div>
        <p className="text-[var(--ae-text-secondary)]">
          Create, control, and inspect Minecraft servers across your connected daemon nodes.
        </p>
      </div>

      <div className="grid gap-4 md:grid-cols-3">
        {[
          {
            href: '/docs/servers/creating',
            icon: Plus,
            title: 'Creating Servers',
            desc: 'Provision standalone servers with the Create Server drawer.',
          },
          {
            href: '/docs/servers/console',
            icon: Terminal,
            title: 'Server Console',
            desc: 'Filter logs, broadcast messages, and run Multi Console.',
          },
          {
            href: '/docs/servers/files',
            icon: FolderOpen,
            title: 'File Manager',
            desc: 'Edit configs with diff review, upload ZIPs, and use SFTP.',
          },
        ].map((item) => (
          <Link key={item.href} href={item.href}>
            <DocsCard className="group h-full cursor-pointer transition-[color,background-color,border-color] duration-[var(--ae-duration-fast)] ease-[var(--ae-ease)] hover:bg-[var(--ae-bg-hover)]">
              <DocsCardHeader>
                <div className="flex items-center justify-between">
                  <item.icon strokeWidth={1.5} aria-hidden="true" className="h-5 w-5 text-[var(--ae-text-secondary)]" />
                  <ArrowRight
                    strokeWidth={1.5}
                    aria-hidden="true"
                    className="h-4 w-4 text-[var(--ae-text-secondary)] group-hover:text-[var(--ae-text-primary)]"
                  />
                </div>
                <DocsCardTitle>{item.title}</DocsCardTitle>
              </DocsCardHeader>
              <DocsCardContent>
                <DocsCardDescription>{item.desc}</DocsCardDescription>
              </DocsCardContent>
            </DocsCard>
          </Link>
        ))}
      </div>

      <DocsCard>
        <DocsCardHeader>
          <DocsCardTitle>Navigating servers</DocsCardTitle>
          <DocsCardDescription>Finding and switching between servers</DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent className="space-y-3">
          <p>
            Open <strong className="font-medium text-[var(--ae-text-primary)]">Servers</strong> from the top
            navigation bar (<code className="rounded bg-[var(--ae-bg-elevated)] px-1 text-[var(--ae-text-primary)]">HorizonBar</code>) to view
            your fleet, filter by status or node, or select multiple servers for bulk actions.
          </p>
          <p>
            When you open a server, the collapsible left rail (<strong className="font-medium text-[var(--ae-text-primary)]">Fleet servers</strong>) lets
            you switch between sibling servers without leaving the page. Each row shows a status indicator and live player count, while the rail footer displays the host node, runtime version, uptime, template, and parent proxy route.
          </p>
        </DocsCardContent>
      </DocsCard>

      <DocsCard>
        <DocsCardHeader>
          <DocsCardTitle>Server lifecycle controls</DocsCardTitle>
          <DocsCardDescription>Choose between normal, graceful, and forced stops</DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent>
          <div className="grid gap-4 md:grid-cols-2 lg:grid-cols-3">
            {[
              {
                icon: Play,
                tone: 'text-[var(--ae-status-live)]',
                title: 'Start & Restart',
                desc: 'Boot a stopped or crashed server, or perform an immediate stop-and-start cycle.',
              },
              {
                icon: Square,
                tone: 'text-[var(--ae-text-secondary)]',
                title: 'Stop',
                desc: 'Sends a standard graceful shutdown command to the Minecraft process so worlds save cleanly.',
              },
              {
                icon: LogOut,
                tone: 'text-[var(--ae-status-active)]',
                title: 'Graceful drain',
                desc: 'Notifies online players with a countdown, transfers or clears them, then restarts or stops the server.',
              },
              {
                icon: OctagonX,
                tone: 'text-[var(--ae-status-fault)]',
                title: 'Force stop',
                desc: 'Found under the More actions menu. Immediately terminates the process when a normal stop hangs.',
              },
              {
                icon: RotateCcw,
                tone: 'text-[var(--ae-text-secondary)]',
                title: 'Edit server',
                desc: 'Updates structural settings like name, memory limit, port, and max players from the More actions menu.',
              },
            ].map((item) => (
              <div
                key={item.title}
                className="rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-elevated)] p-4"
              >
                <div className="mb-1.5 flex items-center gap-2">
                  <item.icon strokeWidth={1.5} aria-hidden="true" className={`h-4 w-4 ${item.tone}`} />
                  <span className="font-medium text-[var(--ae-text-primary)]">{item.title}</span>
                </div>
                <p className="text-sm text-[var(--ae-text-secondary)]">{item.desc}</p>
              </div>
            ))}
          </div>
        </DocsCardContent>
      </DocsCard>

      <DocsCard>
        <DocsCardHeader>
          <DocsCardTitle>Server detail tabs</DocsCardTitle>
          <DocsCardDescription>Everything available inside a server view</DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent>
          <DocsTable>
            <DocsTableHeader>
              <DocsTableRow>
                <DocsTableHead className="w-32">Tab</DocsTableHead>
                <DocsTableHead>Purpose</DocsTableHead>
              </DocsTableRow>
            </DocsTableHeader>
            <DocsTableBody>
              {SERVER_TABS.map(([tab, desc]) => (
                <DocsTableRow key={tab}>
                  <DocsTableCell className="font-medium text-[var(--ae-text-primary)]">{tab}</DocsTableCell>
                  <DocsTableCell>{desc}</DocsTableCell>
                </DocsTableRow>
              ))}
            </DocsTableBody>
          </DocsTable>
        </DocsCardContent>
      </DocsCard>

      <div className="grid gap-4 md:grid-cols-2">
        <DocsCard>
          <DocsCardHeader>
            <DocsCardTitle className="flex items-center gap-2">
              <Package strokeWidth={1.5} aria-hidden="true" className="h-5 w-5 text-[var(--ae-text-secondary)]" />
              Templates
            </DocsCardTitle>
            <DocsCardDescription>Reusable server file sets</DocsCardDescription>
          </DocsCardHeader>
          <DocsCardContent className="space-y-3">
            <p>
              Templates bundle configs, plugin folders, custom JARs, and an optional entry point JAR.
            </p>
            <p>
              When you create a standalone server from a template, files copy once and the server stays
              independent. Auto-scaling groups stay linked to their template and receive updates through
              template rollouts.
            </p>
          </DocsCardContent>
        </DocsCard>

        <DocsCard>
          <DocsCardHeader>
            <DocsCardTitle className="flex items-center gap-2">
              <Layers strokeWidth={1.5} aria-hidden="true" className="h-5 w-5 text-[var(--ae-text-secondary)]" />
              Server groups
            </DocsCardTitle>
            <DocsCardDescription>Shared access and elastic capacity</DocsCardDescription>
          </DocsCardHeader>
          <DocsCardContent className="space-y-3">
            <p>
              Server Groups organize related instances, grant inherited member access, and can scale
              ephemeral instances up or down from a template.
            </p>
            <p>
              Read the{' '}
              <Link
                href="/docs/auto-scaling"
                className="text-[var(--ae-text-primary)] underline underline-offset-2"
              >
                Auto-Scaling guide
              </Link>{' '}
              for scaling thresholds, drains, and gradual rollouts.
            </p>
          </DocsCardContent>
        </DocsCard>
      </div>

      <DocsAlert tone="warn">
        <Lock strokeWidth={1.5} aria-hidden="true" className="h-4 w-4" />
        <DocsAlertTitle className="flex items-center gap-2">
          <span>Group-managed servers</span>
          <Tag tone="warn">Auto-scaling</Tag>
        </DocsAlertTitle>
        <DocsAlertDescription className="space-y-2">
          <p>
            Servers created by an auto-scaling group are temporary capacity and restrict direct edits:
          </p>
          <ul className="list-disc space-y-1 pl-5">
            <li>File edits, Stop, Edit server, and Delete are disabled on individual group instances.</li>
            <li>Keep permanent worlds or configs in templates or snapshots rather than on ephemeral instances.</li>
            <li>Restart, Graceful restart, and Multi Console remain available while the server is running.</li>
            <li>Multi-select Stop and Delete on the Servers page automatically skip group-managed servers.</li>
          </ul>
        </DocsAlertDescription>
      </DocsAlert>

      <DocsAlert tone="neutral">
        <Info strokeWidth={1.5} aria-hidden="true" className="h-4 w-4" />
        <DocsAlertTitle>Default values for new servers</DocsAlertTitle>
        <DocsAlertDescription>
          Administrators can set default and maximum RAM limits per software under{' '}
          <strong className="font-medium text-[var(--ae-text-primary)]">
            Administration → Platform → Server defaults
          </strong>
          .
        </DocsAlertDescription>
      </DocsAlert>
    </div>
  )
}
