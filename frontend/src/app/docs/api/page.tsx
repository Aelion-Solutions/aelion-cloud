import { Metadata } from 'next'
import { DocsCode } from '@/components/docs'
import { OpenApiViewer } from '@/components/docs/openapi-viewer'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'
import { Badge } from '@/components/ui/badge'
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
          <Code className="h-8 w-8 text-slate-400" />
          <h1 className="text-3xl font-bold text-white">API Reference</h1>
        </div>
        <p className="text-slate-400">
          Aelion uses REST for resource APIs and Connect-RPC for console, realtime, and daemon session flows.
        </p>
      </div>

      <Card className="border-slate-700 bg-slate-800/50">
        <CardHeader>
          <CardTitle className="text-white">OpenAPI specification</CardTitle>
          <CardDescription className="text-slate-400">
            Generated from TypeSpec ({VERSION}). Documentation-only - Go handlers remain the runtime source of truth.
          </CardDescription>
        </CardHeader>
        <CardContent className="space-y-4">
          <div className="flex flex-wrap gap-3 text-sm">
            <a
              href="/openapi/openapi.yaml"
              className="text-blue-400 hover:text-blue-300 underline underline-offset-2"
              download
            >
              Download openapi.yaml
            </a>
            <a
              href="/openapi/openapi.json"
              className="text-blue-400 hover:text-blue-300 underline underline-offset-2"
              download
            >
              Download openapi.json
            </a>
          </div>
          <OpenApiViewer />
        </CardContent>
      </Card>

      <Card className="border-slate-700 bg-slate-800/50">
        <CardHeader>
          <CardTitle className="text-white">API surfaces</CardTitle>
          <CardDescription className="text-slate-400">REST is not the only transport</CardDescription>
        </CardHeader>
        <CardContent>
          <div className="grid gap-4 md:grid-cols-2">
            <div className="p-4 rounded-lg bg-slate-900/50 border border-slate-700">
              <div className="flex items-center gap-2 mb-2">
                <Globe className="h-4 w-4 text-slate-400" />
                <span className="font-medium text-white">REST</span>
              </div>
              <p className="text-sm text-slate-400">
                JSON APIs under <code className="bg-slate-800 px-1 rounded">/api</code> for auth, servers, nodes,
                settings, backups, templates, groups, and users.
              </p>
            </div>
            <div className="p-4 rounded-lg bg-slate-900/50 border border-slate-700">
              <div className="flex items-center gap-2 mb-2">
                <Zap className="h-4 w-4 text-amber-400" />
                <span className="font-medium text-white">Connect-RPC</span>
              </div>
              <p className="text-sm text-slate-400">
                Panel streams and console commands use <code className="bg-slate-800 px-1 rounded">/rpc</code>.
                Daemon sessions use the same panel <code className="bg-slate-800 px-1 rounded">/rpc</code> origin.
              </p>
            </div>
          </div>
        </CardContent>
      </Card>

      <Card className="border-slate-700 bg-slate-800/50">
        <CardHeader>
          <CardTitle className="flex items-center gap-2 text-white">
            <Lock className="h-5 w-5 text-amber-400" />
            Authentication
          </CardTitle>
        </CardHeader>
        <CardContent className="space-y-4">
          <div className="p-4 rounded-lg bg-slate-900/50 border border-slate-700">
            <h4 className="font-semibold text-white mb-2">Session JWT</h4>
            <p className="text-sm text-slate-400">
              Browser sessions use login, short-lived access JWTs, httpOnly refresh cookies, and CSRF tokens for
              state-changing auth requests.
            </p>
          </div>
          <div className="p-4 rounded-lg bg-slate-900/50 border border-slate-600">
            <div className="flex items-center gap-2 mb-2">
              <Key className="h-4 w-4 text-emerald-400" />
              <h4 className="font-semibold text-white">API keys</h4>
            </div>
            <p className="text-sm text-slate-400">
              API keys are created in the admin panel, sent with <code className="bg-slate-800 px-1 rounded">X-API-Key</code>,
              and checked against their assigned dot-style permissions.
            </p>
          </div>
        </CardContent>
      </Card>

      <Card className="border-slate-700 bg-slate-800/50">
        <CardHeader>
          <CardTitle className="flex items-center gap-2 text-white">
            <Clock className="h-5 w-5 text-slate-400" />
            Rate limiting
          </CardTitle>
        </CardHeader>
        <CardContent className="space-y-3 text-slate-400">
          <p>
            Rate limiting applies in production mode or when <code className="bg-slate-900 px-1 rounded">RATE_LIMIT_ENABLED</code>
            is set. Check response headers such as <code className="bg-slate-900 px-1 rounded">X-RateLimit-Limit</code>,
            <code className="bg-slate-900 px-1 rounded mx-1">X-RateLimit-Remaining</code>, and
            <code className="bg-slate-900 px-1 rounded ml-1">X-RateLimit-Reset</code>.
          </p>
        </CardContent>
      </Card>

      <Card className="border-slate-700 bg-slate-800/50">
        <CardHeader>
          <CardTitle className="flex items-center gap-2 text-white">
            <Server className="h-5 w-5 text-emerald-400" />
            REST endpoint examples
          </CardTitle>
          <CardDescription className="text-slate-400">Representative endpoints - see the OpenAPI viewer above for the full contract</CardDescription>
        </CardHeader>
        <CardContent className="space-y-4">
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
            <div key={section.title} className="p-4 rounded-lg bg-slate-900/50 border border-slate-700">
              <h4 className="font-semibold text-white mb-3">{section.title}</h4>
              <div className="space-y-2 text-sm">
                {section.rows.map(([method, path, desc]) => (
                  <div key={`${method}-${path}`} className="flex flex-wrap items-center gap-2">
                    <Badge className={method === 'GET' ? 'bg-slate-700/50 text-emerald-400 border-slate-600 w-16 justify-center' : method === 'DELETE' ? 'bg-slate-700/50 text-red-400 border-slate-600 w-16 justify-center' : 'bg-slate-700/50 text-blue-400 border-slate-600 w-16 justify-center'}>
                      {method}
                    </Badge>
                    <code className="text-slate-300">{path}</code>
                    <span className="text-slate-500">- {desc}</span>
                  </div>
                ))}
              </div>
            </div>
          ))}
        </CardContent>
      </Card>

      <Card className="border-slate-700 bg-slate-800/50">
        <CardHeader>
          <CardTitle className="flex items-center gap-2 text-white">
            <Zap className="h-5 w-5 text-amber-400" />
            Connect-RPC examples
          </CardTitle>
          <CardDescription className="text-slate-400">PanelService at /rpc</CardDescription>
        </CardHeader>
        <CardContent>
          <div className="grid gap-3 md:grid-cols-2">
            {[
              ['Subscribe', 'Panel event stream for status, jobs, and nodes.'],
              ['OpenConsole', 'Server console output stream.'],
              ['SendConsoleCommand', 'Send a command to a server console.'],
              ['SubscribeLogs', 'Admin log stream.'],
            ].map(([name, desc]) => (
              <div key={name} className="p-3 rounded-lg bg-slate-900/50 border border-slate-700">
                <code className="text-amber-400">{name}</code>
                <p className="text-sm text-slate-400 mt-1">{desc}</p>
              </div>
            ))}
          </div>
        </CardContent>
      </Card>

      <Card className="border-slate-700 bg-slate-800/50">
        <CardHeader>
          <CardTitle className="text-white">Response format</CardTitle>
        </CardHeader>
        <CardContent>
          <div className="grid gap-4 md:grid-cols-2">
            <div className="p-4 rounded-lg bg-slate-900/50 border border-slate-600">
              <div className="flex items-center gap-2 mb-2">
                <CheckCircle2 className="h-4 w-4 text-emerald-400" />
                <span className="font-medium text-white">Success</span>
              </div>
              <DocsCode lang="json" code={SUCCESS_RESPONSE_EXAMPLE} />
            </div>
            <div className="p-4 rounded-lg bg-slate-900/50 border border-slate-600">
              <div className="flex items-center gap-2 mb-2">
                <AlertCircle className="h-4 w-4 text-red-400" />
                <span className="font-medium text-white">Error</span>
              </div>
              <DocsCode lang="json" code={ERROR_RESPONSE_EXAMPLE} />
            </div>
          </div>
        </CardContent>
      </Card>
    </div>
  )
}
