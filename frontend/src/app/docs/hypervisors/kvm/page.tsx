import { Metadata } from 'next'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'
import { Badge } from '@/components/ui/badge'
import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert'
import { AlertCircle, Layers, Wrench } from 'lucide-react'

export const metadata: Metadata = {
  title: 'KVM/QEMU (Planned) - Aelion Cloud',
  description: 'Planned KVM/QEMU support status',
}

export default function KVMPage() {
  return (
    <div className="space-y-8">
      <div>
        <div className="flex items-center gap-3 mb-2">
          <Layers className="h-8 w-8 text-amber-400" />
          <h1 className="text-3xl font-bold text-white">KVM/QEMU</h1>
          <Badge className="bg-slate-700/50 text-amber-400 border-slate-600">Planned / not available</Badge>
        </div>
        <p className="text-slate-400">
          KVM/QEMU or libvirt automation is planned for the future and is not available in the shipped daemon.
        </p>
      </div>

      <Alert className="bg-slate-800/60 border-slate-600">
        <AlertCircle className="h-4 w-4 text-amber-400" />
        <AlertTitle className="text-amber-400">No current libvirt integration</AlertTitle>
        <AlertDescription className="text-slate-400">
          Aelion Cloud does not manage libvirt sockets, VM images, storage pools, bridges,
          GPU passthrough, or KVM snapshots today.
        </AlertDescription>
      </Alert>

      <Card className="border-slate-700 bg-slate-800/50">
        <CardHeader>
          <CardTitle className="flex items-center gap-2 text-white">
            <Wrench className="h-5 w-5 text-slate-400" />
            What to do today
          </CardTitle>
          <CardDescription className="text-slate-400">Run the daemon on Linux hosts or guests</CardDescription>
        </CardHeader>
        <CardContent className="space-y-3 text-slate-400">
          <p>
            You can use KVM/QEMU outside Aelion to create machines that host daemon nodes.
            Aelion only needs the daemon to be installed, registered, and able to run Minecraft processes.
          </p>
          <ul className="list-disc list-inside space-y-2">
            <li>Provision the VM or physical host with your own tooling.</li>
            <li>Install Java and the daemon on the machine.</li>
            <li>Expose Minecraft ports for players and keep daemon-to-panel connectivity working.</li>
          </ul>
        </CardContent>
      </Card>

      <Card className="bg-slate-800/60 border-slate-600">
        <CardHeader>
          <CardTitle className="text-slate-400">Future direction</CardTitle>
        </CardHeader>
        <CardContent className="text-slate-400">
          A future hypervisor add-on may define KVM automation. No config file, command syntax,
          or API surface is available yet.
        </CardContent>
      </Card>
    </div>
  )
}
