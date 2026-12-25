import { Metadata } from 'next'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'
import { Badge } from '@/components/ui/badge'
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
          <Plus className="h-8 w-8 text-muted-foreground" />
          <h1 className="text-3xl font-bold text-foreground">Creating Servers</h1>
        </div>
        <p className="text-muted-foreground">
          Create Minecraft server instances on registered daemon nodes.
        </p>
      </div>

      <Card className="border-border bg-card">
        <CardHeader>
          <CardTitle className="text-foreground">Create form fields</CardTitle>
          <CardDescription className="text-muted-foreground">Current fields used by the shipped create flow</CardDescription>
        </CardHeader>
        <CardContent>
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
              <div key={item.title} className="p-4 rounded-lg bg-muted/50 border border-border">
                <div className="flex items-center gap-2 mb-2">
                  <item.icon className="h-4 w-4 text-muted-foreground" />
                  <span className="font-medium text-foreground">{item.title}</span>
                </div>
                <p className="text-sm text-muted-foreground">{item.desc}</p>
              </div>
            ))}
          </div>
        </CardContent>
      </Card>

      <div className="space-y-4">
        <h2 className="text-xl font-semibold text-foreground">Creation flow</h2>
        {[
          ['1', 'Open Servers', 'Go to Servers and choose Create Server.'],
          ['2', 'Choose placement', 'Select the node and optional template.'],
          ['3', 'Configure Minecraft', 'Choose software, memory, max players, port behavior, and related server settings.'],
          ['4', 'Create', 'Submit the form. Provisioning runs through backend jobs and daemon actions.'],
        ].map(([step, title, desc]) => (
          <Card key={step} className="border-border bg-card">
            <CardContent className="p-4">
              <div className="flex items-start gap-3">
                <Badge className="h-8 w-8 flex items-center justify-center rounded-full bg-muted text-foreground shrink-0">{step}</Badge>
                <div>
                  <h3 className="font-medium text-foreground">{title}</h3>
                  <p className="text-sm text-muted-foreground">{desc}</p>
                </div>
              </div>
            </CardContent>
          </Card>
        ))}
      </div>

      <Card className="border-border bg-card">
        <CardHeader>
          <CardTitle className="text-foreground">Templates</CardTitle>
          <CardDescription className="text-muted-foreground">Reusable Minecraft server files</CardDescription>
        </CardHeader>
        <CardContent className="space-y-3 text-muted-foreground">
          <p>
            Templates can include server configs, plugin folders, custom JARs, and an entry point JAR.
            When a template entry point is configured, provisioning starts that JAR instead of downloading default software.
            For standalone servers the copy happens once at create time; later template edits do not update that server.
          </p>
          <div className="flex items-start gap-2 p-3 rounded-lg bg-muted/60 border border-border">
            <Info className="h-4 w-4 text-foreground/90 mt-0.5" />
            <p className="text-sm">
              Template files are copied to the daemon node as part of provisioning and job progress is shown in the Jobs drawer.
            </p>
          </div>
        </CardContent>
      </Card>

      <Card className="border-border bg-card">
        <CardHeader>
          <CardTitle className="text-foreground">Game server groups</CardTitle>
          <CardDescription className="text-muted-foreground">Auto-scaled ephemeral capacity</CardDescription>
        </CardHeader>
        <CardContent className="space-y-3 text-muted-foreground">
          <p>
            Game Server Groups create ephemeral group-managed servers from a template for elastic capacity.
            Standalone servers are created separately and are not assigned into groups from the create form.
            Bulk Stop and Delete from the Servers list skip group-managed members; Restart and Multi Console
            remain available when those instances are running.
          </p>
        </CardContent>
      </Card>

      <Card className="bg-muted/60 border-border">
        <CardContent className="pt-6">
          <div className="flex items-start gap-2 text-sm text-muted-foreground">
            <CheckCircle2 className="h-4 w-4 text-emerald-600 dark:text-emerald-400 mt-0.5" />
            <span>
              There is no CPU percentage field in the current create docs. Size CPU at the node/host level and use memory,
              player count, ports, software, node, and template settings in the create flow.
            </span>
          </div>
        </CardContent>
      </Card>
    </div>
  )
}
