import { DocsAlert, DocsAlertDescription, DocsAlertTitle, DocsCard, DocsCardContent, DocsCardDescription, DocsCardHeader, DocsCardTitle } from '@/components/docs'
import { Tag } from '@/ui'
import { Metadata } from 'next'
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
          <Layers strokeWidth={1.5} className="h-8 w-8 text-[var(--ae-status-warn)]" />
          <h1 className="text-3xl font-medium text-[var(--ae-text-primary)]">KVM/QEMU</h1>
          <Tag className="bg-[var(--ae-bg-elevated)] text-[var(--ae-status-warn)] border-[var(--ae-border-subtle)]">Planned / not available</Tag>
        </div>
        <p className="text-[var(--ae-text-secondary)]">
          KVM/QEMU or libvirt automation is planned for the future and is not available in the shipped daemon.
        </p>
      </div>

      <DocsAlert className="bg-[var(--ae-bg-elevated)] border-[var(--ae-border-subtle)]">
        <AlertCircle strokeWidth={1.5} className="h-4 w-4 text-[var(--ae-status-warn)]" />
        <DocsAlertTitle className="text-[var(--ae-status-warn)]">No current libvirt integration</DocsAlertTitle>
        <DocsAlertDescription className="text-[var(--ae-text-secondary)]">
          Aelion Cloud does not manage libvirt sockets, VM images, storage pools, bridges,
          GPU passthrough, or KVM snapshots today.
        </DocsAlertDescription>
      </DocsAlert>

      <DocsCard className="border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)]">
        <DocsCardHeader>
          <DocsCardTitle className="flex items-center gap-2 text-[var(--ae-text-primary)]">
            <Wrench strokeWidth={1.5} className="h-5 w-5 text-[var(--ae-text-secondary)]" />
            What to do today
          </DocsCardTitle>
          <DocsCardDescription className="text-[var(--ae-text-secondary)]">Run the daemon on Linux hosts or guests</DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent className="space-y-3 text-[var(--ae-text-secondary)]">
          <p>
            You can use KVM/QEMU outside Aelion to create machines that host daemon nodes.
            Aelion only needs the daemon to be installed, registered, and able to run Minecraft processes.
          </p>
          <ul className="list-disc list-inside space-y-2">
            <li>Provision the VM or physical host with your own tooling.</li>
            <li>Install Java and the daemon on the machine.</li>
            <li>Expose Minecraft ports for players and keep daemon-to-panel connectivity working.</li>
          </ul>
        </DocsCardContent>
      </DocsCard>

      <DocsCard className="bg-[var(--ae-bg-elevated)] border-[var(--ae-border-subtle)]">
        <DocsCardHeader>
          <DocsCardTitle className="text-[var(--ae-text-secondary)]">Future direction</DocsCardTitle>
        </DocsCardHeader>
        <DocsCardContent className="text-[var(--ae-text-secondary)]">
          A future hypervisor add-on may define KVM automation. No config file, command syntax,
          or API surface is available yet.
        </DocsCardContent>
      </DocsCard>
    </div>
  )
}
