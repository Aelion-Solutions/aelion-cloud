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
import type { Metadata } from 'next'
import Link from 'next/link'
import {
  Bot,
  FileJson,
  Globe,
  Shield,
  Terminal,
  Wrench,
} from 'lucide-react'

export const metadata: Metadata = {
  title: 'Model Context Protocol (MCP) - Aelion Cloud',
  description:
    'Connect Claude Desktop, Cursor, and other MCP-compatible AI agents to Aelion Cloud over the panel HTTP /mcp endpoint or local aecli mcp stdio server with read-only defaults and RBAC enforcement.',
}

const PANEL_ENV_EXAMPLE = `# Panel environment variables (.env or systemd unit)
MCP_ENABLED=true

# Optional: keep false for read-only inspection, or set true to expose guarded mutations
MCP_ALLOW_MUTATIONS=false`

const CLAUDE_DESKTOP_CONFIG = `{
  "mcpServers": {
    "aelion-cloud": {
      "command": "aecli",
      "args": [
        "--profile",
        "prod",
        "mcp",
        "serve"
      ]
    }
  }
}`

const CURSOR_CONFIG = `{
  "mcpServers": {
    "aelion-cloud": {
      "command": "aecli",
      "args": [
        "--profile",
        "prod",
        "mcp",
        "serve",
        "--proxy-remote"
      ]
    }
  }
}`

const REMOTE_HTTP_CONFIG = `{
  "mcpServers": {
    "aelion-cloud-http": {
      "type": "http",
      "url": "https://panel.example.com/mcp",
      "headers": {
        "Authorization": "Bearer <your-token-or-use-x-api-key>",
        "X-API-Key": "<your-scoped-api-key>"
      }
    }
  }
}`

const READ_ONLY_TOOL_GROUPS = [
  {
    category: 'Fleet & health',
    tools: ['health_check', 'get_fleet_metrics', 'get_update_status'],
    notes: 'Cluster health summary, historical fleet CPU/RAM/TPS trends, and release update checks.',
  },
  {
    category: 'Nodes',
    tools: ['list_nodes', 'get_node', 'get_node_inventory'],
    notes: 'Daemon node status, capacity allocation, and heartbeat-backed running server inventory.',
  },
  {
    category: 'Servers & logs',
    tools: [
      'list_servers',
      'get_server',
      'get_server_logs',
      'get_server_metrics',
      'list_server_files',
      'read_server_file',
      'list_server_backups',
    ],
    notes: 'ACL-scoped server details, recent console output, metrics, read-only files, and snapshots.',
  },
  {
    category: 'Live players & Aero',
    tools: ['list_aero_players', 'list_aero_proxies'],
    notes: 'Online player roster (filterable by search, server, or group) and connected Aero proxies.',
  },
  {
    category: 'Groups',
    tools: ['list_groups', 'get_group'],
    notes: 'Auto-scaling bounds, proxy registration, drift state, and heal circuit status.',
  },
  {
    category: 'Templates & plugins',
    tools: [
      'list_templates',
      'get_template',
      'list_template_files',
      'read_template_file',
      'list_plugins',
    ],
    notes: 'Template metadata, template files, built-in packages, and redacted custom plugin sources.',
  },
  {
    category: 'Jobs, alerts & schedules',
    tools: ['list_jobs', 'list_alerts', 'list_schedules', 'list_audit_logs'],
    notes: 'Background jobs, redacted alert channels and deliveries, cron schedules, and audit history.',
  },
] as const

const MUTATING_TOOLS = [
  {
    tool: 'server_power',
    scope: 'servers.execute + operator ACL',
    detail: 'Start, stop, restart, or kill a server with action throttling and optional idempotencyKey.',
  },
  {
    tool: 'server_command',
    scope: 'servers.execute + operator ACL',
    detail: 'Send a console command to a running server subject to console command rate limits.',
  },
  {
    tool: 'group_scale',
    scope: 'server_groups.update + operator ACL',
    detail: 'Update minInstances, maxInstances, or autoscaling enabled state on a group.',
  },
  {
    tool: 'trigger_template_rollout',
    scope: 'server_groups.update + operator ACL',
    detail: 'Start a gradual or full template rollout with surge and player-drain options.',
  },
  {
    tool: 'drain_node / undrain_node',
    scope: 'nodes.update',
    detail: 'Cordon and evacuate ephemeral servers off a node, or return a drained node to service.',
  },
  {
    tool: 'drain_group_capacity',
    scope: 'server_groups.update + operator ACL',
    detail: 'Start a graceful capacity drain on a paused server group.',
  },
  {
    tool: 'transfer_aero_player',
    scope: 'servers.execute + operator ACL',
    detail: 'Move an online player to another server or server group via Aero.',
  },
  {
    tool: 'create_server_backup / restore_server_backup',
    scope: 'backups permissions + operator ACL',
    detail: 'Trigger an on-demand snapshot, or restore a snapshot (restore requires explicit confirm: true).',
  },
  {
    tool: 'prefetch_plugin',
    scope: 'settings.update',
    detail: 'Prefetch a built-in plugin package or custom plugin source into the panel cache.',
  },
] as const

