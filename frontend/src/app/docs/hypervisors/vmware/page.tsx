import { DocsAlert, DocsAlertDescription, DocsAlertTitle, DocsCard, DocsCardContent, DocsCardDescription, DocsCardHeader, DocsCardTitle } from '@/components/docs'
import { Tag } from '@/ui'
import { Metadata } from 'next'
import { AlertCircle, Cloud, Wrench } from 'lucide-react'

export const metadata: Metadata = {
  title: 'VMware ESXi (Planned) - Aelion Cloud',
  description: 'Planned VMware ESXi support status',
}

export default function VMwarePage() {
  return (
    <div className="space-y-8">
      <div>
        <div className="flex items-center gap-3 mb-2">
          <Cloud strokeWidth={1.5} className="h-8 w-8 text-[var(--ae-status-warn)]" />
          <h1 className="text-3xl font-medium text-[var(--ae-text-primary)]">VMware ESXi</h1>
          <Tag className="bg-[var(--ae-bg-elevated)] text-[var(--ae-status-warn)] border-[var(--ae-border-subtle)]">Planned / not available</Tag>
        </div>
        <p className="text-[var(--ae-text-secondary)]">
          VMware and vSphere integration is planned for a future add-on system, but it does not ship today.
        </p>
      </div>

      <DocsAlert className="bg-[var(--ae-bg-elevated)] border-[var(--ae-border-subtle)]">
        <AlertCircle strokeWidth={1.5} className="h-4 w-4 text-[var(--ae-status-warn)]" />
        <DocsAlertTitle className="text-[var(--ae-status-warn)]">No current VMware integration</DocsAlertTitle>
        <DocsAlertDescription className="text-[var(--ae-text-secondary)]">
          Aelion Cloud does not connect to vCenter or ESXi, clone templates, run vMotion, or manage VMware networking.
        </DocsAlertDescription>
      </DocsAlert>

      <DocsCard className="border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)]">
        <DocsCardHeader>
          <DocsCardTitle className="flex items-center gap-2 text-[var(--ae-text-primary)]">
            <Wrench strokeWidth={1.5} className="h-5 w-5 text-[var(--ae-text-secondary)]" />
            What to do today
          </DocsCardTitle>
          <DocsCardDescription className="text-[var(--ae-text-secondary)]">Treat VMware guests as normal nodes</DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent className="space-y-3 text-[var(--ae-text-secondary)]">
          <p>
            If your infrastructure runs on VMware, provision the virtual machine yourself and install
            the Aelion daemon inside the guest operating system.
          </p>
          <ul className="list-disc list-inside space-y-2">
            <li>Allocate CPU, memory, storage, and networking in VMware tools.</li>
            <li>Install Java and the daemon on the guest.</li>
            <li>Register the node from the Aelion panel before creating servers.</li>
          </ul>
        </DocsCardContent>
      </DocsCard>

      <DocsCard className="bg-[var(--ae-bg-elevated)] border-[var(--ae-border-subtle)]">
        <DocsCardHeader>
          <DocsCardTitle className="text-[var(--ae-text-secondary)]">Future direction</DocsCardTitle>
        </DocsCardHeader>
        <DocsCardContent className="text-[var(--ae-text-secondary)]">
          VMware support may arrive through a future add-on or hypervisor system. Until then,
          keep VMware lifecycle automation outside Aelion Cloud.
        </DocsCardContent>
      </DocsCard>
    </div>
  )
}
