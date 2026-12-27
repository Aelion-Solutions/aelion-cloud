import { DocsCard, DocsCardContent, DocsCardDescription, DocsCardHeader, DocsCardTitle } from '@/components/docs'
import { Tag } from '@/ui'
import { Metadata } from 'next'
import { CheckCircle2, FileText, HardDrive, Info, Network, Package, Plus, Server, Users } from 'lucide-react'

export const metadata: Metadata = {
  title: 'Creating Servers - Aelion Cloud',
  description: 'Create Minecraft servers with Aelion Cloud',
}

export default function CreatingServersPage() {
  return (
    <div className="space-y-8">
      <div>
        <div className="flex items-center gap-3 mb-2">
          <Plus strokeWidth={1.5} className="h-8 w-8 text-[var(--ae-text-secondary)]" />
          <h1 className="text-3xl font-medium text-[var(--ae-text-primary)]">Creating Servers</h1>
        </div>
        <p className="text-[var(--ae-text-secondary)]">
          Create Minecraft server instances on registered daemon nodes.
        </p>
      </div>

      <DocsCard className="border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)]">
        <DocsCardHeader>
          <DocsCardTitle className="text-[var(--ae-text-primary)]">Create form fields</DocsCardTitle>
          <DocsCardDescription className="text-[var(--ae-text-secondary)]">Current fields used by the shipped create flow</DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent>
          <div className="grid gap-4 md:grid-cols-2">
            {[
              { icon: FileText, title: 'Name', desc: 'Friendly server name shown in the panel.' },
              { icon: Server, title: 'Node', desc: 'Registered daemon node that will host the server.' },
              { icon: Package, title: 'Software', desc: 'Minecraft software such as Vanilla, Paper, Velocity, BungeeCord, or custom JAR.' },
              { icon: HardDrive, title: 'Memory', desc: 'RAM allocation used for the Java process.' },
              { icon: Users, title: 'Max players', desc: 'Player slot count used by server configuration and status.' },
              { icon: Network, title: 'Port', desc: 'Auto-assigned or manually selected primary Minecraft port.' },
              { icon: Package, title: 'Template', desc: 'Optional file bundle copied once at create time. The server is not linked afterward.' },
            ].map((item) => (
              <div key={item.title} className="p-4 rounded-lg bg-[var(--ae-bg-elevated)] border border-[var(--ae-border-subtle)]">
                <div className="flex items-center gap-2 mb-2">
                  <item.icon className="h-4 w-4 text-[var(--ae-text-secondary)]" />
                  <span className="font-medium text-[var(--ae-text-primary)]">{item.title}</span>
                </div>
                <p className="text-sm text-[var(--ae-text-secondary)]">{item.desc}</p>
              </div>
            ))}
          </div>
        </DocsCardContent>
      </DocsCard>

      <div className="space-y-4">
        <h2 className="text-xl font-semibold text-[var(--ae-text-primary)]">Creation flow</h2>
        {[
          ['1', 'Open Servers', 'Go to Servers and choose Create Server.'],
          ['2', 'Choose placement', 'Select the node and optional template.'],
          ['3', 'Configure Minecraft', 'Choose software, memory, max players, port behavior, and related server settings.'],
          ['4', 'Create', 'Submit the form. Provisioning runs through backend jobs and daemon actions.'],
        ].map(([step, title, desc]) => (
          <DocsCard key={step} className="border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)]">
            <DocsCardContent className="p-4">
              <div className="flex items-start gap-3">
                <Tag className="h-8 w-8 flex items-center justify-center rounded-full bg-[var(--ae-bg-elevated)] text-[var(--ae-text-primary)] shrink-0">{step}</Tag>
                <div>
                  <h3 className="font-medium text-[var(--ae-text-primary)]">{title}</h3>
                  <p className="text-sm text-[var(--ae-text-secondary)]">{desc}</p>
                </div>
              </div>
            </DocsCardContent>
          </DocsCard>
        ))}
      </div>

      <DocsCard className="border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)]">
        <DocsCardHeader>
          <DocsCardTitle className="text-[var(--ae-text-primary)]">Templates</DocsCardTitle>
          <DocsCardDescription className="text-[var(--ae-text-secondary)]">Reusable Minecraft server files</DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent className="space-y-3 text-[var(--ae-text-secondary)]">
          <p>
            Templates can include server configs, plugin folders, custom JARs, and an entry point JAR.
            When a template entry point is configured, provisioning starts that JAR instead of downloading default software.
            For standalone servers the copy happens once at create time; later template edits do not update that server.
          </p>
          <div className="flex items-start gap-2 p-3 rounded-lg bg-[var(--ae-bg-elevated)] border border-[var(--ae-border-subtle)]">
            <Info strokeWidth={1.5} className="h-4 w-4 text-[var(--ae-text-primary)] mt-0.5" />
            <p className="text-sm">
              Template files are copied to the daemon node as part of provisioning and job progress is shown in the Jobs drawer.
            </p>
          </div>
        </DocsCardContent>
      </DocsCard>

      <DocsCard className="border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)]">
        <DocsCardHeader>
          <DocsCardTitle className="text-[var(--ae-text-primary)]">Game server groups</DocsCardTitle>
          <DocsCardDescription className="text-[var(--ae-text-secondary)]">Auto-scaled ephemeral capacity</DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent className="space-y-3 text-[var(--ae-text-secondary)]">
          <p>
            Game Server Groups create ephemeral group-managed servers from a template for elastic capacity.
            Standalone servers are created separately and are not assigned into groups from the create form.
            Bulk Stop and Delete from the Servers list skip group-managed members; Restart and Multi Console
            remain available when those instances are running.
          </p>
        </DocsCardContent>
      </DocsCard>

      <DocsCard className="bg-[var(--ae-bg-elevated)] border-[var(--ae-border-subtle)]">
        <DocsCardContent className="pt-6">
          <div className="flex items-start gap-2 text-sm text-[var(--ae-text-secondary)]">
            <CheckCircle2 strokeWidth={1.5} className="h-4 w-4 text-[var(--ae-status-live)] mt-0.5" />
            <span>
              There is no CPU percentage field in the current create docs. Size CPU at the node/host level and use memory,
              player count, ports, software, node, and template settings in the create flow.
            </span>
          </div>
        </DocsCardContent>
      </DocsCard>
    </div>
  )
}
