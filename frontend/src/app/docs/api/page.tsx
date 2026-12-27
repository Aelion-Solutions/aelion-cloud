import { DocsCard, DocsCardContent, DocsCardDescription, DocsCardHeader, DocsCardTitle, DocsCode } from '@/components/docs'
import { Tag } from '@/ui'
import { Metadata } from 'next'
import { OpenApiViewer } from '@/components/docs/openapi-viewer'
import { AlertCircle, CheckCircle2, Clock, Code, Globe, Key, Lock, Server, Zap } from 'lucide-react'
import { VERSION } from '@aelion/shared'

export const metadata: Metadata = {
  title: 'API Reference - Aelion Cloud',
  description: 'REST and Connect-RPC reference notes for Aelion Cloud',
}

const SUCCESS_RESPONSE_EXAMPLE = [
  '{',
  '  "success": true,',
  '  "data": { ... }',
  '}',
].join('\n')

const ERROR_RESPONSE_EXAMPLE = [
  '{',
  '  "success": false,',
  '  "error": {',
  '    "code": "NOT_FOUND",',
  '    "message": "Server not found"',
  '  }',
  '}',
].join('\n')

export default function APIReferencePage() {
  return (
    <div className="space-y-8">
      <div>
        <div className="flex items-center gap-3 mb-2">
          <Code strokeWidth={1.5} className="h-8 w-8 text-[var(--ae-text-secondary)]" />
          <h1 className="text-3xl font-medium text-[var(--ae-text-primary)]">API Reference</h1>
        </div>
        <p className="text-[var(--ae-text-secondary)]">
          Aelion uses REST for resource APIs and Connect-RPC for console, realtime, and daemon session flows.
        </p>
      </div>

      <DocsCard className="border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)]">
        <DocsCardHeader>
          <DocsCardTitle className="text-[var(--ae-text-primary)]">OpenAPI specification</DocsCardTitle>
          <DocsCardDescription className="text-[var(--ae-text-secondary)]">
            Generated from TypeSpec ({VERSION}). Documentation-only - Go handlers remain the runtime source of truth.
          </DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent className="space-y-4">
          <div className="flex flex-wrap gap-3 text-sm">
            <a
              href="/openapi/openapi.yaml"
              className="text-[var(--ae-accent)] hover:text-[var(--ae-accent-hover)] underline underline-offset-2"
              download
            >
              Download openapi.yaml
            </a>
            <a
              href="/openapi/openapi.json"
              className="text-[var(--ae-accent)] hover:text-[var(--ae-accent-hover)] underline underline-offset-2"
              download
            >
              Download openapi.json
            </a>
          </div>
          <OpenApiViewer />
        </DocsCardContent>
      </DocsCard>

      <DocsCard className="border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)]">
        <DocsCardHeader>
          <DocsCardTitle className="text-[var(--ae-text-primary)]">API surfaces</DocsCardTitle>
          <DocsCardDescription className="text-[var(--ae-text-secondary)]">REST is not the only transport</DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent>
          <div className="grid gap-4 md:grid-cols-2">
            <div className="p-4 rounded-lg bg-[var(--ae-bg-elevated)] border border-[var(--ae-border-subtle)]">
              <div className="flex items-center gap-2 mb-2">
                <Globe strokeWidth={1.5} className="h-4 w-4 text-[var(--ae-text-secondary)]" />
                <span className="font-medium text-[var(--ae-text-primary)]">REST</span>
              </div>
              <p className="text-sm text-[var(--ae-text-secondary)]">
                JSON APIs under <code className="bg-[var(--ae-bg-elevated)] text-[var(--ae-text-primary)] px-1 rounded">/api</code> for auth, servers, nodes,
                settings, backups, templates, groups, and users.
              </p>
            </div>
            <div className="p-4 rounded-lg bg-[var(--ae-bg-elevated)] border border-[var(--ae-border-subtle)]">
              <div className="flex items-center gap-2 mb-2">
                <Zap strokeWidth={1.5} className="h-4 w-4 text-[var(--ae-status-warn)]" />
                <span className="font-medium text-[var(--ae-text-primary)]">Connect-RPC</span>
              </div>
              <p className="text-sm text-[var(--ae-text-secondary)]">
                Panel streams and console commands use <code className="bg-[var(--ae-bg-elevated)] text-[var(--ae-text-primary)] px-1 rounded">/rpc</code>.
                Daemon sessions use the same panel <code className="bg-[var(--ae-bg-elevated)] text-[var(--ae-text-primary)] px-1 rounded">/rpc</code> origin.
              </p>
            </div>
          </div>
        </DocsCardContent>
      </DocsCard>

      <DocsCard className="border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)]">
        <DocsCardHeader>
          <DocsCardTitle className="flex items-center gap-2 text-[var(--ae-text-primary)]">
            <Lock strokeWidth={1.5} className="h-5 w-5 text-[var(--ae-status-warn)]" />
            Authentication
          </DocsCardTitle>
        </DocsCardHeader>
        <DocsCardContent className="space-y-4">
          <div className="p-4 rounded-lg bg-[var(--ae-bg-elevated)] border border-[var(--ae-border-subtle)]">
            <h4 className="font-semibold text-[var(--ae-text-primary)] mb-2">Session JWT</h4>
            <p className="text-sm text-[var(--ae-text-secondary)]">
              Browser sessions use login, short-lived access JWTs, httpOnly refresh cookies, and CSRF tokens for
              state-changing auth requests.
            </p>
          </div>
          <div className="p-4 rounded-lg bg-[var(--ae-bg-elevated)] border border-[var(--ae-border-subtle)]">
            <div className="flex items-center gap-2 mb-2">
              <Key strokeWidth={1.5} className="h-4 w-4 text-[var(--ae-status-live)]" />
              <h4 className="font-semibold text-[var(--ae-text-primary)]">API keys</h4>
            </div>
            <p className="text-sm text-[var(--ae-text-secondary)]">
              API keys are created in the admin panel, sent with <code className="bg-[var(--ae-bg-elevated)] text-[var(--ae-text-primary)] px-1 rounded">X-API-Key</code>,
              and checked against their assigned dot-style permissions.
            </p>
          </div>
        </DocsCardContent>
      </DocsCard>

      <DocsCard className="border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)]">
        <DocsCardHeader>
          <DocsCardTitle className="flex items-center gap-2 text-[var(--ae-text-primary)]">
            <Clock strokeWidth={1.5} className="h-5 w-5 text-[var(--ae-text-secondary)]" />
            Rate limiting
          </DocsCardTitle>
        </DocsCardHeader>
        <DocsCardContent className="space-y-3 text-[var(--ae-text-secondary)]">
          <p>
            Rate limiting applies in production mode or when <code className="bg-[var(--ae-bg-elevated)] text-[var(--ae-text-primary)] px-1 rounded">RATE_LIMIT_ENABLED</code>
            is set. Check response headers such as <code className="bg-[var(--ae-bg-elevated)] text-[var(--ae-text-primary)] px-1 rounded">X-RateLimit-Limit</code>,
            <code className="bg-[var(--ae-bg-elevated)] text-[var(--ae-text-primary)] px-1 rounded mx-1">X-RateLimit-Remaining</code>, and
            <code className="bg-[var(--ae-bg-elevated)] text-[var(--ae-text-primary)] px-1 rounded ml-1">X-RateLimit-Reset</code>.
          </p>
        </DocsCardContent>
      </DocsCard>

      <DocsCard className="border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)]">
        <DocsCardHeader>
          <DocsCardTitle className="flex items-center gap-2 text-[var(--ae-text-primary)]">
            <Server strokeWidth={1.5} className="h-5 w-5 text-[var(--ae-status-live)]" />
            REST endpoint examples
          </DocsCardTitle>
          <DocsCardDescription className="text-[var(--ae-text-secondary)]">Representative endpoints - see the OpenAPI viewer above for the full contract</DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent className="space-y-4">
          {[
            {
              title: 'Servers',
              rows: [
                ['GET', '/api/servers', 'List accessible servers'],
                ['GET', '/api/servers/:id', 'Get server details'],
                ['POST', '/api/servers', 'Create server'],
                ['PUT', '/api/servers/:id', 'Update server'],
                ['DELETE', '/api/servers/:id', 'Delete server'],
                ['POST', '/api/servers/:id/start', 'Start server'],
                ['POST', '/api/servers/:id/stop', 'Stop server'],
                ['POST', '/api/servers/:id/restart', 'Restart server'],
                ['GET', '/api/servers/:id/members', 'List ServerMember ACL rows'],
                ['PUT', '/api/servers/:id/members/:userId', 'Set server ACL level'],
              ],
            },
            {
              title: 'Nodes',
              rows: [
                ['GET', '/api/nodes', 'List nodes'],
                ['POST', '/api/nodes', 'Create node'],
                ['POST', '/api/nodes/:id/registration-token', 'Generate daemon registration token'],
                ['GET', '/api/nodes/:id/remote-config', 'Get remote config (nodes.read)'],
                ['PUT', '/api/nodes/:id/remote-config', 'Update remote config (nodes.update)'],
                ['POST', '/api/nodes/:id/remote-config/push', 'Push saved config to daemon'],
              ],
            },
            {
              title: 'Templates and Groups',
              rows: [
                ['GET', '/api/templates', 'List templates; see OpenAPI for full template routes'],
                ['GET', '/api/groups', 'List groups; see OpenAPI for full group routes and member ACLs'],
              ],
            },
          ].map((section) => (
            <div key={section.title} className="p-4 rounded-lg bg-[var(--ae-bg-elevated)] border border-[var(--ae-border-subtle)]">
              <h4 className="font-semibold text-[var(--ae-text-primary)] mb-3">{section.title}</h4>
              <div className="space-y-2 text-sm">
                {section.rows.map(([method, path, desc]) => (
                  <div key={`${method}-${path}`} className="flex flex-wrap items-center gap-2">
                    <Tag className={method === 'GET' ? 'bg-[var(--ae-bg-elevated)] text-[var(--ae-status-live)] border-[var(--ae-border-subtle)] w-16 justify-center' : method === 'DELETE' ? 'bg-[var(--ae-bg-elevated)] text-[var(--ae-status-fault)] border-[var(--ae-border-subtle)] w-16 justify-center' : 'bg-[var(--ae-bg-elevated)] text-[var(--ae-accent)] border-[var(--ae-border-subtle)] w-16 justify-center'}>
                      {method}
                    </Tag>
                    <code className="text-[var(--ae-text-primary)]">{path}</code>
                    <span className="text-[var(--ae-text-secondary)]">- {desc}</span>
                  </div>
                ))}
              </div>
            </div>
          ))}
        </DocsCardContent>
      </DocsCard>

      <DocsCard className="border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)]">
        <DocsCardHeader>
          <DocsCardTitle className="flex items-center gap-2 text-[var(--ae-text-primary)]">
            <Zap strokeWidth={1.5} className="h-5 w-5 text-[var(--ae-status-warn)]" />
            Connect-RPC examples
          </DocsCardTitle>
          <DocsCardDescription className="text-[var(--ae-text-secondary)]">PanelService at /rpc</DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent>
          <div className="grid gap-3 md:grid-cols-2">
            {[
              ['Subscribe', 'Panel event stream for status, jobs, and nodes.'],
              ['OpenConsole', 'Server console output stream.'],
              ['SendConsoleCommand', 'Send a command to a server console.'],
              ['SubscribeLogs', 'Admin log stream.'],
            ].map(([name, desc]) => (
              <div key={name} className="p-3 rounded-lg bg-[var(--ae-bg-elevated)] border border-[var(--ae-border-subtle)]">
                <code className="text-[var(--ae-status-warn)]">{name}</code>
                <p className="text-sm text-[var(--ae-text-secondary)] mt-1">{desc}</p>
              </div>
            ))}
          </div>
        </DocsCardContent>
      </DocsCard>

      <DocsCard className="border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)]">
        <DocsCardHeader>
          <DocsCardTitle className="text-[var(--ae-text-primary)]">Response format</DocsCardTitle>
        </DocsCardHeader>
        <DocsCardContent>
          <div className="grid gap-4 md:grid-cols-2">
            <div className="p-4 rounded-lg bg-[var(--ae-bg-elevated)] border border-[var(--ae-border-subtle)]">
              <div className="flex items-center gap-2 mb-2">
                <CheckCircle2 strokeWidth={1.5} className="h-4 w-4 text-[var(--ae-status-live)]" />
                <span className="font-medium text-[var(--ae-text-primary)]">Success</span>
              </div>
              <DocsCode lang="json" code={SUCCESS_RESPONSE_EXAMPLE} />
            </div>
            <div className="p-4 rounded-lg bg-[var(--ae-bg-elevated)] border border-[var(--ae-border-subtle)]">
              <div className="flex items-center gap-2 mb-2">
                <AlertCircle strokeWidth={1.5} className="h-4 w-4 text-[var(--ae-status-fault)]" />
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
