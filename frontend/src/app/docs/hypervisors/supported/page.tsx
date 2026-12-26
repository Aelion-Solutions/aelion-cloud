import { Metadata } from 'next'
import Link from 'next/link'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'
import { Badge } from '@/components/ui/badge'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import { AlertCircle, Box, Cloud, Layers, Server } from 'lucide-react'

export const metadata: Metadata = {
  title: 'Planned Hypervisors - Aelion Cloud',
  description: 'Current status of planned hypervisor support',
}

const rows = [
  { name: 'Proxmox VE', status: 'Planned / not available', notes: 'No shipped panel or daemon integration.' },
  { name: 'VMware ESXi', status: 'Planned / not available', notes: 'No shipped vSphere or ESXi API integration.' },
  { name: 'KVM/QEMU', status: 'Planned / not available', notes: 'No shipped libvirt integration.' },
  { name: 'Docker', status: 'Deployment docs only', notes: 'Docker helps run Aelion services; it is not a hypervisor plugin.' },
]

export default function SupportedHypervisorsPage() {
  return (
    <div className="space-y-8">
      <div>
        <div className="flex items-center gap-3 mb-2">
          <AlertCircle className="h-8 w-8 text-amber-600 dark:text-amber-400" />
          <h1 className="text-3xl font-bold text-foreground">Planned Hypervisors</h1>
        </div>
        <p className="text-muted-foreground">
          This section tracks future hypervisor add-on targets. No hypervisor support is currently shipped.
        </p>
      </div>

      <div className="grid gap-4 sm:grid-cols-4">
        {[
          { name: 'Proxmox VE', icon: Server },
          { name: 'VMware ESXi', icon: Cloud },
          { name: 'KVM/QEMU', icon: Layers },
          { name: 'Docker', icon: Box },
        ].map((item) => (
          <Card key={item.name} className="border-border bg-card">
            <CardContent className="pt-6">
              <div className="flex items-center gap-3">
                <div className="p-2 rounded-lg bg-muted">
                  <item.icon className="h-5 w-5 text-amber-600 dark:text-amber-400" />
                </div>
                <div>
                  <p className="font-medium text-foreground">{item.name}</p>
                  <Badge className="bg-muted text-amber-600 dark:text-amber-400 border-border">Planned</Badge>
                </div>
              </div>
            </CardContent>
          </Card>
        ))}
      </div>

      <Card className="border-border bg-card">
        <CardHeader>
          <CardTitle className="text-foreground">Status matrix</CardTitle>
          <CardDescription className="text-muted-foreground">What is available in the shipped product</CardDescription>
        </CardHeader>
        <CardContent>
          <div className="overflow-x-auto">
            <Table>
              <TableHeader>
                <TableRow className="border-border">
                  <TableHead className="text-muted-foreground">Area</TableHead>
                  <TableHead className="text-muted-foreground">Status</TableHead>
                  <TableHead className="text-muted-foreground">Notes</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {rows.map((row) => (
                  <TableRow key={row.name} className="border-border">
                    <TableCell className="font-medium text-foreground">{row.name}</TableCell>
                    <TableCell>
                      <Badge className="bg-muted text-amber-600 dark:text-amber-400 border-border">{row.status}</Badge>
                    </TableCell>
                    <TableCell className="text-muted-foreground">{row.notes}</TableCell>
                  </TableRow>
                ))}
              </TableBody>
            </Table>
          </div>
        </CardContent>
      </Card>

      <Card className="bg-muted/60 border-border">
        <CardHeader>
          <CardTitle className="text-muted-foreground">Current recommendation</CardTitle>
        </CardHeader>
        <CardContent className="text-muted-foreground">
          Run Minecraft servers on registered daemon nodes today. For Docker-based panel or daemon deployment,
          see <Link href="/docs/deployment/docker" className="text-muted-foreground hover:text-foreground"> Deployment - Docker</Link>.
        </CardContent>
      </Card>
    </div>
  )
}
