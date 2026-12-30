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
} from '@/components/docs'
import { Tag } from '@/ui'
import { Metadata } from 'next'
import Link from 'next/link'
import {
  ArrowRight,
  CheckCircle2,
  Container,
  Info,
  Rocket,
  Server,
  Terminal,
} from 'lucide-react'

export const metadata: Metadata = {
  title: 'Quick Start - Aelion Cloud',
  description: 'Install Aelion Cloud with the Linux installer, Docker Compose, or local source and launch your first server.',
}

const firstRunSteps = [
  {
    step: '1',
    title: 'Complete the 6-step /setup wizard',
    body: 'Open the panel in your browser and follow /setup: verify PostgreSQL and Redis, paste the startup setup token from panel logs, create the admin account, set branding, confirm the public panel URL, and review security defaults.',
    href: '/docs/setup',
    linkLabel: 'Setup wizard guide',
  },
  {
    step: '2',
    title: 'Connect your first node',
    body: 'Sign in, open Nodes, click Add node and follow the dialog. Run the command that it shows on the machine for your servers, this can be the same machine as the panel. With Docker Compose, copy only the token instead, set it as AELION_TOKEN in .env and run the up -d command again.',
    href: '/docs/nodes/setup',
    linkLabel: 'Node setup guide',
  },
  {
    step: '3',
    title: 'Create a proxy and a lobby',
    body: 'Create a Velocity proxy on port 25565 and a Paper server that is registered under it. The panel sets up the connection between them.',
    href: '/docs/first-network',
    linkLabel: 'Your first network',
  },
  {
    step: '4',
    title: 'Open the game port on the node',
    body: 'Players connect to the address of the node on the port of the proxy (25565), not to the panel address.',
    href: '/docs/networking',
    linkLabel: 'Networking guide',
  },
] as const

