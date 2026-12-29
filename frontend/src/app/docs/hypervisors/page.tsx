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
import type { DocsCodeLang } from '@/components/docs/docs-code'
import { Metadata } from 'next'
import Link from 'next/link'
import { AlertCircle, Server } from 'lucide-react'

export const metadata: Metadata = {
  title: 'Host Platforms - Aelion Cloud',
  description: 'Host settings for Aelion Cloud nodes on Proxmox VE, KVM, VMware ESXi, and Docker',
}

const GENERAL_RULES = [
  { title: 'Fixed memory', detail: 'Turn off ballooning and memory overcommit. Otherwise the host can take RAM from a running JVM and cause long pauses.' },
  { title: 'Host CPU type', detail: 'Pass the host CPU through to the guest instead of using a generic CPU model.' },
  { title: 'Local NVMe storage', detail: 'Keep server folders on local disks. Network shares are too slow for saving chunks.' },
  { title: 'Synchronized clock', detail: 'Run chrony or systemd-timesyncd in every guest. Node registration can fail when clocks differ.' },
] as const

const PLATFORMS = [
  {
    id: 'proxmox',
    name: 'Proxmox VE',
    settings: [
      ['Guest type', 'VM preferred. LXC works for small setups.'],
      ['CPU type', 'host'],
      ['Memory', 'Fixed, with Ballooning Device unchecked'],
      ['Disk', 'VirtIO SCSI single with IO thread, Discard, and SSD emulation, on local LVM-thin or ZFS'],
      ['Network', 'VirtIO on a bridge such as vmbr0, with Multiqueue up to 8. Avoid double NAT on game ports.'],
    ],
  },
  {
    id: 'kvm',
    name: 'KVM / QEMU',
    settings: [
      ['CPU mode', 'host-passthrough, with vCPUs pinned to one NUMA node'],
      ['Memory', 'Fixed, without virtio-balloon. 2 MiB hugepages help with large heaps.'],
      ['Disk', 'virtio-scsi or virtio-blk with cache=none, io=io_uring, discard=unmap'],
      ['Network', 'virtio-net with vhost-net and multiqueue'],
    ],
  },
  {
    id: 'vmware',
    name: 'VMware ESXi',
    settings: [
      ['Memory', 'Reserve all guest memory'],
      ['CPU', 'Stay within one physical NUMA node'],
      ['Disk', 'PVSCSI controller with an eager zeroed thick disk'],
      ['Network', 'VMXNET3'],
      ['Snapshots', 'Do not leave ESXi snapshots open on a running node. Use Aelion snapshots instead.'],
      ['vMotion', 'Drain the node before moving it.'],
    ],
  },
  {
    id: 'docker',
    name: 'Docker',
    settings: [
      ['Servers', 'Run as Java processes inside the daemon container. Do not mount /var/run/docker.sock.'],
      ['Memory limit', 'RAM of all servers plus 1.5-2 GB'],
      ['Storage', 'Mount /app/data from a local disk or a named volume'],
      ['Network', 'network_mode: host keeps player IPs and avoids publishing large port ranges'],
      ['File limit', 'nofile of at least 65536'],
    ],
  },
] as const

const EXAMPLES: Partial<Record<(typeof PLATFORMS)[number]['id'], { lang: DocsCodeLang; filename: string; code: string }>> = {
  proxmox: {
    lang: 'bash',
    filename: 'Example VM with 8 cores and 32 GB RAM',
    code: `qm create 210 --name aelion-node-1 \\
  --cpu host --cores 8 --sockets 1 \\
  --memory 32768 --balloon 0 \\
  --scsihw virtio-scsi-single \\
  --net0 virtio,bridge=vmbr0,queues=4 \\
  --agent enabled=1 --onboot 1

qm set 210 --scsi0 local-nvme:120,iothread=1,discard=on,ssd=1,cache=none`,
  },
  docker: {
    lang: 'yaml',
    filename: 'docker-compose.node.yml',
    code: `services:
  aelion-daemon:
    image: ghcr.io/aelion-solutions/aelion-cloud/daemon:nightly
    container_name: aelion-daemon
    restart: unless-stopped
    network_mode: host
    ulimits:
      nofile:
        soft: 1048576
        hard: 1048576
    environment:
      AELION_PANEL_URL: https://panel.example.com
      # One-time registration token from the panel, only needed for the first start
      AELION_TOKEN: "<REGISTRATION_TOKEN>"
      AELION_DATA_DIR: /app/data
    volumes:
      - /srv/aelion/data:/app/data`,
  },
}

