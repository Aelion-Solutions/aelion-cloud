import {
  DocsCard,
  DocsCardContent,
  DocsCardDescription,
  DocsCardHeader,
  DocsCardTitle,
  DocsTable,
  DocsTableBody,
  DocsTableCell,
  DocsTableHead,
  DocsTableHeader,
  DocsTableRow,
} from '@/components/docs'
import { Tag } from '@/ui'
import { Metadata } from 'next'
import Link from 'next/link'
import { ArrowRight, CheckCircle2 } from 'lucide-react'

export const metadata: Metadata = {
  title: 'Supported Platforms Matrix - Aelion Cloud',
  description: 'Host OS, container, and hypervisor guest support matrix for Aelion Cloud panel and daemon',
}

const PLATFORM_MATRIX = [
  {
    platform: 'Bare-Metal Linux (systemd)',
    tone: 'live' as const,
    status: 'Primary production',
    panel: 'Supported (x86_64, arm64)',
    daemon: 'Supported (x86_64, arm64)',
    notes: 'Official scripts/install.sh, Type=notify watchdog, SELinux restorecon support.',
  },
  {
    platform: 'Docker / Docker Compose',
    tone: 'live' as const,
    status: 'Official images',
    panel: 'Supported (GHCR multi-arch)',
    daemon: 'Supported (GHCR + Temurin 25)',
    notes: 'Deployment packaging only; daemon supervises JVMs inside the container (no docker.sock plugin).',
  },
  {
    platform: 'Proxmox VE (VM / LXC)',
    tone: 'neutral' as const,
    status: 'Guest host',
    panel: 'Supported inside Linux VM',
    daemon: 'Supported inside Linux VM/LXC',
    notes: 'No Proxmox API automation; disable ballooning and use host CPU + VirtIO SCSI.',
  },
  {
    platform: 'KVM / QEMU (libvirt)',
    tone: 'neutral' as const,
    status: 'Guest host',
    panel: 'Supported inside Linux VM',
    daemon: 'Supported inside Linux VM',
    notes: 'No libvirt API integration; use host-passthrough CPU, fixed RAM/hugepages, virtio-blk/scsi.',
  },
  {
    platform: 'VMware ESXi / vSphere',
    tone: 'neutral' as const,
    status: 'Guest host',
    panel: 'Supported inside Linux VM',
    daemon: 'Supported inside Linux VM',
    notes: 'No vCenter API integration; reserve 100% guest RAM, use PVSCSI and VMXNET3.',
  },
  {
    platform: 'Windows Server (SCM)',
    tone: 'neutral' as const,
    status: 'Supported',
    panel: 'Supported (x86_64)',
    daemon: 'Supported (x86_64)',
    notes: 'Installed under %ProgramFiles%\\Aelion with state in %ProgramData%\\Aelion.',
  },
  {
    platform: 'macOS',
    tone: 'fault' as const,
    status: 'Unsupported host',
    panel: 'Not supported',
    daemon: 'Not supported',
    notes: 'Use Linux or Docker for development and production hosts.',
  },
] as const

export default function SupportedHypervisorsPage() {
  return (
    <div className="space-y-8">
      <div>
        <div className="mb-2 flex items-center gap-3">
          <CheckCircle2 strokeWidth={1.5} className="h-8 w-8 text-[var(--ae-status-live)]" aria-hidden="true" />
          <h1 className="text-3xl font-medium text-[var(--ae-text-primary)]">Supported Platforms Matrix</h1>
        </div>
        <p className="text-[var(--ae-text-secondary)]">
          Verified host operating systems, container runtimes, and hypervisor guest environments for Aelion Cloud.
        </p>
      </div>

      <DocsCard>
        <DocsCardHeader>
          <DocsCardTitle>Platform Support Matrix</DocsCardTitle>
          <DocsCardDescription>Current production status across bare metal, containers, and hypervisors</DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent>
          <DocsTable>
            <DocsTableHeader>
              <DocsTableRow>
                <DocsTableHead>Platform</DocsTableHead>
                <DocsTableHead>Tier</DocsTableHead>
                <DocsTableHead>Panel</DocsTableHead>
                <DocsTableHead>Daemon</DocsTableHead>
                <DocsTableHead>Operator Notes</DocsTableHead>
              </DocsTableRow>
            </DocsTableHeader>
            <DocsTableBody>
              {PLATFORM_MATRIX.map((row) => (
                <DocsTableRow key={row.platform}>
                  <DocsTableCell className="font-medium text-[var(--ae-text-primary)]">{row.platform}</DocsTableCell>
                  <DocsTableCell><Tag tone={row.tone}>{row.status}</Tag></DocsTableCell>
                  <DocsTableCell className="text-xs">{row.panel}</DocsTableCell>
                  <DocsTableCell className="text-xs">{row.daemon}</DocsTableCell>
                  <DocsTableCell>{row.notes}</DocsTableCell>
                </DocsTableRow>
              ))}
            </DocsTableBody>
          </DocsTable>
        </DocsCardContent>
      </DocsCard>

      <DocsCard className="bg-[var(--ae-bg-elevated)]">
        <DocsCardContent className="pt-5">
          <div className="flex flex-wrap items-center justify-between gap-4 text-sm">
            <span className="text-[var(--ae-text-secondary)]">
              Ready to install on Linux or Docker? Follow the deployment runbooks.
            </span>
            <div className="flex items-center gap-4">
              <Link
                href="/docs/deployment"
                className="inline-flex items-center gap-1 text-[var(--ae-text-primary)] underline underline-offset-2"
              >
                Bare-metal deployment <ArrowRight strokeWidth={1.5} className="h-4 w-4" aria-hidden="true" />
              </Link>
              <Link
                href="/docs/deployment/docker"
                className="inline-flex items-center gap-1 text-[var(--ae-text-primary)] underline underline-offset-2"
              >
                Docker deployment <ArrowRight strokeWidth={1.5} className="h-4 w-4" aria-hidden="true" />
              </Link>
            </div>
          </div>
        </DocsCardContent>
      </DocsCard>
    </div>
  )
}
