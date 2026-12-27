import { DocsCard, DocsCardContent, DocsCardDescription, DocsCardHeader, DocsCardTitle } from '@/components/docs'
import { Tag } from '@/ui'
import { Metadata } from 'next'
import Link from 'next/link'
import { ArrowRight, Cpu, Gauge, HardDrive, Puzzle, Save, Send, Settings2, Wifi } from 'lucide-react'

export const metadata: Metadata = {
  title: 'Remote Configuration - Aelion Cloud',
  description: 'Manage daemon settings from the panel',
}

export default function NodeRemoteConfigPage() {
  return (
    <div className="space-y-8">
      <div>
        <div className="flex items-center gap-3 mb-2">
          <Settings2 strokeWidth={1.5} className="h-8 w-8 text-[var(--ae-text-secondary)]" />
          <h1 className="text-3xl font-medium text-[var(--ae-text-primary)]">Remote Configuration</h1>
        </div>
        <p className="text-[var(--ae-text-secondary)]">
          Save daemon settings in the panel and push them to connected nodes.
        </p>
      </div>

      <DocsCard className="border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)]">
        <DocsCardHeader>
          <DocsCardTitle className="text-[var(--ae-text-primary)]">Overview</DocsCardTitle>
          <DocsCardDescription className="text-[var(--ae-text-secondary)]">Centralized node settings without editing each host manually</DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent className="space-y-4">
          <p className="text-[var(--ae-text-secondary)]">
            Remote configuration is stored in the panel database. When a daemon is online,
            saved changes can be pushed over the existing Connect-RPC session.
          </p>
          <div className="grid gap-3 md:grid-cols-2">
            <div className="p-3 rounded-lg bg-[var(--ae-bg-elevated)] border border-[var(--ae-border-subtle)]">
              <div className="flex items-center gap-2 mb-1">
                <Save strokeWidth={1.5} className="h-4 w-4 text-[var(--ae-status-live)]" />
                <span className="font-medium text-[var(--ae-text-primary)]">Save</span>
              </div>
              <p className="text-sm text-[var(--ae-text-secondary)]">Persists config in the panel.</p>
            </div>
            <div className="p-3 rounded-lg bg-[var(--ae-bg-elevated)] border border-[var(--ae-border-subtle)]">
              <div className="flex items-center gap-2 mb-1">
                <Send strokeWidth={1.5} className="h-4 w-4 text-[var(--ae-text-secondary)]" />
                <span className="font-medium text-[var(--ae-text-primary)]">Push</span>
              </div>
              <p className="text-sm text-[var(--ae-text-secondary)]">Sends the saved config to a connected daemon.</p>
            </div>
          </div>
        </DocsCardContent>
      </DocsCard>

      <DocsCard className="border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)]">
        <DocsCardHeader>
          <DocsCardTitle className="text-[var(--ae-text-primary)]">Opening Remote Config</DocsCardTitle>
        </DocsCardHeader>
        <DocsCardContent className="space-y-3 text-[var(--ae-text-secondary)] text-sm">
          <ol className="list-decimal list-inside space-y-2">
            <li>Go to <strong className="text-[var(--ae-text-primary)]">Nodes</strong> in the dashboard.</li>
            <li>Open a node&apos;s menu or node detail page.</li>
            <li>Choose <strong className="text-[var(--ae-text-primary)]">Remote Config</strong>.</li>
          </ol>
          <p>
            Reading requires <Tag tone="neutral" className="text-xs">nodes.read</Tag>.
            Editing requires <Tag tone="neutral" className="text-xs ml-1">nodes.update</Tag>.
          </p>
        </DocsCardContent>
      </DocsCard>

      <DocsCard className="border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)]">
        <DocsCardHeader>
          <DocsCardTitle className="text-[var(--ae-text-primary)]">Configuration tabs</DocsCardTitle>
          <DocsCardDescription className="text-[var(--ae-text-secondary)]">Settings grouped in the remote config dialog</DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent>
          <div className="grid gap-3 md:grid-cols-2">
            {[
              { icon: Cpu, title: 'Resources', desc: 'CPU, memory, and disk warning thresholds.' },
              { icon: HardDrive, title: 'Snapshots', desc: 'Automatic snapshot interval, retention, and compression options.' },
              { icon: Gauge, title: 'Performance', desc: 'Heartbeat interval, timeout, console buffer size, and Java detection.' },
              { icon: Puzzle, title: 'Features', desc: 'Metrics collection, debug mode, and daemon feature toggles.' },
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

      <DocsCard className="border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)]">
        <DocsCardHeader>
          <DocsCardTitle className="flex items-center gap-2 text-[var(--ae-text-primary)]">
            <Wifi strokeWidth={1.5} className="h-5 w-5 text-[var(--ae-text-secondary)]" />
            Daemon side
          </DocsCardTitle>
        </DocsCardHeader>
        <DocsCardContent className="space-y-3 text-[var(--ae-text-secondary)] text-sm">
          <p>
            The daemon applies pushed config and caches a copy under its daemon data directory.
            Some changes apply immediately; others may require restarting the daemon process.
          </p>
          <p>
            If the daemon is offline when you save, the panel keeps the config so you can push it later.
          </p>
        </DocsCardContent>
      </DocsCard>

      <DocsCard className="bg-[var(--ae-bg-elevated)] border-[var(--ae-border-subtle)]">
        <DocsCardContent className="pt-6">
          <div className="flex items-center justify-between gap-4">
            <div>
              <p className="font-medium text-[var(--ae-text-primary)]">REST API</p>
              <p className="text-sm text-[var(--ae-text-secondary)]">Automate remote config with the nodes API.</p>
            </div>
            <Link href="/docs/api" className="flex items-center gap-1 text-[var(--ae-text-secondary)] hover:text-[var(--ae-text-primary)] text-sm">
              API Reference <ArrowRight strokeWidth={1.5} className="h-4 w-4" />
            </Link>
          </div>
        </DocsCardContent>
      </DocsCard>
    </div>
  )
}
