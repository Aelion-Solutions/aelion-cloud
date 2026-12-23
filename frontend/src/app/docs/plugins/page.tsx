import { Metadata } from 'next'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'
import { Badge } from '@/components/ui/badge'
import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert'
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
          <Puzzle className="h-8 w-8 text-slate-400" />
          <h1 className="text-3xl font-bold text-white">Minecraft Plugins</h1>
        </div>
        <p className="text-slate-400">
          Use server file management and templates to install Minecraft plugins.
        </p>
      </div>

      <Card className="border-slate-700 bg-slate-800/50">
        <CardHeader>
          <CardTitle className="flex items-center gap-2 text-white">
            <FolderOpen className="h-5 w-5 text-slate-400" />
            How plugins work today
          </CardTitle>
          <CardDescription className="text-slate-400">Minecraft plugin files, not panel extensions</CardDescription>
        </CardHeader>
        <CardContent className="space-y-4 text-slate-400">
          <p>
            Aelion Cloud does not ship a panel plugin runtime, event hook system, or hypervisor plugin system.
            In the current product, &quot;plugins&quot; means Minecraft server plugins placed in a server or template
            <code className="bg-slate-900 px-1 rounded ml-1">plugins/</code> folder.
          </p>
          <div className="grid gap-4 md:grid-cols-2">
            <div className="p-4 rounded-lg bg-slate-900/50 border border-slate-700">
              <div className="flex items-center gap-2 mb-2">
                <Upload className="h-4 w-4 text-emerald-400" />
                <span className="font-medium text-white">Server file manager</span>
              </div>
              <p className="text-sm">Upload plugin JARs to an existing server&apos;s <code className="bg-slate-800 px-1 rounded">plugins/</code> directory, then restart the server.</p>
            </div>
            <div className="p-4 rounded-lg bg-slate-900/50 border border-slate-700">
              <div className="flex items-center gap-2 mb-2">
                <Package className="h-4 w-4 text-slate-400" />
                <span className="font-medium text-white">Templates</span>
              </div>
              <p className="text-sm">Add plugin JARs and config folders to a template so new Minecraft servers receive the same plugin set.</p>
            </div>
          </div>
        </CardContent>
      </Card>

      <Card className="border-slate-700 bg-slate-800/50">
        <CardHeader>
          <CardTitle className="text-white">Typical workflow</CardTitle>
          <CardDescription className="text-slate-400">Paper, Spigot, and compatible plugin servers</CardDescription>
        </CardHeader>
        <CardContent>
          <ol className="space-y-3 text-slate-400 list-decimal list-inside">
            <li>Use server software that supports plugins, such as Paper or a custom compatible JAR.</li>
            <li>Open the server&apos;s File Manager or the template editor.</li>
            <li>Create or open <code className="bg-slate-900 px-1 rounded">plugins/</code>.</li>
            <li>Upload plugin JARs and any required config files.</li>
            <li>Restart the Minecraft server so the server software loads them.</li>
          </ol>
        </CardContent>
      </Card>

      <Alert className="bg-slate-800/60 border-slate-600">
        <AlertCircle className="h-4 w-4 text-amber-400" />
        <AlertTitle className="text-amber-400">Planned add-ons</AlertTitle>
        <AlertDescription className="text-slate-400">
          A panel add-on system for infrastructure features such as hypervisors is planned, but it is not shipping today.
        </AlertDescription>
      </Alert>

      <Card className="bg-slate-800/60 border-slate-600">
        <CardContent className="pt-6 text-sm text-slate-400">
          <Badge className="bg-slate-700/50 text-slate-400 border-slate-600 mr-2">Tip</Badge>
          Keep plugin versions and dependencies documented in your template notes so every new server uses the same set.
        </CardContent>
      </Card>
    </div>
  )
}
