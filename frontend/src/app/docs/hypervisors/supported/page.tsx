import { DocsCard, DocsCardContent, DocsCardDescription, DocsCardHeader, DocsCardTitle, DocsTable, DocsTableBody, DocsTableCell, DocsTableHead, DocsTableHeader, DocsTableRow } from '@/components/docs'
import { Tag } from '@/ui'
import { Metadata } from 'next'
import Link from 'next/link'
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
          <AlertCircle strokeWidth={1.5} className="h-8 w-8 text-[var(--ae-status-warn)]" />
          <h1 className="text-3xl font-medium text-[var(--ae-text-primary)]">Planned Hypervisors</h1>
        </div>
        <p className="text-[var(--ae-text-secondary)]">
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
          <DocsCard key={item.name} className="border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)]">
            <DocsCardContent className="pt-6">
              <div className="flex items-center gap-3">
                <div className="p-2 rounded-lg bg-[var(--ae-bg-elevated)]">
                  <item.icon strokeWidth={1.5} className="h-5 w-5 text-[var(--ae-status-warn)]" />
                </div>
                <div>
                  <p className="font-medium text-[var(--ae-text-primary)]">{item.name}</p>
                  <Tag className="bg-[var(--ae-bg-elevated)] text-[var(--ae-status-warn)] border-[var(--ae-border-subtle)]">Planned</Tag>
                </div>
              </div>
            </DocsCardContent>
          </DocsCard>
        ))}
      </div>

      <DocsCard className="border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)]">
        <DocsCardHeader>
          <DocsCardTitle className="text-[var(--ae-text-primary)]">Status matrix</DocsCardTitle>
          <DocsCardDescription className="text-[var(--ae-text-secondary)]">What is available in the shipped product</DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent>
          <div className="overflow-x-auto">
            <DocsTable>
              <DocsTableHeader>
                <DocsTableRow className="border-[var(--ae-border-subtle)]">
                  <DocsTableHead className="text-[var(--ae-text-secondary)]">Area</DocsTableHead>
                  <DocsTableHead className="text-[var(--ae-text-secondary)]">Status</DocsTableHead>
                  <DocsTableHead className="text-[var(--ae-text-secondary)]">Notes</DocsTableHead>
                </DocsTableRow>
              </DocsTableHeader>
              <DocsTableBody>
                {rows.map((row) => (
                  <DocsTableRow key={row.name} className="border-[var(--ae-border-subtle)]">
                    <DocsTableCell className="font-medium text-[var(--ae-text-primary)]">{row.name}</DocsTableCell>
                    <DocsTableCell>
                      <Tag className="bg-[var(--ae-bg-elevated)] text-[var(--ae-status-warn)] border-[var(--ae-border-subtle)]">{row.status}</Tag>
                    </DocsTableCell>
                    <DocsTableCell className="text-[var(--ae-text-secondary)]">{row.notes}</DocsTableCell>
                  </DocsTableRow>
                ))}
              </DocsTableBody>
            </DocsTable>
          </div>
        </DocsCardContent>
      </DocsCard>

      <DocsCard className="bg-[var(--ae-bg-elevated)] border-[var(--ae-border-subtle)]">
        <DocsCardHeader>
          <DocsCardTitle className="text-[var(--ae-text-secondary)]">Current recommendation</DocsCardTitle>
        </DocsCardHeader>
        <DocsCardContent className="text-[var(--ae-text-secondary)]">
          Run Minecraft servers on registered daemon nodes today. For Docker-based panel or daemon deployment,
          see <Link href="/docs/deployment/docker" className="text-[var(--ae-text-secondary)] hover:text-[var(--ae-text-primary)]"> Deployment - Docker</Link>.
        </DocsCardContent>
      </DocsCard>
    </div>
  )
}
