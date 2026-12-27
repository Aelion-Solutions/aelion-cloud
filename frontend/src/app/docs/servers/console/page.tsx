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
import {
  AlertCircle,
  Download,
  Filter,
  Layers,
  Megaphone,
  Moon,
  Search,
  Send,
  Terminal,
  Users,
} from 'lucide-react'

export const metadata: Metadata = {
  title: 'Server Console - Aelion Cloud',
  description: 'Stream live Minecraft server logs, filter output, broadcast messages, and run Multi Console',
}

export default function ServerConsolePage() {
  return (
    <div className="space-y-8">
      <div>
        <div className="mb-2 flex items-center gap-3">
          <Terminal strokeWidth={1.5} aria-hidden="true" className="h-8 w-8 text-[var(--ae-text-secondary)]" />
          <h1 className="text-3xl font-medium text-[var(--ae-text-primary)]">Server Console</h1>
        </div>
        <p className="text-[var(--ae-text-secondary)]">
          Inspect live Minecraft output, filter logs, send commands, and manage multiple consoles at once.
        </p>
      </div>

      <DocsCard>
        <DocsCardHeader>
          <DocsCardTitle>Console capabilities</DocsCardTitle>
          <DocsCardDescription>Live Connect-RPC streaming with built-in filtering and presence</DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent>
          <div className="grid gap-4 md:grid-cols-2">
            {[
              {
                icon: Filter,
                title: 'ANSI colors & level filter',
                desc: 'Renders ANSI terminal color codes directly in the log well. Filter lines by All, Info, Warn, or Error.',
              },
              {
                icon: Search,
                title: 'Search & match highlighting',
                desc: 'Type in the Filter logs input to narrow the feed, highlight matching substrings, and view the live match count.',
              },
              {
                icon: Users,
                title: 'Online player presence',
                desc: 'Shows connected players above the log well with 2D player heads, and renders inline player heads next to player mentions in console output.',
              },
              {
                icon: Moon,
                title: 'Dark console switch',
                desc: 'Switch between Chalk Slate light and Obsidian dark console surfaces independently of your global panel theme.',
              },
              {
                icon: Megaphone,
                title: 'Broadcast dialog',
                desc: 'Send announcements to all online players as a Chat Message, Screen Title (with optional subtitle), or Action Bar message.',
              },
              {
                icon: Download,
                title: 'Copy, export & auto-scroll',
                desc: 'Toggle Timestamps, Wrap, and Auto-scroll (with a Jump to latest button), copy filtered logs or warnings/errors only, download a .log file, or clear persisted history.',
              },
            ].map((item) => (
              <div
                key={item.title}
                className="rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-elevated)] p-4"
              >
                <div className="mb-1.5 flex items-center gap-2">
                  <item.icon
                    strokeWidth={1.5}
                    aria-hidden="true"
                    className="h-4 w-4 text-[var(--ae-text-secondary)]"
                  />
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
          <DocsCardTitle className="flex items-center gap-2">
            <Send strokeWidth={1.5} aria-hidden="true" className="h-5 w-5 text-[var(--ae-status-live)]" />
            Sending commands
          </DocsCardTitle>
          <DocsCardDescription>Quick commands and per-tab history</DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent className="space-y-4">
          <p>
            Type any Minecraft command in the bottom prompt and press <strong className="font-medium text-[var(--ae-text-primary)]">Enter</strong>.
            Use the <strong className="font-medium text-[var(--ae-text-primary)]">Up</strong> and{' '}
            <strong className="font-medium text-[var(--ae-text-primary)]">Down</strong> arrow keys to cycle through
            commands sent earlier in this browser tab.
          </p>
          <p>
            Built-in quick command chips (<code className="rounded bg-[var(--ae-bg-elevated)] px-1 text-[var(--ae-text-primary)]">tps</code>,{' '}
            <code className="rounded bg-[var(--ae-bg-elevated)] px-1 text-[var(--ae-text-primary)]">list</code>,{' '}
            <code className="rounded bg-[var(--ae-bg-elevated)] px-1 text-[var(--ae-text-primary)]">save-all</code>, and{' '}
            <code className="rounded bg-[var(--ae-bg-elevated)] px-1 text-[var(--ae-text-primary)]">whitelist list</code>) let
            you run common checks with a single click.
          </p>
          <DocsCode
            lang="text"
            code={`tps
list
save-all
whitelist list`}
          />
        </DocsCardContent>
      </DocsCard>

      <DocsCard>
        <DocsCardHeader>
          <DocsCardTitle className="flex items-center gap-2">
            <Layers strokeWidth={1.5} aria-hidden="true" className="h-5 w-5 text-[var(--ae-status-active)]" />
            Multi Console
          </DocsCardTitle>
          <DocsCardDescription>
            Stream and command up to 20 running servers at <code className="font-mono">/servers/multi-console</code>
          </DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent className="space-y-3">
          <p>
            On the <strong className="font-medium text-[var(--ae-text-primary)]">Servers</strong> page, select
            multiple running servers and choose <strong className="font-medium text-[var(--ae-text-primary)]">Multi Console</strong>.
          </p>
          <ul className="list-disc space-y-1.5 pl-5">
            <li><strong className="font-medium text-[var(--ae-text-primary)]">Merged view:</strong> prefixes each line with a color-coded server name tag.</li>
            <li><strong className="font-medium text-[var(--ae-text-primary)]">Focused view:</strong> click any server chip to inspect only that server&apos;s output, then choose whether commands go to the focused server or broadcast to all running targets.</li>
            <li><strong className="font-medium text-[var(--ae-text-primary)]">Local clear:</strong> clicking Clear resets the Multi Console screen buffer without wiping persisted server logs.</li>
            <li><strong className="font-medium text-[var(--ae-text-primary)]">Group-managed servers:</strong> running auto-scaled servers can join Multi Console sessions and receive commands.</li>
          </ul>
        </DocsCardContent>
      </DocsCard>

      <DocsAlert tone="warn">
        <AlertCircle strokeWidth={1.5} aria-hidden="true" className="h-4 w-4" />
        <DocsAlertTitle>Troubleshooting console streams</DocsAlertTitle>
        <DocsAlertDescription>
          <ul className="list-disc space-y-1.5 pl-5">
            <li><strong className="font-medium text-[var(--ae-text-primary)]">No output:</strong> verify the server is running and its host node is online.</li>
            <li><strong className="font-medium text-[var(--ae-text-primary)]">Disconnected banner:</strong> the stream reconnects automatically; click <strong className="font-medium text-[var(--ae-text-primary)]">Reconnect</strong> in the banner to retry immediately.</li>
            <li><strong className="font-medium text-[var(--ae-text-primary)]">Command rejected:</strong> confirm your role has <code className="rounded bg-[var(--ae-bg-elevated)] px-1 text-[var(--ae-text-primary)]">servers.execute</code> and at least <code className="rounded bg-[var(--ae-bg-elevated)] px-1 text-[var(--ae-text-primary)]">operator</code> access on the server.</li>
            <li><strong className="font-medium text-[var(--ae-text-primary)]">Partial Multi Console delivery:</strong> if a target stops mid-session, remaining servers still receive the command and a toast reports the success/failure count.</li>
          </ul>
        </DocsAlertDescription>
      </DocsAlert>
    </div>
  )
}
