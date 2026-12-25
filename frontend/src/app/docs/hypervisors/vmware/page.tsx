import { Metadata } from 'next'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'
import { Badge } from '@/components/ui/badge'
import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert'
import { AlertCircle, Cloud, Wrench } from 'lucide-react'

export const metadata: Metadata = {
  title: 'VMware ESXi (Planned) - Aelion Cloud',
  description: 'Planned VMware ESXi support status',
}

export default function VMwarePage() {
  return (
    <div className="space-y-8">
      <div>
        <div className="flex items-center gap-3 mb-2">
          <Cloud className="h-8 w-8 text-amber-600 dark:text-amber-400" />
          <h1 className="text-3xl font-bold text-foreground">VMware ESXi</h1>
          <Badge className="bg-muted text-amber-600 dark:text-amber-400 border-border">Planned / not available</Badge>
        </div>
        <p className="text-muted-foreground">
          VMware and vSphere integration is planned for a future add-on system, but it does not ship today.
        </p>
      </div>

      <Alert className="bg-muted/60 border-border">
        <AlertCircle className="h-4 w-4 text-amber-600 dark:text-amber-400" />
        <AlertTitle className="text-amber-600 dark:text-amber-400">No current VMware integration</AlertTitle>
        <AlertDescription className="text-muted-foreground">
          Aelion Cloud does not connect to vCenter or ESXi, clone templates, run vMotion, or manage VMware networking.
        </AlertDescription>
      </Alert>

      <Card className="border-border bg-card">
        <CardHeader>
          <CardTitle className="flex items-center gap-2 text-foreground">
            <Wrench className="h-5 w-5 text-muted-foreground" />
            What to do today
          </CardTitle>
          <CardDescription className="text-muted-foreground">Treat VMware guests as normal nodes</CardDescription>
        </CardHeader>
        <CardContent className="space-y-3 text-muted-foreground">
          <p>
            If your infrastructure runs on VMware, provision the virtual machine yourself and install
            the Aelion daemon inside the guest operating system.
          </p>
          <ul className="list-disc list-inside space-y-2">
            <li>Allocate CPU, memory, storage, and networking in VMware tools.</li>
            <li>Install Java and the daemon on the guest.</li>
            <li>Register the node from the Aelion panel before creating servers.</li>
          </ul>
        </CardContent>
      </Card>

      <Card className="bg-muted/60 border-border">
        <CardHeader>
          <CardTitle className="text-muted-foreground">Future direction</CardTitle>
        </CardHeader>
        <CardContent className="text-muted-foreground">
          VMware support may arrive through a future add-on or hypervisor system. Until then,
          keep VMware lifecycle automation outside Aelion Cloud.
        </CardContent>
      </Card>
    </div>
  )
}
