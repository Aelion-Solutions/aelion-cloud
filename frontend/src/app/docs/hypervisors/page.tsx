import { DocsAlert, DocsAlertDescription, DocsAlertTitle, DocsCard, DocsCardContent, DocsCardDescription, DocsCardHeader, DocsCardTitle } from '@/components/docs'
import { Tag } from '@/ui'
import { Metadata } from 'next'
import Link from 'next/link'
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
          <Cpu strokeWidth={1.5} className="h-8 w-8 text-[var(--ae-status-warn)]" />
          <h1 className="text-3xl font-medium text-[var(--ae-text-primary)]">Hypervisors (Planned)</h1>
          <Tag className="bg-[var(--ae-bg-elevated)] text-[var(--ae-status-warn)] border-[var(--ae-border-subtle)]">Not available</Tag>
        </div>
        <p className="text-[var(--ae-text-secondary)]">
          Hypervisor and infrastructure add-ons are planned, but no hypervisor integration ships today.
        </p>
      </div>

      <DocsAlert className="bg-[var(--ae-bg-elevated)] border-[var(--ae-border-subtle)]">
        <AlertCircle strokeWidth={1.5} className="h-4 w-4 text-[var(--ae-status-warn)]" />
        <DocsAlertTitle className="text-[var(--ae-status-warn)]">Current product status</DocsAlertTitle>
        <DocsAlertDescription className="text-[var(--ae-text-secondary)]">
          Aelion Cloud currently manages Minecraft server processes through registered daemon nodes.
          It does not create VMs, talk to Proxmox or vSphere, or manage Docker containers as hypervisor plugins.
        </DocsAlertDescription>
      </DocsAlert>

      <div className="grid gap-4 sm:grid-cols-2">
        {plannedHypervisors.map((item) => (
          <Link key={item.name} href={item.href}>
            <DocsCard className="border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)] hover:border-[var(--ae-border-control)] transition-[color,background-color,border-color] duration-[var(--ae-duration-fast)] ease-[var(--ae-ease)] h-full">
              <DocsCardHeader>
                <div className="flex items-center justify-between gap-3">
                  <DocsCardTitle className="flex items-center gap-2 text-[var(--ae-text-primary)]">
                    <item.icon className="h-5 w-5 text-[var(--ae-status-warn)]" />
                    {item.name}
                  </DocsCardTitle>
                  <Tag className="bg-[var(--ae-bg-elevated)] text-[var(--ae-status-warn)] border-[var(--ae-border-subtle)]">Planned</Tag>
                </div>
                <DocsCardDescription className="text-[var(--ae-text-secondary)]">{item.description}</DocsCardDescription>
              </DocsCardHeader>
              <DocsCardContent className="flex items-center gap-1 text-sm text-[var(--ae-status-warn)]">
                Read status <ArrowRight strokeWidth={1.5} className="h-4 w-4" />
              </DocsCardContent>
            </DocsCard>
          </Link>
        ))}
      </div>

      <DocsCard className="border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)]">
        <DocsCardHeader>
          <DocsCardTitle className="text-[var(--ae-text-primary)]">What to use today</DocsCardTitle>
          <DocsCardDescription className="text-[var(--ae-text-secondary)]">Current deployment path</DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent className="space-y-3 text-[var(--ae-text-secondary)]">
          <p>
            Deploy the panel, backend, and daemon using the normal development or Docker deployment docs.
            Register each node with the panel, then create Minecraft servers on those nodes.
          </p>
          <p>
            For containerized panel/daemon operations, use <Link href="/docs/deployment/docker" className="text-[var(--ae-text-secondary)] hover:text-[var(--ae-text-primary)]">Deployment - Docker</Link> and the repository&apos;s <code className="bg-[var(--ae-bg-elevated)] text-[var(--ae-text-primary)] px-1 rounded">docker/README.md</code>.
          </p>
        </DocsCardContent>
      </DocsCard>
    </div>
  )
}
