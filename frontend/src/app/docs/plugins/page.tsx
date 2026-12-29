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
import { Metadata } from 'next'
import Link from 'next/link'
import {
  AlertCircle,
  GitBranch,
  Package,
  ListChecks,
  Puzzle,
  RefreshCw,
  SlidersHorizontal,
  Upload,
} from 'lucide-react'

export const metadata: Metadata = {
  title: 'Minecraft Plugins - Aelion Cloud',
  description: 'Manage Aelion Aero, custom plugin providers, group-scoped deployment, and manual plugin JARs',
}

const CUSTOM_SOURCE_EXAMPLE = `[
  {
    "id": "example-maven-plugin",
    "displayName": "Example Maven Plugin",
    "provider": "maven",
    "mavenRepoUrl": "https://repo.example.com/releases",
    "groupId": "com.example.plugins",
    "artifacts": {
      "PAPER": "example-paper",
      "VELOCITY": "example-velocity"
    },
    "usernameEnv": "MAVEN_REPO_USER",
    "tokenEnv": "MAVEN_REPO_TOKEN",
    "softwares": ["PAPER", "VELOCITY"],
    "enabled": true,
    "autoInstall": true,
    "scope": { "mode": "global" }
  }
]`

export default function PluginsPage() {
  return (
    <div className="space-y-8">
      <div>
        <div className="mb-2 flex items-center gap-3">
          <Puzzle strokeWidth={1.5} aria-hidden="true" className="h-8 w-8 text-[var(--ae-text-secondary)]" />
          <h1 className="text-3xl font-medium text-[var(--ae-text-primary)]">Minecraft Plugins</h1>
        </div>
        <p className="text-[var(--ae-text-secondary)]">
          Deploy Aelion Aero and companion plugins, connect private or public release providers, or upload JARs directly.
        </p>
      </div>

      <DocsCard>
        <DocsCardHeader>
          <DocsCardTitle className="flex items-center gap-2">
            <Puzzle strokeWidth={1.5} aria-hidden="true" className="h-5 w-5 text-[var(--ae-status-live)]" />
            Aelion plugin catalog &amp; Aelion Aero
          </DocsCardTitle>
          <DocsCardDescription>
            Managed centrally under Administration → Operations → Plugins
          </DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent className="space-y-4">
          <p>
            Aelion Cloud ships a built-in catalog for first-party open-source Minecraft bridge plugins. The
            panel caches release JARs locally, tracks latest or pinned versions, and deploys matching artifacts
            to your daemon nodes automatically.
          </p>
          <DocsTable>
            <DocsTableHeader>
              <DocsTableRow>
                <DocsTableHead className="w-36">Package</DocsTableHead>
                <DocsTableHead className="w-28">Role</DocsTableHead>
                <DocsTableHead>Purpose &amp; supported software</DocsTableHead>
              </DocsTableRow>
            </DocsTableHeader>
            <DocsTableBody>
              <DocsTableRow>
                <DocsTableCell className="font-medium text-[var(--ae-text-primary)]">Aelion Aero</DocsTableCell>
                <DocsTableCell>
                  <Tag tone="live">Required</Tag>
                </DocsTableCell>
                <DocsTableCell>
                  Connects Paper, Spigot, Velocity, and BungeeCord servers to the panel for{' '}
                  <code className="rounded bg-[var(--ae-bg-elevated)] px-1 text-[var(--ae-text-primary)]">/ae</code>{' '}
                  commands, live proxy registration, player presence/transfers, TPS/MSPT metrics, and localhost
                  control (default control port <code className="rounded bg-[var(--ae-bg-elevated)] px-1 text-[var(--ae-text-primary)]">25580</code>).
                  Source: <code className="font-mono text-[var(--ae-text-primary)]">Aelion-Solutions/aelion-aero</code>.
                </DocsTableCell>
              </DocsTableRow>
              <DocsTableRow>
                <DocsTableCell className="font-medium text-[var(--ae-text-primary)]">Aelion Signs</DocsTableCell>
                <DocsTableCell>
                  <Tag tone="neutral">Recommended</Tag>
                </DocsTableCell>
                <DocsTableCell>
                  Server and group join/status signs powered by the Aelion Aero fleet bridge (Paper and Spigot).
                  Source: <code className="font-mono text-[var(--ae-text-primary)]">Aelion-Solutions/aelion-aero-modules</code>.
                </DocsTableCell>
              </DocsTableRow>
              <DocsTableRow>
                <DocsTableCell className="font-medium text-[var(--ae-text-primary)]">Aelion Party</DocsTableCell>
                <DocsTableCell>
                  <Tag tone="neutral">Optional</Tag>
                </DocsTableCell>
                <DocsTableCell>
                  Parties for Velocity networks: players invite friends and join games together. It is loaded by
                  Aelion Aero, so it only runs on proxies that have it in their module list.
                  Source: <code className="font-mono text-[var(--ae-text-primary)]">Aelion-Solutions/aelion-aero-modules</code>.
                </DocsTableCell>
              </DocsTableRow>
              <DocsTableRow>
                <DocsTableCell className="font-medium text-[var(--ae-text-primary)]">Aelion Proxy</DocsTableCell>
                <DocsTableCell>
                  <Tag tone="neutral">Optional</Tag>
                </DocsTableCell>
                <DocsTableCell>
                  Server list text, tab list and network maintenance with an allow list, for Velocity and
                  BungeeCord. It is loaded by Aelion Aero, so it only runs on proxies that have it in their
                  module list. Source:{' '}
                  <code className="font-mono text-[var(--ae-text-primary)]">Aelion-Solutions/aelion-aero-modules</code>.
                </DocsTableCell>
              </DocsTableRow>
              <DocsTableRow>
                <DocsTableCell className="font-medium text-[var(--ae-text-primary)]">Aelion LuckPerms</DocsTableCell>
                <DocsTableCell>
                  <Tag tone="neutral">Optional</Tag>
                </DocsTableCell>
                <DocsTableCell>
                  Lets LuckPerms ranks apply to one group or server only, through the contexts{' '}
                  <code className="rounded bg-[var(--ae-bg-elevated)] px-1 text-[var(--ae-text-primary)]">aelion-group</code>{' '}
                  and{' '}
                  <code className="rounded bg-[var(--ae-bg-elevated)] px-1 text-[var(--ae-text-primary)]">aelion-server</code>.
                  Needs the LuckPerms plugin on the same server. It is loaded by Aelion Aero, so it only runs on
                  servers and proxies that have it in their module list. Source:{' '}
                  <code className="font-mono text-[var(--ae-text-primary)]">Aelion-Solutions/aelion-aero-modules</code>.
                </DocsTableCell>
              </DocsTableRow>
              <DocsTableRow>
                <DocsTableCell className="font-medium text-[var(--ae-text-primary)]">Aelion NPCs</DocsTableCell>
                <DocsTableCell>
                  <Tag tone="neutral">Planned</Tag>
                </DocsTableCell>
                <DocsTableCell>
                  Panel-managed routing NPCs for Paper and Spigot servers (coming soon).
                </DocsTableCell>
              </DocsTableRow>
            </DocsTableBody>
          </DocsTable>
        </DocsCardContent>
      </DocsCard>

      <DocsCard>
        <DocsCardHeader>
          <DocsCardTitle className="flex items-center gap-2">
            <ListChecks strokeWidth={1.5} aria-hidden="true" className="h-5 w-5 text-[var(--ae-text-secondary)]" />
            Module lists
          </DocsCardTitle>
          <DocsCardDescription>
            Choose per template, group, or server what runs next to Aelion Aero
          </DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent className="space-y-4">
          <ul className="list-disc space-y-1.5 pl-5">
            <li>
              Set the list on a template under Templates → Actions → Modules. Groups follow their template and
              store only what they add or remove.
            </li>
            <li>
              Proxies and standalone servers have their own list on the Modules tab of the server. A new server
              starts with a copy of its template&apos;s list.
            </li>
            <li>
              The panel checks the list before every start and delivers what is missing. If that check fails, the
              server still starts with the files it has.
            </li>
            <li>
              A module stays on its approved version until you update it in the list. The new version applies to
              each server at its next start.
            </li>
            <li>
              Without a list, a server keeps following the scope rules under Administration → Operations →
              Plugins.
            </li>
          </ul>
        </DocsCardContent>
      </DocsCard>

      <DocsCard>
        <DocsCardHeader>
          <DocsCardTitle className="flex items-center gap-2">
            <GitBranch strokeWidth={1.5} aria-hidden="true" className="h-5 w-5 text-[var(--ae-text-secondary)]" />
            Custom plugin sources
          </DocsCardTitle>
          <DocsCardDescription>
            Connect GitHub Releases, Forgejo / Gitea, or Maven / Reposilite via <code className="font-mono">plugins.customSources</code>
          </DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent className="space-y-4">
          <p>
            Under <strong className="font-medium text-[var(--ae-text-primary)]">Administration → Operations → Plugins</strong>,
            add custom plugin sources stored in the{' '}
            <code className="rounded bg-[var(--ae-bg-elevated)] px-1 text-[var(--ae-text-primary)]">
              plugins.customSources
            </code>{' '}
            setting. All remote URLs require HTTPS and credentials can be supplied via allowlisted environment
            variables (<code className="rounded bg-[var(--ae-bg-elevated)] px-1 text-[var(--ae-text-primary)]">*_TOKEN</code>,{' '}
            <code className="rounded bg-[var(--ae-bg-elevated)] px-1 text-[var(--ae-text-primary)]">*_PAT</code>,{' '}
            <code className="rounded bg-[var(--ae-bg-elevated)] px-1 text-[var(--ae-text-primary)]">*_USER</code>,{' '}
            <code className="rounded bg-[var(--ae-bg-elevated)] px-1 text-[var(--ae-text-primary)]">*_USERNAME</code>) or
            saved inline (always redacted in API responses).
          </p>

          <div className="grid gap-4 md:grid-cols-3">
            {[
              {
                title: 'GitHub Releases',
                provider: 'github',
                desc: 'Download release JARs from public or private owner/repo releases using per-software asset filename prefixes.',
              },
              {
                title: 'Forgejo / Gitea',
                provider: 'forgejo',
                desc: 'Pull release JARs from any self-hosted HTTPS Forgejo or Gitea instance with owner/repo and asset prefix mappings.',
              },
              {
                title: 'Maven / Reposilite',
                provider: 'maven',
                desc: 'Resolve versioned JARs from maven-metadata.xml using repository URL, groupId, per-software artifactId, and optional classifier or Basic Auth.',
              },
            ].map((item) => (
              <div
                key={item.provider}
                className="rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-elevated)] p-4"
              >
                <div className="mb-1.5 flex items-center justify-between gap-2">
                  <span className="font-medium text-[var(--ae-text-primary)]">{item.title}</span>
                  <Tag tone="mono">{item.provider}</Tag>
                </div>
                <p className="text-sm text-[var(--ae-text-secondary)]">{item.desc}</p>
              </div>
            ))}
          </div>

          <DocsCode lang="json" filename="plugins.customSources" code={CUSTOM_SOURCE_EXAMPLE} />
        </DocsCardContent>
      </DocsCard>

      <DocsCard>
        <DocsCardHeader>
          <DocsCardTitle className="flex items-center gap-2">
            <SlidersHorizontal strokeWidth={1.5} aria-hidden="true" className="h-5 w-5 text-[var(--ae-text-secondary)]" />
            Scoping, pinning, updates &amp; rollback
          </DocsCardTitle>
          <DocsCardDescription>Fleet-wide plugin lifecycle controls</DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent>
          <div className="grid gap-4 md:grid-cols-2">
            {[
              {
                title: 'Group-scoped deployment',
                desc: 'Set any catalog or custom plugin to global, scoped (filter by group type, group IDs, tags, or specific servers with exclusions), or manual.',
              },
              {
                title: 'Version pinning & rollback',
                desc: 'Pin a plugin to an exact release or revert to the previous cached version in one click (optionally triggering a group rollout).',
              },
              {
                title: 'Update checker',
                desc: 'The background update checker (or Check for Updates / POST /api/plugins/check-updates) checks configured providers for newer versions.',
              },
              {
                title: 'Fleet JAR drift inventory & sync',
                desc: 'Inspect installed JAR SHA-256 digests across nodes via GET /api/plugins/inventory. Drift appears in the Dashboard incident strip; sync a group with POST /api/plugins/custom/:sourceId/sync-group/:groupId.',
              },
            ].map((item) => (
              <div
                key={item.title}
                className="rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-elevated)] p-4"
              >
                <h3 className="mb-1 font-medium text-[var(--ae-text-primary)]">{item.title}</h3>
                <p className="text-sm text-[var(--ae-text-secondary)]">{item.desc}</p>
              </div>
            ))}
          </div>
        </DocsCardContent>
      </DocsCard>

      <DocsCard>
        <DocsCardHeader>
          <DocsCardTitle className="flex items-center gap-2">
            <Upload strokeWidth={1.5} aria-hidden="true" className="h-5 w-5 text-[var(--ae-text-secondary)]" />
            Installing third-party plugins (Modrinth, Hangar, Spigot)
          </DocsCardTitle>
          <DocsCardDescription>Manual JAR uploads and template bundling</DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent className="space-y-4">
          <p>
            For community plugins downloaded from hubs such as Modrinth, Hangar, or SpigotMC, install them via
            either the server File Manager or a reusable Template:
          </p>
          <div className="grid gap-4 md:grid-cols-2">
            <div className="rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-elevated)] p-4">
              <div className="mb-1.5 flex items-center gap-2">
                <Upload strokeWidth={1.5} aria-hidden="true" className="h-4 w-4 text-[var(--ae-status-live)]" />
                <span className="font-medium text-[var(--ae-text-primary)]">Single server</span>
              </div>
              <p className="text-sm text-[var(--ae-text-secondary)]">
                Open the server&apos;s{' '}
                <Link
                  href="/docs/servers/files"
                  className="text-[var(--ae-text-primary)] underline underline-offset-2"
                >
                  Files tab
                </Link>{' '}
                (or connect via SFTP), upload the JAR into{' '}
                <code className="rounded bg-[var(--ae-bg-surface)] px-1 text-[var(--ae-text-primary)]">plugins/</code>,
                and restart the server.
              </p>
            </div>
            <div className="rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-elevated)] p-4">
              <div className="mb-1.5 flex items-center gap-2">
                <Package strokeWidth={1.5} aria-hidden="true" className="h-4 w-4 text-[var(--ae-text-secondary)]" />
                <span className="font-medium text-[var(--ae-text-primary)]">Templates &amp; groups</span>
              </div>
              <p className="text-sm text-[var(--ae-text-secondary)]">
                Place plugin JARs and configs inside a Template&apos;s{' '}
                <code className="rounded bg-[var(--ae-bg-surface)] px-1 text-[var(--ae-text-primary)]">plugins/</code>{' '}
                folder so every newly created or auto-scaled server receives the exact same setup.
              </p>
            </div>
          </div>
        </DocsCardContent>
      </DocsCard>

      <DocsAlert tone="neutral">
        <RefreshCw strokeWidth={1.5} aria-hidden="true" className="h-4 w-4" />
        <DocsAlertTitle>Offline cache fallback</DocsAlertTitle>
        <DocsAlertDescription>
          Use <strong className="font-medium text-[var(--ae-text-primary)]">Prefetch</strong> in the Plugins tab
          to pre-download JARs to the panel&apos;s local cache. If GitHub, Forgejo, or Maven is temporarily
          unreachable, Aelion Cloud falls back to the cached JAR on disk so provisioning keeps working.
        </DocsAlertDescription>
      </DocsAlert>

      <DocsAlert tone="warn">
        <AlertCircle strokeWidth={1.5} aria-hidden="true" className="h-4 w-4" />
        <DocsAlertTitle>Panel extensions vs Minecraft plugins</DocsAlertTitle>
        <DocsAlertDescription>
          This page covers Minecraft server plugins managed by the panel. A separate panel add-on runtime for
          infrastructure integrations (such as hypervisors) is planned and not shipped yet.
        </DocsAlertDescription>
      </DocsAlert>
    </div>
  )
}
