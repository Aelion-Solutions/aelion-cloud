import { beforeEach, describe, expect, it, vi } from 'vitest'
import { fireEvent, screen, waitFor } from '@testing-library/react'
import { TemplateCategory } from '@aelion/shared'
import TemplatesPage from '@/app/(dashboard)/templates/page'
import { TemplateDriftDialog } from '@/components/dialogs/template-drift-dialog'
import type { TemplateDriftResponse } from '@/types/api-responses'
import { renderWithProviders } from '../utils/render'
import { getTestMocks } from '../vitest.mocks'

vi.mock('@/hooks/use-job', () => ({
  useJob: () => ({ data: null }),
}))

const sampleDrift: TemplateDriftResponse = {
  templateId: 'tpl-1',
  templateName: 'Lobby Paper',
  latestRevision: 5,
  totalGroups: 3,
  staleGroups: 2,
  staleServers: 2,
  groups: [
    {
      groupId: 'grp-1',
      groupName: 'Lobby EU',
      currentRevision: 3,
      latestRevision: 5,
      isStale: true,
      rolloutActive: false,
      totalServers: 2,
      staleServerCount: 1,
      servers: [
        {
          serverId: 'srv-1',
          serverName: 'Lobby-EU-01',
          revision: 3,
          isStale: true,
          status: 'running',
        },
        {
          serverId: 'srv-2',
          serverName: 'Lobby-EU-02',
          revision: 5,
          isStale: false,
          status: 'running',
        },
      ],
    },
    {
      groupId: 'grp-2',
      groupName: 'Lobby NA',
      currentRevision: 4,
      latestRevision: 5,
      isStale: true,
      rolloutActive: true,
      totalServers: 1,
      staleServerCount: 1,
      servers: [
        {
          serverId: 'srv-3',
          serverName: 'Lobby-NA-01',
          revision: 4,
          isStale: true,
          status: 'restarting',
        },
      ],
    },
    {
      groupId: 'grp-3',
      groupName: 'Lobby Asia',
      currentRevision: 5,
      latestRevision: 5,
      isStale: false,
      rolloutActive: false,
      totalServers: 0,
      staleServerCount: 0,
      servers: [],
    },
  ],
}

