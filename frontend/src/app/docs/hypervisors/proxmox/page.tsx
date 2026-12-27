import {
  DocsAlert,
  DocsAlertDescription,
  DocsAlertTitle,
  DocsCard,
  DocsCardContent,
  DocsCardDescription,
  DocsCardHeader,
  DocsCardTitle,
  DocsCode,
  DocsTable,
  DocsTableBody,
  DocsTableCell,
  DocsTableHead,
  DocsTableHeader,
  DocsTableRow,
} from '@/components/docs'
import { Tag } from '@/ui'
import { Metadata } from 'next'
import { AlertCircle, Server } from 'lucide-react'

export const metadata: Metadata = {
  title: 'Proxmox VE Host Tuning - Aelion Cloud',
  description: 'VM and LXC host configuration, VirtIO SCSI storage, and bridge networking for Proxmox VE nodes',
}

const PROXMOX_SETTINGS = [
  { field: 'Guest type', setting: 'KVM VM (preferred) or privileged/unprivileged LXC', notes: 'Full KVM VMs isolate kernels cleanly for systemd + SELinux + custom sysctl tuning; LXC works for dense single-host homelabs when /proc/meminfo reflects cgroup limits.' },
  { field: 'CPU type', setting: 'host (disable NUMA unless multi-socket)', notes: 'Avoid default x86-64-v2-AES for Minecraft nodes; host passthrough unlocks full SIMD/AVX2 performance.' },
  { field: 'Memory', setting: 'Fixed RAM, Ballooning Device = Unchecked', notes: 'Prevents KSM/ballooning from stealing pages beneath active JVM heaps and keeps MemAvailable accurate.' },
  { field: 'Disk bus & options', setting: 'VirtIO SCSI single, Cache = None (or Write back with UPS), IO thread = On, Discard = On, SSD emulation = On', notes: 'Use raw/LVM-thin or ZFS zvols with 16K–64K volblocksize on local NVMe rather than qcow2 over NFS.' },
  { field: 'Network adapter', setting: 'VirtIO (paravirtualized), Multiqueue = vCPU count (max 8)', notes: 'Attach directly to vmbr0 or VLAN-tagged bridge; avoid double-NAT on game ports.' },
  { field: 'Proxmox firewall', setting: 'Allow outbound TCP 443 to panel; inbound TCP 25565+ for players', notes: 'Enable conntrack table sizing if hosting high-PPS proxy nodes.' },
] as const

export default function ProxmoxPage() {
  return (
    <div className="space-y-8">
      <div>
        <div className="mb-2 flex items-center gap-3">
          <Server strokeWidth={1.5} className="h-8 w-8 text-[var(--ae-text-secondary)]" aria-hidden="true" />
          <h1 className="text-3xl font-medium text-[var(--ae-text-primary)]">Proxmox VE</h1>
          <Tag tone="neutral">Guest VM / LXC Host</Tag>
        </div>
        <p className="text-[var(--ae-text-secondary)]">
          Configure Proxmox VE virtual machines or LXC containers hosting <code className="text-[var(--ae-text-primary)]">aelion-panel</code> and <code className="text-[var(--ae-text-primary)]">aelion-daemon</code>.
        </p>
      </div>

      <DocsAlert tone="warn">
        <AlertCircle strokeWidth={1.5} aria-hidden="true" />
        <DocsAlertTitle>No Proxmox API integration</DocsAlertTitle>
        <DocsAlertDescription>
          Aelion Cloud does not create Proxmox VMs/LXCs or talk to port 8006. Provision guests in Proxmox VE, then install and register <code className="text-[var(--ae-text-primary)]">aelion-daemon</code> inside each guest.
        </DocsAlertDescription>
      </DocsAlert>

      <DocsCard>
        <DocsCardHeader>
          <DocsCardTitle>VM Hardware and Storage Settings</DocsCardTitle>
          <DocsCardDescription>Recommended Proxmox VE guest profile for game-server nodes</DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent>
          <DocsTable>
            <DocsTableHeader>
              <DocsTableRow>
                <DocsTableHead>Option</DocsTableHead>
                <DocsTableHead>Recommended Value</DocsTableHead>
                <DocsTableHead>Notes</DocsTableHead>
              </DocsTableRow>
            </DocsTableHeader>
            <DocsTableBody>
              {PROXMOX_SETTINGS.map((row) => (
                <DocsTableRow key={row.field}>
                  <DocsTableCell className="font-medium text-[var(--ae-text-primary)]">{row.field}</DocsTableCell>
                  <DocsTableCell className="font-mono text-xs text-[var(--ae-text-primary)]">{row.setting}</DocsTableCell>
                  <DocsTableCell>{row.notes}</DocsTableCell>
                </DocsTableRow>
              ))}
            </DocsTableBody>
          </DocsTable>
        </DocsCardContent>
      </DocsCard>

      <DocsCard>
        <DocsCardHeader>
          <DocsCardTitle>Proxmox CLI Provisioning Reference</DocsCardTitle>
          <DocsCardDescription>Example qm settings for a dedicated 8 vCPU / 32 GB node VM</DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent>
          <DocsCode
            lang="bash"
            code={`# Create VM with host CPU, fixed RAM (balloon=0), VirtIO SCSI single, and multiqueue VirtIO NIC
qm create 210 --name aelion-node-1 \\
  --cpu host --cores 8 --sockets 1 \\
  --memory 32768 --balloon 0 \\
  --scsihw virtio-scsi-single \\
  --net0 virtio,bridge=vmbr0,queues=4 \\
  --agent enabled=1 --onboot 1

# Attach NVMe-backed disk with iothread, discard, and ssd flag
qm set 210 --scsi0 local-nvme:120,iothread=1,discard=on,ssd=1,cache=none`}
          />
        </DocsCardContent>
      </DocsCard>
    </div>
  )
}
