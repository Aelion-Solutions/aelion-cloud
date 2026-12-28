import {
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
import { OpenApiViewer } from '@/components/docs/openapi-viewer'
import {
  AlertCircle,
  CheckCircle2,
  Clock,
  Code,
  Cpu,
  Globe,
  Key,
  Lock,
  Server,
  Zap,
} from 'lucide-react'
import { VERSION } from '@aelion/shared'

export const metadata: Metadata = {
  title: 'API Reference - Aelion Cloud',
  description: 'Interactive OpenAPI specification, Connect-RPC methods, authentication, and rate limits for Aelion Cloud',
}

const SUCCESS_RESPONSE_EXAMPLE = `{
  "success": true,
  "data": { ... }
}`

const ERROR_RESPONSE_EXAMPLE = `{
  "success": false,
  "error": {
    "code": "NOT_FOUND",
    "message": "Server not found",
    "requestId": "req-01..."
  }
}`

export default function APIReferencePage() {
  return (
    <div className="space-y-8">
      <div>
        <div className="mb-2 flex items-center gap-3">
          <Code strokeWidth={1.5} aria-hidden="true" className="h-8 w-8 text-[var(--ae-text-secondary)]" />
          <h1 className="text-3xl font-medium text-[var(--ae-text-primary)]">API Reference</h1>
        </div>
        <p className="text-[var(--ae-text-secondary)]">
          Aelion Cloud exposes JSON REST APIs at <code className="rounded bg-[var(--ae-bg-elevated)] px-1 text-[var(--ae-text-primary)]">/api</code>,
          Connect-RPC streams at <code className="rounded bg-[var(--ae-bg-elevated)] px-1 text-[var(--ae-text-primary)]">/rpc</code>,
          and an optional remote MCP endpoint at <code className="rounded bg-[var(--ae-bg-elevated)] px-1 text-[var(--ae-text-primary)]">/mcp</code>.
        </p>
      </div>

      <DocsCard>
        <DocsCardHeader>
          <DocsCardTitle>Interactive OpenAPI specification</DocsCardTitle>
          <DocsCardDescription>
            Generated from TypeSpec ({VERSION}). Go HTTP handlers remain the runtime source of truth.
          </DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent className="space-y-4">
          <div className="flex flex-wrap gap-4 text-sm">
            <a
              href="/openapi/openapi.yaml"
              className="text-[var(--ae-accent)] underline underline-offset-2 hover:text-[var(--ae-accent-hover)]"
              download
            >
              Download openapi.yaml
            </a>
            <a
              href="/openapi/openapi.json"
              className="text-[var(--ae-accent)] underline underline-offset-2 hover:text-[var(--ae-accent-hover)]"
              download
            >
              Download openapi.json
            </a>
          </div>
          <OpenApiViewer />
        </DocsCardContent>
      </DocsCard>

      <DocsCard>
        <DocsCardHeader>
          <DocsCardTitle>API surfaces</DocsCardTitle>
          <DocsCardDescription>Transports served by the panel</DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent>
          <div className="grid gap-4 md:grid-cols-3">
            <div className="rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-elevated)] p-4">
              <div className="mb-1.5 flex items-center gap-2">
                <Globe strokeWidth={1.5} aria-hidden="true" className="h-4 w-4 text-[var(--ae-text-secondary)]" />
                <span className="font-medium text-[var(--ae-text-primary)]">REST (<code className="font-mono">/api</code>)</span>
              </div>
              <p className="text-sm text-[var(--ae-text-secondary)]">
                Resource endpoints for auth, servers, files, snapshots, nodes, groups, templates, plugins, schedules, and users.
              </p>
            </div>
            <div className="rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-elevated)] p-4">
              <div className="mb-1.5 flex items-center gap-2">
                <Zap strokeWidth={1.5} aria-hidden="true" className="h-4 w-4 text-[var(--ae-status-warn)]" />
                <span className="font-medium text-[var(--ae-text-primary)]">Connect-RPC (<code className="font-mono">/rpc</code>)</span>
              </div>
              <p className="text-sm text-[var(--ae-text-secondary)]">
                Real-time panel subscriptions, live server consoles, admin log streams, and outbound daemon sessions.
              </p>
            </div>
            <div className="rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-elevated)] p-4">
              <div className="mb-1.5 flex items-center gap-2">
                <Cpu strokeWidth={1.5} aria-hidden="true" className="h-4 w-4 text-[var(--ae-status-active)]" />
                <span className="font-medium text-[var(--ae-text-primary)]">Remote MCP (<code className="font-mono">/mcp</code>)</span>
              </div>
              <p className="text-sm text-[var(--ae-text-secondary)]">
                Optional Model Context Protocol endpoint (disabled by default via <code className="font-mono">MCP_ENABLED</code>; read-only unless <code className="font-mono">MCP_ALLOW_MUTATIONS=true</code>).
              </p>
            </div>
          </div>
        </DocsCardContent>
      </DocsCard>

      <DocsCard>
        <DocsCardHeader>
          <DocsCardTitle className="flex items-center gap-2">
            <Lock strokeWidth={1.5} aria-hidden="true" className="h-5 w-5 text-[var(--ae-status-warn)]" />
            Authentication
          </DocsCardTitle>
        </DocsCardHeader>
        <DocsCardContent>
          <div className="grid gap-4 md:grid-cols-2">
            <div className="rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-elevated)] p-4">
              <h3 className="mb-1.5 font-medium text-[var(--ae-text-primary)]">Session JWT</h3>
              <p className="text-sm text-[var(--ae-text-secondary)]">
                Browser sessions authenticate with short-lived Bearer access tokens, <code className="font-mono">httpOnly</code> refresh
                cookies, and CSRF tokens on state-changing requests.
              </p>
            </div>
            <div className="rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-elevated)] p-4">
              <div className="mb-1.5 flex items-center gap-2">
                <Key strokeWidth={1.5} aria-hidden="true" className="h-4 w-4 text-[var(--ae-status-live)]" />
                <h3 className="font-medium text-[var(--ae-text-primary)]">Scoped API keys</h3>
              </div>
              <p className="text-sm text-[var(--ae-text-secondary)]">
                Create keys under <strong className="font-medium text-[var(--ae-text-primary)]">Account → API keys</strong> or{' '}
                <strong className="font-medium text-[var(--ae-text-primary)]">Administration → Access &amp; security → API keys</strong>.
                Send <code className="font-mono">X-API-Key: ael_...</code> on REST, Connect-RPC, or <code className="font-mono">/mcp</code>.
                Keys are strictly limited to their explicitly selected dot-notation permissions.
              </p>
            </div>
          </div>
        </DocsCardContent>
      </DocsCard>

      <DocsCard>
        <DocsCardHeader>
          <DocsCardTitle className="flex items-center gap-2">
            <Clock strokeWidth={1.5} aria-hidden="true" className="h-5 w-5 text-[var(--ae-text-secondary)]" />
            Rate limiting
          </DocsCardTitle>
        </DocsCardHeader>
        <DocsCardContent className="space-y-2">
          <p>
            Rate limiting runs in production mode or when{' '}
            <code className="rounded bg-[var(--ae-bg-elevated)] px-1 text-[var(--ae-text-primary)]">RATE_LIMIT_ENABLED=true</code>.
            Inspect <code className="rounded bg-[var(--ae-bg-elevated)] px-1 text-[var(--ae-text-primary)]">X-RateLimit-Limit</code>,{' '}
            <code className="rounded bg-[var(--ae-bg-elevated)] px-1 text-[var(--ae-text-primary)]">X-RateLimit-Remaining</code>,{' '}
            <code className="rounded bg-[var(--ae-bg-elevated)] px-1 text-[var(--ae-text-primary)]">X-RateLimit-Reset</code>, and{' '}
            <code className="rounded bg-[var(--ae-bg-elevated)] px-1 text-[var(--ae-text-primary)]">Retry-After</code> headers on
            every response. See{' '}
            <Link
              href="/docs/security"
              className="text-[var(--ae-text-primary)] underline underline-offset-2"
            >
              Security
            </Link>{' '}
            for exact per-route limits.
          </p>
        </DocsCardContent>
      </DocsCard>

      <DocsCard>
        <DocsCardHeader>
          <DocsCardTitle className="flex items-center gap-2">
            <Server strokeWidth={1.5} aria-hidden="true" className="h-5 w-5 text-[var(--ae-status-live)]" />
            Common REST endpoints
          </DocsCardTitle>
          <DocsCardDescription>
            Representative routes — browse the interactive OpenAPI viewer above for full request and response schemas
          </DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent className="space-y-4">
          {[
            {
              title: 'Servers',
              rows: [
                ['GET', '/api/servers', 'List accessible servers'],
                ['POST', '/api/servers', 'Create a standalone server'],
                ['POST', '/api/servers/:id/start', 'Start a server'],
                ['POST', '/api/servers/:id/stop', 'Stop (or graceful drain) a server'],
                ['POST', '/api/servers/:id/restart', 'Restart (or graceful drain) a server'],
                ['POST', '/api/servers/:id/broadcast', 'Send chat, title, or action bar broadcast'],
                ['GET', '/api/servers/:id/members', 'List ServerMember ACL entries'],
              ],
            },
            {
              title: 'Nodes, Groups & Templates',
              rows: [
                ['GET', '/api/nodes', 'List registered daemon nodes'],
                ['POST', '/api/nodes/:id/registration-token', 'Generate a daemon registration token'],
                ['PUT', '/api/nodes/:id/remote-config', 'Update node remote config'],
                ['GET', '/api/groups', 'List server groups and scaling configs'],
                ['POST', '/api/groups/:id/heal-circuit/reset', 'Reset a tripped heal circuit breaker'],
                ['GET', '/api/templates', 'List reusable server templates'],
              ],
            },
          ].map((section) => (
            <div
              key={section.title}
              className="rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-elevated)] p-4"
            >
              <h3 className="mb-3 font-medium text-[var(--ae-text-primary)]">{section.title}</h3>
              <div className="space-y-2 text-sm">
                {section.rows.map(([method, path, desc]) => (
                  <div key={`${method}-${path}`} className="flex flex-wrap items-center gap-2">
                    <Tag
                      tone={method === 'GET' ? 'live' : method === 'DELETE' ? 'fault' : 'active'}
                      className="w-16 justify-center font-mono"
                    >
                      {method}
                    </Tag>
                    <code className="font-mono text-[var(--ae-text-primary)]">{path}</code>
                    <span className="text-[var(--ae-text-secondary)]">— {desc}</span>
                  </div>
                ))}
              </div>
            </div>
          ))}
        </DocsCardContent>
      </DocsCard>

      <DocsCard>
        <DocsCardHeader>
          <DocsCardTitle className="flex items-center gap-2">
            <Zap strokeWidth={1.5} aria-hidden="true" className="h-5 w-5 text-[var(--ae-status-warn)]" />
            Connect-RPC methods
          </DocsCardTitle>
          <DocsCardDescription>PanelService mounted at <code className="font-mono">/rpc</code></DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent>
          <div className="grid gap-3 md:grid-cols-2">
            {[
              ['Subscribe', 'Stream live server status, resource stats, jobs, and node events.'],
              ['OpenConsole', 'Stream real-time console output and buffered history for one or more servers.'],
              ['SendConsoleCommand', 'Send a command line to a running Minecraft server.'],
              ['SubscribeLogs', 'Stream live panel system logs for authorized admins.'],
            ].map(([name, desc]) => (
              <div
                key={name}
                className="rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-elevated)] p-3.5"
              >
                <code className="font-mono font-medium text-[var(--ae-text-primary)]">{name}</code>
                <p className="mt-1 text-sm text-[var(--ae-text-secondary)]">{desc}</p>
              </div>
            ))}
          </div>
        </DocsCardContent>
      </DocsCard>

      <DocsCard>
        <DocsCardHeader>
          <DocsCardTitle>Response envelope</DocsCardTitle>
          <DocsCardDescription>Every JSON error includes an <code className="font-mono">X-Request-Id</code> correlation ID</DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent>
          <div className="grid gap-4 md:grid-cols-2">
            <div className="space-y-2 rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-elevated)] p-4">
              <div className="flex items-center gap-2">
                <CheckCircle2 strokeWidth={1.5} aria-hidden="true" className="h-4 w-4 text-[var(--ae-status-live)]" />
                <span className="font-medium text-[var(--ae-text-primary)]">Success</span>
              </div>
              <DocsCode lang="json" code={SUCCESS_RESPONSE_EXAMPLE} />
            </div>
            <div className="space-y-2 rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-elevated)] p-4">
              <div className="flex items-center gap-2">
                <AlertCircle strokeWidth={1.5} aria-hidden="true" className="h-4 w-4 text-[var(--ae-status-fault)]" />
                <span className="font-medium text-[var(--ae-text-primary)]">Error</span>
              </div>
              <DocsCode lang="json" code={ERROR_RESPONSE_EXAMPLE} />
            </div>
          </div>
        </DocsCardContent>
      </DocsCard>
    </div>
  )
}
