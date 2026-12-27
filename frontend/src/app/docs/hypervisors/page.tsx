import {
  DocsAlert,
  DocsAlertDescription,
  DocsAlertTitle,
  DocsCard,
  DocsCardContent,
  DocsCardDescription,
  DocsCardHeader,
  DocsCardTitle,
} from '@/components/docs'
import { Tag } from '@/ui'
import { Metadata } from 'next'
import Link from 'next/link'
import { AlertCircle, ArrowRight, Box, Cloud, Cpu, Layers, Server } from 'lucide-react'

export const metadata: Metadata = {
  title: 'Hypervisors & Host Platforms - Aelion Cloud',
  description: 'Host tuning, storage, and networking guidance for running Aelion Cloud nodes on Docker, KVM, Proxmox VE, and VMware',
}

const PLATFORMS = [
  {
    name: 'Proxmox VE',
    href: '/docs/hypervisors/proxmox',
    status: 'Guest VM / LXC host',
    description: 'CPU host passthrough, VirtIO SCSI SSD/discard, disable ballooning, and bridge/firewall rules for node VMs.',
    icon: Server,
  },
  {
    name: 'KVM / QEMU',
    href: '/docs/hypervisors/kvm',
    status: 'Guest VM host',
    description: 'libvirt host-passthrough CPUs, hugepages/fixed RAM, virtio-blk/scsi NVMe tuning, and virtio-net.',
    icon: Layers,
  },
  {
    name: 'VMware ESXi',
    href: '/docs/hypervisors/vmware',
    status: 'Guest VM host',
    description: '100% memory reservation, PVSCSI storage, VMXNET3 networking, and vCPU scheduling guidance.',
    icon: Cloud,
  },
  {
    name: 'Docker',
    href: '/docs/hypervisors/docker',
    status: 'Official service images',
    description: 'Containerized panel and daemon runtime guidance, bind/volume storage, and host networking.',
    icon: Box,
  },
] as const

export default function HypervisorsPage() {
  return (
    <div className="space-y-8">
      <div>
        <div className="mb-2 flex items-center gap-3">
          <Cpu strokeWidth={1.5} className="h-8 w-8 text-[var(--ae-text-secondary)]" aria-hidden="true" />
          <h1 className="text-3xl font-medium text-[var(--ae-text-primary)]">Hypervisors and Host Platforms</h1>
        </div>
        <p className="text-[var(--ae-text-secondary)]">
          Platform tuning, storage, and networking guidance for running <code className="text-[var(--ae-text-primary)]">aelion-daemon</code> nodes on virtualized or containerized infrastructure.
        </p>
      </div>

      <DocsAlert tone="warn">
        <AlertCircle strokeWidth={1.5} aria-hidden="true" />
        <DocsAlertTitle>No hypervisor API control-plane plugin is shipped</DocsAlertTitle>
        <DocsAlertDescription>
          Aelion Cloud supervises Minecraft JVM processes directly through <code className="text-[var(--ae-text-primary)]">aelion-daemon</code> inside each host OS or container.
          It does not call Proxmox, vSphere, libvirt, or Docker Engine APIs to provision VMs or spin up per-server containers.
          Provision your VM or container with your platform tooling, apply the tuning below, and register <code className="text-[var(--ae-text-primary)]">aelion-daemon</code> as a standard node.
        </DocsAlertDescription>
      </DocsAlert>

      <div className="grid gap-4 sm:grid-cols-2">
        {PLATFORMS.map((item) => (
          <Link key={item.name} href={item.href} className="group block">
            <DocsCard className="h-full transition-[color,background-color,border-color] duration-[var(--ae-duration-fast)] ease-[var(--ae-ease)] hover:border-[var(--ae-border-control)]">
              <DocsCardHeader>
                <div className="flex items-center justify-between gap-2">
                  <div className="flex items-center gap-2">
                    <item.icon strokeWidth={1.5} className="h-5 w-5 text-[var(--ae-text-secondary)]" aria-hidden="true" />
                    <DocsCardTitle>{item.name}</DocsCardTitle>
                  </div>
                  <Tag tone="neutral">{item.status}</Tag>
                </div>
                <DocsCardDescription>{item.description}</DocsCardDescription>
              </DocsCardHeader>
              <DocsCardContent className="flex items-center gap-1 text-sm text-[var(--ae-text-secondary)] group-hover:text-[var(--ae-text-primary)]">
                Host tuning guide <ArrowRight strokeWidth={1.5} className="h-4 w-4" aria-hidden="true" />
              </DocsCardContent>
            </DocsCard>
          </Link>
        ))}
      </div>

      <DocsCard className="bg-[var(--ae-bg-elevated)]">
        <DocsCardHeader>
          <DocsCardTitle>Universal Virtualization Rules for Minecraft Nodes</DocsCardTitle>
          <DocsCardDescription>Baseline requirements across every hypervisor</DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent className="space-y-3 text-sm text-[var(--ae-text-secondary)]">
          <ul className="list-disc space-y-1.5 pl-5">
            <li>
              <strong className="font-medium text-[var(--ae-text-primary)]">Disable memory ballooning and overcommit:</strong>{' '}
              JVM heaps touch pages continuously; hypervisor ballooning triggers swap thrashing and multi-second GC pauses.
            </li>
            <li>
              <strong className="font-medium text-[var(--ae-text-primary)]">Pass through host CPU flags:</strong>{' '}
              Expose AES-NI, AVX2, and invariant TSC so JVM crypto, chunk compression, and tick timing run at native speed.
            </li>
            <li>
              <strong className="font-medium text-[var(--ae-text-primary)]">Back server volumes with local NVMe:</strong>{' '}
              Chunk saves and SQLite/plugin writes require low random-write latency; avoid high-latency network shares for active world directories.
            </li>
            <li>
              <strong className="font-medium text-[var(--ae-text-primary)]">Keep host clocks synchronized:</strong>{' '}
              Run <code className="text-[var(--ae-text-primary)]">chrony</code> or <code className="text-[var(--ae-text-primary)]">systemd-timesyncd</code> inside every guest; RSA registration tokens and JWT auth fail if guest clock skew exceeds a few seconds.
            </li>
          </ul>
          <div className="pt-2">
            <Link
              href="/docs/hypervisors/supported"
              className="inline-flex items-center gap-1 text-sm text-[var(--ae-text-primary)] underline underline-offset-2"
            >
              View full platform support matrix <ArrowRight strokeWidth={1.5} className="h-4 w-4" aria-hidden="true" />
            </Link>
          </div>
        </DocsCardContent>
      </DocsCard>
    </div>
  )
}