export default function QuickStartPage() {
  return (
    <div className="flex flex-col gap-8">
      <header className="flex items-start gap-3">
        <div
          className="flex h-11 w-11 shrink-0 items-center justify-center rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-elevated)] text-[var(--ae-text-secondary)]"
          aria-hidden="true"
        >
          <Rocket size={20} strokeWidth={1.5} />
        </div>
        <div className="flex min-w-0 flex-col gap-1">
          <div className="flex flex-wrap items-center gap-2">
            <h1 className="text-[1.5rem] font-medium leading-tight tracking-[-0.015em] text-[var(--ae-text-primary)]">
              Quick Start
            </h1>
            <Tag tone="warn">Alpha</Tag>
          </div>
          <p className="text-[0.875rem] leading-relaxed text-[var(--ae-text-secondary)]">
            Install Aelion Cloud on a Linux host, run it with Docker Compose, or develop from source, then connect your first node and start a Minecraft server.
          </p>
        </div>
      </header>

      <DocsCard>
        <DocsCardHeader>
          <DocsCardTitle>Before You Start</DocsCardTitle>
          <DocsCardDescription>
            Verify these prerequisites for your chosen install method. Full matrix on{' '}
            <Link
              href="/docs/requirements"
              className="text-[var(--ae-text-primary)] underline underline-offset-2"
            >
              Requirements
            </Link>
            .
          </DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent>
          <ul className="space-y-2 text-[0.875rem] text-[var(--ae-text-secondary)]">
            {[
              'PostgreSQL 15+ and Redis 6+. The install command and Docker Compose set them up for you.',
              'Linux x86_64/arm64 (recommended for production systemd) or Windows host. macOS is not a supported host OS.',
              'Java 25 on every node. The node command and the daemon Docker image bring it along. Older Minecraft versions also run on Java 17 or 21.',
              'For source development only: Node.js 22+ (24+ recommended), Corepack (Yarn 4), and Go 1.26+.',
            ].map((item) => (
              <li key={item} className="flex items-start gap-2">
                <CheckCircle2
                  size={15}
                  strokeWidth={1.5}
                  aria-hidden="true"
                  className="mt-0.5 shrink-0 text-[var(--ae-status-live)]"
                />
                <span>{item}</span>
              </li>
            ))}
          </ul>
        </DocsCardContent>
      </DocsCard>

      {/* Option 1: Official Linux Installer */}
      <DocsCard>
        <DocsCardHeader>
          <div className="flex flex-wrap items-center justify-between gap-2">
            <div className="flex items-center gap-2">
              <Server size={18} strokeWidth={1.5} aria-hidden="true" className="text-[var(--ae-text-secondary)]" />
              <DocsCardTitle>Option 1: One Command (Linux)</DocsCardTitle>
            </div>
            <Tag tone="live">Production</Tag>
          </div>
          <DocsCardDescription>
            Installs the panel with PostgreSQL and Redis on one machine and starts it. Tested on Debian 13, Ubuntu 22.04 and 24.04, and Rocky Linux 10.
          </DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent className="space-y-4">
          <DocsCode
            lang="bash"
            code={`curl -fsSL https://raw.githubusercontent.com/Aelion-Solutions/aelion-cloud/devel/scripts/install.sh | sudo bash`}
          />
          <p className="text-[0.8125rem] text-[var(--ae-text-secondary)]">
            After about a minute it prints a link. Open it in your browser, create the admin account, and you are in. Running
            the command again updates the panel and keeps your data.
          </p>
          <p className="text-[0.8125rem] text-[var(--ae-text-secondary)]">
            If a domain points to the machine, add it and the panel gets a free HTTPS certificate. Ports 80 and 443 must be
            reachable from the internet. With <code className="font-mono text-[var(--ae-text-primary)]">--guided</code> the
            installer asks for each setting instead. If the first link had the wrong address, run the command again with{' '}
            <code className="font-mono text-[var(--ae-text-primary)]">--host</code> before you finish the setup.
          </p>
          <DocsCode
            lang="bash"
            code={`curl -fsSL https://raw.githubusercontent.com/Aelion-Solutions/aelion-cloud/devel/scripts/install.sh | sudo bash -s -- --host panel.example.com`}
          />
          <p className="text-[0.8125rem] text-[var(--ae-text-secondary)]">
            The <Link href="/docs/deployment" className="text-[var(--ae-text-primary)] underline underline-offset-2">Deployment guide</Link>{' '}
            covers your own database, other ports, manual installs, and Windows. <Link href="/docs/nodes/setup" className="text-[var(--ae-text-primary)] underline underline-offset-2">Node Setup</Link>{' '}
            shows how to add a game node.
          </p>
        </DocsCardContent>
      </DocsCard>

      {/* Option 2: Docker Compose */}
      <DocsCard>
        <DocsCardHeader>
          <div className="flex flex-wrap items-center justify-between gap-2">
            <div className="flex items-center gap-2">
              <Container size={18} strokeWidth={1.5} aria-hidden="true" className="text-[var(--ae-text-secondary)]" />
              <DocsCardTitle>Option 2: Docker Compose (2-Minute Stack)</DocsCardTitle>
            </div>
            <Tag tone="neutral">Containers</Tag>
          </div>
          <DocsCardDescription>
            Runs PostgreSQL, Redis, <code className="font-mono text-[var(--ae-text-primary)]">aelion-panel</code>, and <code className="font-mono text-[var(--ae-text-primary)]">aelion-daemon</code> using prebuilt GHCR images.
          </DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent className="space-y-4">
          <DocsCode
            lang="bash"
            code={`git clone https://github.com/Aelion-Solutions/aelion-cloud
cd aelion-cloud/examples/docker
[ -f .env ] || install -m 600 .env.example .env

# Fill in random passwords and secrets
for key in POSTGRES_PASSWORD REDIS_PASSWORD JWT_SECRET JWT_REFRESH_SECRET TWO_FACTOR_ENCRYPTION_KEY; do
  sed -i "s/^$key=$/$key=$(openssl rand -hex 32)/" .env
done

docker compose -f docker-compose.full.yml up -d

# Read the one-time setup token
docker compose -f docker-compose.full.yml logs panel | grep -A 1 "SETUP TOKEN"`}
          />
          <p className="text-[0.8125rem] text-[var(--ae-text-secondary)]">
            Need external PostgreSQL/Redis or Caddy TLS? Use{' '}
            <code className="rounded-[var(--ae-radius-xs)] bg-[var(--ae-bg-elevated)] px-1.5 py-0.5 font-mono text-[var(--ae-text-primary)]">
              docker-compose.external.yml
            </code>{' '}
            or read the{' '}
            <Link
              href="/docs/deployment/docker"
              className="text-[var(--ae-text-primary)] underline underline-offset-2"
            >
              Docker deployment guide
            </Link>
            .
          </p>
        </DocsCardContent>
      </DocsCard>

      {/* Option 3: Local Source Development */}
      <DocsCard>
        <DocsCardHeader>
          <div className="flex flex-wrap items-center justify-between gap-2">
            <div className="flex items-center gap-2">
              <Terminal size={18} strokeWidth={1.5} aria-hidden="true" className="text-[var(--ae-text-secondary)]" />
              <DocsCardTitle>Option 3: Local Development from Source</DocsCardTitle>
            </div>
            <Tag tone="neutral">Contributors</Tag>
          </div>
          <DocsCardDescription>
            Run the Go panel, optional Next.js HMR server, and daemon directly from the monorepo.
          </DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent className="space-y-4">
          <DocsCode
            lang="bash"
            code={`# 1. Copy shared environment defaults and start local Postgres (:5432), Redis (:6380), and MinIO
cp .env.example .env
yarn dev:infra

# 2. Install workspace dependencies
corepack enable
yarn install

# 3. Start services in separate terminals
yarn dev:panel    # Go panel (UI + /api + /rpc) on http://localhost:8080
yarn dev:ui       # Optional Next.js HMR on http://localhost:3000 (proxies /api and /rpc to :8080)
yarn dev:daemon   # Local AEmon node agent`}
          />
          <DocsAlert>
            <Info size={16} strokeWidth={1.5} aria-hidden="true" />
            <DocsAlertTitle>Single listener in production</DocsAlertTitle>
            <DocsAlertDescription>
              In development, <code className="font-mono text-[var(--ae-text-primary)]">yarn dev:panel</code> listens on port <code className="font-mono text-[var(--ae-text-primary)]">8080</code> and Next.js HMR runs on <code className="font-mono text-[var(--ae-text-primary)]">3000</code>. Production embeds the static UI directly inside <code className="font-mono text-[var(--ae-text-primary)]">aelion-panel</code> on ports <code className="font-mono text-[var(--ae-text-primary)]">80</code>/<code className="font-mono text-[var(--ae-text-primary)]">443</code> with no Node.js runtime.
            </DocsAlertDescription>
          </DocsAlert>
        </DocsCardContent>
      </DocsCard>

      <DocsAlert tone="warn">
        <Info size={16} strokeWidth={1.5} aria-hidden="true" />
        <DocsAlertTitle>Signing in needs HTTPS or a private address</DocsAlertTitle>
        <DocsAlertDescription>
          On a rented server, setup works at <code className="font-mono text-[var(--ae-text-primary)]">http://</code> and its public IP, but signing in afterwards does not. For the first steps, open a tunnel from your own computer with <code className="font-mono text-[var(--ae-text-primary)]">ssh -L 8080:localhost:80 user@your-server</code> and use <code className="font-mono text-[var(--ae-text-primary)]">http://localhost:8080</code>. For daily use, set up <Link href="/docs/deployment/expose" className="text-[var(--ae-accent)] underline-offset-2 hover:underline">HTTPS</Link>.
        </DocsAlertDescription>
      </DocsAlert>

      {/* First-Run Walkthrough */}
      <section className="flex flex-col gap-3" aria-labelledby="first-run-heading">
        <div className="flex flex-col gap-0.5">
          <h2
            id="first-run-heading"
            className="text-[1.125rem] font-medium leading-tight text-[var(--ae-text-primary)]"
          >
            First-Run Checklist
          </h2>
          <p className="text-[0.875rem] text-[var(--ae-text-secondary)]">
            Once the panel is running, go from a blank install to a network that players can join in four steps.
          </p>
        </div>

        <div className="flex flex-col gap-3">
          {firstRunSteps.map((item) => (
            <DocsCard key={item.step}>
              <DocsCardContent className="flex items-start gap-3.5 pt-4">
                <span className="flex h-7 w-7 shrink-0 items-center justify-center rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-elevated)] font-mono text-[0.8125rem] font-medium text-[var(--ae-text-primary)]">
                  {item.step}
                </span>
                <div className="flex min-w-0 flex-1 flex-col gap-1.5">
                  <h3 className="text-[0.9375rem] font-medium text-[var(--ae-text-primary)]">
                    {item.title}
                  </h3>
                  <p className="text-[0.8125rem] leading-relaxed text-[var(--ae-text-secondary)]">
                    {item.body}
                  </p>
                  <Link
                    href={item.href}
                    className="inline-flex w-fit items-center gap-1 text-[0.8125rem] font-medium text-[var(--ae-accent)] underline-offset-2 hover:underline"
                  >
                    <span>{item.linkLabel}</span>
                    <ArrowRight size={13} strokeWidth={1.5} aria-hidden="true" />
                  </Link>
                </div>
              </DocsCardContent>
            </DocsCard>
          ))}
        </div>
      </section>
    </div>
  )
}
