import { Metadata } from 'next'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'
import { Badge } from '@/components/ui/badge'
import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert'
import { AlertCircle, Server, Wrench } from 'lucide-react'

export const metadata: Metadata = {
  title: 'Proxmox VE (Planned) - Aelion Cloud',
  description: 'Planned Proxmox VE support status',
}

export default function ProxmoxPage() {
  return (
    <div className="space-y-8">
      <div>
        <div className="flex items-center gap-3 mb-2">
          <Server className="h-8 w-8 text-amber-600 dark:text-amber-400" />
          <h1 className="text-3xl font-bold text-foreground">Proxmox VE</h1>
          <Badge className="bg-muted text-amber-600 dark:text-amber-400 border-border">Planned / not available</Badge>
        </div>
        <p className="text-muted-foreground">
          Proxmox VE support is a future add-on target and is not part of the shipped panel or daemon.
        </p>
      </div>

      <Alert className="bg-muted/60 border-border">
        <AlertCircle className="h-4 w-4 text-amber-600 dark:text-amber-400" />
        <AlertTitle className="text-amber-600 dark:text-amber-400">No current Proxmox integration</AlertTitle>
        <AlertDescription className="text-muted-foreground">
          Aelion Cloud does not create Proxmox VMs or LXC containers, connect to the Proxmox API,
          or manage Proxmox storage and networks today.
        </AlertDescription>
      </Alert>

      <Card className="border-border bg-card">
        <CardHeader>
          <CardTitle className="flex items-center gap-2 text-foreground">
            <Wrench className="h-5 w-5 text-muted-foreground" />
            What to do today
          </CardTitle>
          <CardDescription className="text-muted-foreground">Use Proxmox outside Aelion if it hosts your nodes</CardDescription>
        </CardHeader>
        <CardContent className="space-y-3 text-muted-foreground">
          <p>
            You can still run Aelion daemon nodes inside VMs or containers that you create and maintain in Proxmox.
            From Aelion&apos;s perspective, those machines are normal nodes.
          </p>
          <ul className="list-disc list-inside space-y-2">
            <li>Create and size the VM or container in Proxmox yourself.</li>
            <li>Install Java and the Aelion daemon on that machine.</li>
            <li>Register the daemon with the panel, then create Minecraft servers on the node.</li>
          </ul>
        </CardContent>
      </Card>

      <Card className="bg-muted/60 border-border">
        <CardHeader>
          <CardTitle className="text-muted-foreground">Future direction</CardTitle>
        </CardHeader>
        <CardContent className="text-muted-foreground">
          A future add-on or hypervisor system may automate infrastructure provisioning, but no configuration
          schema or API contract is available yet.
        </CardContent>
      </Card>
    </div>
  )
}
