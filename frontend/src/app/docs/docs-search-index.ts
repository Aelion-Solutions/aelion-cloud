export interface DocsSearchEntry {
  href: string
  title: string
  section: string
  description: string
  keywords: readonly string[]
}

export const DOCS_SEARCH_INDEX: readonly DocsSearchEntry[] = [
  {
    href: '/docs',
    title: 'Introduction',
    section: 'Getting Started',
    description: 'Overview of Aelion Cloud documentation, system requirements, and quick links.',
    keywords: [
      'home',
      'overview',
      'getting started',
      'cim',
      'minecraft',
      'panel',
      'requirements',
      'credits',
      'version',
    ],
  },
  {
    href: '/docs/architecture',
    title: 'Architecture',
    section: 'Getting Started',
    description: 'Understand Aelion Cloud core components, daemon sessions, Connect-RPC flow, and multi-panel HA leader election.',
    keywords: [
      'system architecture',
      'components',
      'panel',
      'daemon',
      'postgresql',
      'redis',
      'connect-rpc',
      'rpc',
      'rsa',
      'terminology',
      'high availability',
      'ha',
      'leader election',
      'distributed locks',
      'multi-panel',
    ],
  },
  {
    href: '/docs/requirements',
    title: 'System Requirements',
    section: 'Getting Started',
    description: 'Supported host operating systems, hardware sizing, software prerequisites, and default ports.',
    keywords: [
      'platforms',
      'linux',
      'systemd',
      'windows',
      'node.js',
      'java',
      'postgresql',
      'redis',
      'ports',
      'sizing',
      'cpu',
      'ram',
    ],
  },
  {
    href: '/docs/quick-start',
    title: 'Quick Start',
    section: 'Getting Started',
    description: 'Start Aelion Cloud locally from the monorepo or Docker Compose during alpha.',
    keywords: [
      'install',
      'local development',
      'yarn',
      'corepack',
      'docker compose',
      'env',
      'dev:backend',
      'dev:ui',
      'dev:daemon',
      'prerequisites',
    ],
  },
  {
    href: '/docs/setup',
    title: 'Setup Guide Overview',
    section: 'Setup Guide',
    description: 'Complete walkthrough of the initial Aelion Cloud setup wizard and first-time configuration.',
    keywords: [
      'setup wizard',
      'initial setup',
      'onboarding',
      'first run',
      'checklist',
    ],
  },
  {
    href: '/docs/setup/backend-connection',
    title: 'Panel Not Ready',
    section: 'Setup Guide',
    description: 'What to do when the setup wizard cannot reach the panel backend or shows the waiting overlay.',
    keywords: [
      'backend connection',
      'overlay',
      'health check',
      'unreachable',
      'startup',
      'status',
    ],
  },
  {
    href: '/docs/setup/admin-account',
    title: 'Admin Account',
    section: 'Setup Guide',
    description: 'Create the initial administrator account and choose auto-generated or custom password options.',
    keywords: [
      'administrator',
      'password',
      'auto-generated',
      'email',
      'username',
      'credentials',
    ],
  },
  {
    href: '/docs/setup/branding',
    title: 'Branding',
    section: 'Setup Guide',
    description: 'Customize panel name, logo, colors, and appearance during initial setup.',
    keywords: [
      'logo',
      'colors',
      'appearance',
      'theme',
      'white-label',
      'name',
    ],
  },
  {
    href: '/docs/setup/urls',
    title: 'Public Panel URL',
    section: 'Setup Guide',
    description: 'Configure the public origin advertised to daemons, plugins, and browser sessions.',
    keywords: [
      'origin',
      'url',
      'domain',
      'https',
      'localhost',
      'lan',
      'reverse proxy',
      'cookie',
    ],
  },
  {
    href: '/docs/setup/security',
    title: 'Security Settings',
    section: 'Setup Guide',
    description: 'Configure registration policy, JWT and refresh cookie session defaults, and login protection.',
    keywords: [
      'registration',
      'session timeout',
      'jwt',
      'refresh cookie',
      'login attempts',
      'lockout',
      'rate limiting',
      'email verification',
    ],
  },
  {
    href: '/docs/servers',
    title: 'Server Management Overview',
    section: 'Server Management',
    description: 'Overview of Minecraft server controls, tabs, templates, groups, and lifecycle management.',
    keywords: [
      'minecraft servers',
      'start',
      'stop',
      'restart',
      'kill',
      'controls',
      'groups',
      'jvm',
      'auto-start',
    ],
  },
  {
    href: '/docs/servers/creating',
    title: 'Creating Servers',
    section: 'Server Management',
    description: 'Create Minecraft servers, configure memory and ports, and use templates or server groups.',
    keywords: [
      'new server',
      'create form',
      'paper',
      'velocity',
      'forge',
      'fabric',
      'templates',
      'port',
      'memory',
      'ram',
    ],
  },
  {
    href: '/docs/servers/console',
    title: 'Server Console',
    section: 'Server Management',
    description: 'Use the live Connect-RPC Minecraft server console, command input, and auto-scroll controls.',
    keywords: [
      'live console',
      'logs',
      'commands',
      'auto-scroll',
      'multi-console',
      'terminal',
      'stream',
    ],
  },
  {
    href: '/docs/servers/files',
    title: 'File Manager',
    section: 'Server Management',
    description: 'Browse, edit, upload, and manage Minecraft server files, configs, and plugin JARs.',
    keywords: [
      'files',
      'server.properties',
      'eula.txt',
      'config tab',
      'sftp',
      'upload',
      'plugins',
      'editor',
    ],
  },
  {
    href: '/docs/templates',
    title: 'Templates, Variables & Drift',
    section: 'Server Management',
    description: 'Build reusable server templates, substitute provision-time variables, sync bundles to nodes, track drift, and run gradual or full rollouts.',
    keywords: [
      'templates',
      'template variables',
      'placeholders',
      'drift',
      'sync',
      'rollout',
      'gradual rollout',
      'full rollout',
      'entrypoint',
      'zip',
      'allowedNodeIds',
    ],
  },
  {
    href: '/docs/groups',
    title: 'Game Server Groups',
    section: 'Server Management',
    description: 'Manage declarative server pools with scaling bounds, automatic Velocity/BungeeCord proxy registration, node constraints, group ACLs, and graceful draining.',
    keywords: [
      'groups',
      'server groups',
      'declarative',
      'standalone',
      'proxy registration',
      'velocity',
      'bungeecord',
      'preferredNodes',
      'excludeNodes',
      'group access',
      'acl',
      'drain capacity',
    ],
  },
  {
    href: '/docs/players',
    title: 'Live Players & Avatars',
    section: 'Server Management',
    description: 'Monitor online players via AelionAero, transfer, kick, broadcast announcements, and understand the same-origin Minecraft player head proxy.',
    keywords: [
      'players',
      'live players',
      'aero',
      'aelionaero',
      'avatar',
      'player head',
      'mojang',
      'steve',
      'alex',
      'transfer',
      'kick',
      'broadcast',
      'latency',
      'ssrf',
    ],
  },
  {
    href: '/docs/nodes',
    title: 'Node Management Overview',
    section: 'Nodes',
    description: 'Manage infrastructure nodes, daemon authentication, status indicators, cordon/drain evacuation, and resource monitoring.',
    keywords: [
      'nodes',
      'infrastructure',
      'daemon',
      'authentication',
      'status',
      'monitoring',
      'cpu',
      'memory',
      'disk',
      'cordon',
      'drain',
      'evacuation',
      'maintenance',
      'undrain',
    ],
  },
  {
    href: '/docs/nodes/setup',
    title: 'Adding Nodes',
    section: 'Nodes',
    description: 'Step-by-step guide to creating a node, generating a registration token, and pairing a daemon.',
    keywords: [
      'node setup',
      'registration token',
      'register daemon',
      'key management',
      'pair',
      'fqdn',
    ],
  },
  {
    href: '/docs/nodes/daemon',
    title: 'Daemon Configuration',
    section: 'Nodes',
    description: 'Configure and operate aelion-daemon and daemonctl CLI commands, services, and logs.',
    keywords: [
      'aelion-daemon',
      'daemonctl',
      'service',
      'systemd',
      'env',
      'credentials',
      'rotate-keys',
      'logs',
      'cli',
    ],
  },
  {
    href: '/docs/nodes/remote-config',
    title: 'Remote Configuration',
    section: 'Nodes',
    description: 'Inspect, edit, and push daemon configuration tabs remotely from the panel.',
    keywords: [
      'remote config',
      'push config',
      'daemon settings',
      'nodes.read',
      'nodes.update',
    ],
  },
  {
    href: '/docs/hypervisors',
    title: 'Hypervisors Overview (Planned)',
    section: 'Hypervisors (Planned)',
    description: 'Roadmap overview for planned VM and container hypervisor integrations.',
    keywords: [
      'hypervisors',
      'planned',
      'roadmap',
      'virtualization',
      'vm',
    ],
  },
  {
    href: '/docs/hypervisors/supported',
    title: 'Planned Hypervisors',
    section: 'Hypervisors (Planned)',
    description: 'Status matrix and current recommendations for planned hypervisor backends.',
    keywords: [
      'status matrix',
      'proxmox',
      'vmware',
      'kvm',
      'docker',
      'roadmap',
    ],
  },
  {
    href: '/docs/hypervisors/proxmox',
    title: 'Proxmox VE (Planned)',
    section: 'Hypervisors (Planned)',
    description: 'Planned Proxmox VE integration status and future direction.',
    keywords: ['proxmox', 'pve', 'lxc', 'qemu', 'planned'],
  },
  {
    href: '/docs/hypervisors/vmware',
    title: 'VMware ESXi (Planned)',
    section: 'Hypervisors (Planned)',
    description: 'Planned VMware ESXi hypervisor integration status and future direction.',
    keywords: ['vmware', 'esxi', 'vcenter', 'vsphere', 'planned'],
  },
  {
    href: '/docs/hypervisors/kvm',
    title: 'KVM/QEMU (Planned)',
    section: 'Hypervisors (Planned)',
    description: 'Planned KVM/QEMU libvirt integration status and future direction.',
    keywords: ['kvm', 'qemu', 'libvirt', 'linux', 'planned'],
  },
  {
    href: '/docs/hypervisors/docker',
    title: 'Docker Hypervisor Status',
    section: 'Hypervisors (Planned)',
    description: 'Difference between Docker deployment for Aelion Cloud and planned Docker workload orchestration.',
    keywords: ['docker', 'containers', 'hypervisor', 'status'],
  },
  {
    href: '/docs/users',
    title: 'Users & Permissions',
    section: 'Users & Permissions',
    description: 'Manage user accounts, RBAC roles, dot-style permissions, and per-server or group ACLs.',
    keywords: [
      'users',
      'roles',
      'rbac',
      'permissions',
      'acl',
      'groups',
      'members',
      'admin',
    ],
  },
  {
    href: '/docs/security',
    title: 'Security',
    section: 'Security',
    description: 'Security architecture, authentication, 2FA, CSRF, API keys, and production hardening checklist.',
    keywords: [
      'security model',
      '2fa',
      'totp',
      'csrf',
      'jwt',
      'api keys',
      'tls',
      'https',
      'hardening',
      'checklist',
    ],
  },
  {
    href: '/docs/customization',
    title: 'Customization',
    section: 'Customization',
    description: 'Customize Aelion Cloud branding, light/dark themes, layout preferences, and environment variables.',
    keywords: [
      'branding',
      'theme',
      'light mode',
      'dark mode',
      'colors',
      'layout',
      'environment',
    ],
  },
  {
    href: '/docs/deployment',
    title: 'Deployment Overview',
    section: 'Deployment',
    description: 'Deploy Aelion Cloud on bare-metal Linux systemd, Windows services, containers, or multi-panel HA clusters.',
    keywords: [
      'deploy',
      'production',
      'systemd',
      'bare metal',
      'components',
      'checklist',
      'high availability',
      'ha',
      'multi-panel',
      'replicas',
      'load balancer',
    ],
  },
  {
    href: '/docs/deployment/docker',
    title: 'Docker Deployment',
    section: 'Deployment',
    description: 'Run Aelion Cloud with official GHCR Docker images and Docker Compose stacks.',
    keywords: [
      'docker',
      'docker compose',
      'ghcr',
      'containers',
      'images',
      'ports',
      'volumes',
    ],
  },
  {
    href: '/docs/deployment/expose',
    title: 'Exposing to the Internet',
    section: 'Deployment',
    description: 'Safely publish your panel using Nginx/Caddy reverse proxies or Cloudflare Tunnel with TLS.',
    keywords: [
      'reverse proxy',
      'nginx',
      'caddy',
      'cloudflare tunnel',
      'https',
      'tls',
      'ssl',
      'public',
      'http/2',
    ],
  },
  {
    href: '/docs/deployment/upgrading',
    title: 'Upgrading Aelion Cloud',
    section: 'Deployment',
    description: 'Upgrade panel, daemon, and Docker stacks remotely or via CLI with Ed25519 signature verification, SLSA attestations, and rollback.',
    keywords: [
      'upgrade',
      'update',
      'remote fleet updates',
      'fleet update',
      'drainfirst',
      'rollback',
      'pg_dump',
      'ed25519',
      'sha256sums',
      'install.sh',
      'selinux',
      'restorecon',
      'cosign',
      'slsa',
      'nightly',
      'rc',
      'stable',
    ],
  },
  {
    href: '/docs/plugins',
    title: 'Minecraft Plugins',
    section: 'Minecraft Plugins',
    description: 'Manage Minecraft plugins with templates, declarative scoping, version pinning, 1-click rollback, and fleet JAR drift inventory.',
    keywords: [
      'plugins',
      'jar',
      'templates',
      'spigot',
      'paper',
      'velocity',
      'modrinth',
      'scoping',
      'pin',
      'rollback',
      'drift',
      'inventory',
      'declarative',
    ],
  },
  {
    href: '/docs/api',
    title: 'API Reference',
    section: 'API Reference',
    description: 'Interactive OpenAPI specification, REST endpoints, API keys, rate limits, and Connect-RPC flows.',
    keywords: [
      'openapi',
      'swagger',
      'scalar',
      'rest',
      'connect-rpc',
      'x-api-key',
      'rate limit',
      'endpoints',
      'json',
    ],
  },
  {
    href: '/docs/backups',
    title: 'Snapshots & Recovery',
    section: 'Snapshots & Recovery',
    description: 'Back up Minecraft worlds, snapshots, PostgreSQL databases, and understand recovery workflows.',
    keywords: [
      'backups',
      'snapshots',
      'restore',
      'recovery',
      's3',
      'minio',
      'pg_dump',
      'worlds',
    ],
  },
  {
    href: '/docs/performance',
    title: 'Performance Tuning',
    section: 'Performance Tuning',
    description: 'Optimize panel responsiveness, Aikar/JVM flags, node OS limits, and Minecraft server TPS.',
    keywords: [
      'performance',
      'jvm',
      'aikar',
      'garbage collection',
      'g1gc',
      'tps',
      'memory',
      'tuning',
      'optimization',
    ],
  },
  {
    href: '/docs/networking',
    title: 'Networking Guide',
    section: 'Networking Guide',
    description: 'Configure ports, firewall rules, reverse proxies, DNS records, SSL/TLS, and Minecraft proxy networks.',
    keywords: [
      'networking',
      'ports',
      '25565',
      '8080',
      'firewall',
      'ufw',
      'dns',
      'srv',
      'ssl',
      'tls',
      'velocity',
      'bungeecord',
    ],
  },
  {
    href: '/docs/auto-scaling',
    title: 'Auto-Scaling',
    section: 'Auto-Scaling',
    description: 'Configure server group auto-scaling thresholds, gradual template rollouts, heal circuit breakers, and ephemeral template instances.',
    keywords: [
      'auto-scaling',
      'autoscaling',
      'groups',
      'ephemeral',
      'templates',
      'scale',
      'capacity',
      'players',
      'gradual rollout',
      'template rollout',
      'heal circuit',
      'circuit breaker',
    ],
  },
  {
    href: '/docs/observability',
    title: 'Observability & Automation',
    section: 'Observability',
    description: 'Configure alerting webhooks, historical fleet metrics, Prometheus /metrics scraping, and cron-based scheduled tasks.',
    keywords: [
      'observability',
      'alerting',
      'alerts',
      'notifications',
      'webhooks',
      'discord',
      'slack',
      'hmac',
      'prometheus',
      'metrics',
      'historical metrics',
      'fleet metrics',
      'tps',
      'mspt',
      'schedules',
      'scheduled tasks',
      'cron',
      'automation',
    ],
  },
  {
    href: '/docs/schedules',
    title: 'Schedules & Alerting Notifications',
    section: 'Operations & Platform',
    description: 'Automate timezone-aware cron restarts, commands, snapshots, and rollouts with HA locking, and deliver alerts to Discord, Slack, or HMAC webhooks.',
    keywords: [
      'schedules',
      'cron',
      'timezone',
      'leader lock',
      'graceful_restart',
      'console_command',
      'snapshot',
      'notifications',
      'alerting',
      'webhooks',
      'discord',
      'slack',
      'hmac',
      'test delivery',
    ],
  },
  {
    href: '/docs/cli',
    title: 'Aelion Cloud CLI (aecli)',
    section: 'Developer & Automation',
    description: 'Install, authenticate, self-update, and script Aelion Cloud with aecli, including live fleet monitoring, template deploys, players, files, and shell completions.',
    keywords: [
      'cli',
      'aecli',
      'install',
      'login',
      'keyring',
      'profile',
      'context',
      'update',
      'ed25519',
      'top',
      'deploy',
      'broadcast',
      'doctor',
      'completions',
      'json',
    ],
  },
  {
    href: '/docs/mcp',
    title: 'Model Context Protocol (MCP)',
    section: 'Developer & Automation',
    description: 'Connect Claude Desktop, Cursor, and MCP-compatible AI agents over the panel HTTP /mcp endpoint or local aecli mcp stdio server with RBAC guardrails.',
    keywords: [
      'mcp',
      'model context protocol',
      'ai',
      'agent',
      'claude desktop',
      'cursor',
      'stdio',
      'streamable http',
      'proxy-remote',
      'api key',
      'rbac',
      'tools',
    ],
  },
  {
    href: '/docs/troubleshooting',
    title: 'Troubleshooting',
    section: 'Troubleshooting',
    description: 'Diagnose connection errors, offline nodes, server startup crashes, database issues, and logs.',
    keywords: [
      'troubleshooting',
      'errors',
      'offline',
      'crash',
      'server unreachable',
      'logs',
      'debug',
      'eula',
      'java',
      'firewall',
    ],
  },
  {
    href: '/docs/faq',
    title: 'FAQ',
    section: 'FAQ',
    description: 'Answers to frequently asked questions about Aelion Cloud architecture, licensing, and usage.',
    keywords: [
      'faq',
      'questions',
      'answers',
      'help',
      'support',
      'license',
      'free',
      'open source',
    ],
  },
  {
    href: '/docs/legal',
    title: 'Legal Overview',
    section: 'Legal',
    description: 'Legal information, software vendor vs. instance operator responsibilities, and policy links.',
    keywords: ['legal', 'vendor', 'operator', 'compliance', 'agpl'],
  },
  {
    href: '/docs/legal/terms',
    title: 'Terms of Service',
    section: 'Legal',
    description: 'Terms and conditions governing use of Aelion Cloud software and documentation.',
    keywords: ['terms', 'tos', 'license grant', 'warranty', 'liability'],
  },
  {
    href: '/docs/legal/privacy',
    title: 'Privacy Policy',
    section: 'Legal',
    description: 'Privacy notice covering data collection, storage, cookies, and data protection rights.',
    keywords: ['privacy', 'gdpr', 'cookies', 'data protection', 'retention'],
  },
  {
    href: '/docs/legal/licenses',
    title: 'Open Source Licenses',
    section: 'Legal',
    description: 'GNU AGPL-3.0 license details, acknowledgments, and third-party open source licenses.',
    keywords: ['licenses', 'agpl-3.0', 'open source', 'third-party', 'mit', 'apache'],
  },
]

