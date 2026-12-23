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
    description: 'Installation options for Node/Yarn or containerized panel deployments.',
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
            <Badge variant="outline" className="text-xs border-slate-600 text-slate-400">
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
            <Card className="h-full border-slate-700 bg-slate-800/50 hover:bg-slate-800 transition-colors cursor-pointer group">
              <CardHeader className="pb-2">
                <div className="flex items-start justify-between gap-2">
                  <div className="flex h-8 w-8 items-center justify-center rounded-md bg-slate-700/60">
                    <section.icon className="h-4 w-4 text-slate-400" />
                  </div>
                  <ArrowRight className="h-4 w-4 text-slate-500 group-hover:text-slate-300 transition-colors" />
                </div>
                <CardTitle className="text-white">{section.title}</CardTitle>
              </CardHeader>
              <CardContent>
                <CardDescription className="text-slate-400">
                  {section.description}
                </CardDescription>
              </CardContent>
            </Card>
          </Link>
        ))}
      </div>

      {/* Requirements overview - full matrix lives on /docs/requirements */}
      <Card className="border-slate-700 bg-slate-800/50">
        <CardHeader>
          <CardTitle className="text-white">System Requirements</CardTitle>
          <CardDescription>
            Linux systemd for production; Windows services supported. macOS is not a host OS. Full matrix on{' '}
            <Link href="/docs/requirements" className="text-slate-300 hover:text-white underline underline-offset-2">
              Requirements
            </Link>
            .
          </CardDescription>
        </CardHeader>
        <CardContent>
          <div className="grid gap-4 md:grid-cols-3">
            <div className="space-y-2">
              <h4 className="font-medium text-white">Panel host</h4>
              <ul className="text-sm text-slate-400 space-y-1">
                <li>• Node.js 22+ and PostgreSQL</li>
                <li>• 1 CPU / 512MB RAM minimum</li>
                <li>• HTTPS reverse proxy in production</li>
              </ul>
            </div>
            <div className="space-y-2">
              <h4 className="font-medium text-white">Frontend clients</h4>
              <ul className="text-sm text-slate-400 space-y-1">
                <li>• Modern browser</li>
                <li>• Panel is not a static export</li>
                <li>• Needs Node or Docker to host</li>
              </ul>
            </div>
            <div className="space-y-2">
              <h4 className="font-medium text-white">Daemon (per node)</h4>
              <ul className="text-sm text-slate-400 space-y-1">
                <li>• Linux recommended</li>
                <li>• Java 17+ for Minecraft</li>
                <li>• RAM/disk for your game servers</li>
              </ul>
            </div>
          </div>
        </CardContent>
      </Card>

      {/* Project Info Card */}
      <Card className="border-slate-700 bg-linear-to-br from-slate-800/50 to-slate-900/50">
        <CardHeader>
          <div className="flex items-center justify-between">
            <div className="flex items-center gap-3">
              <div className="p-2 rounded-lg bg-slate-700/60">
                <Code2 className="h-5 w-5 text-emerald-400" />
              </div>
              <div>
                <CardTitle className="text-white">About {PROJECT_INFO.name}</CardTitle>
                <CardDescription>Project information and credits</CardDescription>
              </div>
            </div>
            <div className="flex items-center gap-2">
              <Badge className="bg-slate-700/60 text-slate-300 border-slate-600">
                v{PROJECT_INFO.version}
              </Badge>
              <Badge className="bg-slate-700/40 text-slate-400 border-slate-600">
                {PROJECT_INFO.versionLabel}
              </Badge>
            </div>
          </div>
        </CardHeader>
        <CardContent className="space-y-6">
          {/* Version Info */}
          <div className="grid gap-4 md:grid-cols-2 lg:grid-cols-4">
            <div className="p-4 rounded-lg bg-slate-800/50 border border-slate-700/50">
              <p className="text-xs text-slate-500 uppercase tracking-wide mb-1">Version</p>
              <p className="text-lg font-semibold text-white">{PROJECT_INFO.version}</p>
              <p className="text-xs text-slate-400">{PROJECT_INFO.versionLabel} Release</p>
            </div>
            <div className="p-4 rounded-lg bg-slate-800/50 border border-slate-700/50">
              <p className="text-xs text-slate-500 uppercase tracking-wide mb-1">License</p>
              <p className="text-lg font-semibold text-white">{PROJECT_INFO.license}</p>
              <p className="text-xs text-slate-400">GNU AGPL-3.0</p>
            </div>
            <div className="p-4 rounded-lg bg-slate-800/50 border border-slate-700/50">
              <p className="text-xs text-slate-500 uppercase tracking-wide mb-1">Platforms</p>
              <p className="text-lg font-semibold text-white">Cross-Platform</p>
              <p className="text-xs text-slate-400">Linux and Windows</p>
            </div>
            <div className="p-4 rounded-lg bg-slate-800/50 border border-slate-700/50">
              <p className="text-xs text-slate-500 uppercase tracking-wide mb-1">Database</p>
              <p className="text-lg font-semibold text-white">PostgreSQL</p>
              <p className="text-xs text-slate-400">Required for panel</p>
            </div>
          </div>

          {/* Developer Info */}
          <div className="p-4 rounded-lg bg-slate-800/50 border border-slate-700/50">
            <div className="flex items-start justify-between">
              <div className="flex items-center gap-3">
                <div className="h-12 w-12 rounded-full bg-linear-to-br from-emerald-500 to-blue-500 flex items-center justify-center">
                  <span className="text-white font-bold text-lg">V</span>
                </div>
                <div>
                  <p className="font-semibold text-white">{PROJECT_INFO.developer.name}</p>
                  <p className="text-sm text-slate-400">Project Developer</p>
                </div>
              </div>
              <a
                href={PROJECT_INFO.developer.website}
                target="_blank"
                rel="noopener noreferrer"
                className="p-2 rounded-lg hover:bg-slate-700/50 transition-colors text-slate-400 hover:text-white"
              >
                <ExternalLink className="h-5 w-5" />
              </a>
            </div>
          </div>

          {/* Copyright */}
          <div className="text-center pt-4 border-t border-slate-700/50">
            <p className="text-sm text-slate-400 flex items-center justify-center gap-1">
              Made with <Heart className="h-4 w-4 text-slate-400" /> by {PROJECT_INFO.developer.name}
            </p>
            <p className="text-xs text-slate-500 mt-1">
              {LEGAL_INFO.getCopyrightNotice()}
            </p>
            <p className="text-xs text-slate-600 mt-1">
              A product of {PROJECT_INFO.company.name}
            </p>
          </div>
        </CardContent>
      </Card>
    </div>
  )
}
