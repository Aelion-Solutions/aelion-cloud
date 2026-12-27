import { DocsCard, DocsCardContent, DocsCardDescription, DocsCardHeader, DocsCardTitle, DocsCode } from '@/components/docs'
import { Metadata } from 'next'
import { AlertCircle, Info, Layers, Pin, Send, Terminal } from 'lucide-react'

export const metadata: Metadata = {
  title: 'Server Console - Aelion Cloud',
  description: 'Use the live Minecraft server console',
}

export default function ServerConsolePage() {
  return (
    <div className="space-y-8">
      <div>
        <div className="flex items-center gap-3 mb-2">
          <Terminal strokeWidth={1.5} className="h-8 w-8 text-[var(--ae-text-secondary)]" />
          <h1 className="text-3xl font-medium text-[var(--ae-text-primary)]">Server Console</h1>
        </div>
        <p className="text-[var(--ae-text-secondary)]">
          Watch live output and send Minecraft commands through the panel.
        </p>
      </div>

      <DocsCard className="border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)]">
        <DocsCardHeader>
          <DocsCardTitle className="text-[var(--ae-text-primary)]">Live console stream</DocsCardTitle>
          <DocsCardDescription className="text-[var(--ae-text-secondary)]">Console output streams over Connect-RPC</DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent className="space-y-4 text-[var(--ae-text-secondary)]">
          <p>
            The console displays new server output while the server is running and the daemon is connected.
            Connection status is shown in the console header.
          </p>
          <div className="flex items-center gap-2 p-3 rounded-lg bg-[var(--ae-bg-elevated)] border border-[var(--ae-border-subtle)]">
            <Info strokeWidth={1.5} className="h-4 w-4 text-[var(--ae-status-live)]" />
            <span className="text-sm">Refresh the page or reconnect if the daemon drops offline.</span>
          </div>
        </DocsCardContent>
      </DocsCard>

      <div className="grid gap-4 md:grid-cols-2">
        <DocsCard className="border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)]">
          <DocsCardHeader>
            <DocsCardTitle className="flex items-center gap-2 text-[var(--ae-text-primary)]">
              <Send strokeWidth={1.5} className="h-5 w-5 text-[var(--ae-status-live)]" />
              Send commands
            </DocsCardTitle>
          </DocsCardHeader>
          <DocsCardContent className="space-y-3 text-[var(--ae-text-secondary)]">
            <p>
              Type a command in the input field and press Enter or click Send.
              Commands are sent to the running Minecraft process.
              Use ↑ / ↓ to recall commands sent earlier in this browser tab (stored per server in session storage only).
            </p>
            <DocsCode lang="text" code={`say Hello everyone!
list
save-all
stop`} />
          </DocsCardContent>
        </DocsCard>

        <DocsCard className="border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)]">
          <DocsCardHeader>
            <DocsCardTitle className="flex items-center gap-2 text-[var(--ae-text-primary)]">
              <Pin strokeWidth={1.5} className="h-5 w-5 text-[var(--ae-text-secondary)]" />
              Auto-scroll
            </DocsCardTitle>
          </DocsCardHeader>
          <DocsCardContent className="space-y-3 text-[var(--ae-text-secondary)]">
            <p>
              Use the Auto-scroll toggle to follow new output automatically.
              Turn it off when you need to inspect earlier lines without the view jumping.
            </p>
            <ul className="space-y-1 text-sm">
              <li>- On: follows the newest output.</li>
              <li>- Off: keeps your current scroll position.</li>
            </ul>
          </DocsCardContent>
        </DocsCard>
      </div>

      <DocsCard className="border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)]">
        <DocsCardHeader>
          <DocsCardTitle className="flex items-center gap-2 text-[var(--ae-text-primary)]">
            <Layers strokeWidth={1.5} className="h-5 w-5 text-[var(--ae-status-active)]" />
            Multi Console Mode
          </DocsCardTitle>
          <DocsCardDescription className="text-[var(--ae-text-secondary)]">
            Run one command on multiple selected servers
          </DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent className="space-y-3 text-[var(--ae-text-secondary)]">
          <p>
            On the Servers page, select multiple servers and choose <strong className="text-[var(--ae-text-primary)]">Multi Console</strong>.
            Only running servers are included (up to 20 per session).
          </p>
          <ul className="space-y-1 text-sm">
            <li>- Merged view prefixes each line with the server name.</li>
            <li>- Focus a server chip to inspect that server&apos;s scrollback.</li>
            <li>- The shared command bar still fans out to all running servers in the selection.</li>
            <li>- Clear resets the local view only; it does not wipe persisted console history on every server.</li>
            <li>- Group-managed (Auto) servers can receive console commands when they are running.</li>
          </ul>
        </DocsCardContent>
      </DocsCard>

      <DocsCard className="bg-[var(--ae-bg-elevated)] border-[var(--ae-border-subtle)]">
        <DocsCardHeader>
          <DocsCardTitle className="flex items-center gap-2 text-[var(--ae-status-warn)]">
            <AlertCircle strokeWidth={1.5} className="h-5 w-5 text-[var(--ae-status-warn)]" />
            Troubleshooting
          </DocsCardTitle>
        </DocsCardHeader>
        <DocsCardContent>
          <ul className="space-y-2 text-sm text-[var(--ae-text-secondary)]">
            <li><strong className="text-[var(--ae-text-primary)]">No output:</strong> confirm the server is running and the daemon is online.</li>
            <li><strong className="text-[var(--ae-text-primary)]">Command rejected:</strong> confirm your server access level allows console control.</li>
            <li><strong className="text-[var(--ae-text-primary)]">Delayed output:</strong> high load or network latency can delay stream updates.</li>
            <li><strong className="text-[var(--ae-text-primary)]">Partial multi-console send:</strong> some targets may fail while others succeed; check the toast summary.</li>
          </ul>
        </DocsCardContent>
      </DocsCard>
    </div>
  )
}
