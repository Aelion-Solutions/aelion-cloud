import { Metadata } from 'next'
import Link from 'next/link'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'
import { Badge } from '@/components/ui/badge'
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
    <div className="docs-page">
      <header className="docs-page-header">
        <div className="docs-page-header__icon" aria-hidden>
          <BookOpen />
        </div>
        <div className="docs-page-header__text">
          <div className="flex items-center gap-2">
            <h1>{PROJECT_INFO.name}</h1>
            <Badge variant="outline" className="text-xs border-border text-muted-foreground">
              {PROJECT_INFO.shortName}
            </Badge>
          </div>
          <p>{PROJECT_INFO.tagline} for Minecraft Servers and Networks</p>
        </div>
      </header>

      {/* Quick Links */}
      <div className="grid gap-3 md:grid-cols-2 lg:grid-cols-3">
        {sections.map((section) => (
          <Link key={section.href} href={section.href} className="block h-full">
            <Card className="h-full border-border bg-card hover:bg-muted/70 transition-colors cursor-pointer group">
              <CardHeader className="pb-2">
                <div className="flex items-start justify-between gap-2">
                  <div className="flex h-8 w-8 items-center justify-center rounded-md bg-muted">
                    <section.icon className="h-4 w-4 text-muted-foreground" />
                  </div>
                  <ArrowRight className="h-4 w-4 text-muted-foreground group-hover:text-foreground transition-colors" />
                </div>
                <CardTitle className="text-foreground">{section.title}</CardTitle>
              </CardHeader>
              <CardContent>
                <CardDescription className="text-muted-foreground">
                  {section.description}
                </CardDescription>
              </CardContent>
            </Card>
          </Link>
        ))}
      </div>

      {/* Requirements overview - full matrix lives on /docs/requirements */}
      <Card className="border-border bg-card">
        <CardHeader>
          <CardTitle className="text-foreground">System Requirements</CardTitle>
          <CardDescription>
            Linux systemd for production; Windows services supported. macOS is not a host OS. Full matrix on{' '}
            <Link href="/docs/requirements" className="text-foreground/90 hover:text-foreground underline underline-offset-2">
              Requirements
            </Link>
            .
          </CardDescription>
        </CardHeader>
        <CardContent>
          <div className="grid gap-4 md:grid-cols-3">
            <div className="space-y-2">
              <h4 className="font-medium text-foreground">Panel host</h4>
              <ul className="text-sm text-muted-foreground space-y-1">
                <li>• Single Go binary (aelion-panel) with PostgreSQL</li>
                <li>• 1 CPU / 512MB RAM minimum</li>
                <li>• HTTPS reverse proxy in production</li>
              </ul>
            </div>
            <div className="space-y-2">
              <h4 className="font-medium text-foreground">Web UI</h4>
              <ul className="text-sm text-muted-foreground space-y-1">
                <li>• Embedded static export served by aelion-panel</li>
                <li>• Modern desktop or mobile browser</li>
                <li>• No separate Node.js runtime required</li>
              </ul>
            </div>
            <div className="space-y-2">
              <h4 className="font-medium text-foreground">Daemon (per node)</h4>
              <ul className="text-sm text-muted-foreground space-y-1">
                <li>• Linux recommended</li>
                <li>• Java 17+ for Minecraft</li>
                <li>• RAM/disk for your game servers</li>
              </ul>
            </div>
          </div>
        </CardContent>
      </Card>

      {/* Project Info Card */}
      <Card className="border-border bg-card">
        <CardHeader>
          <div className="flex items-center justify-between">
            <div className="flex items-center gap-3">
              <div className="p-2 rounded-lg bg-muted">
                <Code2 className="h-5 w-5 text-emerald-600 dark:text-emerald-400" />
              </div>
              <div>
                <CardTitle className="text-foreground">About {PROJECT_INFO.name}</CardTitle>
                <CardDescription>Project information and credits</CardDescription>
              </div>
            </div>
            <div className="flex items-center gap-2">
              <Badge className="bg-muted text-foreground/90 border-border">
                v{PROJECT_INFO.version}
              </Badge>
              <Badge className="bg-muted/60 text-muted-foreground border-border">
                {PROJECT_INFO.versionLabel}
              </Badge>
            </div>
          </div>
        </CardHeader>
        <CardContent className="space-y-6">
          {/* Version Info */}
          <div className="grid gap-4 md:grid-cols-2 lg:grid-cols-4">
            <div className="p-4 rounded-lg bg-muted/50 border border-border/60">
              <p className="text-xs text-muted-foreground uppercase tracking-wide mb-1">Version</p>
              <p className="text-lg font-semibold text-foreground">{PROJECT_INFO.version}</p>
              <p className="text-xs text-muted-foreground">{PROJECT_INFO.versionLabel} Release</p>
            </div>
            <div className="p-4 rounded-lg bg-muted/50 border border-border/60">
              <p className="text-xs text-muted-foreground uppercase tracking-wide mb-1">License</p>
              <p className="text-lg font-semibold text-foreground">{PROJECT_INFO.license}</p>
              <p className="text-xs text-muted-foreground">GNU AGPL-3.0</p>
            </div>
            <div className="p-4 rounded-lg bg-muted/50 border border-border/60">
              <p className="text-xs text-muted-foreground uppercase tracking-wide mb-1">Platforms</p>
              <p className="text-lg font-semibold text-foreground">Cross-Platform</p>
              <p className="text-xs text-muted-foreground">Linux and Windows</p>
            </div>
            <div className="p-4 rounded-lg bg-muted/50 border border-border/60">
              <p className="text-xs text-muted-foreground uppercase tracking-wide mb-1">Database</p>
              <p className="text-lg font-semibold text-foreground">PostgreSQL</p>
              <p className="text-xs text-muted-foreground">Required for panel</p>
            </div>
          </div>

          {/* Developer Info */}
          <div className="p-4 rounded-lg bg-muted/50 border border-border/60">
            <div className="flex items-start justify-between">
              <div className="flex items-center gap-3">
                <div className="h-12 w-12 rounded-full bg-primary flex items-center justify-center">
                  <span className="text-primary-foreground font-bold text-lg">V</span>
                </div>
                <div>
                  <p className="font-semibold text-foreground">{PROJECT_INFO.developer.name}</p>
                  <p className="text-sm text-muted-foreground">Project Developer</p>
                </div>
              </div>
              <a
                href={PROJECT_INFO.developer.website}
                target="_blank"
                rel="noopener noreferrer"
                className="p-2 rounded-lg hover:bg-muted transition-colors text-muted-foreground hover:text-foreground"
              >
                <ExternalLink className="h-5 w-5" />
              </a>
            </div>
          </div>

          {/* Copyright */}
          <div className="text-center pt-4 border-t border-border/60">
            <p className="text-sm text-muted-foreground flex items-center justify-center gap-1">
              Made with <Heart className="h-4 w-4 text-muted-foreground" /> by {PROJECT_INFO.developer.name}
            </p>
            <p className="text-xs text-muted-foreground mt-1">
              {LEGAL_INFO.getCopyrightNotice()}
            </p>
            <p className="text-xs text-muted-foreground mt-1">
              A product of {PROJECT_INFO.company.name}
            </p>
          </div>
        </CardContent>
      </Card>
    </div>
  )
}
