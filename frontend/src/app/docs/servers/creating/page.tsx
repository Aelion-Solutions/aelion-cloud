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
import {
  CheckCircle2,
  FileText,
  HardDrive,
  Info,
  Network,
  Package,
  Plus,
  Server,
  Sliders,
  Users,
} from 'lucide-react'

export const metadata: Metadata = {
  title: 'Creating Servers - Aelion Cloud',
  description: 'Create standalone Minecraft servers using the Create Server drawer',
}

const CREATE_FIELDS = [
  {
    icon: FileText,
    title: 'Server name',
    desc: '2 to 50 characters using letters, numbers, spaces, hyphens, or underscores.',
  },
  {
    icon: Package,
    title: 'Software & version',
    desc: 'Pick Paper, Vanilla, Forge, Fabric, Velocity, BungeeCord, or Custom JAR with a direct download URL.',
  },
  {
    icon: Package,
    title: 'Template (optional)',
    desc: 'Copies a template file set once during provisioning. Later template edits do not alter standalone servers.',
  },
  {
    icon: Server,
    title: 'Node placement',
    desc: 'Choose Auto-select or a specific daemon node. Selecting a node previews available RAM and an estimated free port.',
  },
  {
    icon: Network,
    title: 'Proxy registration',
    desc: 'For backend servers, optionally attach the server to an existing Velocity or BungeeCord proxy and assign a role.',
  },
  {
    icon: HardDrive,
    title: 'Memory allocation',
    desc: 'Set JVM RAM from 512 MiB up to the limit configured in Administration → Platform → Server defaults.',
  },
  {
    icon: Users,
    title: 'Max players',
    desc: 'Set the concurrent player slot limit from 1 to 1,000 using the slider or quick presets.',
  },
  {
    icon: Sliders,
    title: 'Port & lifecycle',
    desc: 'Leave port automatic or set a fixed port (1024–65535), and toggle Start after provision, Auto-start on daemon boot, and Restart on crash.',
  },
] as const

export default function CreatingServersPage() {
  return (
    <div className="space-y-8">
      <div>
        <div className="mb-2 flex items-center gap-3">
          <Plus strokeWidth={1.5} aria-hidden="true" className="h-8 w-8 text-[var(--ae-text-secondary)]" />
          <h1 className="text-3xl font-medium text-[var(--ae-text-primary)]">Creating Servers</h1>
        </div>
        <p className="text-[var(--ae-text-secondary)]">
          Provision standalone Minecraft servers on your daemon nodes using the Create Server drawer.
        </p>
      </div>

      <div className="space-y-3">
        <h2 className="text-xl font-medium text-[var(--ae-text-primary)]">Step-by-step flow</h2>
        {[
          ['1', 'Open the Create Server drawer', 'Go to Servers in the top navigation bar and click Create Server.'],
          ['2', 'Pick software and placement', 'Name the server, choose Minecraft software and version, and select a node or Auto-select.'],
          ['3', 'Attach a template or proxy (optional)', 'Copy starting files from a template, or register a backend server under an existing proxy.'],
          ['4', 'Set resources and submit', 'Adjust RAM, max players, port, and startup switches, then click Create Server. Track progress in the Jobs drawer.'],
        ].map(([step, title, desc]) => (
          <DocsCard key={step}>
            <DocsCardContent className="pt-4">
              <div className="flex items-start gap-3">
                <Tag tone="mono" className="mt-0.5 shrink-0">
                  {step}
                </Tag>
                <div>
                  <h3 className="font-medium text-[var(--ae-text-primary)]">{title}</h3>
                  <p className="mt-0.5 text-sm text-[var(--ae-text-secondary)]">{desc}</p>
                </div>
              </div>
            </DocsCardContent>
          </DocsCard>
        ))}
      </div>

      <DocsCard>
        <DocsCardHeader>
          <DocsCardTitle>Create drawer fields</DocsCardTitle>
          <DocsCardDescription>Options available when provisioning a standalone server</DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent>
          <div className="grid gap-4 md:grid-cols-2">
            {CREATE_FIELDS.map((item) => (
              <div
                key={item.title}
                className="rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-elevated)] p-4"
              >
                <div className="mb-1.5 flex items-center gap-2">
                  <item.icon
                    strokeWidth={1.5}
                    aria-hidden="true"
                    className="h-4 w-4 text-[var(--ae-text-secondary)]"
                  />
                  <span className="font-medium text-[var(--ae-text-primary)]">{item.title}</span>
                </div>
                <p className="text-sm text-[var(--ae-text-secondary)]">{item.desc}</p>
              </div>
            ))}
          </div>
        </DocsCardContent>
      </DocsCard>

      <DocsCard>
        <DocsCardHeader>
          <DocsCardTitle>Templates and custom JARs</DocsCardTitle>
          <DocsCardDescription>How starting files are applied</DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent className="space-y-3">
          <p>
            Templates can bundle plugin directories, server configs, and a custom entry point JAR. When a
            template defines an entry point JAR, the daemon starts that JAR instead of downloading a default
            build.
          </p>
          <p>
            For standalone servers, template files are copied once at creation time. If you want multiple
            instances to stay synchronized with a template and update via rollouts, use{' '}
            <Link
              href="/docs/auto-scaling"
              className="text-[var(--ae-text-primary)] underline underline-offset-2"
            >
              Server Groups
            </Link>{' '}
            instead.
          </p>
        </DocsCardContent>
      </DocsCard>

      <DocsAlert tone="neutral">
        <Info strokeWidth={1.5} aria-hidden="true" className="h-4 w-4" />
        <DocsAlertTitle>Software starting defaults</DocsAlertTitle>
        <DocsAlertDescription>
          Until you move the memory slider manually, switching software automatically applies the
          recommended starting memory configured under{' '}
          <strong className="font-medium text-[var(--ae-text-primary)]">
            Administration → Platform → Server defaults
          </strong>
          .
        </DocsAlertDescription>
      </DocsAlert>

      <DocsAlert tone="live">
        <CheckCircle2 strokeWidth={1.5} aria-hidden="true" className="h-4 w-4" />
        <DocsAlertTitle>CPU sizing</DocsAlertTitle>
        <DocsAlertDescription>
          Server creation sets memory, player slots, and ports rather than a CPU percentage cap. Manage
          overall host CPU capacity through node allocation and{' '}
          <strong className="font-medium text-[var(--ae-text-primary)]">
            Administration → Platform → Node defaults
          </strong>
          .
        </DocsAlertDescription>
      </DocsAlert>
    </div>
  )
}