export default function HypervisorsPage() {
  return (
    <div className="space-y-8">
      <div>
        <div className="mb-2 flex items-center gap-3">
          <Server strokeWidth={1.5} className="h-8 w-8 text-[var(--ae-text-secondary)]" aria-hidden="true" />
          <h1 className="text-3xl font-medium text-[var(--ae-text-primary)]">Host Platforms</h1>
        </div>
        <p className="text-[var(--ae-text-secondary)]">
          Recommended settings for nodes that run in a VM or container. Supported operating systems are listed under{' '}
          <Link href="/docs/requirements" className="text-[var(--ae-text-primary)] underline underline-offset-2">
            Requirements
          </Link>
          .
        </p>
      </div>

      <DocsAlert tone="neutral">
        <AlertCircle strokeWidth={1.5} aria-hidden="true" />
        <DocsAlertTitle>Aelion Cloud does not create VMs or containers</DocsAlertTitle>
        <DocsAlertDescription>
          Create the VM or container with your own tools, then{' '}
          <Link href="/docs/nodes/setup" className="text-[var(--ae-text-primary)] underline underline-offset-2">
            register it as a node
          </Link>
          .
        </DocsAlertDescription>
      </DocsAlert>

      <DocsCard>
        <DocsCardHeader>
          <DocsCardTitle>On Every Platform</DocsCardTitle>
        </DocsCardHeader>
        <DocsCardContent>
          <ul className="list-disc space-y-1.5 pl-5 text-sm text-[var(--ae-text-secondary)]">
            {GENERAL_RULES.map((rule) => (
              <li key={rule.title}>
                <strong className="font-medium text-[var(--ae-text-primary)]">{rule.title}:</strong> {rule.detail}
              </li>
            ))}
          </ul>
        </DocsCardContent>
      </DocsCard>

      {PLATFORMS.map((platform) => {
        const example = EXAMPLES[platform.id]
        return (
          <DocsCard key={platform.id} id={platform.id} className="scroll-mt-24">
            <DocsCardHeader>
              <DocsCardTitle>{platform.name}</DocsCardTitle>
              {platform.id === 'docker' && (
                <DocsCardDescription>
                  Images, tags, and Compose stacks are covered in the{' '}
                  <Link href="/docs/deployment/docker" className="text-[var(--ae-text-primary)] underline underline-offset-2">
                    Docker deployment guide
                  </Link>
                  .
                </DocsCardDescription>
              )}
            </DocsCardHeader>
            <DocsCardContent className="space-y-4">
              <DocsTable>
                <DocsTableHeader>
                  <DocsTableRow>
                    <DocsTableHead className="w-40">Setting</DocsTableHead>
                    <DocsTableHead>Recommendation</DocsTableHead>
                  </DocsTableRow>
                </DocsTableHeader>
                <DocsTableBody>
                  {platform.settings.map(([setting, value]) => (
                    <DocsTableRow key={setting}>
                      <DocsTableCell className="font-medium text-[var(--ae-text-primary)]">{setting}</DocsTableCell>
                      <DocsTableCell>{value}</DocsTableCell>
                    </DocsTableRow>
                  ))}
                </DocsTableBody>
              </DocsTable>
              {example && <DocsCode lang={example.lang} filename={example.filename} code={example.code} />}
            </DocsCardContent>
          </DocsCard>
        )
      })}
    </div>
  )
}
