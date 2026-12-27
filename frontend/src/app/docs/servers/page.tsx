import { DocsCard, DocsCardContent, DocsCardDescription, DocsCardHeader, DocsCardTitle } from '@/components/docs'
import { Tag } from '@/ui'
import { Metadata } from 'next'
import Link from 'next/link'
import { ArrowRight, FileText, FolderOpen, Info, Layers, Lock, Package, Play, Plus, RotateCcw, Server, Square, Terminal } from 'lucide-react'

export const metadata: Metadata = {
  title: 'Server Management - Aelion Cloud',
  description: 'Create and manage Minecraft servers with Aelion Cloud',
}

export default function ServersOverviewPage() {
  return (
    <div className="space-y-8">
      <div>
        <div className="flex items-center gap-3 mb-2">
          <Server strokeWidth={1.5} className="h-8 w-8 text-[var(--ae-text-secondary)]" />
          <h1 className="text-3xl font-medium text-[var(--ae-text-primary)]">Server Management</h1>
        </div>
        <p className="text-[var(--ae-text-secondary)]">
          Create, configure, and operate Minecraft servers on daemon nodes.
        </p>
      </div>

      <div className="grid gap-4 md:grid-cols-3">
        {[
          { href: '/docs/servers/creating', icon: Plus, title: 'Creating Servers', desc: 'Create Minecraft server instances.' },
          { href: '/docs/servers/console', icon: Terminal, title: 'Server Console', desc: 'Stream output and send commands.' },
          { href: '/docs/servers/files', icon: FolderOpen, title: 'File Manager', desc: 'Browse and edit server files.' },
        ].map((item) => (
          <Link key={item.href} href={item.href}>
            <DocsCard className="h-full border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)] hover:bg-[var(--ae-bg-hover)] transition-[color,background-color,border-color] duration-[var(--ae-duration-fast)] ease-[var(--ae-ease)] cursor-pointer group">
              <DocsCardHeader>
                <div className="flex items-center justify-between">
                  <item.icon className="h-6 w-6 text-[var(--ae-text-secondary)]" />
                  <ArrowRight strokeWidth={1.5} className="h-4 w-4 text-[var(--ae-text-secondary)] group-hover:text-[var(--ae-text-primary)]" />
                </div>
                <DocsCardTitle className="text-[var(--ae-text-primary)]">{item.title}</DocsCardTitle>
              </DocsCardHeader>
              <DocsCardContent>
                <DocsCardDescription className="text-[var(--ae-text-secondary)]">{item.desc}</DocsCardDescription>
              </DocsCardContent>
            </DocsCard>
          </Link>
        ))}
      </div>

      <DocsCard className="border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)]">
        <DocsCardHeader>
          <DocsCardTitle className="text-[var(--ae-text-primary)]">Server controls</DocsCardTitle>
          <DocsCardDescription className="text-[var(--ae-text-secondary)]">Basic lifecycle actions</DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent>
          <div className="grid gap-4 md:grid-cols-2 lg:grid-cols-4">
            {[
              { icon: Play, title: 'Start', desc: 'Start a stopped server.' },
              { icon: Square, title: 'Stop', desc: 'Gracefully stop a running server.' },
              { icon: RotateCcw, title: 'Restart', desc: 'Stop and start the server.' },
              { icon: FileText, title: 'Configure', desc: 'Edit Server, Config, Advanced, and Files.' },
            ].map((item) => (
              <div key={item.title} className="p-4 rounded-lg bg-[var(--ae-bg-elevated)] border border-[var(--ae-border-subtle)]">
                <div className="flex items-center gap-2 mb-2">
                  <item.icon className="h-5 w-5 text-[var(--ae-status-live)]" />
                  <span className="font-medium text-[var(--ae-text-primary)]">{item.title}</span>
                </div>
                <p className="text-sm text-[var(--ae-text-secondary)]">{item.desc}</p>
              </div>
            ))}
          </div>
        </DocsCardContent>
      </DocsCard>

      <DocsCard className="border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)]">
        <DocsCardHeader>
          <DocsCardTitle className="text-[var(--ae-text-primary)]">Key features</DocsCardTitle>
        </DocsCardHeader>
        <DocsCardContent>
          <ul className="space-y-3 text-[var(--ae-text-secondary)]">
            <li>- <strong className="text-[var(--ae-text-primary)]">Minecraft software:</strong> Vanilla, Paper, Velocity, BungeeCord, and custom JAR workflows.</li>
            <li>- <strong className="text-[var(--ae-text-primary)]">Recent servers:</strong> The last five servers you open appear under Servers in the dashboard sidebar.</li>
            <li>- <strong className="text-[var(--ae-text-primary)]">Provisioning defaults:</strong> New servers can use configured default memory, player, port, and software values.</li>
            <li>- <strong className="text-[var(--ae-text-primary)]">Realtime console:</strong> Live output and command send over Connect-RPC.</li>
            <li>- <strong className="text-[var(--ae-text-primary)]">Config tab:</strong> Visual editors for <code className="bg-[var(--ae-bg-elevated)] text-[var(--ae-text-primary)] px-1 rounded">server.properties</code>, ops, whitelist, bans, and proxy primary configs. Panel max players / port in Edit Server can differ from file values.</li>
            <li>- <strong className="text-[var(--ae-text-primary)]">Advanced tab:</strong> JVM args and lifecycle toggles (auto-start, restart on crash). Structural fields stay in Edit Server.</li>
            <li>- <strong className="text-[var(--ae-text-primary)]">File manager:</strong> List, read, write, create directories, move, copy, and delete server files.</li>
            <li>- <strong className="text-[var(--ae-text-primary)]">Snapshots:</strong> Server file snapshots and snapshot scheduling live under Snapshots &amp; Recovery.</li>
            <li>- <strong className="text-[var(--ae-text-primary)]">Whitelist and bans:</strong> Prefer the Config tab, or use Minecraft commands / Files for raw edits.</li>
          </ul>
        </DocsCardContent>
      </DocsCard>

      <DocsCard className="border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)]">
        <DocsCardHeader>
          <DocsCardTitle className="flex items-center gap-2 text-[var(--ae-text-primary)]">
            <Layers strokeWidth={1.5} className="h-5 w-5 text-[var(--ae-text-secondary)]" />
            Server groups
          </DocsCardTitle>
          <DocsCardDescription className="text-[var(--ae-text-secondary)]">Organization, ACL inheritance, and optional auto-scaling</DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent className="space-y-3 text-[var(--ae-text-secondary)]">
          <p>
            Server Groups organize related servers and can provide inherited access through group membership.
            Groups may also be configured for auto-scaling from templates.
          </p>
          <div className="flex items-start gap-2 p-3 rounded-lg bg-[var(--ae-bg-elevated)] border border-[var(--ae-border-subtle)]">
            <Info strokeWidth={1.5} className="h-4 w-4 text-[var(--ae-text-primary)] mt-0.5" />
            <p className="text-sm">Group-managed servers are ephemeral capacity; put reusable data in templates or snapshots.</p>
          </div>
        </DocsCardContent>
      </DocsCard>

      <DocsCard className="border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)]">
        <DocsCardHeader>
          <DocsCardTitle className="flex items-center gap-2 text-[var(--ae-text-primary)]">
            <Package strokeWidth={1.5} className="h-5 w-5 text-[var(--ae-text-secondary)]" />
            Server templates
          </DocsCardTitle>
        </DocsCardHeader>
        <DocsCardContent className="space-y-3 text-[var(--ae-text-secondary)]">
          <p>
            Templates are reusable Minecraft server file sets. They can include configs, plugin folders,
            custom JARs, and an entry point JAR for startup.
          </p>
          <p>
            Creating a standalone server from a template copies those files once. The new server is then a normal
            standalone instance and is not updated when you edit the template. Groups stay linked to a template and
            pick up new revisions through template rollout.
          </p>
        </DocsCardContent>
      </DocsCard>

      <DocsCard className="bg-[var(--ae-bg-elevated)] border-[var(--ae-border-subtle)]">
        <DocsCardHeader>
          <DocsCardTitle className="flex items-center gap-2 text-[var(--ae-status-warn)]">
            <Lock strokeWidth={1.5} className="h-5 w-5 text-[var(--ae-status-warn)]" />
            Group-managed servers
            <Tag className="bg-[var(--ae-bg-elevated)] text-[var(--ae-status-warn)] border-[var(--ae-border-subtle)]">Auto-scaling</Tag>
          </DocsCardTitle>
        </DocsCardHeader>
        <DocsCardContent className="space-y-2 text-sm text-[var(--ae-text-secondary)]">
          <p>Group-managed servers are created by the scaler and have restricted direct controls.</p>
          <ul className="space-y-1">
            <li>- Do not store durable-only state on disposable group instances.</li>
            <li>- Use templates for repeatable files and Snapshots for recoverable server data.</li>
            <li>- Multi-select Stop and Delete skip group-managed servers; Restart and Multi Console remain available when running.</li>
            <li>- Manage capacity from the Server Groups scaler, not by bulk-stopping ephemeral members.</li>
          </ul>
        </DocsCardContent>
      </DocsCard>
    </div>
  )
}
