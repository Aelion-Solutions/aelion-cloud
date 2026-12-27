import { DocsAlert, DocsAlertDescription, DocsAlertTitle, DocsCard, DocsCardContent, DocsCardDescription, DocsCardHeader, DocsCardTitle } from '@/components/docs'
import { Tag } from '@/ui'
import { Metadata } from 'next'
import { AlertCircle, Server, Wrench } from 'lucide-react'

export const metadata: Metadata = {
  title: 'Proxmox VE (Planned) - Aelion Cloud',
  description: 'Planned Proxmox VE support status',
}

export default function ProxmoxPage() {
  return (
    <div className="space-y-8">
      <div>
        <div className="flex items-center gap-3 mb-2">
          <Server strokeWidth={1.5} className="h-8 w-8 text-[var(--ae-status-warn)]" />
          <h1 className="text-3xl font-medium text-[var(--ae-text-primary)]">Proxmox VE</h1>
          <Tag className="bg-[var(--ae-bg-elevated)] text-[var(--ae-status-warn)] border-[var(--ae-border-subtle)]">Planned / not available</Tag>
        </div>
        <p className="text-[var(--ae-text-secondary)]">
          Proxmox VE support is a future add-on target and is not part of the shipped panel or daemon.
        </p>
      </div>

      <DocsAlert className="bg-[var(--ae-bg-elevated)] border-[var(--ae-border-subtle)]">
        <AlertCircle strokeWidth={1.5} className="h-4 w-4 text-[var(--ae-status-warn)]" />
        <DocsAlertTitle className="text-[var(--ae-status-warn)]">No current Proxmox integration</DocsAlertTitle>
        <DocsAlertDescription className="text-[var(--ae-text-secondary)]">
          Aelion Cloud does not create Proxmox VMs or LXC containers, connect to the Proxmox API,
          or manage Proxmox storage and networks today.
        </DocsAlertDescription>
      </DocsAlert>

      <DocsCard className="border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)]">
        <DocsCardHeader>
          <DocsCardTitle className="flex items-center gap-2 text-[var(--ae-text-primary)]">
            <Wrench strokeWidth={1.5} className="h-5 w-5 text-[var(--ae-text-secondary)]" />
            What to do today
          </DocsCardTitle>
          <DocsCardDescription className="text-[var(--ae-text-secondary)]">Use Proxmox outside Aelion if it hosts your nodes</DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent className="space-y-3 text-[var(--ae-text-secondary)]">
          <p>
            You can still run Aelion daemon nodes inside VMs or containers that you create and maintain in Proxmox.
            From Aelion&apos;s perspective, those machines are normal nodes.
          </p>
          <ul className="list-disc list-inside space-y-2">
            <li>Create and size the VM or container in Proxmox yourself.</li>
            <li>Install Java and the Aelion daemon on that machine.</li>
            <li>Register the daemon with the panel, then create Minecraft servers on the node.</li>
          </ul>
        </DocsCardContent>
      </DocsCard>

      <DocsCard className="bg-[var(--ae-bg-elevated)] border-[var(--ae-border-subtle)]">
        <DocsCardHeader>
          <DocsCardTitle className="text-[var(--ae-text-secondary)]">Future direction</DocsCardTitle>
        </DocsCardHeader>
        <DocsCardContent className="text-[var(--ae-text-secondary)]">
          A future add-on or hypervisor system may automate infrastructure provisioning, but no configuration
          schema or API contract is available yet.
        </DocsCardContent>
      </DocsCard>
    </div>
  )
}