export default function McpDocsPage() {
  return (
    <div className="space-y-8">
      <div>
        <div className="mb-2 flex items-center gap-3">
          <Bot
            strokeWidth={1.5}
            aria-hidden="true"
            className="h-8 w-8 text-[var(--ae-text-secondary)]"
          />
          <h1 className="text-3xl font-medium text-[var(--ae-text-primary)]">
            Model Context Protocol (MCP)
          </h1>
        </div>
        <p className="text-[var(--ae-text-secondary)]">
          Connect AI coding editors and desktop assistants to Aelion Cloud with read-only defaults,
          scoped API keys, full audit logging, and opt-in operational tools.
        </p>
      </div>

      <DocsCard>
        <DocsCardHeader>
          <div className="flex items-center gap-2">
            <Globe
              strokeWidth={1.5}
              aria-hidden="true"
              className="h-5 w-5 text-[var(--ae-status-live)]"
            />
            <DocsCardTitle>Two supported transports</DocsCardTitle>
          </div>
          <DocsCardDescription>
            Choose direct panel HTTP or local CLI stdio depending on your client
          </DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent className="space-y-4">
          <DocsTable>
            <DocsTableHeader>
              <DocsTableRow>
                <DocsTableHead>Transport</DocsTableHead>
                <DocsTableHead>Endpoint / Command</DocsTableHead>
                <DocsTableHead>Authentication</DocsTableHead>
                <DocsTableHead>Best for</DocsTableHead>
              </DocsTableRow>
            </DocsTableHeader>
            <DocsTableBody>
              <DocsTableRow>
                <DocsTableCell className="text-[var(--ae-text-primary)]">
                  Panel Streamable HTTP
                </DocsTableCell>
                <DocsTableCell className="font-mono text-xs">POST /mcp</DocsTableCell>
                <DocsTableCell>
                  Header-only <code className="font-mono text-xs">X-API-Key</code> or{' '}
                  <code className="font-mono text-xs">Authorization: Bearer</code> (cookies ignored)
                </DocsTableCell>
                <DocsTableCell>
                  Remote editors, hosted agents, and clients with native Streamable HTTP support.
                </DocsTableCell>
              </DocsTableRow>
              <DocsTableRow>
                <DocsTableCell className="text-[var(--ae-text-primary)]">
                  Local CLI stdio
                </DocsTableCell>
                <DocsTableCell className="font-mono text-xs">
                  aecli mcp serve [--proxy-remote]
                </DocsTableCell>
                <DocsTableCell>
                  Active <code className="font-mono text-xs">aecli</code> keyring profile or{' '}
                  <code className="font-mono text-xs">AELION_API_KEY</code>
                </DocsTableCell>
                <DocsTableCell>
                  Claude Desktop, Cursor, and local stdio MCP hosts. Add{' '}
                  <code className="font-mono text-xs">--proxy-remote</code> to forward directly to
                  panel <code className="font-mono text-xs">/mcp</code> with zero schema drift.
                </DocsTableCell>
              </DocsTableRow>
            </DocsTableBody>
          </DocsTable>

          <DocsCode lang="env" filename="Panel environment" code={PANEL_ENV_EXAMPLE} />
        </DocsCardContent>
      </DocsCard>

      <DocsCard>
        <DocsCardHeader>
          <div className="flex items-center gap-2">
            <Wrench
              strokeWidth={1.5}
              aria-hidden="true"
              className="h-5 w-5 text-[var(--ae-text-secondary)]"
            />
            <DocsCardTitle>Tool categories, resources &amp; prompts</DocsCardTitle>
          </div>
          <DocsCardDescription>
            26 read-only inspection tools enabled by default, plus 11 opt-in operational tools
          </DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent className="space-y-4">
          <h3 className="text-sm font-medium text-[var(--ae-text-primary)]">
            Read-only tools (default)
          </h3>
          <DocsTable>
            <DocsTableHeader>
              <DocsTableRow>
                <DocsTableHead>Category</DocsTableHead>
                <DocsTableHead>Tools</DocsTableHead>
                <DocsTableHead>Purpose</DocsTableHead>
              </DocsTableRow>
            </DocsTableHeader>
            <DocsTableBody>
              {READ_ONLY_TOOL_GROUPS.map((group) => (
                <DocsTableRow key={group.category}>
                  <DocsTableCell className="text-[var(--ae-text-primary)]">
                    {group.category}
                  </DocsTableCell>
                  <DocsTableCell>
                    <div className="flex flex-wrap gap-1">
                      {group.tools.map((tool) => (
                        <Tag key={tool} tone="mono">
                          {tool}
                        </Tag>
                      ))}
                    </div>
                  </DocsTableCell>
                  <DocsTableCell>{group.notes}</DocsTableCell>
                </DocsTableRow>
              ))}
            </DocsTableBody>
          </DocsTable>

          <h3 className="pt-2 text-sm font-medium text-[var(--ae-text-primary)]">
            Opt-in mutating tools (<code className="font-mono text-xs">MCP_ALLOW_MUTATIONS=true</code>{' '}
            or <code className="font-mono text-xs">--allow-mutations</code>)
          </h3>
          <DocsTable>
            <DocsTableHeader>
              <DocsTableRow>
                <DocsTableHead>Tool</DocsTableHead>
                <DocsTableHead>Required permission</DocsTableHead>
                <DocsTableHead>Behavior</DocsTableHead>
              </DocsTableRow>
            </DocsTableHeader>
            <DocsTableBody>
              {MUTATING_TOOLS.map((item) => (
                <DocsTableRow key={item.tool}>
                  <DocsTableCell className="font-mono text-xs text-[var(--ae-text-primary)]">
                    {item.tool}
                  </DocsTableCell>
                  <DocsTableCell className="font-mono text-xs">{item.scope}</DocsTableCell>
                  <DocsTableCell>{item.detail}</DocsTableCell>
                </DocsTableRow>
              ))}
            </DocsTableBody>
          </DocsTable>

          <div className="grid gap-3 md:grid-cols-2">
            <div className="rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-elevated)] p-3.5">
              <p className="mb-1.5 text-sm font-medium text-[var(--ae-text-primary)]">
                Built-in resources
              </p>
              <div className="flex flex-wrap gap-1.5">
                {[
                  'aelion://health',
                  'aelion://nodes',
                  'aelion://servers',
                  'aelion://groups',
                  'aelion://templates',
                  'aelion://plugins',
                  'aelion://audit/recent',
                ].map((uri) => (
                  <Tag key={uri} tone="mono">
                    {uri}
                  </Tag>
                ))}
              </div>
            </div>
            <div className="rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-elevated)] p-3.5">
              <p className="mb-1.5 text-sm font-medium text-[var(--ae-text-primary)]">
                Guided prompts
              </p>
              <div className="flex flex-wrap gap-1.5">
                {[
                  'fleet-overview',
                  'triage-fleet',
                  'diagnose-server',
                  'capacity-review',
                  'backup-readiness',
                  'audit-review',
                ].map((prompt) => (
                  <Tag key={prompt} tone="neutral">
                    {prompt}
                  </Tag>
                ))}
              </div>
            </div>
          </div>
        </DocsCardContent>
      </DocsCard>

      <DocsCard>
        <DocsCardHeader>
          <div className="flex items-center gap-2">
            <Shield
              strokeWidth={1.5}
              aria-hidden="true"
              className="h-5 w-5 text-[var(--ae-status-warn)]"
            />
            <DocsCardTitle>RBAC &amp; safety guardrails</DocsCardTitle>
          </div>
          <DocsCardDescription>
            Defense-in-depth controls built into both /mcp and aecli mcp
          </DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent className="space-y-3">
          <ul className="list-inside list-disc space-y-1.5">
            <li>
              <strong className="text-[var(--ae-text-primary)]">Scoped API keys:</strong> API keys
              are restricted strictly to their granted permission list with no admin role bypass,
              and every server or group call checks per-resource ACLs.
            </li>
            <li>
              <strong className="text-[var(--ae-text-primary)]">No destructive admin tools:</strong>{' '}
              Deleting servers, nodes, users, or revoking keys is intentionally omitted from MCP.
            </li>
            <li>
              <strong className="text-[var(--ae-text-primary)]">Secret &amp; path protection:</strong>{' '}
              File tools block path traversal (<code className="font-mono text-xs">..</code>) and
              protected Aero credential files (<code className="font-mono text-xs">.aelion-*.ae</code>,{' '}
              <code className="font-mono text-xs">plugins/*/aero.ae</code>), redact secrets from
              error output, and cap response sizes (<code className="font-mono text-xs">2 MiB</code>{' '}
              HTTP body limit; configurable <code className="font-mono text-xs">--max-log-lines</code>{' '}
              and <code className="font-mono text-xs">--max-file-bytes</code> in{' '}
              <code className="font-mono text-xs">aecli mcp</code>).
            </li>
            <li>
              <strong className="text-[var(--ae-text-primary)]">Audit logging:</strong> Every tool
              invocation on <code className="font-mono text-xs">/mcp</code> records an{' '}
              <code className="font-mono text-xs">mcp.tool_call</code> entry with actor, auth method,
              tool name, and outcome.
            </li>
          </ul>
        </DocsCardContent>
      </DocsCard>

      <DocsCard>
        <DocsCardHeader>
          <div className="flex items-center gap-2">
            <FileJson
              strokeWidth={1.5}
              aria-hidden="true"
              className="h-5 w-5 text-[var(--ae-text-secondary)]"
            />
            <DocsCardTitle>Client configuration examples</DocsCardTitle>
          </div>
          <DocsCardDescription>
            Copy-pasteable snippets for Claude Desktop, Cursor, and HTTP-capable MCP editors
          </DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent className="space-y-5">
          <div className="space-y-2">
            <h3 className="text-sm font-medium text-[var(--ae-text-primary)]">
              Claude Desktop (<code className="font-mono text-xs">claude_desktop_config.json</code>)
            </h3>
            <DocsCode lang="json" filename="claude_desktop_config.json" code={CLAUDE_DESKTOP_CONFIG} />
          </div>

          <div className="space-y-2">
            <h3 className="text-sm font-medium text-[var(--ae-text-primary)]">
              Cursor (<code className="font-mono text-xs">.cursor/mcp.json</code> via remote proxy)
            </h3>
            <DocsCode lang="json" filename=".cursor/mcp.json" code={CURSOR_CONFIG} />
          </div>

          <div className="space-y-2">
            <h3 className="text-sm font-medium text-[var(--ae-text-primary)]">
              Direct Streamable HTTP client (panel <code className="font-mono text-xs">/mcp</code>)
            </h3>
            <DocsCode lang="json" filename="mcp.json" code={REMOTE_HTTP_CONFIG} />
          </div>

          <p className="text-xs text-[var(--ae-text-muted)]">
            Generate tailored configs automatically with{' '}
            <code className="rounded bg-[var(--ae-bg-elevated)] px-1 text-[var(--ae-text-primary)]">
              aecli mcp config --client claude --profile prod
            </code>{' '}
            or{' '}
            <code className="rounded bg-[var(--ae-bg-elevated)] px-1 text-[var(--ae-text-primary)]">
              aecli mcp config --client cursor --proxy-remote
            </code>
            . See the{' '}
            <Link
              href="/docs/cli"
              className="text-[var(--ae-text-primary)] underline-offset-2 hover:underline"
            >
              CLI guide
            </Link>{' '}
            for profile setup.
          </p>
        </DocsCardContent>
      </DocsCard>

      <DocsAlert tone="neutral">
        <Terminal strokeWidth={1.5} aria-hidden="true" />
        <DocsAlertTitle>Prefer a dedicated least-privilege API key</DocsAlertTitle>
        <DocsAlertDescription>
          Create a dedicated API key with only read permissions (such as{' '}
          <code className="font-mono text-xs">servers.read</code>,{' '}
          <code className="font-mono text-xs">nodes.read</code>,{' '}
          <code className="font-mono text-xs">server_groups.read</code>) for diagnostic agents, and
          add execution scopes only when an operator workflow requires them.
        </DocsAlertDescription>
      </DocsAlert>
    </div>
  )
}
