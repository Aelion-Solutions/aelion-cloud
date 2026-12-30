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
import Link from 'next/link'
import { ArrowRight, Container, Database, HardDrive, Server } from 'lucide-react'

export const metadata: Metadata = {
  title: 'Docker Deployment - Aelion Cloud',
  description: 'Deploy Aelion Cloud panel and daemon containers with official GHCR images and Compose stacks',
}

const IMAGES = [
  {
    image: 'ghcr.io/aelion-solutions/aelion-cloud/panel',
    dockerfile: 'docker/Dockerfile.panel',
    runtime: 'Alpine Linux (Go binary + embedded UI, no Node.js)',
    ports: '80, 443',
  },
  {
    image: 'ghcr.io/aelion-solutions/aelion-cloud/daemon',
    dockerfile: 'docker/Dockerfile.daemon',
    runtime: 'Eclipse Temurin OpenJDK 25 + aelion-daemon + daemonctl',
    ports: '25565+ (game servers), 2222 (optional SFTP)',
  },
] as const

const COMPOSE_FILES = [
  { file: 'examples/docker/docker-compose.full.yml', purpose: 'Recommended quickstart. Pulls published GHCR images with Postgres, Redis, panel, and daemon.' },
  { file: 'examples/docker/docker-compose.external.yml', purpose: 'Panel and daemon containers wired to external managed PostgreSQL and Redis.' },
  { file: 'docker/docker-compose.prod.yml', purpose: 'Source-built production stack: Postgres 18, Redis 8, panel (h2c on :80), and Caddy TLS.' },
  { file: 'docker/docker-compose.distributed.yml', purpose: 'Reference split for panel host and remote daemon hosts.' },
  { file: 'docker/docker-compose.daemon-dev.yml', purpose: 'Standalone daemon container targeting a host-native panel with AELION_TOKEN auto-register.' },
  { file: 'docker/docker-compose.local.yml', purpose: 'PostgreSQL, Redis, and MinIO dependencies for local host-native development.' },
] as const

const DAEMON_CONTAINER_VARS = [
  { name: 'AELION_PANEL_URL', defaultValue: 'http://localhost:8080', purpose: 'Panel origin used during registration.' },
  { name: 'AELION_TOKEN', defaultValue: '-', purpose: 'One-time registration JWT. Entrypoint auto-registers on first start when present.' },
  { name: 'AELION_RPC_URL', defaultValue: '(derived)', purpose: 'Explicit Connect-RPC base URL override (for example https://panel.example.com/rpc).' },
  { name: 'AELION_RPC_TLS_CA', defaultValue: '-', purpose: 'Custom CA certificate path for private PKI / internal HTTPS.' },
  { name: 'AELION_DATA_DIR', defaultValue: '/app/data', purpose: 'Persistent volume mount for credentials, remote-config cache, and server data.' },
  { name: 'AELION_SFTP_ENABLED / AELION_SFTP_PORT', defaultValue: 'false / 2222', purpose: 'Opt-in SFTP listener; publish port 2222 only when enabled.' },
  { name: 'AELION_PUBLIC_IP', defaultValue: '-', purpose: 'Public IP or DNS hostname advertised to SFTP clients.' },
] as const

