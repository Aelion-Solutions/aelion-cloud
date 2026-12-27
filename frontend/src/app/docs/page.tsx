import { DocsCard, DocsCardContent, DocsCardDescription, DocsCardHeader, DocsCardTitle } from '@/components/docs'
import { Tag } from '@/ui'
import { Metadata } from 'next'
import Link from 'next/link'
import { LEGAL_INFO, VERSION_INFO, CREDITS_INFO } from '@/lib/constants'
import { 
  BookOpen,
  Server, 
  Shield, 
  Settings, 
  Globe, 
  Users,
  Wrench,
  ArrowRight,
  Rocket,
  Code2,
  Heart,
  ExternalLink,
  Network,
  Package,
  Puzzle
} from 'lucide-react'

// Use centralized constants
const PROJECT_INFO = {
  name: LEGAL_INFO.productNameShort,
  tagline: LEGAL_INFO.tagline,
  shortName: 'CIM',
  version: VERSION_INFO.version,
  versionLabel: VERSION_INFO.label,
  developer: CREDITS_INFO.developer,
  license: LEGAL_INFO.license.type,
  company: LEGAL_INFO.company,
}

export const metadata: Metadata = {
  title: `Documentation - ${PROJECT_INFO.name}`,
  description: `${PROJECT_INFO.tagline} for Minecraft Servers and Networks. Complete documentation and setup guide.`,
}

const sections = [
  {
    title: 'Getting Started',
    description: 'New to Aelion Cloud? Start here to learn the basics.',
    icon: Rocket,
    href: '/docs/quick-start',
  },
  {
    title: 'Architecture',
    description: 'Understand the CIM system components and communication flow.',
    icon: Network,
    href: '/docs/architecture',
  },
  {
    title: 'Setup Guide',
    description: 'Complete guide to configuring your installation.',
    icon: Settings,
    href: '/docs/setup',
  },
  {
    title: 'Deployment',
    description: 'Installation options for single-binary systemd or containerized panel deployments.',
    icon: Package,
    href: '/docs/deployment',
  },
  {
    title: 'Server Management',
    description: 'Create, configure, and manage Minecraft servers.',
    icon: Server,
    href: '/docs/servers',
  },
  {
    title: 'Nodes & Daemons',
    description: 'Configure infrastructure nodes and daemon agents.',
    icon: Globe,
    href: '/docs/nodes',
  },
  {
    title: 'Plugins',
    description: 'Manage Minecraft server plugins and template integrations.',
    icon: Puzzle,
    href: '/docs/plugins',
  },
  {
    title: 'Users & Permissions',
    description: 'Manage users, groups, and access permissions.',
    icon: Users,
    href: '/docs/users',
  },
  {
    title: 'Security',
    description: 'Best practices for securing your installation.',
    icon: Shield,
    href: '/docs/security',
  },
  {
    title: 'Troubleshooting',
    description: 'Common issues and how to resolve them.',
    icon: Wrench,
    href: '/docs/troubleshooting',
  },
]

