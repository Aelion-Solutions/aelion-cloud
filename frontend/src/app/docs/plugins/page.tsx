import { DocsAlert, DocsAlertDescription, DocsAlertTitle, DocsCard, DocsCardContent, DocsCardDescription, DocsCardHeader, DocsCardTitle } from '@/components/docs'
import { Tag } from '@/ui'
import { Metadata } from 'next'
import { AlertCircle, FolderOpen, Package, Puzzle, Upload } from 'lucide-react'

export const metadata: Metadata = {
  title: 'Minecraft Plugins - Aelion Cloud',
  description: 'Manage Minecraft server plugins with templates and server files',
}

export default function PluginsPage() {
  return (
    <div className="space-y-8">
      <div>
        <div className="flex items-center gap-3 mb-2">
          <Puzzle strokeWidth={1.5} className="h-8 w-8 text-[var(--ae-text-secondary)]" />
          <h1 className="text-3xl font-medium text-[var(--ae-text-primary)]">Minecraft Plugins</h1>
        </div>
        <p className="text-[var(--ae-text-secondary)]">
          Use server file management and templates to install Minecraft plugins.
        </p>
      </div>

      <DocsCard className="border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)]">
        <DocsCardHeader>
          <DocsCardTitle className="flex items-center gap-2 text-[var(--ae-text-primary)]">
            <FolderOpen strokeWidth={1.5} className="h-5 w-5 text-[var(--ae-text-secondary)]" />
            How plugins work today
          </DocsCardTitle>
          <DocsCardDescription className="text-[var(--ae-text-secondary)]">Minecraft plugin files, not panel extensions</DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent className="space-y-4 text-[var(--ae-text-secondary)]">
          <p>
            Aelion Cloud does not ship a panel plugin runtime, event hook system, or hypervisor plugin system.
            In the current product, &quot;plugins&quot; means Minecraft server plugins placed in a server or template
            <code className="bg-[var(--ae-bg-elevated)] text-[var(--ae-text-primary)] px-1 rounded ml-1">plugins/</code> folder.
          </p>
          <div className="grid gap-4 md:grid-cols-2">
            <div className="p-4 rounded-lg bg-[var(--ae-bg-elevated)] border border-[var(--ae-border-subtle)]">
              <div className="flex items-center gap-2 mb-2">
                <Upload strokeWidth={1.5} className="h-4 w-4 text-[var(--ae-status-live)]" />
                <span className="font-medium text-[var(--ae-text-primary)]">Server file manager</span>
              </div>
              <p className="text-sm">Upload plugin JARs to an existing server&apos;s <code className="bg-[var(--ae-bg-elevated)] text-[var(--ae-text-primary)] px-1 rounded">plugins/</code> directory, then restart the server.</p>
            </div>
            <div className="p-4 rounded-lg bg-[var(--ae-bg-elevated)] border border-[var(--ae-border-subtle)]">
              <div className="flex items-center gap-2 mb-2">
                <Package strokeWidth={1.5} className="h-4 w-4 text-[var(--ae-text-secondary)]" />
                <span className="font-medium text-[var(--ae-text-primary)]">Templates</span>
              </div>
              <p className="text-sm">Add plugin JARs and config folders to a template so new Minecraft servers receive the same plugin set.</p>
            </div>
          </div>
        </DocsCardContent>
      </DocsCard>

      <DocsCard className="border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)]">
        <DocsCardHeader>
          <DocsCardTitle className="text-[var(--ae-text-primary)]">Typical workflow</DocsCardTitle>
          <DocsCardDescription className="text-[var(--ae-text-secondary)]">Paper, Spigot, and compatible plugin servers</DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent>
          <ol className="space-y-3 text-[var(--ae-text-secondary)] list-decimal list-inside">
            <li>Use server software that supports plugins, such as Paper or a custom compatible JAR.</li>
            <li>Open the server&apos;s File Manager or the template editor.</li>
            <li>Create or open <code className="bg-[var(--ae-bg-elevated)] text-[var(--ae-text-primary)] px-1 rounded">plugins/</code>.</li>
            <li>Upload plugin JARs and any required config files.</li>
            <li>Restart the Minecraft server so the server software loads them.</li>
          </ol>
        </DocsCardContent>
      </DocsCard>

      <DocsCard className="border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)]">
        <DocsCardHeader>
          <DocsCardTitle className="text-[var(--ae-text-primary)]">Declarative Plugin Scoping, Pinning &amp; Rollback</DocsCardTitle>
          <DocsCardDescription className="text-[var(--ae-text-secondary)]">
            Fleet-wide managed plugin lifecycle from Admin → Plugins
          </DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent className="space-y-4 text-sm text-[var(--ae-text-secondary)]">
          <p>
            In addition to manual uploads and templates, administrators can manage Aelion and
            custom plugin sources centrally in <strong className="text-[var(--ae-text-primary)]">Admin → Plugins</strong>:
          </p>
          <div className="grid gap-3 md:grid-cols-2">
            <div className="p-4 rounded-lg bg-[var(--ae-bg-elevated)] border border-[var(--ae-border-subtle)]">
              <p className="font-medium text-[var(--ae-text-primary)] mb-1">Declarative Scope Rules</p>
              <p>
                Set each package to <code className="bg-[var(--ae-bg-elevated)] text-[var(--ae-text-primary)] px-1 rounded">global</code>,{' '}
                <code className="bg-[var(--ae-bg-elevated)] text-[var(--ae-text-primary)] px-1 rounded">scoped</code> (filter by
                group type, group IDs, tags, or specific servers with explicit exclusions), or{' '}
                <code className="bg-[var(--ae-bg-elevated)] text-[var(--ae-text-primary)] px-1 rounded">manual</code> via{' '}
                <code className="bg-[var(--ae-bg-elevated)] text-[var(--ae-text-primary)] px-1 rounded">PUT /api/plugins/aelion/:packageId/scope</code>.
              </p>
            </div>
            <div className="p-4 rounded-lg bg-[var(--ae-bg-elevated)] border border-[var(--ae-border-subtle)]">
              <p className="font-medium text-[var(--ae-text-primary)] mb-1">Version Pinning &amp; 1-Click Rollback</p>
              <p>
                Pin a plugin to a specific release (<code className="bg-[var(--ae-bg-elevated)] text-[var(--ae-text-primary)] px-1 rounded">PUT /api/plugins/aelion/:packageId/pin</code>)
                or revert immediately to the previous known-good version via{' '}
                <code className="bg-[var(--ae-bg-elevated)] text-[var(--ae-text-primary)] px-1 rounded">POST /api/plugins/:id/rollback</code>.
              </p>
            </div>
            <div className="p-4 rounded-lg bg-[var(--ae-bg-elevated)] border border-[var(--ae-border-subtle)]">
              <p className="font-medium text-[var(--ae-text-primary)] mb-1">Fleet JAR Drift Inventory</p>
              <p>
                Scan installed plugin JARs and SHA-256 digests across all connected nodes using{' '}
                <code className="bg-[var(--ae-bg-elevated)] text-[var(--ae-text-primary)] px-1 rounded">GET /api/plugins/inventory</code>.
                Any server running an unexpected version is surfaced in the Dashboard incident strip
                and the Fleet JAR Drift Inventory table.
              </p>
            </div>
            <div className="p-4 rounded-lg bg-[var(--ae-bg-elevated)] border border-[var(--ae-border-subtle)]">
              <p className="font-medium text-[var(--ae-text-primary)] mb-1">Custom Source Group Sync</p>
              <p>
                Trigger manual update checks (<code className="bg-[var(--ae-bg-elevated)] text-[var(--ae-text-primary)] px-1 rounded">POST /api/plugins/check-updates</code>)
                and push custom plugin sources to an entire server group with{' '}
                <code className="bg-[var(--ae-bg-elevated)] text-[var(--ae-text-primary)] px-1 rounded">POST /api/plugins/custom/:sourceId/sync-group/:groupId</code>.
              </p>
            </div>
          </div>
        </DocsCardContent>
      </DocsCard>

      <DocsAlert className="bg-[var(--ae-bg-elevated)] border-[var(--ae-border-subtle)]">
        <AlertCircle strokeWidth={1.5} className="h-4 w-4 text-[var(--ae-status-warn)]" />
        <DocsAlertTitle className="text-[var(--ae-status-warn)]">Planned add-ons</DocsAlertTitle>
        <DocsAlertDescription className="text-[var(--ae-text-secondary)]">
          A panel add-on system for infrastructure features such as hypervisors is planned, but it is not shipping today.
        </DocsAlertDescription>
      </DocsAlert>

      <DocsCard className="bg-[var(--ae-bg-elevated)] border-[var(--ae-border-subtle)]">
        <DocsCardContent className="pt-6 text-sm text-[var(--ae-text-secondary)]">
          <Tag className="bg-[var(--ae-bg-elevated)] text-[var(--ae-text-secondary)] border-[var(--ae-border-subtle)] mr-2">Tip</Tag>
          Keep plugin versions and dependencies documented in your template notes so every new server uses the same set.
        </DocsCardContent>
      </DocsCard>
    </div>
  )
}
