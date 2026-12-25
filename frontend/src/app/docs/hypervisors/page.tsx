import { Metadata } from 'next'
import Link from 'next/link'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'
import { Badge } from '@/components/ui/badge'
import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert'
import { Cpu, Server, Box, Cloud, Layers, AlertCircle, ArrowRight } from 'lucide-react'

export const metadata: Metadata = {
  title: 'Hypervisors (Planned) - Aelion Cloud',
  description: 'Planned hypervisor support for Aelion Cloud',
}

const plannedHypervisors = [
  {
    name: 'Proxmox VE',
    href: '/docs/hypervisors/proxmox',
    description: 'Future add-on target for Proxmox-managed virtual machines or containers.',
    icon: Server,
  },
  {
    name: 'VMware ESXi',
    href: '/docs/hypervisors/vmware',
    description: 'Future add-on target for vSphere or ESXi environments.',
    icon: Cloud,
  },
  {
    name: 'KVM/QEMU',
    href: '/docs/hypervisors/kvm',
    description: 'Future add-on target for Linux virtualization through libvirt or similar tooling.',
    icon: Layers,
  },
  {
    name: 'Docker',
    href: '/docs/hypervisors/docker',
    description: 'Aelion ships Docker deployment guidance, but not a Docker hypervisor plugin.',
    icon: Box,
  },
]

export default function HypervisorsPage() {
  return (
    <div className="space-y-8">
      <div>
        <div className="flex items-center gap-3 mb-2">
          <Cpu className="h-8 w-8 text-amber-600 dark:text-amber-400" />
          <h1 className="text-3xl font-bold text-foreground">Hypervisors (Planned)</h1>
          <Badge className="bg-muted text-amber-600 dark:text-amber-400 border-border">Not available</Badge>
        </div>
        <p className="text-muted-foreground">
          Hypervisor and infrastructure add-ons are planned, but no hypervisor integration ships today.
        </p>
      </div>

      <Alert className="bg-muted/60 border-border">
        <AlertCircle className="h-4 w-4 text-amber-600 dark:text-amber-400" />
        <AlertTitle className="text-amber-600 dark:text-amber-400">Current product status</AlertTitle>
        <AlertDescription className="text-muted-foreground">
          Aelion Cloud currently manages Minecraft server processes through registered daemon nodes.
          It does not create VMs, talk to Proxmox or vSphere, or manage Docker containers as hypervisor plugins.
        </AlertDescription>
      </Alert>

      <div className="grid gap-4 sm:grid-cols-2">
        {plannedHypervisors.map((item) => (
          <Link key={item.name} href={item.href}>
            <Card className="border-border bg-card hover:border-foreground/30 transition-colors h-full">
              <CardHeader>
                <div className="flex items-center justify-between gap-3">
                  <CardTitle className="flex items-center gap-2 text-foreground">
                    <item.icon className="h-5 w-5 text-amber-600 dark:text-amber-400" />
                    {item.name}
                  </CardTitle>
                  <Badge className="bg-muted text-amber-600 dark:text-amber-400 border-border">Planned</Badge>
                </div>
                <CardDescription className="text-muted-foreground">{item.description}</CardDescription>
              </CardHeader>
              <CardContent className="flex items-center gap-1 text-sm text-amber-600 dark:text-amber-400">
                Read status <ArrowRight className="h-4 w-4" />
              </CardContent>
            </Card>
          </Link>
        ))}
      </div>

      <Card className="border-border bg-card">
        <CardHeader>
          <CardTitle className="text-foreground">What to use today</CardTitle>
          <CardDescription className="text-muted-foreground">Current deployment path</CardDescription>
        </CardHeader>
        <CardContent className="space-y-3 text-muted-foreground">
          <p>
            Deploy the panel, backend, and daemon using the normal development or Docker deployment docs.
            Register each node with the panel, then create Minecraft servers on those nodes.
          </p>
          <p>
            For containerized panel/daemon operations, use <Link href="/docs/deployment/docker" className="text-muted-foreground hover:text-foreground">Deployment - Docker</Link> and the repository&apos;s <code className="bg-muted text-foreground px-1 rounded">docker/README.md</code>.
          </p>
        </CardContent>
      </Card>
    </div>
  )
}
