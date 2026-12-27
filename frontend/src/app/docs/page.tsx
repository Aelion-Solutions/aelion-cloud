import {
  DocsCard,
  DocsCardContent,
  DocsCardDescription,
  DocsCardHeader,
  DocsCardTitle,
} from '@/components/docs'
import { Tag } from '@/ui'
import { Metadata } from 'next'
import Link from 'next/link'
import { LEGAL_INFO, VERSION_INFO, CREDITS_INFO } from '@/lib/constants'
import {
  Activity,
  ArrowRight,
  BookOpen,
  Bot,
  CalendarClock,
  ExternalLink,
  FileText,
  Globe,
  HardDrive,
  HelpCircle,
  Layers,
  Network,
  Package,
  Palette,
  Puzzle,
  Rocket,
  Server,
  Settings,
  Shield,
  Terminal,
  UserCheck,
  Users,
  Wrench,
  type LucideIcon,
} from 'lucide-react'

const PROJECT_INFO = {
  name: LEGAL_INFO.productNameShort,
  tagline: LEGAL_INFO.tagline,
  version: VERSION_INFO.version,
  versionLabel: VERSION_INFO.label,
  developer: CREDITS_INFO.developer,
  license: LEGAL_INFO.license.type,
  company: LEGAL_INFO.company,
}

export const metadata: Metadata = {
  title: `Documentation - ${PROJECT_INFO.name}`,
  description: `Operator documentation for ${PROJECT_INFO.name}: installation, setup, server management, nodes, CLI, and MCP.`,
}

interface SectionLink {
  title: string
  description: string
  icon: LucideIcon
  href: string
}

interface SectionGroup {
  heading: string
  description: string
  items: readonly SectionLink[]
}

const sectionGroups: readonly SectionGroup[] = [
  {
    heading: 'Getting Started',
    description: 'Install the panel, verify host prerequisites, and finish first-run setup.',
    items: [
      {
        title: 'Quick Start',
        description: 'Install via Linux systemd script, Docker Compose, or local source.',
        icon: Rocket,
        href: '/docs/quick-start',
      },
      {
        title: 'Requirements',
        description: 'Supported hosts, software versions, hardware sizing, and ports.',
        icon: Server,
        href: '/docs/requirements',
      },
      {
        title: 'Architecture',
        description: 'Panel, AEmon daemon, PostgreSQL, Redis, HA locks, and AelionAero.',
        icon: Network,
        href: '/docs/architecture',
      },
      {
        title: 'Setup Wizard',
        description: 'Walkthrough of the 6-step initial setup flow at /setup.',
        icon: Settings,
        href: '/docs/setup',
      },
      {
        title: 'Deployment',
        description: 'Production systemd units, Docker stacks, TLS proxies, and upgrades.',
        icon: Package,
        href: '/docs/deployment',
      },
    ],
  },
  {
    heading: 'Servers, Nodes & Fleet',
    description: 'Run Minecraft servers, sync templates, manage players, and automate schedules.',
    items: [
      {
        title: 'Servers',
        description: 'Create servers, stream live consoles, and manage server files.',
        icon: Server,
        href: '/docs/servers',
      },
      {
        title: 'Nodes & Daemons',
        description: 'Register AEmon agents, enable SFTP, and drain hosts safely.',
        icon: Globe,
        href: '/docs/nodes',
      },
      {
        title: 'Templates',
        description: 'Build reusable server packs and keep nodes synced.',
        icon: Layers,
        href: '/docs/templates',
      },
      {
        title: 'Server Groups',
        description: 'Organize fleets, share access, and run rolling updates or scaling.',
        icon: Layers,
        href: '/docs/groups',
      },
      {
        title: 'Players',
        description: 'Inspect online players, run moderation actions, and transfer via proxy.',
        icon: UserCheck,
        href: '/docs/players',
      },
      {
        title: 'Plugins',
        description: 'Install Minecraft plugins, detect JAR drift, and track updates.',
        icon: Puzzle,
        href: '/docs/plugins',
      },
      {
        title: 'Schedules',
        description: 'Run recurring restarts, commands, and backups on cron schedules.',
        icon: CalendarClock,
        href: '/docs/schedules',
      },
      {
        title: 'Backups & Recovery',
        description: 'Take server snapshots, upload offsite to S3, and restore panel state.',
        icon: HardDrive,
        href: '/docs/backups',
      },
    ],
  },
  {
    heading: 'Automation, Security & Platform',
    description: 'Integrate tooling, manage access control, and tune appearance.',
    items: [
      {
        title: 'CLI (aecli)',
        description: 'Operate servers, nodes, and templates from scripts and terminals.',
        icon: Terminal,
        href: '/docs/cli',
      },
      {
        title: 'MCP Server',
        description: 'Connect AI tools to /mcp with read-only or opt-in mutation scopes.',
        icon: Bot,
        href: '/docs/mcp',
      },
      {
        title: 'API Reference',
        description: 'Interactive OpenAPI reference for the panel REST endpoints.',
        icon: FileText,
        href: '/docs/api',
      },
      {
        title: 'Users & Permissions',
        description: 'Configure system roles, custom RBAC permissions, and server ACLs.',
        icon: Users,
        href: '/docs/users',
      },
      {
        title: 'Security',
        description: 'Harden TLS, 2FA, node keys, rate limits, and secrets.',
        icon: Shield,
        href: '/docs/security',
      },
      {
        title: 'Customization',
        description: 'Configure Aelion Vantage themes, dark console mode, and brand colors.',
        icon: Palette,
        href: '/docs/customization',
      },
      {
        title: 'Observability',
        description: 'Scrape Prometheus /metrics, configure webhooks, and check health probes.',
        icon: Activity,
        href: '/docs/observability',
      },
      {
        title: 'Troubleshooting',
        description: 'Diagnose startup failures, daemon disconnects, and network issues.',
        icon: Wrench,
        href: '/docs/troubleshooting',
      },
      {
        title: 'FAQ',
        description: 'Quick answers on licensing, upgrades, offline hosts, RBAC, and tooling.',
        icon: HelpCircle,
        href: '/docs/faq',
      },
    ],
  },
]

