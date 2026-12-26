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
          <Puzzle className="h-8 w-8 text-muted-foreground" />
          <h1 className="text-3xl font-bold text-foreground">Minecraft Plugins</h1>
        </div>
        <p className="text-muted-foreground">
          Use server file management and templates to install Minecraft plugins.
        </p>
      </div>

      <Card className="border-border bg-card">
        <CardHeader>
          <CardTitle className="flex items-center gap-2 text-foreground">
            <FolderOpen className="h-5 w-5 text-muted-foreground" />
            How plugins work today
          </CardTitle>
          <CardDescription className="text-muted-foreground">Minecraft plugin files, not panel extensions</CardDescription>
        </CardHeader>
        <CardContent className="space-y-4 text-muted-foreground">
          <p>
            Aelion Cloud does not ship a panel plugin runtime, event hook system, or hypervisor plugin system.
            In the current product, &quot;plugins&quot; means Minecraft server plugins placed in a server or template
            <code className="bg-muted text-foreground px-1 rounded ml-1">plugins/</code> folder.
          </p>
          <div className="grid gap-4 md:grid-cols-2">
            <div className="p-4 rounded-lg bg-muted/50 border border-border">
              <div className="flex items-center gap-2 mb-2">
                <Upload className="h-4 w-4 text-emerald-600 dark:text-emerald-400" />
                <span className="font-medium text-foreground">Server file manager</span>
              </div>
              <p className="text-sm">Upload plugin JARs to an existing server&apos;s <code className="bg-muted text-foreground px-1 rounded">plugins/</code> directory, then restart the server.</p>
            </div>
            <div className="p-4 rounded-lg bg-muted/50 border border-border">
              <div className="flex items-center gap-2 mb-2">
                <Package className="h-4 w-4 text-muted-foreground" />
                <span className="font-medium text-foreground">Templates</span>
              </div>
              <p className="text-sm">Add plugin JARs and config folders to a template so new Minecraft servers receive the same plugin set.</p>
            </div>
          </div>
        </CardContent>
      </Card>

      <Card className="border-border bg-card">
        <CardHeader>
          <CardTitle className="text-foreground">Typical workflow</CardTitle>
          <CardDescription className="text-muted-foreground">Paper, Spigot, and compatible plugin servers</CardDescription>
        </CardHeader>
        <CardContent>
          <ol className="space-y-3 text-muted-foreground list-decimal list-inside">
            <li>Use server software that supports plugins, such as Paper or a custom compatible JAR.</li>
            <li>Open the server&apos;s File Manager or the template editor.</li>
            <li>Create or open <code className="bg-muted text-foreground px-1 rounded">plugins/</code>.</li>
            <li>Upload plugin JARs and any required config files.</li>
            <li>Restart the Minecraft server so the server software loads them.</li>
          </ol>
        </CardContent>
      </Card>

      <Card className="border-border bg-card">
        <CardHeader>
          <CardTitle className="text-foreground">Declarative Plugin Scoping, Pinning &amp; Rollback</CardTitle>
          <CardDescription className="text-muted-foreground">
            Fleet-wide managed plugin lifecycle from Admin → Plugins
          </CardDescription>
        </CardHeader>
        <CardContent className="space-y-4 text-sm text-muted-foreground">
          <p>
            In addition to manual uploads and templates, administrators can manage Aelion and
            custom plugin sources centrally in <strong className="text-foreground">Admin → Plugins</strong>:
          </p>
          <div className="grid gap-3 md:grid-cols-2">
            <div className="p-4 rounded-lg bg-muted/50 border border-border">
              <p className="font-medium text-foreground mb-1">Declarative Scope Rules</p>
              <p>
                Set each package to <code className="bg-muted text-foreground px-1 rounded">global</code>,{' '}
                <code className="bg-muted text-foreground px-1 rounded">scoped</code> (filter by
                group type, group IDs, tags, or specific servers with explicit exclusions), or{' '}
                <code className="bg-muted text-foreground px-1 rounded">manual</code> via{' '}
                <code className="bg-muted text-foreground px-1 rounded">PUT /api/plugins/aelion/:packageId/scope</code>.
              </p>
            </div>
            <div className="p-4 rounded-lg bg-muted/50 border border-border">
              <p className="font-medium text-foreground mb-1">Version Pinning &amp; 1-Click Rollback</p>
              <p>
                Pin a plugin to a specific release (<code className="bg-muted text-foreground px-1 rounded">PUT /api/plugins/aelion/:packageId/pin</code>)
                or revert immediately to the previous known-good version via{' '}
                <code className="bg-muted text-foreground px-1 rounded">POST /api/plugins/:id/rollback</code>.
              </p>
            </div>
            <div className="p-4 rounded-lg bg-muted/50 border border-border">
              <p className="font-medium text-foreground mb-1">Fleet JAR Drift Inventory</p>
              <p>
                Scan installed plugin JARs and SHA-256 digests across all connected nodes using{' '}
                <code className="bg-muted text-foreground px-1 rounded">GET /api/plugins/inventory</code>.
                Any server running an unexpected version is surfaced in the Dashboard incident strip
                and the Fleet JAR Drift Inventory table.
              </p>
            </div>
            <div className="p-4 rounded-lg bg-muted/50 border border-border">
              <p className="font-medium text-foreground mb-1">Custom Source Group Sync</p>
              <p>
                Trigger manual update checks (<code className="bg-muted text-foreground px-1 rounded">POST /api/plugins/check-updates</code>)
                and push custom plugin sources to an entire server group with{' '}
                <code className="bg-muted text-foreground px-1 rounded">POST /api/plugins/custom/:sourceId/sync-group/:groupId</code>.
              </p>
            </div>
          </div>
        </CardContent>
      </Card>

      <Alert className="bg-muted/60 border-border">
        <AlertCircle className="h-4 w-4 text-amber-600 dark:text-amber-400" />
        <AlertTitle className="text-amber-600 dark:text-amber-400">Planned add-ons</AlertTitle>
        <AlertDescription className="text-muted-foreground">
          A panel add-on system for infrastructure features such as hypervisors is planned, but it is not shipping today.
        </AlertDescription>
      </Alert>

      <Card className="bg-muted/60 border-border">
        <CardContent className="pt-6 text-sm text-muted-foreground">
          <Badge className="bg-muted text-muted-foreground border-border mr-2">Tip</Badge>
          Keep plugin versions and dependencies documented in your template notes so every new server uses the same set.
        </CardContent>
      </Card>
    </div>
  )
}