function scoreEntry(entry: DocsSearchEntry, rawQuery: string, tokens: string[]): number {
  const title = entry.title.toLowerCase()
  const section = entry.section.toLowerCase()
  const description = entry.description.toLowerCase()
  const href = entry.href.toLowerCase()
  const keywords = entry.keywords.map((keyword) => keyword.toLowerCase())

  let score = 0

  if (title === rawQuery) {
    score += 100
  } else if (title.startsWith(rawQuery)) {
    score += 60
  } else if (title.includes(rawQuery)) {
    score += 40
  }

  for (const token of tokens) {
    let tokenMatched = false

    if (title.includes(token)) {
      score += 20
      tokenMatched = true
    }

    if (keywords.includes(token)) {
      score += 18
      tokenMatched = true
    } else if (keywords.some((keyword) => keyword.includes(token))) {
      score += 10
      tokenMatched = true
    }

    if (section.includes(token)) {
      score += 8
      tokenMatched = true
    }

    if (description.includes(token)) {
      score += 5
      tokenMatched = true
    }

    if (href.includes(token)) {
      score += 4
      tokenMatched = true
    }

    if (!tokenMatched) {
      return 0
    }
  }

  return score
}

/**
 * Search documentation pages across title, section, description, href, and keywords.
 * Multi-word queries require every token to match at least one field.
 */
export function searchDocs(query: string): DocsSearchEntry[] {
  const normalized = query.trim().toLowerCase()
  if (!normalized) {
    return []
  }

  const tokens = normalized.split(/\s+/).filter(Boolean)
  if (tokens.length === 0) {
    return []
  }

  const scored: Array<{ entry: DocsSearchEntry; score: number; index: number }> = []

  for (let index = 0; index < DOCS_SEARCH_INDEX.length; index++) {
    const entry = DOCS_SEARCH_INDEX[index]
    const score = scoreEntry(entry, normalized, tokens)
    if (score > 0) {
      scored.push({ entry, score, index })
    }
  }

  scored.sort((a, b) => (b.score === a.score ? a.index - b.index : b.score - a.score))
  return scored.map((item) => item.entry)
}