export default function DocsPage() {
  return (
    <div className="flex flex-col gap-8">
      <header className="flex items-center gap-3">
        <div className="flex h-11 w-11 shrink-0 items-center justify-center rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-elevated)] text-[var(--ae-text-secondary)]" aria-hidden>
          <BookOpen strokeWidth={1.5} />
        </div>
        <div className="flex min-w-0 flex-col gap-1 [&_h1]:text-[1.5rem] [&_h1]:font-medium [&_h1]:leading-tight [&_h1]:tracking-[-0.015em] [&_h1]:text-[var(--ae-text-primary)] [&_p]:text-[0.875rem] [&_p]:text-[var(--ae-text-secondary)]">
          <div className="flex items-center gap-2">
            <h1>{PROJECT_INFO.name}</h1>
            <Tag tone="neutral" className="text-xs border-[var(--ae-border-subtle)] text-[var(--ae-text-secondary)]">
              {PROJECT_INFO.shortName}
            </Tag>
          </div>
          <p>{PROJECT_INFO.tagline} for Minecraft Servers and Networks</p>
        </div>
      </header>

      {/* Quick Links */}
      <div className="grid gap-3 md:grid-cols-2 lg:grid-cols-3">
        {sections.map((section) => (
          <Link key={section.href} href={section.href} className="block h-full">
            <DocsCard className="h-full border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)] hover:bg-[var(--ae-bg-hover)] transition-[color,background-color,border-color] duration-[var(--ae-duration-fast)] ease-[var(--ae-ease)] cursor-pointer group">
              <DocsCardHeader className="pb-2">
                <div className="flex items-start justify-between gap-2">
                  <div className="flex h-8 w-8 items-center justify-center rounded-md bg-[var(--ae-bg-elevated)]">
                    <section.icon strokeWidth={1.5} className="h-4 w-4 text-[var(--ae-text-secondary)]" />
                  </div>
                  <ArrowRight strokeWidth={1.5} className="h-4 w-4 text-[var(--ae-text-secondary)] group-hover:text-[var(--ae-text-primary)] transition-[color,background-color,border-color] duration-[var(--ae-duration-fast)] ease-[var(--ae-ease)]" />
                </div>
                <DocsCardTitle className="text-[var(--ae-text-primary)]">{section.title}</DocsCardTitle>
              </DocsCardHeader>
              <DocsCardContent>
                <DocsCardDescription className="text-[var(--ae-text-secondary)]">
                  {section.description}
                </DocsCardDescription>
              </DocsCardContent>
            </DocsCard>
          </Link>
        ))}
      </div>

      {/* Requirements overview - full matrix lives on /docs/requirements */}
      <DocsCard className="border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)]">
        <DocsCardHeader>
          <DocsCardTitle className="text-[var(--ae-text-primary)]">System Requirements</DocsCardTitle>
          <DocsCardDescription>
            Linux systemd for production; Windows services supported. macOS is not a host OS. Full matrix on{' '}
            <Link href="/docs/requirements" className="text-[var(--ae-text-primary)] hover:text-[var(--ae-text-primary)] underline underline-offset-2">
              Requirements
            </Link>
            .
          </DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent>
          <div className="grid gap-4 md:grid-cols-3">
            <div className="space-y-2">
              <h4 className="font-medium text-[var(--ae-text-primary)]">Panel host</h4>
              <ul className="text-sm text-[var(--ae-text-secondary)] space-y-1">
                <li>• Single Go binary (aelion-panel) with PostgreSQL</li>
                <li>• 1 CPU / 512MB RAM minimum</li>
                <li>• HTTPS reverse proxy in production</li>
              </ul>
            </div>
            <div className="space-y-2">
              <h4 className="font-medium text-[var(--ae-text-primary)]">Web UI</h4>
              <ul className="text-sm text-[var(--ae-text-secondary)] space-y-1">
                <li>• Embedded static export served by aelion-panel</li>
                <li>• Modern desktop or mobile browser</li>
                <li>• No separate Node.js runtime required</li>
              </ul>
            </div>
            <div className="space-y-2">
              <h4 className="font-medium text-[var(--ae-text-primary)]">Daemon (per node)</h4>
              <ul className="text-sm text-[var(--ae-text-secondary)] space-y-1">
                <li>• Linux recommended</li>
                <li>• Java 17+ for Minecraft</li>
                <li>• RAM/disk for your game servers</li>
              </ul>
            </div>
          </div>
        </DocsCardContent>
      </DocsCard>

      {/* Project Info Card */}
      <DocsCard className="border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)]">
        <DocsCardHeader>
          <div className="flex items-center justify-between">
            <div className="flex items-center gap-3">
              <div className="p-2 rounded-lg bg-[var(--ae-bg-elevated)]">
                <Code2 strokeWidth={1.5} className="h-5 w-5 text-[var(--ae-status-live)]" />
              </div>
              <div>
                <DocsCardTitle className="text-[var(--ae-text-primary)]">About {PROJECT_INFO.name}</DocsCardTitle>
                <DocsCardDescription>Project information and credits</DocsCardDescription>
              </div>
            </div>
            <div className="flex items-center gap-2">
              <Tag className="bg-[var(--ae-bg-elevated)] text-[var(--ae-text-primary)] border-[var(--ae-border-subtle)]">
                v{PROJECT_INFO.version}
              </Tag>
              <Tag className="bg-[var(--ae-bg-elevated)] text-[var(--ae-text-secondary)] border-[var(--ae-border-subtle)]">
                {PROJECT_INFO.versionLabel}
              </Tag>
            </div>
          </div>
        </DocsCardHeader>
        <DocsCardContent className="space-y-6">
          {/* Version Info */}
          <div className="grid gap-4 md:grid-cols-2 lg:grid-cols-4">
            <div className="p-4 rounded-lg bg-[var(--ae-bg-elevated)] border border-[var(--ae-border-subtle)]">
              <p className="text-xs text-[var(--ae-text-secondary)] font-medium mb-1">Version</p>
              <p className="text-lg font-semibold text-[var(--ae-text-primary)]">{PROJECT_INFO.version}</p>
              <p className="text-xs text-[var(--ae-text-secondary)]">{PROJECT_INFO.versionLabel} Release</p>
            </div>
            <div className="p-4 rounded-lg bg-[var(--ae-bg-elevated)] border border-[var(--ae-border-subtle)]">
              <p className="text-xs text-[var(--ae-text-secondary)] font-medium mb-1">License</p>
              <p className="text-lg font-semibold text-[var(--ae-text-primary)]">{PROJECT_INFO.license}</p>
              <p className="text-xs text-[var(--ae-text-secondary)]">GNU AGPL-3.0</p>
            </div>
            <div className="p-4 rounded-lg bg-[var(--ae-bg-elevated)] border border-[var(--ae-border-subtle)]">
              <p className="text-xs text-[var(--ae-text-secondary)] font-medium mb-1">Platforms</p>
              <p className="text-lg font-semibold text-[var(--ae-text-primary)]">Cross-Platform</p>
              <p className="text-xs text-[var(--ae-text-secondary)]">Linux and Windows</p>
            </div>
            <div className="p-4 rounded-lg bg-[var(--ae-bg-elevated)] border border-[var(--ae-border-subtle)]">
              <p className="text-xs text-[var(--ae-text-secondary)] font-medium mb-1">Database</p>
              <p className="text-lg font-semibold text-[var(--ae-text-primary)]">PostgreSQL</p>
              <p className="text-xs text-[var(--ae-text-secondary)]">Required for panel</p>
            </div>
          </div>

          {/* Developer Info */}
          <div className="p-4 rounded-lg bg-[var(--ae-bg-elevated)] border border-[var(--ae-border-subtle)]">
            <div className="flex items-start justify-between">
              <div className="flex items-center gap-3">
                <div className="h-12 w-12 rounded-full bg-[var(--ae-action-primary-bg)] flex items-center justify-center">
                  <span className="text-[var(--ae-action-primary-fg)] font-medium text-lg">V</span>
                </div>
                <div>
                  <p className="font-semibold text-[var(--ae-text-primary)]">{PROJECT_INFO.developer.name}</p>
                  <p className="text-sm text-[var(--ae-text-secondary)]">Project Developer</p>
                </div>
              </div>
              <a
                href={PROJECT_INFO.developer.website}
                target="_blank"
                rel="noopener noreferrer"
                className="p-2 rounded-lg hover:bg-[var(--ae-bg-hover)] transition-[color,background-color,border-color] duration-[var(--ae-duration-fast)] ease-[var(--ae-ease)] text-[var(--ae-text-secondary)] hover:text-[var(--ae-text-primary)]"
              >
                <ExternalLink strokeWidth={1.5} className="h-5 w-5" />
              </a>
            </div>
          </div>

          {/* Copyright */}
          <div className="text-center pt-4 border-t border-[var(--ae-border-subtle)]">
            <p className="text-sm text-[var(--ae-text-secondary)] flex items-center justify-center gap-1">
              Made with <Heart strokeWidth={1.5} className="h-4 w-4 text-[var(--ae-text-secondary)]" /> by {PROJECT_INFO.developer.name}
            </p>
            <p className="text-xs text-[var(--ae-text-secondary)] mt-1">
              {LEGAL_INFO.getCopyrightNotice()}
            </p>
            <p className="text-xs text-[var(--ae-text-secondary)] mt-1">
              A product of {PROJECT_INFO.company.name}
            </p>
          </div>
        </DocsCardContent>
      </DocsCard>
    </div>
  )
}
