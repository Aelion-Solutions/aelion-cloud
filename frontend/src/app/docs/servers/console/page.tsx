import { Metadata } from 'next'
import { DocsCode } from '@/components/docs'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'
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
          <Terminal className="h-8 w-8 text-slate-400" />
          <h1 className="text-3xl font-bold text-white">Server Console</h1>
        </div>
        <p className="text-slate-400">
          Watch live output and send Minecraft commands through the panel.
        </p>
      </div>

      <Card className="border-slate-700 bg-slate-800/50">
        <CardHeader>
          <CardTitle className="text-white">Live console stream</CardTitle>
          <CardDescription className="text-slate-400">Console output streams over Connect-RPC</CardDescription>
        </CardHeader>
        <CardContent className="space-y-4 text-slate-400">
          <p>
            The console displays new server output while the server is running and the daemon is connected.
            Connection status is shown in the console header.
          </p>
          <div className="flex items-center gap-2 p-3 rounded-lg bg-slate-800/60 border border-slate-600">
            <Info className="h-4 w-4 text-emerald-400" />
            <span className="text-sm">Refresh the page or reconnect if the daemon drops offline.</span>
          </div>
        </CardContent>
      </Card>

      <div className="grid gap-4 md:grid-cols-2">
        <Card className="border-slate-700 bg-slate-800/50">
          <CardHeader>
            <CardTitle className="flex items-center gap-2 text-white">
              <Send className="h-5 w-5 text-emerald-400" />
              Send commands
            </CardTitle>
          </CardHeader>
          <CardContent className="space-y-3 text-slate-400">
            <p>
              Type a command in the input field and press Enter or click Send.
              Commands are sent to the running Minecraft process.
              Use ↑ / ↓ to recall commands sent earlier in this browser tab (stored per server in session storage only).
            </p>
            <DocsCode lang="text" code={`say Hello everyone!
list
save-all
stop`} />
          </CardContent>
        </Card>

        <Card className="border-slate-700 bg-slate-800/50">
          <CardHeader>
            <CardTitle className="flex items-center gap-2 text-white">
              <Pin className="h-5 w-5 text-slate-400" />
              Auto-scroll
            </CardTitle>
          </CardHeader>
          <CardContent className="space-y-3 text-slate-400">
            <p>
              Use the Auto-scroll toggle to follow new output automatically.
              Turn it off when you need to inspect earlier lines without the view jumping.
            </p>
            <ul className="space-y-1 text-sm">
              <li>- On: follows the newest output.</li>
              <li>- Off: keeps your current scroll position.</li>
            </ul>
          </CardContent>
        </Card>
      </div>

      <Card className="border-slate-700 bg-slate-800/50">
        <CardHeader>
          <CardTitle className="flex items-center gap-2 text-white">
            <Layers className="h-5 w-5 text-sky-400" />
            Multi Console Mode
          </CardTitle>
          <CardDescription className="text-slate-400">
            Run one command on multiple selected servers
          </CardDescription>
        </CardHeader>
        <CardContent className="space-y-3 text-slate-400">
          <p>
            On the Servers page, select multiple servers and choose <strong className="text-white">Multi Console</strong>.
            Only running servers are included (up to 20 per session).
          </p>
          <ul className="space-y-1 text-sm">
            <li>- Merged view prefixes each line with the server name.</li>
            <li>- Focus a server chip to inspect that server&apos;s scrollback.</li>
            <li>- The shared command bar still fans out to all running servers in the selection.</li>
            <li>- Clear resets the local view only; it does not wipe persisted console history on every server.</li>
            <li>- Group-managed (Auto) servers can receive console commands when they are running.</li>
          </ul>
        </CardContent>
      </Card>

      <Card className="bg-slate-800/60 border-slate-600">
        <CardHeader>
          <CardTitle className="flex items-center gap-2 text-amber-400">
            <AlertCircle className="h-5 w-5 text-amber-400" />
            Troubleshooting
          </CardTitle>
        </CardHeader>
        <CardContent>
          <ul className="space-y-2 text-sm text-slate-400">
            <li><strong className="text-white">No output:</strong> confirm the server is running and the daemon is online.</li>
            <li><strong className="text-white">Command rejected:</strong> confirm your server access level allows console control.</li>
            <li><strong className="text-white">Delayed output:</strong> high load or network latency can delay stream updates.</li>
            <li><strong className="text-white">Partial multi-console send:</strong> some targets may fail while others succeed; check the toast summary.</li>
          </ul>
        </CardContent>
      </Card>
    </div>
  )
}
