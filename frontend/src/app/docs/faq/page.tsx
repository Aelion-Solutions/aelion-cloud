import { DocsCard, DocsCardContent, DocsCardDescription, DocsCardHeader, DocsCardTitle } from '@/components/docs'
import { Metadata } from 'next'
import Link from 'next/link'
import { ChevronDown, Globe, HelpCircle, Server, Settings, Shield, Users } from 'lucide-react'
import type { ReactNode } from 'react'

export const metadata: Metadata = {
  title: 'FAQ - Aelion Cloud',
  description: 'Frequently asked questions about Aelion Cloud',
}

interface FAQItem {
  question: string
  answer: ReactNode
}

interface FAQSection {
  title: string
  icon: React.ElementType
  items: FAQItem[]
}

const faqSections: FAQSection[] = [
  {
    title: 'General',
    icon: HelpCircle,
    items: [
      {
        question: 'What is Aelion Cloud?',
        answer:
          'Aelion Cloud is a panel for running Minecraft servers across one or more machines. You manage servers from the web UI; a small daemon on each node starts processes and handles files.',
      },
      {
        question: 'Is Aelion Cloud free to use?',
        answer:
          'Yes for self-hosting: Aelion Cloud Community Edition is open source under the GNU AGPL-3.0 license (see LICENSE in the repo). Commercial and hosting licenses for closed-source modifications or white-labeling may be offered separately.',
      },
      {
        question: 'What operating systems are supported?',
        answer: (
          <>
            Linux systemd is the production path for the panel and AEmon. Windows services are supported. macOS
            is not a supported host OS. For the full platform matrix and sizing, see{' '}
            <Link href="/docs/requirements" className="text-[var(--ae-text-secondary)] hover:text-[var(--ae-text-primary)] underline">
              System Requirements
            </Link>
            .
          </>
        ),
      },
    ],
  },
  {
    title: 'Servers',
    icon: Server,
    items: [
      {
        question: 'What Minecraft server types are supported?',
        answer:
          'You can create Vanilla, Paper, Velocity, BungeeCord, and custom JAR servers from the create dialog.',
      },
      {
        question: 'How many servers can I run?',
        answer:
          'There is no hard product limit. It depends on each node’s CPU, RAM, disk, and open ports - and how heavy each Minecraft world is.',
      },
      {
        question: 'Can I import existing servers?',
        answer:
          'Yes. Copy the server files onto a node (file manager or direct disk access), then point the panel server at the right JAR and settings.',
      },
      {
        question: 'How do I update server software?',
        answer:
          'There is no one-click updater yet. Replace the JAR in the file manager, or ship a new JAR through a template for the next deploy.',
      },
      {
        question: 'What are Server Templates?',
        answer:
          'Reusable file packs for new servers - configs, plugins folders, custom JARs, and which JAR should start.',
      },
      {
        question: 'What are Server Groups?',
        answer:
          'Groups let you organize servers, share access with members of the group, and optionally auto-scale instances from a template.',
      },
    ],
  },
  {
    title: 'Users & Permissions',
    icon: Users,
    items: [
      {
        question: 'Can users only see assigned servers?',
        answer:
          'Yes. Admins see everything; other users only see servers (or group servers) they were given access to on the server Access tab.',
      },
      {
        question: 'What access levels exist for server ACLs?',
        answer: 'viewer, operator, and owner - on a single server or inherited from a Server Group.',
      },
      {
        question: 'Are there User Groups?',
        answer:
          'Not as a separate “org group” feature. Access is per server or per Server Group membership under Management → Users and each server’s Access tab.',
      },
    ],
  },
  {
    title: 'Security',
    icon: Shield,
    items: [
      {
        question: 'Is HTTPS required?',
        answer: 'Strongly recommended in production so logins, cookies, and API traffic stay encrypted.',
      },
      {
        question: 'How are passwords and API keys stored?',
        answer:
          'Passwords and API keys are hashed. A separate master secret protects node private keys - not API keys.',
      },
      {
        question: 'When is the recovery key shown?',
        answer:
          'Once, on the first admin login. Save it somewhere safe off the server. Hardware migration with that key is not implemented yet.',
      },
    ],
  },
  {
    title: 'Technical',
    icon: Settings,
    items: [
      {
        question: 'What database does Aelion Cloud use?',
        answer: 'PostgreSQL. Set DATABASE_URL before starting the panel.',
      },
      {
        question: 'How does the live console work?',
        answer:
          'The browser streams console output through the panel; the panel talks to the daemon on the node. There is no Socket.IO layer.',
      },
      {
        question: 'Can I run the panel and daemon on the same machine?',
        answer:
          'Yes for small setups. Give the machine enough RAM for PostgreSQL, the panel, and your Minecraft servers.',
      },
    ],
  },
  {
    title: 'Deployment',
    icon: Globe,
    items: [
      {
        question: 'How do I deploy to production?',
        answer: (
          <>
            Follow{' '}
            <Link href="/docs/deployment" className="text-[var(--ae-text-secondary)] hover:text-[var(--ae-text-primary)] underline">
              Deployment
            </Link>
            : PostgreSQL, env files, HTTPS reverse proxy, and keep the daemon running on each node.
          </>
        ),
      },
      {
        question: 'Can I use Docker?',
        answer: (
          <>
            Yes - see{' '}
            <Link href="/docs/deployment/docker" className="text-[var(--ae-text-secondary)] hover:text-[var(--ae-text-primary)] underline">
              Docker deployment
            </Link>{' '}
            and <code className="bg-[var(--ae-bg-elevated)] px-1 rounded text-xs">docker/README.md</code> in the repo. That is
            container packaging, not a hypervisor plugin.
          </>
        ),
      },
      {
        question: 'How do I back up my data?',
        answer: (
          <>
            Database with <code className="bg-[var(--ae-bg-elevated)] px-1 rounded text-xs">pg_dump</code>, panel metadata via the
            backup API, and Minecraft files via server Snapshots. Details are on{' '}
            <Link href="/docs/backups" className="text-[var(--ae-text-secondary)] hover:text-[var(--ae-text-primary)] underline">
              Snapshots &amp; Recovery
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
    <div className="space-y-8">
      <div>
        <div className="flex items-center gap-3 mb-2">
          <HelpCircle strokeWidth={1.5} className="h-8 w-8 text-[var(--ae-text-secondary)]" />
          <h1 className="text-3xl font-medium text-[var(--ae-text-primary)]">FAQ</h1>
        </div>
        <p className="text-[var(--ae-text-secondary)]">Short answers. Deep detail lives on the linked docs pages.</p>
      </div>

      {faqSections.map((section) => (
        <DocsCard key={section.title} className="border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)]">
          <DocsCardHeader>
            <div className="flex items-center gap-2">
              <section.icon className="h-5 w-5 text-[var(--ae-text-secondary)]" />
              <DocsCardTitle className="text-[var(--ae-text-primary)]">{section.title}</DocsCardTitle>
            </div>
          </DocsCardHeader>
          <DocsCardContent className="space-y-4">
            {section.items.map((item) => (
              <div key={item.question} className="p-4 rounded-lg bg-[var(--ae-bg-elevated)] border border-[var(--ae-border-subtle)]">
                <div className="flex items-start gap-2">
                  <ChevronDown strokeWidth={1.5} className="h-5 w-5 text-[var(--ae-text-secondary)] mt-0.5 shrink-0" />
                  <div>
                    <h4 className="font-medium text-[var(--ae-text-primary)] mb-2">{item.question}</h4>
                    <div className="text-sm text-[var(--ae-text-secondary)]">{item.answer}</div>
                  </div>
                </div>
              </div>
            ))}
          </DocsCardContent>
        </DocsCard>
      ))}

      <DocsCard className="bg-[var(--ae-bg-elevated)] border-[var(--ae-border-subtle)]">
        <DocsCardHeader>
          <DocsCardTitle className="text-[var(--ae-text-secondary)]">Still have questions?</DocsCardTitle>
          <DocsCardDescription className="text-[var(--ae-text-secondary)]">
            Start with{' '}
            <Link href="/docs/requirements" className="text-[var(--ae-text-secondary)] hover:text-[var(--ae-text-primary)] underline">
              Requirements
            </Link>
            ,{' '}
            <Link href="/docs/quick-start" className="text-[var(--ae-text-secondary)] hover:text-[var(--ae-text-primary)] underline">
              Quick Start
            </Link>
            , or{' '}
            <Link href="/docs/deployment" className="text-[var(--ae-text-secondary)] hover:text-[var(--ae-text-primary)] underline">
              Deployment
            </Link>
            .
          </DocsCardDescription>
        </DocsCardHeader>
      </DocsCard>
    </div>
  )
}
