import type * as React from 'react'
import { describe, expect, it, vi } from 'vitest'
import { render, screen } from '@testing-library/react'

vi.mock('next/link', () => ({
  default: ({ children, href, ...props }: { children: React.ReactNode; href: string }) => (
    <a href={href} {...props}>
      {children}
    </a>
  ),
}))

vi.mock('@/components/docs', async () => {
  const actual = await vi.importActual<typeof import('@/components/docs')>('@/components/docs')
  return {
    ...actual,
    DocsCode: ({ code, filename }: { code: string; filename?: string }) => (
      <div data-testid="docs-code-stub" data-filename={filename ?? ''}>
        <pre>
          <code>{code}</code>
        </pre>
      </div>
    ),
  }
})

import PlayersDocsPage from '@/app/docs/players/page'
import TemplatesDocsPage from '@/app/docs/templates/page'
import GroupsDocsPage from '@/app/docs/groups/page'
import SchedulesDocsPage from '@/app/docs/schedules/page'
import CliDocsPage from '@/app/docs/cli/page'
import McpDocsPage from '@/app/docs/mcp/page'

describe('New operator documentation guides', () => {
  it('renders /docs/players with Aero roster, permissions, and same-origin avatar proxy details', () => {
    render(<PlayersDocsPage />)

    expect(screen.getByRole('heading', { level: 1, name: /Live Players & Avatars/i })).toBeInTheDocument()
    expect(screen.getByText(/Same-origin player head proxy/i)).toBeInTheDocument()
    expect(screen.getByText('servers.read')).toBeInTheDocument()
    expect(screen.getAllByText('servers.execute').length).toBeGreaterThanOrEqual(3)
    expect(screen.getByText(/Steve \/ Alex fallback/i)).toBeInTheDocument()
  })

  it('renders /docs/templates with variables, sync status, drift detection, and gradual vs full rollouts', () => {
    render(<TemplatesDocsPage />)

    expect(
      screen.getByRole('heading', { level: 1, name: /Templates, Variables & Drift/i }),
    ).toBeInTheDocument()
    expect(screen.getByText('{{SERVER_NAME}}')).toBeInTheDocument()
    expect(screen.getByText('{{GROUP_NAME}}')).toBeInTheDocument()
    expect(screen.getByText(/Node synchronization/i)).toBeInTheDocument()
    expect(screen.getByText(/Drift detection/i)).toBeInTheDocument()
    expect(screen.getByText(/Gradual rollouts vs full rollouts/i)).toBeInTheDocument()
  })

  it('renders /docs/groups with scaling bounds, proxy registration, node constraints, ACLs, and draining', () => {
    render(<GroupsDocsPage />)

    expect(screen.getByRole('heading', { level: 1, name: /Game Server Groups/i })).toBeInTheDocument()
    expect(screen.getByText(/Static vs dynamic scaling bounds/i)).toBeInTheDocument()
    expect(screen.getByText(/Automatic proxy registration/i)).toBeInTheDocument()
    expect(screen.getByText(/Node placement constraints/i)).toBeInTheDocument()
    expect(screen.getByText(/Group-scoped access control/i)).toBeInTheDocument()
    expect(screen.getByText(/Graceful capacity draining/i)).toBeInTheDocument()
  })

  it('renders /docs/schedules with cron actions, HA locking, and Discord/Slack/HMAC webhooks', () => {
    render(<SchedulesDocsPage />)

    expect(
      screen.getByRole('heading', { level: 1, name: /Schedules & Alerting Notifications/i }),
    ).toBeInTheDocument()
    expect(screen.getByText('graceful_restart')).toBeInTheDocument()
    expect(screen.getByText(/High-availability scheduler locking/i)).toBeInTheDocument()
    expect(screen.getByText('node.offline')).toBeInTheDocument()
    expect(screen.getByText(/X-Aelion-Signature-256/i)).toBeInTheDocument()
  })

  it('renders /docs/cli with installation, profiles, Ed25519 self-updates, commands, and completions', () => {
    render(<CliDocsPage />)

    expect(screen.getByRole('heading', { level: 1, name: /Aelion Cloud CLI/i })).toBeInTheDocument()
    expect(screen.getByText(/Ed25519-signed self-updates/i)).toBeInTheDocument()
    expect(screen.getByText(/Key operator commands/i)).toBeInTheDocument()
    expect(screen.getByText(/Scripting, exit codes & shell completions/i)).toBeInTheDocument()
    expect(screen.getByText(/Troubleshoot connectivity with aecli doctor/i)).toBeInTheDocument()
  })

  it('renders /docs/mcp with HTTP and stdio transports, tool categories, RBAC guardrails, and client configs', () => {
    render(<McpDocsPage />)

    expect(
      screen.getByRole('heading', { level: 1, name: /Model Context Protocol \(MCP\)/i }),
    ).toBeInTheDocument()
    expect(screen.getByText(/Two supported transports/i)).toBeInTheDocument()
    expect(screen.getByText('list_aero_players')).toBeInTheDocument()
    expect(screen.getByText('server_power')).toBeInTheDocument()
    expect(screen.getByText(/RBAC & safety guardrails/i)).toBeInTheDocument()
    expect(screen.getByText(/Client configuration examples/i)).toBeInTheDocument()
  })
})
