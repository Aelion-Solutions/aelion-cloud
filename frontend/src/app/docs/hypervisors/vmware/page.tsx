import {
  DocsAlert,
  DocsAlertDescription,
  DocsAlertTitle,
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
import { AlertCircle, Cloud } from 'lucide-react'

export const metadata: Metadata = {
  title: 'VMware ESXi Host Tuning - Aelion Cloud',
  description: 'Memory reservation, PVSCSI storage, VMXNET3 networking, and CPU scheduling guidance for VMware ESXi guests',
}

const VMWARE_SETTINGS = [
  { subsystem: 'Memory reservation', setting: 'Reserve all guest memory (All locked)', reason: 'Disables ESXi ballooning (vmmemctl) and host swap files so JVM heaps never stall on page faults.' },
  { subsystem: 'vCPU sizing', setting: 'Stay within one physical NUMA node; Latency Sensitivity = High', reason: 'Minimizes CPU Ready (%RDY) time and keeps Minecraft main-thread tick jitter low.' },
  { subsystem: 'Storage controller', setting: 'VMware Paravirtual (PVSCSI) + Eager Zeroed Thick disk', reason: 'Lower CPU overhead per IOPS and avoids first-write zeroing pauses during world generation.' },
  { subsystem: 'Network adapter', setting: 'VMXNET3 with RSS enabled', reason: 'Paravirtualized 10 GbE NIC with far lower interrupt latency than E1000e.' },
  { subsystem: 'Snapshots', setting: 'Do not leave ESXi VM snapshots open on active game nodes', reason: 'Delta VMDK chains degrade random write throughput and cause TPS drops during autosaves; use Aelion snapshots instead.' },
  { subsystem: 'Time sync', setting: 'Disable VMware Tools periodic time sync; run chrony in guest', reason: 'Prevents sudden backward clock jumps that disrupt Minecraft tick loops and JWT token validation.' },
] as const

export default function VMwarePage() {
  return (
    <div className="space-y-8">
      <div>
        <div className="mb-2 flex items-center gap-3">
          <Cloud strokeWidth={1.5} className="h-8 w-8 text-[var(--ae-text-secondary)]" aria-hidden="true" />
          <h1 className="text-3xl font-medium text-[var(--ae-text-primary)]">VMware ESXi / vSphere</h1>
          <Tag tone="neutral">Guest VM Host</Tag>
        </div>
        <p className="text-[var(--ae-text-secondary)]">
          Guest configuration, storage, and networking settings for Linux VMs running <code className="text-[var(--ae-text-primary)]">aelion-daemon</code> on ESXi or vSphere.
        </p>
      </div>

      <DocsAlert tone="warn">
        <AlertCircle strokeWidth={1.5} aria-hidden="true" />
        <DocsAlertTitle>No vSphere or ESXi API integration</DocsAlertTitle>
        <DocsAlertDescription>
          Aelion Cloud does not connect to vCenter, trigger vMotion, or clone VMware templates. Provision Linux guests in vSphere, apply the settings below, and register <code className="text-[var(--ae-text-primary)]">aelion-daemon</code> as a normal node.
        </DocsAlertDescription>
      </DocsAlert>

      <DocsCard>
        <DocsCardHeader>
          <DocsCardTitle>ESXi Guest Configuration</DocsCardTitle>
          <DocsCardDescription>Settings that directly affect tick stability and disk I/O</DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent>
          <DocsTable>
            <DocsTableHeader>
              <DocsTableRow>
                <DocsTableHead>Subsystem</DocsTableHead>
                <DocsTableHead>Recommended Setting</DocsTableHead>
                <DocsTableHead>Operational Impact</DocsTableHead>
              </DocsTableRow>
            </DocsTableHeader>
            <DocsTableBody>
              {VMWARE_SETTINGS.map((row) => (
                <DocsTableRow key={row.subsystem}>
                  <DocsTableCell className="font-medium text-[var(--ae-text-primary)]">{row.subsystem}</DocsTableCell>
                  <DocsTableCell className="font-mono text-xs text-[var(--ae-text-primary)]">{row.setting}</DocsTableCell>
                  <DocsTableCell>{row.reason}</DocsTableCell>
                </DocsTableRow>
              ))}
            </DocsTableBody>
          </DocsTable>
        </DocsCardContent>
      </DocsCard>

      <DocsCard className="bg-[var(--ae-bg-elevated)]">
        <DocsCardHeader>
          <DocsCardTitle>Maintenance and vMotion</DocsCardTitle>
        </DocsCardHeader>
        <DocsCardContent className="text-sm text-[var(--ae-text-secondary)]">
          Before evacuating an ESXi host or running live vMotion on high-player nodes, cordon or drain the node in Aelion Cloud
          (<code className="text-[var(--ae-text-primary)]">POST /api/nodes/:id/drain</code>) so active players are transferred cleanly rather than experiencing vMotion stun timeouts.
        </DocsCardContent>
      </DocsCard>
    </div>
  )
}