export default function DockerDeploymentPage() {
  return (
    <div className="space-y-8">
      <div>
        <div className="mb-2 flex items-center gap-3">
          <Container strokeWidth={1.5} className="h-8 w-8 text-[var(--ae-text-secondary)]" aria-hidden="true" />
          <h1 className="text-3xl font-medium text-[var(--ae-text-primary)]">Docker Deployment</h1>
        </div>
        <p className="text-[var(--ae-text-secondary)]">
          Multi-arch (<code className="text-[var(--ae-text-primary)]">linux/amd64</code> and <code className="text-[var(--ae-text-primary)]">linux/arm64</code>) GHCR images and Compose stacks for panel and daemon hosts.
        </p>
      </div>

      {/* Official Images */}
      <DocsCard>
        <DocsCardHeader>
          <DocsCardTitle>Official Images</DocsCardTitle>
          <DocsCardDescription>Published with SLSA provenance and SBOM attestations on every release</DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent className="space-y-4">
          <DocsTable>
            <DocsTableHeader>
              <DocsTableRow>
                <DocsTableHead>Image</DocsTableHead>
                <DocsTableHead>Runtime</DocsTableHead>
                <DocsTableHead>Exposed Ports</DocsTableHead>
              </DocsTableRow>
            </DocsTableHeader>
            <DocsTableBody>
              {IMAGES.map((item) => (
                <DocsTableRow key={item.image}>
                  <DocsTableCell className="font-mono text-xs text-[var(--ae-text-primary)]">{item.image}</DocsTableCell>
                  <DocsTableCell>{item.runtime}</DocsTableCell>
                  <DocsTableCell className="font-mono text-xs">{item.ports}</DocsTableCell>
                </DocsTableRow>
              ))}
            </DocsTableBody>
          </DocsTable>

          <div className="flex flex-wrap items-center gap-2 text-xs text-[var(--ae-text-secondary)]">
            <span>Available tags:</span>
            <Tag tone="mono">latest</Tag>
            <Tag tone="mono">vX.Y.Z</Tag>
            <Tag tone="mono">rc</Tag>
            <Tag tone="mono">nightly</Tag>
            <Tag tone="mono">sha-&lt;commit&gt;</Tag>
          </div>
        </DocsCardContent>
      </DocsCard>

      {/* Quickstart */}
      <DocsCard>
        <DocsCardHeader>
          <DocsCardTitle>Quickstart with Published Images</DocsCardTitle>
          <DocsCardDescription>No local build step required</DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent className="space-y-4">
          <DocsCode
            lang="bash"
            filename="examples/docker"
            code={`# Needs git and Docker. Put sudo before the docker commands if your user is not in the docker group.
git clone https://github.com/Aelion-Solutions/aelion-cloud
cd aelion-cloud/examples/docker
[ -f .env ] || install -m 600 .env.example .env

# Fill in random passwords and secrets
for key in POSTGRES_PASSWORD REDIS_PASSWORD JWT_SECRET JWT_REFRESH_SECRET TWO_FACTOR_ENCRYPTION_KEY; do
  sed -i "s/^$key=$/$key=$(openssl rand -hex 32)/" .env
done

docker compose -f docker-compose.full.yml up -d

# Read the one-time setup token printed by the panel on first boot
docker compose -f docker-compose.full.yml logs panel | grep -A 1 "SETUP TOKEN"

# After the setup: click Nodes > Add node, set the token as AELION_TOKEN in .env, then
docker compose -f docker-compose.full.yml up -d`}
          />

          <ul className="list-disc space-y-1.5 pl-5 text-sm text-[var(--ae-text-secondary)]">
            <li>Until the node has a token, the daemon container keeps restarting. That is expected.</li>
            <li>PostgreSQL keeps the password of its first start. If you change it in <code className="text-[var(--ae-text-primary)]">.env</code> later, the panel can no longer connect.</li>
            <li>Keep a copy of <code className="text-[var(--ae-text-primary)]">.env</code>. Without <code className="text-[var(--ae-text-primary)]">TWO_FACTOR_ENCRYPTION_KEY</code>, two-factor logins stop working.</li>
            <li>The node publishes ports 25565 to 25575, but the panel hands out ports up to 25665. After adding the node, open its resources and set the port range to 25565 to 25575, or widen the range in the compose file.</li>
          </ul>
          <DocsAlert tone="neutral">
            <Server strokeWidth={1.5} aria-hidden="true" />
            <DocsAlertTitle>Production Compose network isolation</DocsAlertTitle>
            <DocsAlertDescription>
              <code className="text-[var(--ae-text-primary)]">docker/docker-compose.prod.yml</code> places PostgreSQL 18 and Redis 8 on an{' '}
              <code className="text-[var(--ae-text-primary)]">internal: true</code> Docker network (<code className="text-[var(--ae-text-primary)]">aelion-internal</code>)
              bound only to <code className="text-[var(--ae-text-primary)]">127.0.0.1</code> on the host. Caddy sits on{' '}
              <code className="text-[var(--ae-text-primary)]">aelion-public</code>, terminates TLS on 80/443, and proxies h2c to{' '}
              <code className="text-[var(--ae-text-primary)]">panel:80</code> with <code className="text-[var(--ae-text-primary)]">TRUST_PROXY=true</code> and{' '}
              <code className="text-[var(--ae-text-primary)]">DAEMON_RPC_ALLOW_CLEARTEXT=true</code> on the internal link.
            </DocsAlertDescription>
          </DocsAlert>
        </DocsCardContent>
      </DocsCard>

      {/* Compose Files */}
      <DocsCard>
        <DocsCardHeader>
          <DocsCardTitle>Compose Stacks</DocsCardTitle>
          <DocsCardDescription>Reference files in docker/ and examples/docker/</DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent>
          <DocsTable>
            <DocsTableHeader>
              <DocsTableRow>
                <DocsTableHead>File</DocsTableHead>
                <DocsTableHead>Purpose</DocsTableHead>
              </DocsTableRow>
            </DocsTableHeader>
            <DocsTableBody>
              {COMPOSE_FILES.map((row) => (
                <DocsTableRow key={row.file}>
                  <DocsTableCell className="font-mono text-xs text-[var(--ae-text-primary)]">{row.file}</DocsTableCell>
                  <DocsTableCell>{row.purpose}</DocsTableCell>
                </DocsTableRow>
              ))}
            </DocsTableBody>
          </DocsTable>
        </DocsCardContent>
      </DocsCard>

      {/* Daemon Container & Auto-Registration */}
      <DocsCard>
        <DocsCardHeader>
          <DocsCardTitle>Daemon Container Configuration</DocsCardTitle>
          <DocsCardDescription>Auto-registration, volumes, and health checks</DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent className="space-y-4">
          <DocsTable>
            <DocsTableHeader>
              <DocsTableRow>
                <DocsTableHead>Variable</DocsTableHead>
                <DocsTableHead>Default</DocsTableHead>
                <DocsTableHead>Purpose</DocsTableHead>
              </DocsTableRow>
            </DocsTableHeader>
            <DocsTableBody>
              {DAEMON_CONTAINER_VARS.map((item) => (
                <DocsTableRow key={item.name}>
                  <DocsTableCell className="font-mono text-xs text-[var(--ae-text-primary)]">{item.name}</DocsTableCell>
                  <DocsTableCell className="font-mono text-xs">{item.defaultValue}</DocsTableCell>
                  <DocsTableCell>{item.purpose}</DocsTableCell>
                </DocsTableRow>
              ))}
            </DocsTableBody>
          </DocsTable>

          <DocsCode
            lang="bash"
            filename="Build local images and check container health"
            code={`# Build locally from repository root
docker build -t aelion-cloud/panel:dev -f docker/Dockerfile.panel .
docker build -t aelion-cloud/daemon:dev -f docker/Dockerfile.daemon .

# Panel health check
curl -fsS http://127.0.0.1/api/health

# Daemon health check (verifies active Connect-RPC session)
docker compose -f docker/docker-compose.daemon-dev.yml exec daemon daemonctl health`}
          />
        </DocsCardContent>
      </DocsCard>

      {/* External Dependencies */}
      <DocsAlert tone="warn">
        <Database strokeWidth={1.5} aria-hidden="true" />
        <DocsAlertTitle>PostgreSQL and Redis are required</DocsAlertTitle>
        <DocsAlertDescription>
          The panel image does not embed a database. Supply <code className="text-[var(--ae-text-primary)]">DATABASE_URL</code> (PostgreSQL 14+, prod Compose uses 18)
          and <code className="text-[var(--ae-text-primary)]">REDIS_URL</code> (Redis 7/8). Background jobs run on River inside PostgreSQL; RabbitMQ is not used.
        </DocsAlertDescription>
      </DocsAlert>

      {/* Footer Navigation */}
      <DocsCard className="bg-[var(--ae-bg-elevated)]">
        <DocsCardContent className="pt-5">
          <div className="flex items-center justify-between gap-4">
            <div className="flex items-center gap-3">
              <HardDrive strokeWidth={1.5} className="h-5 w-5 text-[var(--ae-text-secondary)]" aria-hidden="true" />
              <div>
                <p className="font-medium text-[var(--ae-text-primary)]">Reverse Proxy and TLS</p>
                <p className="text-sm text-[var(--ae-text-secondary)]">Configure Caddy h2c or Nginx HTTP/2 streaming in front of the panel.</p>
              </div>
            </div>
            <Link
              href="/docs/deployment/expose"
              className="inline-flex items-center gap-1 text-sm text-[var(--ae-text-secondary)] transition-[color] duration-[var(--ae-duration-fast)] ease-[var(--ae-ease)] hover:text-[var(--ae-text-primary)]"
            >
              Expose guide <ArrowRight strokeWidth={1.5} className="h-4 w-4" aria-hidden="true" />
            </Link>
          </div>
        </DocsCardContent>
      </DocsCard>
    </div>
  )
}
