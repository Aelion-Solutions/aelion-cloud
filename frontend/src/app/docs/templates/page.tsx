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
  CloudUpload,
  FolderOpen,
  GitCompareArrows,
  Layers,
  Rocket,
  Variable,
} from 'lucide-react'

export const metadata: Metadata = {
  title: 'Templates, Variables & Drift - Aelion Cloud',
  description:
    'Build reusable Minecraft server templates, substitute provision-time variables, sync bundles to daemon nodes, track revision drift, and run gradual or full rollouts.',
}

const TEMPLATE_PROPERTIES_EXAMPLE = `# server.properties inside a Paper template
server-name={{SERVER_NAME}}
server-port={{SERVER_PORT}}
max-players={{MAX_PLAYERS}}
motd={{MOTD}} ({{GROUP_NAME}} on {{NODE_NAME}})`

const TEMPLATE_SYNC_DRIFT_EXAMPLE = `# Check which nodes have the latest template checksum
curl -H "X-API-Key: <key>" https://panel.example.com/api/templates/<template-id>/sync-status

# Push the latest revision to every allowed node
curl -X POST -H "X-API-Key: <key>" -H "Content-Type: application/json" \\
  -d '{"syncAll": true}' \\
  https://panel.example.com/api/templates/<template-id>/sync

# Inspect outdated groups and servers, then start gradual rollouts for all of them
curl -H "X-API-Key: <key>" https://panel.example.com/api/templates/<template-id>/drift
curl -X POST -H "X-API-Key: <key>" -H "Content-Type: application/json" \\
  -d '{"mode": "gradual"}' \\
  https://panel.example.com/api/templates/<template-id>/rollout-stale`

const VARIABLE_GROUPS = [
  {
    category: 'Server',
    vars: [
      { token: '{{SERVER_NAME}}', desc: 'Display name of the server (e.g. Survival-01)' },
      { token: '{{SERVER_ID}}', desc: 'Unique server ID assigned by the panel' },
      { token: '{{SERVER_PORT}}', desc: 'Allocated game port (e.g. 25565)' },
      { token: '{{SERVER_IP}}', desc: 'Advertised IP or hostname of the host node' },
      { token: '{{SERVER_VERSION}}', desc: 'Minecraft version configured on the server' },
      { token: '{{MAX_PLAYERS}}', desc: 'Configured maximum player slots' },
      { token: '{{SERVER_TYPE}}', desc: 'Server software identifier (e.g. paper, velocity)' },
      { token: '{{MOTD}}', desc: 'Message of the day (defaults to server name)' },
      { token: '{{MEMORY_MIN}} / {{MEMORY_MAX}}', desc: 'Minimum and maximum heap allocation in MB' },
    ],
  },
  {
    category: 'Network',
    vars: [
      { token: '{{NODE_NAME}} / {{NODE_ID}}', desc: 'Host daemon node name and unique ID' },
      { token: '{{GROUP_NAME}}', desc: 'Parent server group name (empty for standalone servers)' },
    ],
  },
  {
    category: 'System',
    vars: [
      { token: '{{DATE}}', desc: 'Provisioning date in YYYY-MM-DD format' },
      { token: '{{TIMESTAMP}}', desc: 'Unix timestamp at provision time' },
      { token: '{{UUID}}', desc: 'Random UUID generated when the server is provisioned' },
    ],
  },
] as const

