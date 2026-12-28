import { beforeEach, describe, expect, it, vi } from 'vitest'
import { fireEvent, screen, waitFor, within } from '@testing-library/react'
import { TemplateCategory } from '@aelion/shared'
import TemplatesPage from '@/app/(dashboard)/templates/page'
import { renderWithProviders } from '../utils/render'
import { getTestMocks } from '../vitest.mocks'
import { ensureRadixDomMocks } from '../w2-admin/helpers'

vi.mock('@/hooks/use-job', () => ({
  useJob: () => ({ data: null }),
}))

describe('TemplatesPage', () => {
  const { apiMocks, toastMocks } = getTestMocks()

  const sampleTemplates = [
    {
      id: 'tpl-1',
      name: 'Lobby Paper',
      description: 'Core lobby files',
      serverSoftware: 'paper',
      minecraftVersion: '1.21.4',
      category: TemplateCategory.LOBBY,
      allowedNodeIds: ['node-1'],
      fileCount: 12,
      totalSize: 20480,
      entryPointJar: 'jars/paper.jar',
      revision: 3,
      defaultConfig: { memory: 2048, maxPlayers: 40 },
      updatedAt: '2026-06-24T10:00:00.000Z',
      usageCount: { groups: 2 },
      nodeSync: [
        { nodeId: 'node-1', status: 'synced' },
        { nodeId: 'node-2', status: 'outdated' },
        { nodeId: 'node-3', status: 'error' },
      ],
    },
    {
      id: 'tpl-2',
      name: 'Empty Game',
      serverSoftware: 'paper',
      minecraftVersion: '1.21.1',
      category: TemplateCategory.GAME,
      allowedNodeIds: [],
      fileCount: 0,
      totalSize: 0,
      defaultConfig: { memory: 1024, maxPlayers: 20 },
      updatedAt: '2026-06-24T09:00:00.000Z',
      nodeSync: [],
    },
  ]

  beforeEach(() => {
    vi.clearAllMocks()
    window.localStorage.removeItem('aelion-templates-view-mode')
    ensureRadixDomMocks()
    apiMocks.get.mockImplementation(async (url: string) => {
      if (url === '/api/templates') return { data: { data: sampleTemplates } }
      return { data: { data: [] } }
    })
    apiMocks.post.mockResolvedValue({ data: { data: { jobId: 'job-sync-1' } } })
  })

  it('renders template cards with sync summaries, empty-file alert, and queues sync now', async () => {
    renderWithProviders(<TemplatesPage />)

    expect(await screen.findByText('Lobby Paper')).toBeInTheDocument()
    expect(screen.getByText('2 templates')).toBeInTheDocument()
    expect(screen.getByLabelText('Filter by category')).toHaveTextContent('All categories (2)')
    expect(screen.getByText('rev 3')).toBeInTheDocument()
    expect(screen.getByText('1 outdated')).toBeInTheDocument()
    expect(screen.getByText('1 error')).toBeInTheDocument()
    expect(screen.getByText('1/3 nodes')).toBeInTheDocument()
    expect(screen.getByText('Used by 2 groups')).toBeInTheDocument()
    expect(screen.getByText(/No files uploaded/i)).toBeInTheDocument()

    // Filter by search & clear
    const search = screen.getByPlaceholderText('Filter templates')
    fireEvent.change(search, { target: { value: 'Lobby' } })
    expect(screen.getByText('Lobby Paper')).toBeInTheDocument()
    expect(screen.queryByText('Empty Game')).not.toBeInTheDocument()

    // Non-matching search -> clear filter
    fireEvent.change(search, { target: { value: 'does-not-exist' } })
    expect(screen.getByText('No templates found')).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: /Clear filter/i }))
    expect(screen.getByText('Empty Game')).toBeInTheDocument()

    // Filter by category via SelectField & clear
    const categoryTrigger = screen.getByLabelText('Filter by category')
    fireEvent.click(categoryTrigger)
    fireEvent.click(await screen.findByRole('option', { name: 'Lobby' }))
    expect(screen.getByText('Lobby Paper')).toBeInTheDocument()
    expect(screen.queryByText('Empty Game')).not.toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: /^Clear$/i }))
    expect(screen.getByText('Empty Game')).toBeInTheDocument()

    // Refresh button
    fireEvent.click(screen.getByRole('button', { name: 'Refresh' }))

    // Trigger Sync now
    fireEvent.click(screen.getByRole('button', { name: /Sync now/i }))
    await waitFor(() => {
      expect(apiMocks.post).toHaveBeenCalledWith('/api/templates/tpl-1/sync', { syncAll: true })
    })
    expect(toastMocks.info).toHaveBeenCalledWith('Template sync started', expect.any(Object))

    // Toggle to dense AWS List view (LedgerTable) and back to Cards view
    fireEvent.click(screen.getByRole('button', { name: 'List view' }))
    const table = screen.getByRole('table', { name: 'Templates' })
    expect(within(table).getByText('Lobby Paper')).toBeInTheDocument()
    expect(within(table).getByText('Empty Game')).toBeInTheDocument()
    expect(within(table).getByText('rev 3')).toBeInTheDocument()
    expect(window.localStorage.getItem('aelion-templates-view-mode')).toBe('list')

    fireEvent.click(screen.getByRole('button', { name: 'Grid view' }))
    expect(screen.queryByRole('table')).not.toBeInTheDocument()
    expect(window.localStorage.getItem('aelion-templates-view-mode')).toBe('cards')
  })

  it('renders empty state and API error / forbidden states', async () => {
    apiMocks.get.mockImplementation(async (url: string) => {
      if (url === '/api/templates') return { data: { data: [] } }
      return { data: { data: [] } }
    })
    const { unmount } = renderWithProviders(<TemplatesPage />)
    expect(await screen.findByText('No templates created')).toBeInTheDocument()
    unmount()

    apiMocks.get.mockImplementation(async (url: string) => {
      if (url === '/api/templates') throw { response: { status: 403 } }
      return { data: { data: [] } }
    })
    const { unmount: unmount2 } = renderWithProviders(<TemplatesPage />)
    expect(
      await screen.findByText(/You don't have permission to view server templates/i),
    ).toBeInTheDocument()
    unmount2()

    apiMocks.get.mockImplementation(async (url: string) => {
      if (url === '/api/templates') throw new Error('DB offline')
      return { data: { data: [] } }
    })
    renderWithProviders(<TemplatesPage />)
    expect(await screen.findByText('Failed to load templates')).toBeInTheDocument()
  })
})
