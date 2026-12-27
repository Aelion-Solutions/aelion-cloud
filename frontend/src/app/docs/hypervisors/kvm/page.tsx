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
import { AlertCircle, Layers } from 'lucide-react'

export const metadata: Metadata = {
  title: 'KVM / QEMU Host Tuning - Aelion Cloud',
  description: 'libvirt CPU pinning, memory backing, VirtIO storage, and networking tuning for KVM/QEMU node VMs',
}

const KVM_SETTINGS = [
  { subsystem: 'CPU mode', setting: 'host-passthrough (migratable=off for max IPC)', reason: 'Exposes physical CPU instructions (AVX2, AES-NI, invariant TSC) and L3 cache topology to the JVM.' },
  { subsystem: 'vCPU pinning & NUMA', setting: 'Pin vCPUs to cores within a single NUMA node', reason: 'Prevents cross-socket memory latency spikes on dual-socket EPYC/Xeon hosts.' },
  { subsystem: 'Memory', setting: 'Fixed allocation + 2 MiB hugepages (no virtio-balloon)', reason: 'Eliminates TLB misses under large JVM heaps and prevents host memory reclamation.' },
  { subsystem: 'Storage controller', setting: 'virtio-scsi or virtio-blk, cache=none, io=io_uring, discard=unmap', reason: 'Bypasses double host page caching and delivers near-native NVMe random write IOPS for region saves.' },
  { subsystem: 'Networking', setting: 'virtio-net with vhost-net + multiqueue (queues = vCPUs)', reason: 'Reduces packet jitter and SoftIRQ contention under high player counts.' },
  { subsystem: 'Clock', setting: 'kvm-clock + guest chrony', reason: 'Keeps tick timers accurate and prevents JWT / RSA registration skew.' },
] as const

export default function KVMPage() {
  return (
    <div className="space-y-8">
      <div>
        <div className="mb-2 flex items-center gap-3">
          <Layers strokeWidth={1.5} className="h-8 w-8 text-[var(--ae-text-secondary)]" aria-hidden="true" />
          <h1 className="text-3xl font-medium text-[var(--ae-text-primary)]">KVM / QEMU</h1>
          <Tag tone="neutral">Guest VM Host</Tag>
        </div>
        <p className="text-[var(--ae-text-secondary)]">
          Tune libvirt / KVM Linux guests running <code className="text-[var(--ae-text-primary)]">aelion-daemon</code> for consistent single-thread tick times and low storage latency.
        </p>
      </div>

      <DocsAlert tone="warn">
        <AlertCircle strokeWidth={1.5} aria-hidden="true" />
        <DocsAlertTitle>No direct libvirt orchestration</DocsAlertTitle>
        <DocsAlertDescription>
          Aelion Cloud does not connect to <code className="text-[var(--ae-text-primary)]">libvirtd</code> or create KVM domains. Provision the guest VM with libvirt, Terraform, or cloud-init, then install and register <code className="text-[var(--ae-text-primary)]">aelion-daemon</code> inside the guest.
        </DocsAlertDescription>
      </DocsAlert>

      <DocsCard>
        <DocsCardHeader>
          <DocsCardTitle>Recommended Domain Tuning</DocsCardTitle>
          <DocsCardDescription>Guest XML parameters for production Minecraft nodes</DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent>
          <DocsTable>
            <DocsTableHeader>
              <DocsTableRow>
                <DocsTableHead>Subsystem</DocsTableHead>
                <DocsTableHead>Recommended Setting</DocsTableHead>
                <DocsTableHead>Why It Matters</DocsTableHead>
              </DocsTableRow>
            </DocsTableHeader>
            <DocsTableBody>
              {KVM_SETTINGS.map((row) => (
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

      <DocsCard>
        <DocsCardHeader>
          <DocsCardTitle>Host Pre-Flight Verification</DocsCardTitle>
          <DocsCardDescription>Verify KVM acceleration, vhost-net, and guest storage inside the host and VM</DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent>
          <DocsCode
            lang="bash"
            code={`# On KVM host: confirm hardware virtualization and vhost_net module
lsmod | grep -E 'kvm|vhost_net'
virsh dumpxml aelion-node-1 | grep -E 'cpu mode|cache=|io=|memballoon'

# Inside guest VM: verify VirtIO block device, clock sync, and MemAvailable
lsblk -o NAME,ROTA,DISC-MAX,MODEL
chronyc tracking
grep -E 'MemTotal|MemAvailable' /proc/meminfo`}
          />
        </DocsCardContent>
      </DocsCard>
    </div>
  )
}
