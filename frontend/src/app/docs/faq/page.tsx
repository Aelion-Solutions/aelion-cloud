import {
  DocsCard,
  DocsCardContent,
  DocsCardDescription,
  DocsCardHeader,
  DocsCardTitle,
} from '@/components/docs'
import { Metadata } from 'next'
import Link from 'next/link'
import {
  ArrowUpCircle,
  Bot,
  HelpCircle,
  Network,
  Scale,
  Shield,
  type LucideIcon,
} from 'lucide-react'
import type { ReactNode } from 'react'

export const metadata: Metadata = {
  title: 'FAQ - Aelion Cloud',
  description: 'Operator FAQ covering licensing, panel upgrades without downtime, offline mode, proxy integration, RBAC, aecli, and MCP.',
}

interface FAQItem {
  question: string
  answer: ReactNode
}

interface FAQSection {
  title: string
  icon: LucideIcon
  items: readonly FAQItem[]
}

const faqSections: readonly FAQSection[] = [
  {
    title: 'Licensing & Platforms',
    icon: Scale,
    items: [
      {
        question: 'Is Aelion Cloud free to self-host?',
        answer: (
          <>
            Yes. Aelion Cloud Community Edition is open source under the{' '}
            <strong className="font-medium text-[var(--ae-text-primary)]">GNU AGPL-3.0-only</strong> license. You can self-host, inspect, and modify it freely; if you run a modified version over a network, AGPL-3.0 requires disclosing those changes. Commercial and hosting licenses for closed-source modifications or white-labeling are available separately.
          </>
        ),
      },
      {
        question: 'Which operating systems are supported?',
        answer: (
          <>
            Linux with systemd is the primary production path for both{' '}
            <code className="font-mono text-[var(--ae-text-primary)]">aelion-panel</code> and{' '}
            <code className="font-mono text-[var(--ae-text-primary)]">aelion-daemon</code>. Windows services are supported. macOS is not a supported host OS, though the web UI and <code className="font-mono text-[var(--ae-text-primary)]">aecli</code> work from macOS clients. See{' '}
            <Link href="/docs/requirements" className="text-[var(--ae-text-primary)] underline underline-offset-2">
              System Requirements
            </Link>
            .
          </>
        ),
      },
    ],
  },
  {
    title: 'Upgrades & Offline Operation',
    icon: ArrowUpCircle,
    items: [
      {
        question: 'Can I upgrade the panel without stopping running Minecraft servers?',
        answer: (
          <>
            Yes. Minecraft servers run on daemon nodes managed by{' '}
            <code className="font-mono text-[var(--ae-text-primary)]">aelion-daemon</code>, not inside the panel process. Restarting or upgrading{' '}
            <code className="font-mono text-[var(--ae-text-primary)]">aelion-panel</code> briefly interrupts the web UI and control streams while active game servers stay online for players; daemons reconnect automatically when the panel returns. When upgrading a daemon node itself, cordon and drain the node (or pass{' '}
            <code className="font-mono text-[var(--ae-text-primary)]">drainFirst: true</code>) so players move cleanly before restart. See{' '}
            <Link href="/docs/deployment/upgrading" className="text-[var(--ae-text-primary)] underline underline-offset-2">
              Upgrading
            </Link>
            .
          </>
        ),
      },
      {
        question: 'Can Aelion Cloud run in an air-gapped or offline environment?',
        answer:
          'Yes for core control-plane and server operations once release binaries or container images, Java, and Minecraft JARs/templates are staged locally. Features that reach external APIs — software version catalogs, plugin marketplace downloads, GitHub update checks, and external avatar lookups — require outbound internet, so supply custom JARs and local templates on offline networks.',
      },
      {
        question: 'How do I back up my installation?',
        answer: (
          <>
            Back up PostgreSQL with <code className="font-mono text-[var(--ae-text-primary)]">pg_dump</code>, export panel configuration via Admin → Backups, and protect world data with server Snapshots (with optional S3 offsite uploads). See{' '}
            <Link href="/docs/backups" className="text-[var(--ae-text-primary)] underline underline-offset-2">
              Backups &amp; Recovery
            </Link>
            .
          </>
        ),
      },
    ],
  },
  {
    title: 'Servers & Proxy Integration',
    icon: Network,
    items: [
      {
        question: 'Which Minecraft server and proxy types are supported?',
        answer:
          'You can provision Vanilla, Paper, Velocity, BungeeCord, and custom JAR servers, package reusable file bundles as Templates, and scale fleets with Server Groups.',
      },
      {
        question: 'How does proxy integration work with Velocity or BungeeCord?',
        answer: (
          <>
            Aelion Cloud integrates with proxies through the{' '}
            <strong className="font-medium text-[var(--ae-text-primary)]">AelionAero</strong> companion plugin. The panel and daemon automatically provision{' '}
            <code className="font-mono text-[var(--ae-text-primary)]">aero.ae</code> identity and config files into proxy and backend servers to keep backend server lists synced, report live player counts and TPS, and transfer players cleanly during graceful drains. See{' '}
            <Link href="/docs/architecture" className="text-[var(--ae-text-primary)] underline underline-offset-2">
              Architecture
            </Link>{' '}
            and{' '}
            <Link href="/docs/networking" className="text-[var(--ae-text-primary)] underline underline-offset-2">
              Networking
            </Link>
            .
          </>
        ),
      },
      {
        question: 'Can I run the panel and daemon on the same machine?',
        answer:
          'Yes for small deployments or testing. Size the machine with enough RAM and disk I/O for PostgreSQL, Redis, the panel, and your Minecraft JVMs.',
      },
    ],
  },
  {
    title: 'Security & RBAC',
    icon: Shield,
    items: [
      {
        question: 'How do roles and server permissions (RBAC) work?',
        answer: (
          <>
            Aelion Cloud combines global roles with per-server and per-group access control. Four system roles ship out of the box (<code className="font-mono text-[var(--ae-text-primary)]">Administrator</code>, <code className="font-mono text-[var(--ae-text-primary)]">Developer</code>, <code className="font-mono text-[var(--ae-text-primary)]">Operator</code>, <code className="font-mono text-[var(--ae-text-primary)]">Viewer</code>), and admins can create custom roles with granular permissions. Non-admin users only see servers assigned via Server ACLs (<code className="font-mono text-[var(--ae-text-primary)]">viewer</code>, <code className="font-mono text-[var(--ae-text-primary)]">operator</code>, <code className="font-mono text-[var(--ae-text-primary)]">owner</code>) or Server Group membership. See{' '}
            <Link href="/docs/users" className="text-[var(--ae-text-primary)] underline underline-offset-2">
              Users &amp; Permissions
            </Link>
            .
          </>
        ),
      },
      {
        question: 'When is the recovery key shown and what does it protect?',
        answer:
          'The recovery key is displayed once on the first admin login when the panel generates its master secrets file. That master secret encrypts stored node private keys and webhook secrets; keep the recovery key offline. Unlocking the panel with it on a host with a different hardware ID is not available yet.',
      },
      {
        question: 'Is HTTPS required?',
        answer:
          'HTTPS is required for cookie-authenticated logins on public hostnames. HTTP is permitted on localhost and RFC 1918 private networks for local development or LAN deployments.',
      },
    ],
  },
  {
    title: 'CLI (aecli) & MCP',
    icon: Bot,
    items: [
      {
        question: 'How do I manage Aelion Cloud from the command line?',
        answer: (
          <>
            Use <code className="font-mono text-[var(--ae-text-primary)]">aecli</code> (from{' '}
            <code className="font-mono text-[var(--ae-text-primary)]">Aelion-Solutions/aelioncloud-cli</code>) with a panel API key to inspect nodes, start or stop servers, push templates, and automate maintenance from shell scripts or CI pipelines. See the{' '}
            <Link href="/docs/cli" className="text-[var(--ae-text-primary)] underline underline-offset-2">
              CLI guide
            </Link>
            .
          </>
        ),
      },
      {
        question: 'How does the built-in MCP server work?',
        answer: (
          <>
            Enable <code className="font-mono text-[var(--ae-text-primary)]">MCP_ENABLED=true</code> on{' '}
            <code className="font-mono text-[var(--ae-text-primary)]">aelion-panel</code> to mount the Model Context Protocol endpoint at{' '}
            <code className="font-mono text-[var(--ae-text-primary)]">/mcp</code>. Clients authenticate with{' '}
            <code className="font-mono text-[var(--ae-text-primary)]">X-API-Key</code> or{' '}
            <code className="font-mono text-[var(--ae-text-primary)]">Authorization: Bearer</code> headers and inherit the caller&apos;s RBAC permissions. By default, <code className="font-mono text-[var(--ae-text-primary)]">/mcp</code> is read-only (26 read-only tools and 7 <code className="font-mono text-[var(--ae-text-primary)]">aelion://*</code> resources); write operations require setting{' '}
            <code className="font-mono text-[var(--ae-text-primary)]">MCP_ALLOW_MUTATIONS=true</code>. See the{' '}
            <Link href="/docs/mcp" className="text-[var(--ae-text-primary)] underline underline-offset-2">
              MCP guide
            </Link>
            .
          </>
        ),
      },
    ],
  },
]

export default function FAQPage() {
  return (
    <div className="flex flex-col gap-8">
      <header className="flex items-start gap-3">
        <div
          className="flex h-11 w-11 shrink-0 items-center justify-center rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-elevated)] text-[var(--ae-text-secondary)]"
          aria-hidden="true"
        >
          <HelpCircle size={20} strokeWidth={1.5} />
        </div>
        <div className="flex min-w-0 flex-col gap-1">
          <h1 className="text-[1.5rem] font-medium leading-tight tracking-[-0.015em] text-[var(--ae-text-primary)]">
            Frequently Asked Questions
          </h1>
          <p className="text-[0.875rem] leading-relaxed text-[var(--ae-text-secondary)]">
            Direct answers to common operator questions. Follow the linked guides for full procedures.
          </p>
        </div>
      </header>

      {faqSections.map((section) => {
        const Icon = section.icon
        return (
          <DocsCard key={section.title}>
            <DocsCardHeader>
              <div className="flex items-center gap-2">
                <Icon size={18} strokeWidth={1.5} aria-hidden="true" className="text-[var(--ae-text-secondary)]" />
                <DocsCardTitle>{section.title}</DocsCardTitle>
              </div>
            </DocsCardHeader>
            <DocsCardContent className="space-y-3">
              {section.items.map((item) => (
                <div
                  key={item.question}
                  className="rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-elevated)] p-4"
                >
                  <h3 className="text-[0.9375rem] font-medium text-[var(--ae-text-primary)]">
                    {item.question}
                  </h3>
                  <p className="mt-1.5 text-[0.8125rem] leading-relaxed text-[var(--ae-text-secondary)]">
                    {item.answer}
                  </p>
                </div>
              ))}
            </DocsCardContent>
          </DocsCard>
        )
      })}

      <DocsCard>
        <DocsCardHeader>
          <DocsCardTitle>Need more detail?</DocsCardTitle>
          <DocsCardDescription>
            Continue to{' '}
            <Link href="/docs/quick-start" className="text-[var(--ae-text-primary)] underline underline-offset-2">
              Quick Start
            </Link>
            ,{' '}
            <Link href="/docs/setup" className="text-[var(--ae-text-primary)] underline underline-offset-2">
              Setup Guide
            </Link>
            , or{' '}
            <Link href="/docs/troubleshooting" className="text-[var(--ae-text-primary)] underline underline-offset-2">
              Troubleshooting
            </Link>
            .
          </DocsCardDescription>
        </DocsCardHeader>
      </DocsCard>
    </div>
  )
}