describe('TemplateDriftDialog and TemplatesPage Check Drift integration', () => {
  const { apiMocks, toastMocks } = getTestMocks()

  beforeEach(() => {
    vi.clearAllMocks()
    apiMocks.get.mockImplementation(async (url: string) => {
      if (url === '/api/templates') {
        return {
          data: {
            data: [
              {
                id: 'tpl-1',
                name: 'Lobby Paper',
                serverSoftware: 'paper',
                minecraftVersion: '1.21.4',
                category: TemplateCategory.LOBBY,
                allowedNodeIds: [],
                fileCount: 10,
                totalSize: 4096,
                revision: 5,
                defaultConfig: { memory: 2048, maxPlayers: 40 },
                updatedAt: '2026-06-24T10:00:00.000Z',
                nodeSync: [],
              },
            ],
          },
        }
      }
      if (url === '/api/templates/tpl-1/drift') {
        return { data: { data: sampleDrift } }
      }
      return { data: { data: [] } }
    })
    apiMocks.post.mockResolvedValue({
      data: {
        data: {
          triggeredGroups: ['grp-1'],
          skippedGroups: ['grp-2'],
        },
      },
    })
  })

  it('opens TemplateDriftDialog from TemplatesPage, renders group/server drift details, and triggers gradual stale rollout', async () => {
    renderWithProviders(<TemplatesPage />)

    expect(await screen.findByText('Lobby Paper')).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: 'Check Drift' }))

    expect(await screen.findByText('Template Drift — Lobby Paper')).toBeInTheDocument()
    expect(await screen.findByText('Lobby EU')).toBeInTheDocument()
    expect(screen.getByText('Lobby NA')).toBeInTheDocument()
    expect(screen.getByText('Lobby Asia')).toBeInTheDocument()
    expect(screen.getByText('Rolling out')).toBeInTheDocument()
    expect(screen.getAllByText('Outdated').length).toBeGreaterThanOrEqual(2)
    expect(screen.getAllByText('Up to date').length).toBeGreaterThanOrEqual(2)
    expect(screen.getByRole('link', { name: 'Lobby-EU-01' })).toHaveAttribute(
      'href',
      '/servers/srv-1',
    )
    expect(screen.getByText('No servers currently provisioned in this group.')).toBeInTheDocument()

    // Mobile-normalized footer button widths and primary rollout CTA ordering
    const rolloutBtn = screen.getByRole('button', { name: /Update all outdated groups \(gradual\)/i })
    const refreshBtn = screen.getByRole('button', { name: 'Refresh' })
    const footerCloseBtn = screen
      .getAllByRole('button', { name: 'Close' })
      .find((btn) => btn.className.includes('w-full'))
    expect(rolloutBtn.className).toContain('w-full')
    expect(rolloutBtn.className).toContain('sm:w-auto')
    expect(refreshBtn.className).toContain('w-full')
    expect(refreshBtn.className).toContain('sm:w-auto')
    expect(footerCloseBtn).toBeDefined()
    expect(footerCloseBtn?.className).toContain('sm:w-auto')

    // Trigger gradual rollout for all stale groups
    fireEvent.click(rolloutBtn)
    await waitFor(() => {
      expect(apiMocks.post).toHaveBeenCalledWith('/api/templates/tpl-1/rollout-stale', {
        mode: 'gradual',
      })
      expect(toastMocks.success).toHaveBeenCalledWith(
        'Started gradual rollout for 1 outdated group',
        { description: '1 group skipped (already rolling out).' },
      )
    })
  })

  it('handles empty groups, 404 unavailable drift, error state, and rollout error/info branches', async () => {
    apiMocks.get.mockResolvedValueOnce({
      data: {
        data: {
          templateId: 'tpl-empty',
          templateName: 'Unused Template',
          latestRevision: 1,
          totalGroups: 0,
          staleGroups: 0,
          staleServers: 0,
          groups: [],
        },
      },
    })

    const { unmount } = renderWithProviders(
      <TemplateDriftDialog
        open
        onOpenChange={vi.fn()}
        templateId="tpl-empty"
        templateName="Unused Template"
      />,
    )
    expect(await screen.findByText('No groups use this template')).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: /Update all outdated groups/i })).not.toBeInTheDocument()
    unmount()

    // 404 graceful empty state
    apiMocks.get.mockRejectedValueOnce({ response: { status: 404 } })
    const { unmount: unmount2 } = renderWithProviders(
      <TemplateDriftDialog
        open
        onOpenChange={vi.fn()}
        templateId="tpl-404"
        templateName="Legacy Template"
      />,
    )
    expect(await screen.findByText('No drift data available')).toBeInTheDocument()
    unmount2()

    // Error state + retry
    apiMocks.get.mockRejectedValueOnce(new Error('DB timeout'))
    const { unmount: unmount3 } = renderWithProviders(
      <TemplateDriftDialog
        open
        onOpenChange={vi.fn()}
        templateId="tpl-err"
        templateName="Broken Template"
      />,
    )
    expect(await screen.findByText('Failed to check template drift')).toBeInTheDocument()
    apiMocks.get.mockResolvedValueOnce({ data: { data: sampleDrift } })
    fireEvent.click(screen.getByRole('button', { name: 'Retry' }))
    expect(await screen.findByText('Lobby EU')).toBeInTheDocument()
    unmount3()

    // Rollout info branches (all skipped, none triggered) + Refresh + Close + error toast
    const onOpenChange = vi.fn()
    apiMocks.get.mockResolvedValue({ data: { data: sampleDrift } })
    apiMocks.post
      .mockResolvedValueOnce({ data: { data: { triggeredGroups: [], skippedGroups: ['grp-2'] } } })
      .mockResolvedValueOnce({ data: { data: { triggeredGroups: [], skippedGroups: [] } } })
      .mockRejectedValueOnce(new Error('Permission denied'))

    renderWithProviders(
      <TemplateDriftDialog
        open
        onOpenChange={onOpenChange}
        templateId="tpl-1"
        templateName="Lobby Paper"
      />,
    )
    const rolloutBtn = await screen.findByRole('button', {
      name: /Update all outdated groups \(gradual\)/i,
    })

    fireEvent.click(rolloutBtn)
    await waitFor(() => {
      expect(toastMocks.info).toHaveBeenCalledWith(
        'All outdated groups already have an active rollout in progress',
      )
    })

    fireEvent.click(rolloutBtn)
    await waitFor(() => {
      expect(toastMocks.info).toHaveBeenCalledWith('All groups are already up to date')
    })

    fireEvent.click(rolloutBtn)
    await waitFor(() => {
      expect(toastMocks.error).toHaveBeenCalledWith('Failed to start the rollout')
    })

    fireEvent.click(screen.getByRole('button', { name: 'Refresh' }))
    fireEvent.click(screen.getAllByRole('button', { name: 'Close' })[0]!)
    expect(onOpenChange).toHaveBeenCalledWith(false)
  })
})