export default function DocsPage() {
  return (
    <div className="flex flex-col gap-8">
      <header className="flex items-start gap-3">
        <div
          className="flex h-11 w-11 shrink-0 items-center justify-center rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-elevated)] text-[var(--ae-text-secondary)]"
          aria-hidden="true"
        >
          <BookOpen size={20} strokeWidth={1.5} />
        </div>
        <div className="flex min-w-0 flex-col gap-1">
          <div className="flex flex-wrap items-center gap-2">
            <h1 className="text-[1.5rem] font-medium leading-tight tracking-[-0.015em] text-[var(--ae-text-primary)]">
              {PROJECT_INFO.name} Documentation
            </h1>
            <Tag tone="neutral">v{PROJECT_INFO.version}</Tag>
            <Tag tone="neutral">{PROJECT_INFO.versionLabel}</Tag>
          </div>
          <p className="text-[0.875rem] leading-relaxed text-[var(--ae-text-secondary)]">
            Manage Minecraft servers and proxies across one or more Linux or Windows nodes from a single Go control plane.
          </p>
        </div>
      </header>

      {sectionGroups.map((group) => (
        <section key={group.heading} className="flex flex-col gap-3">
          <div className="flex flex-col gap-0.5">
            <h2 className="text-[1.125rem] font-medium leading-tight text-[var(--ae-text-primary)]">
              {group.heading}
            </h2>
            <p className="text-[0.875rem] text-[var(--ae-text-secondary)]">{group.description}</p>
          </div>

          <div className="grid gap-3 md:grid-cols-2 lg:grid-cols-3">
            {group.items.map((section) => {
              const Icon = section.icon
              return (
                <Link key={section.href} href={section.href} className="group block h-full">
                  <DocsCard className="h-full transition-[background-color,border-color] duration-[var(--ae-duration-fast)] ease-[var(--ae-ease)] group-hover:border-[var(--ae-border-control)] group-hover:bg-[var(--ae-bg-hover)]">
                    <DocsCardHeader className="pb-2">
                      <div className="flex items-start justify-between gap-2">
                        <div className="flex h-8 w-8 items-center justify-center rounded-[var(--ae-radius-sm)] bg-[var(--ae-bg-elevated)] text-[var(--ae-text-secondary)]">
                          <Icon size={16} strokeWidth={1.5} aria-hidden="true" />
                        </div>
                        <ArrowRight
                          size={15}
                          strokeWidth={1.5}
                          aria-hidden="true"
                          className="text-[var(--ae-text-muted)] transition-[color] duration-[var(--ae-duration-fast)] ease-[var(--ae-ease)] group-hover:text-[var(--ae-text-primary)]"
                        />
                      </div>
                      <h3 className="pt-1 text-[0.9375rem] font-medium leading-snug text-[var(--ae-text-primary)]">
                        {section.title}
                      </h3>
                    </DocsCardHeader>
                    <DocsCardContent>
                      <p className="text-[0.8125rem] leading-relaxed text-[var(--ae-text-secondary)]">
                        {section.description}
                      </p>
                    </DocsCardContent>
                  </DocsCard>
                </Link>
              )
            })}
          </div>
        </section>
      ))}

      <DocsCard>
        <DocsCardHeader>
          <DocsCardTitle>At a Glance</DocsCardTitle>
          <DocsCardDescription>
            Linux systemd is the primary production path; Windows services are supported; macOS is not a host OS. See{' '}
            <Link
              href="/docs/requirements"
              className="text-[var(--ae-text-primary)] underline underline-offset-2"
            >
              System Requirements
            </Link>{' '}
            for sizing and ports.
          </DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent className="space-y-5">
          <div className="grid gap-3 md:grid-cols-3">
            <div className="rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-elevated)] p-3.5">
              <h3 className="text-[0.875rem] font-medium text-[var(--ae-text-primary)]">
                Control Plane
              </h3>
              <p className="mt-1 text-[0.8125rem] leading-relaxed text-[var(--ae-text-secondary)]">
                Single Go binary (<code className="font-mono text-[var(--ae-text-primary)]">aelion-panel</code>) with embedded Next.js 16 UI, PostgreSQL, and Redis.
              </p>
            </div>
            <div className="rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-elevated)] p-3.5">
              <h3 className="text-[0.875rem] font-medium text-[var(--ae-text-primary)]">
                Node Agent
              </h3>
              <p className="mt-1 text-[0.8125rem] leading-relaxed text-[var(--ae-text-secondary)]">
                <code className="font-mono text-[var(--ae-text-primary)]">aelion-daemon</code> (AEmon) connects outbound to <code className="font-mono text-[var(--ae-text-primary)]">/rpc</code> and runs Java 17+ Minecraft servers.
              </p>
            </div>
            <div className="rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-elevated)] p-3.5">
              <h3 className="text-[0.875rem] font-medium text-[var(--ae-text-primary)]">
                License &amp; Release
              </h3>
              <p className="mt-1 text-[0.8125rem] leading-relaxed text-[var(--ae-text-secondary)]">
                Community Edition under GNU {PROJECT_INFO.license} ({PROJECT_INFO.versionLabel} v{PROJECT_INFO.version}).
              </p>
            </div>
          </div>

          <div className="flex flex-wrap items-center justify-between gap-3 border-t border-[var(--ae-border-subtle)] pt-4 text-[0.8125rem] text-[var(--ae-text-secondary)]">
            <div className="space-y-0.5">
              <p className="text-[var(--ae-text-primary)] font-medium">
                Maintained by {PROJECT_INFO.developer.name} ({PROJECT_INFO.company.name})
              </p>
              <p className="text-[0.75rem] text-[var(--ae-text-muted)]">
                {LEGAL_INFO.getCopyrightNotice()}
              </p>
            </div>
            <a
              href={PROJECT_INFO.company.website}
              target="_blank"
              rel="noopener noreferrer"
              className="inline-flex items-center gap-1.5 rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-elevated)] px-3 py-1.5 text-[0.8125rem] font-medium text-[var(--ae-text-primary)] transition-[background-color,border-color] duration-[var(--ae-duration-fast)] ease-[var(--ae-ease)] hover:border-[var(--ae-border-control)] hover:bg-[var(--ae-bg-hover)]"
            >
              <span>GitHub repository</span>
              <ExternalLink size={14} strokeWidth={1.5} aria-hidden="true" />
            </a>
          </div>
        </DocsCardContent>
      </DocsCard>
    </div>
  )
}