export default function TemplatesDocsPage() {
  return (
    <div className="space-y-8">
      <div>
        <div className="mb-2 flex items-center gap-3">
          <Layers
            strokeWidth={1.5}
            aria-hidden="true"
            className="h-8 w-8 text-[var(--ae-text-secondary)]"
          />
          <h1 className="text-3xl font-medium text-[var(--ae-text-primary)]">
            Templates, Variables &amp; Drift
          </h1>
        </div>
        <p className="text-[var(--ae-text-secondary)]">
          Package server binaries, plugins, and configs once, sync them to daemon nodes, and roll
          out revisions across server groups without manual file copying.
        </p>
      </div>

      <DocsCard>
        <DocsCardHeader>
          <div className="flex items-center gap-2">
            <FolderOpen
              strokeWidth={1.5}
              aria-hidden="true"
              className="h-5 w-5 text-[var(--ae-text-secondary)]"
            />
            <DocsCardTitle>Template anatomy &amp; file manager</DocsCardTitle>
          </div>
          <DocsCardDescription>
            What a template stores and how files are organized
          </DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent className="space-y-4">
          <p>
            A template combines a file tree on the panel with runtime defaults so new standalone
            servers and ephemeral group instances boot identically every time.
          </p>
          <ul className="list-inside list-disc space-y-1.5">
            <li>
              <strong className="text-[var(--ae-text-primary)]">Base files &amp; entrypoint:</strong>{' '}
              Upload individual files, folders, or a ZIP archive (with optional clear-before-extract
              and zip-bomb protection). Set{' '}
              <code className="rounded bg-[var(--ae-bg-elevated)] px-1 text-[var(--ae-text-primary)]">
                entryPointJar
              </code>{' '}
              to pick the server JAR to launch.
            </li>
            <li>
              <strong className="text-[var(--ae-text-primary)]">Runtime defaults:</strong> Store
              server software, Minecraft version, default memory (512 MB minimum), Java path, JVM
              arguments, and server arguments in{' '}
              <code className="rounded bg-[var(--ae-bg-elevated)] px-1 text-[var(--ae-text-primary)]">
                defaultConfig
              </code>
              .
            </li>
            <li>
              <strong className="text-[var(--ae-text-primary)]">Allowed nodes:</strong> Optionally
              restrict a template to specific{' '}
              <code className="rounded bg-[var(--ae-bg-elevated)] px-1 text-[var(--ae-text-primary)]">
                allowedNodeIds
              </code>{' '}
              so its files only sync to nodes intended for that workload.
            </li>
            <li>
              <strong className="text-[var(--ae-text-primary)]">Built-in file manager:</strong>{' '}
              Create folders, edit text configs in place, move, copy, delete, or download selected
              paths as a ZIP directly from the Templates page or via{' '}
              <Link
                href="/docs/cli"
                className="text-[var(--ae-text-primary)] underline-offset-2 hover:underline"
              >
                aecli files --template
              </Link>
              .
            </li>
          </ul>
        </DocsCardContent>
      </DocsCard>

      <DocsCard>
        <DocsCardHeader>
          <div className="flex items-center gap-2">
            <Variable
              strokeWidth={1.5}
              aria-hidden="true"
              className="h-5 w-5 text-[var(--ae-text-secondary)]"
            />
            <DocsCardTitle>Template variables</DocsCardTitle>
          </div>
          <DocsCardDescription>
            Insert provision-time placeholders into config files with the Variables picker
          </DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent className="space-y-4">
          <p>
            Open the <strong className="text-[var(--ae-text-primary)]">Variables</strong> popover
            inside the template file editor to browse, search, copy, or insert{' '}
            <code className="rounded bg-[var(--ae-bg-elevated)] px-1 text-[var(--ae-text-primary)]">
              {'{{PLACEHOLDER}}'}
            </code>{' '}
            tokens. The panel highlights variables already used in the active file and resolves them
            when a server is provisioned.
          </p>

          <DocsTable>
            <DocsTableHeader>
              <DocsTableRow>
                <DocsTableHead>Category</DocsTableHead>
                <DocsTableHead>Placeholder</DocsTableHead>
                <DocsTableHead>Value at provision time</DocsTableHead>
              </DocsTableRow>
            </DocsTableHeader>
            <DocsTableBody>
              {VARIABLE_GROUPS.flatMap((group) =>
                group.vars.map((item, idx) => (
                  <DocsTableRow key={item.token}>
                    <DocsTableCell className="text-[var(--ae-text-primary)]">
                      {idx === 0 ? group.category : ''}
                    </DocsTableCell>
                    <DocsTableCell className="font-mono text-xs text-[var(--ae-text-primary)]">
                      {item.token}
                    </DocsTableCell>
                    <DocsTableCell>{item.desc}</DocsTableCell>
                  </DocsTableRow>
                )),
              )}
            </DocsTableBody>
          </DocsTable>

          <DocsCode
            lang="properties"
            filename="server.properties"
            code={TEMPLATE_PROPERTIES_EXAMPLE}
          />
        </DocsCardContent>
      </DocsCard>

      <DocsCard>
        <DocsCardHeader>
          <div className="flex items-center gap-2">
            <CloudUpload
              strokeWidth={1.5}
              aria-hidden="true"
              className="h-5 w-5 text-[var(--ae-status-live)]"
            />
            <DocsCardTitle>Node synchronization</DocsCardTitle>
          </div>
          <DocsCardDescription>
            Distribute template files to daemon nodes before provisioning
          </DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent className="space-y-4">
          <p>
            Whenever you edit template files, the template revision advances and nodes holding older
            copies are marked <strong className="text-[var(--ae-text-primary)]">Outdated</strong>.
            Open <strong className="text-[var(--ae-text-primary)]">Sync Status</strong> on any
            template to inspect every node&apos;s sync state, last-synced timestamp, and any transfer
            error.
          </p>
          <div className="flex flex-wrap gap-2">
            {['Synced', 'Syncing', 'Outdated', 'Pending', 'Error'].map((state) => (
              <Tag key={state} tone="neutral">
                {state}
              </Tag>
            ))}
          </div>
          <p>
            Click <strong className="text-[var(--ae-text-primary)]">Sync all outdated</strong> (or
            sync a single node) to queue a background template sync job. Progress is visible in the
            Jobs drawer without blocking the dialog.
          </p>
        </DocsCardContent>
      </DocsCard>

      <DocsCard>
        <DocsCardHeader>
          <div className="flex items-center gap-2">
            <GitCompareArrows
              strokeWidth={1.5}
              aria-hidden="true"
              className="h-5 w-5 text-[var(--ae-status-warn)]"
            />
            <DocsCardTitle>Drift detection</DocsCardTitle>
          </div>
          <DocsCardDescription>
            Track which groups and running instances are behind the latest template revision
          </DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent className="space-y-4">
          <p>
            Open <strong className="text-[var(--ae-text-primary)]">Template Drift</strong> to compare
            the template&apos;s latest revision against every server group and individual server
            currently using it.
          </p>
          <ul className="list-inside list-disc space-y-1.5">
            <li>
              Summary counters show <strong className="text-[var(--ae-text-primary)]">Latest Rev</strong>,{' '}
              <strong className="text-[var(--ae-text-primary)]">Total Groups</strong>,{' '}
              <strong className="text-[var(--ae-text-primary)]">Outdated groups</strong>, and{' '}
              <strong className="text-[var(--ae-text-primary)]">Outdated servers</strong>.
            </li>
            <li>
              Each group displays its status (<code className="font-mono text-xs">Up to date</code>,{' '}
              <code className="font-mono text-xs">Outdated</code>, or{' '}
              <code className="font-mono text-xs">Rolling out</code>) and lists every server with a
              direct link to that server&apos;s detail page.
            </li>
            <li>
              Click <strong className="text-[var(--ae-text-primary)]">Update all outdated groups (gradual)</strong>{' '}
              to trigger zero-downtime rollouts across every outdated group you have operator access to
              while skipping groups already rolling out.
            </li>
          </ul>
          <DocsCode lang="bash" code={TEMPLATE_SYNC_DRIFT_EXAMPLE} />
        </DocsCardContent>
      </DocsCard>

      <DocsCard>
        <DocsCardHeader>
          <div className="flex items-center gap-2">
            <Rocket
              strokeWidth={1.5}
              aria-hidden="true"
              className="h-5 w-5 text-[var(--ae-text-secondary)]"
            />
            <DocsCardTitle>Gradual rollouts vs full rollouts</DocsCardTitle>
          </div>
          <DocsCardDescription>
            Choose between zero-downtime replacement and immediate pool redeployment
          </DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent className="space-y-4">
          <DocsTable>
            <DocsTableHeader>
              <DocsTableRow>
                <DocsTableHead>Dimension</DocsTableHead>
                <DocsTableHead>Gradual rollout</DocsTableHead>
                <DocsTableHead>Full rollout</DocsTableHead>
              </DocsTableRow>
            </DocsTableHeader>
            <DocsTableBody>
              <DocsTableRow>
                <DocsTableCell className="text-[var(--ae-text-primary)]">
                  Player impact
                </DocsTableCell>
                <DocsTableCell>
                  Zero downtime. An old server is only drained after its replacement has finished
                  starting. Players who cannot be moved within 5 minutes are disconnected. API
                  clients can change that with <code className="text-[var(--ae-text-primary)]">drainTimeoutSeconds</code>.
                </DocsTableCell>
                <DocsTableCell>
                  Disruptive. Force-stops and deletes all old group servers, including
                  servers with online players.
                </DocsTableCell>
              </DocsTableRow>
              <DocsTableRow>
                <DocsTableCell className="text-[var(--ae-text-primary)]">
                  Temporary headroom
                </DocsTableCell>
                <DocsTableCell>
                  Servers are replaced one at a time, so the group runs one extra server.
                </DocsTableCell>
                <DocsTableCell>
                  No surge overhead; reprovisions <code className="font-mono text-xs">minInstances</code>{' '}
                  fresh servers after cleanup.
                </DocsTableCell>
              </DocsTableRow>
              <DocsTableRow>
                <DocsTableCell className="text-[var(--ae-text-primary)]">
                  Cancellable
                </DocsTableCell>
                <DocsTableCell>
                  Yes, via the Cancel Rollout control or{' '}
                  <code className="font-mono text-xs">POST /api/groups/{'{id}'}/template-rollout/cancel</code>.
                </DocsTableCell>
                <DocsTableCell>
                  Yes. Servers that were not replaced yet keep running on the old version.
                </DocsTableCell>
              </DocsTableRow>
              <DocsTableRow>
                <DocsTableCell className="text-[var(--ae-text-primary)]">
                  Auto-sync before start
                </DocsTableCell>
                <DocsTableCell>
                  Yes. If target nodes are outdated, the panel queues a template sync job and starts
                  the rollout automatically once sync completes.
                </DocsTableCell>
                <DocsTableCell>
                  Yes. Same automatic sync-then-rollout handoff when nodes are behind.
                </DocsTableCell>
              </DocsTableRow>
              <DocsTableRow>
                <DocsTableCell className="text-[var(--ae-text-primary)]">
                  New version does not start or crashes
                </DocsTableCell>
                <DocsTableCell>
                  Stops after three new servers failed to start or crashed, and reports why. The
                  old servers keep running.
                </DocsTableCell>
                <DocsTableCell>
                  The group has no working server until the template is fixed.
                </DocsTableCell>
              </DocsTableRow>
            </DocsTableBody>
          </DocsTable>
          <p>
            Groups only change their version through a rollout. Until then, servers that the group
            creates, for example when it scales up, use the files of the version it is on, even when
            the template was edited since. Edits made during a rollout need another rollout.
          </p>
          <p className="text-xs text-[var(--ae-text-muted)]">
            Need to deploy from a local Git checkout in one step? Use{' '}
            <code className="rounded bg-[var(--ae-bg-elevated)] px-1 text-[var(--ae-text-primary)]">
              aecli deploy &lt;group-id&gt; --dir ./template --mode gradual --watch
            </code>{' '}
            documented in the{' '}
            <Link
              href="/docs/cli"
              className="text-[var(--ae-text-primary)] underline-offset-2 hover:underline"
            >
              CLI guide
            </Link>
            .
          </p>
        </DocsCardContent>
      </DocsCard>

      <DocsAlert tone="warn">
        <Layers strokeWidth={1.5} aria-hidden="true" />
        <DocsAlertTitle>Empty templates block rollouts</DocsAlertTitle>
        <DocsAlertDescription>
          Upload at least your server JAR and base configuration before triggering a rollout. A
          template with zero files cannot provision instances and will be blocked in the rollout
          dialog.
        </DocsAlertDescription>
      </DocsAlert>
    </div>
  )
}
