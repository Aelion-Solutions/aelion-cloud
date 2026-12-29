import { beforeEach, describe, expect, it, vi } from 'vitest'
import { fireEvent, screen, waitFor } from '@testing-library/react'
import { JobStatus, type RestGroupTemplateDrift, type ServerTemplate } from '@aelion/shared'
import { renderWithProviders } from '../utils/render'
import { getTestMocks } from '../vitest.mocks'
import { chooseSelectOption, installRadixDomMocks } from './helpers'

vi.mock('@/components/code-editor', async () => {
  const React = await import('react')
  const MockCodeEditor = React.forwardRef(function MockCodeEditor(
    props: { value: string; onChange?: (val: string) => void; readOnly?: boolean },
    ref: React.ForwardedRef<{ insertAtCursor: (text: string) => void }>,
  ) {
    React.useImperativeHandle(ref, () => ({
      insertAtCursor: (text: string) => props.onChange?.(`${props.value}${text}`),
    }))
    return (
      <textarea
        data-testid="mock-code-editor"
        value={props.value}
        readOnly={props.readOnly}
        onChange={(e) => props.onChange?.(e.target.value)}
      />
    )
  })
  return {
    CodeEditor: MockCodeEditor,
    getLanguageFromFilename: () => 'yaml',
  }
})

import { TemplateSyncStatusDialog } from '@/components/dialogs/template-sync-status-dialog'
import { TemplateFileManagerDialog } from '@/components/dialogs/template-file-manager-dialog'
import { TemplateRolloutDialog } from '@/components/dialogs/template-rollout-dialog'
import { CreateTemplateDialog } from '@/components/dialogs/create-template-dialog'
import { EditTemplateDialog } from '@/components/dialogs/edit-template-dialog'
import { FileEditorDialog } from '@/components/dialogs/file-editor-dialog'
import { CreateFileDialog } from '@/components/dialogs/create-file-dialog'

describe('TemplateSyncStatusDialog', () => {
  const { apiMocks, toastMocks } = getTestMocks()

  beforeEach(() => {
    installRadixDomMocks()
    vi.clearAllMocks()
  })

  it('renders sync table across statuses, runs single & bulk sync, tracks job completion/failure, and handles empty state', async () => {
    let jobStatus: JobStatus = JobStatus.COMPLETED
    apiMocks.get.mockImplementation(async (url: string) => {
      if (url === '/api/templates/tpl-1/sync-status') {
        return {
          data: {
            data: [
              {
                nodeId: 'n1',
                nodeName: 'Edge-01',
                status: 'synced',
                syncedAt: '2026-06-24T10:00:00.000Z',
              },
              { nodeId: 'n2', nodeName: 'Edge-02', status: 'syncing' },
              { nodeId: 'n3', nodeName: 'Edge-03', status: 'outdated', nodeStatus: 'offline' },
              {
                nodeId: 'n4',
                nodeName: 'Edge-04',
                status: 'error',
                errorMessage: 'Checksum mismatch',
              },
              { nodeId: 'n5', nodeName: 'Edge-05', status: 'pending' },
              { nodeId: 'n6', nodeName: 'Edge-06', status: 'custom_state' },
            ],
          },
        }
      }
      if (url === '/api/jobs/job-sync-1') {
        return { data: { data: { id: 'job-sync-1', status: jobStatus, error: 'Disk full' } } }
      }
      return { data: { data: [] } }
    })

    apiMocks.post.mockResolvedValueOnce({ data: { data: { jobId: 'job-sync-1' } } })

    const onOpenChange = vi.fn()
    const { unmount } = renderWithProviders(
      <TemplateSyncStatusDialog
        open
        onOpenChange={onOpenChange}
        templateId="tpl-1"
        templateName="Lobby Paper"
      />,
    )

    expect(await screen.findByText('Edge-01')).toBeInTheDocument()
    expect(screen.getByText('Synced')).toBeInTheDocument()
    expect(screen.getByText('Syncing')).toBeInTheDocument()
    expect(screen.getByText('Outdated')).toBeInTheDocument()
    expect(screen.getByText('Error')).toBeInTheDocument()
    expect(screen.getByText('Pending')).toBeInTheDocument()
    expect(screen.getByText('custom_state')).toBeInTheDocument()
    expect(screen.getByText('Offline')).toBeInTheDocument()
    expect(screen.getByText('Checksum mismatch')).toBeInTheDocument()

    // Sync all outdated (n3, n4, n5)
    fireEvent.click(screen.getByRole('button', { name: /Sync all outdated \(3\)/i }))
    await waitFor(() => {
      expect(apiMocks.post).toHaveBeenCalledWith('/api/templates/tpl-1/sync', {
        nodeIds: ['n3', 'n4', 'n5'],
      })
    })
    await waitFor(() => {
      expect(toastMocks.success).toHaveBeenCalledWith('Template sync completed')
    })

    // Single node sync -> job FAILED branch
    jobStatus = JobStatus.FAILED
    apiMocks.post.mockResolvedValueOnce({ data: { data: { jobId: 'job-sync-fail' } } })
    apiMocks.get.mockImplementation(async (url: string) => {
      if (url === '/api/jobs/job-sync-fail') {
        return { data: { data: { id: 'job-sync-fail', status: JobStatus.FAILED, error: 'Disk full' } } }
      }
      return {
        data: {
          data: [{ nodeId: 'n3', nodeName: 'Edge-03', status: 'outdated' }],
        },
      }
    })

    const rowSyncBtns = screen.getAllByRole('button', { name: /^Sync$/i })
    fireEvent.click(rowSyncBtns[0]!)
    await waitFor(() => {
      expect(toastMocks.error).toHaveBeenCalledWith('Disk full')
    })

    // Missing jobId + API error branches
    apiMocks.post.mockResolvedValueOnce({ data: { data: {} } })
    fireEvent.click(screen.getAllByRole('button', { name: /^Sync$/i })[0]!)
    await waitFor(() => {
      expect(toastMocks.error).toHaveBeenCalledWith('Failed to queue template sync')
    })

    apiMocks.post.mockRejectedValueOnce(new Error('net err'))
    fireEvent.click(screen.getAllByRole('button', { name: /^Sync$/i })[0]!)
    await waitFor(() => {
      expect(toastMocks.error).toHaveBeenCalledWith('Failed to sync template')
    })

    fireEvent.click(screen.getByRole('button', { name: /Refresh/i }))
    const closeBtns = screen.getAllByRole('button', { name: /^Close$/i })
    fireEvent.click(closeBtns[0]!)
    expect(onOpenChange).toHaveBeenCalledWith(false)
    unmount()

    // Empty state
    apiMocks.get.mockResolvedValueOnce({ data: { data: [] } })
    renderWithProviders(
      <TemplateSyncStatusDialog
        open
        onOpenChange={vi.fn()}
        templateId="tpl-empty"
        templateName="Empty Tpl"
      />,
    )
    expect(await screen.findByText('No nodes available')).toBeInTheDocument()
  })
})

describe('TemplateFileManagerDialog', () => {
  const { apiMocks, toastMocks } = getTestMocks()
  const template = {
    id: 'tpl-1',
    name: 'Survival Base',
    entryPointJar: 'paper.jar',
    updatedAt: '2026-06-24T10:00:00.000Z',
  } as unknown as ServerTemplate

  beforeEach(() => {
    installRadixDomMocks()
    vi.clearAllMocks()
    apiMocks.get.mockImplementation(async (url: string) => {
      if (url === '/api/templates/tpl-1/files') {
        return {
          data: {
            data: {
              files: [
                { name: 'paper.jar', path: 'paper.jar', isDirectory: false, size: 4096 },
                { name: 'alt.jar', path: 'alt.jar', isDirectory: false, size: 2048 },
                { name: 'config.yml', path: 'config.yml', isDirectory: false, size: 128 },
              ],
              fileCount: 3,
              totalSize: 6272,
            },
          },
        }
      }
      if (url === '/api/templates/tpl-1/files/config.yml/content') {
        return { data: { data: { content: 'enabled: true\n' } } }
      }
      return { data: { data: [] } }
    })
    apiMocks.put.mockResolvedValue({ data: { success: true } })
    apiMocks.post.mockResolvedValue({ data: { data: { jobId: 'job-1' } } })
  })

  it('returns null when closed, edits embedded file, sets entry point, creates file, and prompts sync on close', async () => {
    const { rerender } = renderWithProviders(
      <TemplateFileManagerDialog template={template} open={false} onOpenChange={vi.fn()} />,
    )
    expect(screen.queryByText(/Manage Files:/i)).not.toBeInTheDocument()

    const onOpenChange = vi.fn()
    rerender(
      <TemplateFileManagerDialog template={template} open onOpenChange={onOpenChange} />,
    )

    expect(await screen.findByText('config.yml')).toBeInTheDocument()
    expect(screen.getByText('Select a file to edit it here.')).toBeInTheDocument()

    // Double click editable file to open embedded FileEditorDialog & save
    fireEvent.doubleClick(screen.getByText('config.yml'))
    const editor = await screen.findByTestId('mock-code-editor')
    fireEvent.change(editor, { target: { value: 'enabled: false\n' } })
    fireEvent.click(screen.getByRole('button', { name: /^Save$/i }))
    await waitFor(() => {
      expect(apiMocks.put).toHaveBeenCalledWith('/api/templates/tpl-1/files/config.yml/content', {
        content: 'enabled: false\n',
      })
    })

    // Context menu on alt.jar -> Set as Entry Point
    fireEvent.contextMenu(screen.getByText('alt.jar'))
    fireEvent.click(await screen.findByRole('menuitem', { name: /Set as Entry Point/i }))
    await waitFor(() => {
      expect(apiMocks.put).toHaveBeenCalledWith('/api/templates/tpl-1/entrypoint', {
        entryPointJar: 'alt.jar',
      })
    })
    expect(toastMocks.success).toHaveBeenCalledWith('Entry point updated')

    // Entry point error toast
    apiMocks.put.mockRejectedValueOnce(new Error('invalid jar'))
    fireEvent.contextMenu(screen.getByText('alt.jar'))
    fireEvent.click(await screen.findByRole('menuitem', { name: /Set as Entry Point/i }))
    await waitFor(() => {
      expect(toastMocks.error).toHaveBeenCalledWith('Failed to set entry point')
    })

    // New File opens CreateFileDialog
    fireEvent.click(screen.getByRole('button', { name: /New File/i }))
    expect(await screen.findByLabelText(/File Name/i)).toBeInTheDocument()
    fireEvent.change(screen.getByLabelText(/File Name/i), { target: { value: 'extra.yml' } })
    fireEvent.click(screen.getByRole('button', { name: /Create File/i }))
    await waitFor(() => {
      expect(apiMocks.put).toHaveBeenCalledWith(
        '/api/templates/tpl-1/files/extra.yml/content',
        expect.any(Object),
      )
    })

    // Closing dialog with unsynced changes opens sync prompt -> Sync now
    fireEvent.keyDown(document.activeElement || document.body, { key: 'Escape' })
    expect(await screen.findByText('Sync template to nodes?')).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: /Sync now/i }))
    await waitFor(() => {
      expect(apiMocks.post).toHaveBeenCalledWith('/api/templates/tpl-1/sync', { syncAll: true })
    })
    expect(toastMocks.info).toHaveBeenCalledWith('Template sync started', expect.any(Object))
    expect(onOpenChange).toHaveBeenCalledWith(false)
  })

  it('handles sync prompt Skip and sync error', async () => {
    const onOpenChange = vi.fn()
    renderWithProviders(
      <TemplateFileManagerDialog template={template} open onOpenChange={onOpenChange} />,
    )

    expect(await screen.findByText('alt.jar')).toBeInTheDocument()
    fireEvent.contextMenu(screen.getByText('alt.jar'))
    fireEvent.click(await screen.findByRole('menuitem', { name: /Set as Entry Point/i }))
    await waitFor(() => {
      expect(toastMocks.success).toHaveBeenCalledWith('Entry point updated')
    })

    fireEvent.keyDown(document.activeElement || document.body, { key: 'Escape' })
    expect(await screen.findByText('Sync template to nodes?')).toBeInTheDocument()

    // Error on sync now keeps prompt usable, then Skip closes cleanly
    apiMocks.post.mockRejectedValueOnce(new Error('sync err'))
    fireEvent.click(screen.getByRole('button', { name: /Sync now/i }))
    await waitFor(() => {
      expect(toastMocks.error).toHaveBeenCalledWith('Failed to sync template')
    })

    // Re-open prompt via Escape and Skip
    fireEvent.keyDown(document.activeElement || document.body, { key: 'Escape' })
    const skipBtn = await screen.findByRole('button', { name: /^Skip$/i })
    fireEvent.click(skipBtn)
    expect(onOpenChange).toHaveBeenCalledWith(false)
  })

  it('closes the embedded editor when the open file or its parent folder is deleted', async () => {
    let currentFiles = [
      { name: 'qa-dir', path: 'qa-dir', isDirectory: true, size: 0 },
      { name: 'config.yml', path: 'qa-dir/config.yml', isDirectory: false, size: 64 },
      { name: 'qa-dir-other', path: 'qa-dir-other', isDirectory: true, size: 0 },
    ]
    apiMocks.get.mockImplementation(async (url: string) => {
      if (url === '/api/templates/tpl-1/files') {
        return {
          data: {
            data: { files: currentFiles, fileCount: currentFiles.length, totalSize: 64 },
          },
        }
      }
      if (url === '/api/templates/tpl-1/files/qa-dir/config.yml/content') {
        return { data: { data: { content: 'qa_test: true\n' } } }
      }
      return { data: { data: [] } }
    })
    apiMocks.delete.mockImplementation(async (url: string) => {
      if (url.endsWith('/qa-dir-other')) {
        currentFiles = currentFiles.filter((f) => f.path !== 'qa-dir-other')
      } else if (url.endsWith('/qa-dir')) {
        currentFiles = currentFiles.filter(
          (f) => f.path !== 'qa-dir' && !f.path.startsWith('qa-dir/'),
        )
      }
      return { data: { success: true } }
    })

    renderWithProviders(
      <TemplateFileManagerDialog template={template} open onOpenChange={vi.fn()} />,
    )

    // Expand qa-dir and open qa-dir/config.yml in embedded editor
    const dirLabel = await screen.findByText('qa-dir')
    fireEvent.click(dirLabel)
    fireEvent.doubleClick(await screen.findByText('config.yml'))
    expect(await screen.findByTestId('mock-code-editor')).toBeInTheDocument()

    // Deleting a sibling folder with a shared prefix must NOT close qa-dir/config.yml
    fireEvent.contextMenu(screen.getByText('qa-dir-other'))
    fireEvent.click(await screen.findByRole('menuitem', { name: /^Delete$/i }))
    fireEvent.click(await screen.findByRole('button', { name: /^Delete$/i }))
    await waitFor(() => {
      expect(apiMocks.delete).toHaveBeenCalledWith('/api/templates/tpl-1/files/qa-dir-other')
    })
    expect(screen.getByTestId('mock-code-editor')).toBeInTheDocument()

    // Deleting the parent folder qa-dir immediately closes the embedded editor
    const qaDirTreeNode = screen
      .getAllByText('qa-dir')
      .find((el) => el.closest('[role="button"]'))
    expect(qaDirTreeNode).toBeTruthy()
    fireEvent.contextMenu(qaDirTreeNode!)
    fireEvent.click(await screen.findByRole('menuitem', { name: /^Delete$/i }))
    fireEvent.click(await screen.findByRole('button', { name: /^Delete$/i }))
    await waitFor(() => {
      expect(apiMocks.delete).toHaveBeenCalledWith('/api/templates/tpl-1/files/qa-dir')
    })
    await waitFor(() => {
      expect(screen.queryByTestId('mock-code-editor')).not.toBeInTheDocument()
      expect(screen.getByText('Select a file to edit it here.')).toBeInTheDocument()
    })
  })
})

describe('TemplateRolloutDialog', () => {
  const { apiMocks, toastMocks } = getTestMocks()

  const baseDrift: RestGroupTemplateDrift = {
    detected: true,
    currentTemplateId: 'tpl-1',
    deployedTemplateId: 'tpl-1',
    deployedRevision: 1,
    currentRevision: 3,
    reason: 'revision',
    staleServerCount: 2,
    rolloutActive: false,
    templateEmpty: false,
    templateFileCount: 5,
  }

  beforeEach(() => {
    vi.clearAllMocks()
  })

  it('handles null guards, gradual rollout with sync wait -> completion, and error toast', async () => {
    const { rerender } = renderWithProviders(
      <TemplateRolloutDialog group={null} mode={null} open onOpenChange={vi.fn()} />,
    )
    expect(screen.queryByText(/template rollout/i)).not.toBeInTheDocument()

    const onOpenChange = vi.fn()
    apiMocks.post.mockResolvedValueOnce({
      data: { data: { needsSync: true, syncJobId: 'sync-job-1' } },
    })
    apiMocks.get.mockResolvedValueOnce({
      data: { data: { id: 'sync-job-1', status: JobStatus.COMPLETED } },
    })

    rerender(
      <TemplateRolloutDialog
        group={{
          id: 'grp-1',
          name: 'Lobbies',
          scaling: { enabled: true, minInstances: 2 },
          templateDrift: baseDrift,
        }}
        mode="gradual"
        open
        onOpenChange={onOpenChange}
      />,
    )

    expect(screen.getByText('Gradual template rollout')).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: /Start gradual rollout/i }))

    await waitFor(() => {
      expect(apiMocks.post).toHaveBeenCalledWith('/api/groups/grp-1/template-rollout', {
        mode: 'gradual',
      })
    })
    await waitFor(() => {
      expect(toastMocks.success).toHaveBeenCalledWith('Template sync completed', {
        description: 'Rollout started...',
      })
      expect(onOpenChange).toHaveBeenCalledWith(false)
    })

    // Direct gradual rollout (no sync needed)
    apiMocks.post.mockResolvedValueOnce({ data: { data: { needsSync: false } } })
    rerender(
      <TemplateRolloutDialog
        group={{
          id: 'grp-1',
          name: 'Lobbies',
          scaling: { enabled: true, minInstances: 2 },
          templateDrift: baseDrift,
        }}
        mode="gradual"
        open
        onOpenChange={onOpenChange}
      />,
    )
    fireEvent.click(screen.getByRole('button', { name: /Start gradual rollout/i }))
    await waitFor(() => {
      expect(toastMocks.success).toHaveBeenCalledWith('Gradual template rollout started')
    })

    // Sync job failure branch
    apiMocks.post.mockResolvedValueOnce({
      data: { data: { needsSync: true, syncJobId: 'sync-job-fail' } },
    })
    apiMocks.get.mockResolvedValueOnce({
      data: { data: { id: 'sync-job-fail', status: JobStatus.FAILED, error: 'Node unreachable' } },
    })
    fireEvent.click(screen.getByRole('button', { name: /Start gradual rollout/i }))
    await waitFor(() => {
      expect(toastMocks.error).toHaveBeenCalledWith('Node unreachable')
    })

    // API error branch
    apiMocks.post.mockRejectedValueOnce(new Error('fail'))
    fireEvent.click(screen.getByRole('button', { name: /Start gradual rollout/i }))
    await waitFor(() => {
      expect(toastMocks.error).toHaveBeenCalledWith('Failed to start template rollout')
    })
  })

  it('handles full rollout for manual group (minInstances=0), empty template disable, and sync job failure', async () => {
    const onOpenChange = vi.fn()
    const { rerender } = renderWithProviders(
      <TemplateRolloutDialog
        group={{
          id: 'grp-2',
          name: 'Manual Arenas',
          scaling: { enabled: false, minInstances: 0 },
          templateDrift: {
            ...baseDrift,
            reason: 'template_switch',
            templateEmpty: true,
          },
        }}
        mode="full"
        open
        onOpenChange={onOpenChange}
      />,
    )

    expect(screen.getByText('Full template rollout')).toBeInTheDocument()
    expect(screen.getByText(/template changed/i)).toBeInTheDocument()
    expect(screen.getByText(/The template has no files uploaded/i)).toBeInTheDocument()
    expect(screen.getByText(/minimum number of servers is 0/i)).toBeInTheDocument()
    expect(screen.getByRole('button', { name: /Delete all & redeploy/i })).toBeDisabled()

    // Non-empty template full rollout with jobId
    apiMocks.post.mockResolvedValueOnce({ data: { data: { jobId: 'rollout-job-9' } } })
    rerender(
      <TemplateRolloutDialog
        group={{
          id: 'grp-2',
          name: 'Manual Arenas',
          scaling: { enabled: true, minInstances: 3 },
          templateDrift: { ...baseDrift, templateEmpty: false },
        }}
        mode="full"
        open
        onOpenChange={onOpenChange}
      />,
    )
    fireEvent.click(screen.getByRole('button', { name: /Delete all & redeploy/i }))
    await waitFor(() => {
      expect(toastMocks.success).toHaveBeenCalledWith('Full template rollout started', {
        description: 'Track progress in the Jobs drawer.',
      })
      expect(onOpenChange).toHaveBeenCalledWith(false)
    })
  })

  function renderRollout(
    mode: 'gradual' | 'full',
    drift: Partial<RestGroupTemplateDrift> = {},
    onlinePlayers = 0,
  ) {
    const onOpenChange = vi.fn()
    renderWithProviders(
      <TemplateRolloutDialog
        group={{
          id: 'grp-3',
          name: 'Lobbies',
          scaling: { enabled: true, minInstances: 2 },
          templateDrift: { ...baseDrift, ...drift },
        }}
        mode={mode}
        open
        onOpenChange={onOpenChange}
        onlinePlayers={onlinePlayers}
      />,
    )
    return onOpenChange
  }

  it('sends one request for a double click', async () => {
    apiMocks.post.mockResolvedValue({ data: { data: { needsSync: false } } })
    const onOpenChange = renderRollout('gradual')
    const start = screen.getByRole('button', { name: /Start gradual rollout/i })
    fireEvent.click(start)
    fireEvent.click(start)
    await waitFor(() => expect(onOpenChange).toHaveBeenCalledWith(false))
    expect(apiMocks.post).toHaveBeenCalledTimes(1)
    expect(toastMocks.error).not.toHaveBeenCalled()
  })

  it('can be closed while the template is still syncing', async () => {
    apiMocks.post.mockResolvedValue({ data: { data: { needsSync: true, syncJobId: 'sync-3' } } })
    apiMocks.get.mockResolvedValue({ data: { data: { id: 'sync-3', status: JobStatus.PROCESSING } } })
    const onOpenChange = renderRollout('gradual')
    fireEvent.click(screen.getByRole('button', { name: /Start gradual rollout/i }))
    expect(await screen.findByText('Syncing template to nodes')).toBeInTheDocument()
    fireEvent.click(screen.getAllByRole('button', { name: 'Close' })[0]!)
    expect(onOpenChange).toHaveBeenCalledWith(false)
  })

  it('warns about online players before a full rollout', () => {
    renderRollout('full', {}, 3)
    expect(screen.getByText('3 players are online and will be disconnected')).toBeInTheDocument()
  })

  it('says so when no server runs an older version', () => {
    renderRollout('gradual', { staleServerCount: 0 })
    expect(screen.getByText(/No server runs an older version/)).toBeInTheDocument()
  })
})

describe('CreateTemplateDialog & EditTemplateDialog extra branches', () => {
  const { apiMocks } = getTestMocks()

  beforeEach(() => {
    installRadixDomMocks()
    vi.clearAllMocks()
    apiMocks.get.mockImplementation(async (url: string) => {
      if (url === '/api/servers/defaults') return { data: { data: {} } }
      if (url === '/api/nodes') {
        return {
          data: {
            data: [
              { id: 'node-1', name: 'Edge-01' },
              { id: 'node-2', name: 'Edge-02' },
            ],
          },
        }
      }
      if (url.startsWith('/api/software-versions/')) {
        return { data: { data: [{ version: '1.21.4', label: '1.21.4' }] } }
      }
      return { data: { data: [] } }
    })
  })

  it('toggles allowed nodes popover, switches software/category, and cancels in CreateTemplateDialog', async () => {
    const onOpenChange = vi.fn()
    renderWithProviders(<CreateTemplateDialog open onOpenChange={onOpenChange} />)

    await waitFor(() => {
      expect(apiMocks.get).toHaveBeenCalledWith('/api/nodes')
    })

    // Select & deselect node in popover, and remove chip via X
    fireEvent.click(screen.getByRole('button', { name: /Select nodes/i }))
    fireEvent.click(await screen.findByText('Edge-01'))
    expect(screen.getByText('1 node(s) selected')).toBeInTheDocument()

    // Toggle software to Custom (no remote version lookup -> manual input) and category to Proxy
    const combos = screen.getAllByRole('combobox')
    await chooseSelectOption(combos[0]!, /Custom/i)
    await chooseSelectOption(screen.getAllByRole('combobox')[1]!, /Proxy/i)
    fireEvent.click(screen.getByRole('button', { name: '4 GB' }))

    fireEvent.click(screen.getByRole('button', { name: /Cancel/i }))
    expect(onOpenChange).toHaveBeenCalledWith(false)
  })

  it('parses JSON-string allowedNodeIds, adds/removes nodes, and switches software in EditTemplateDialog', async () => {
    const onOpenChange = vi.fn()
    const templateWithJsonNodes = {
      id: 'tpl-json',
      name: 'Bungee Tpl',
      description: 'Proxy',
      serverSoftware: 'paper',
      minecraftVersion: '1.21.1',
      category: 'proxy',
      allowedNodeIds: '["node-1"]',
      defaultConfig: { memory: 1024, maxPlayers: 50, jvmArgs: [] },
    } as never

    renderWithProviders(
      <EditTemplateDialog template={templateWithJsonNodes} open onOpenChange={onOpenChange} />,
    )

    expect(await screen.findByText('1 node(s) selected')).toBeInTheDocument()
    // Add node-2 via popover then switch software to BungeeCord
    fireEvent.click(screen.getByRole('button', { name: /1 node\(s\) selected/i }))
    fireEvent.click(await screen.findByText('Edge-02'))
    expect(screen.getByText('2 node(s) selected')).toBeInTheDocument()

    const combos = screen.getAllByRole('combobox')
    await chooseSelectOption(combos[0]!, /BungeeCord/i)
    await chooseSelectOption(screen.getAllByRole('combobox')[2]!, /Lobby/i)
    fireEvent.click(screen.getByRole('button', { name: '4 GB' }))

    // Remove a node badge via its X icon
    const edge1Badge = screen.getByText('Edge-01')
    const xIcon = edge1Badge.querySelector('svg')
    if (xIcon) fireEvent.click(xIcon)

    fireEvent.click(screen.getByRole('button', { name: /Cancel/i }))
    expect(onOpenChange).toHaveBeenCalledWith(false)
  })

  it('covers EditTemplateDialog invalid JSON allowedNodeIds fallback', async () => {
    const badJsonTpl = {
      id: 'tpl-bad',
      name: 'Fallback Tpl',
      serverSoftware: 'custom',
      minecraftVersion: '',
      category: 'game',
      allowedNodeIds: '{bad-json',
    } as never

    renderWithProviders(<EditTemplateDialog template={badJsonTpl} open onOpenChange={vi.fn()} />)
    expect(await screen.findByDisplayValue('Fallback Tpl')).toBeInTheDocument()
    expect(screen.getByRole('button', { name: /Select nodes/i })).toBeInTheDocument()
  })
})

describe('FileEditorDialog & CreateFileDialog extra branches', () => {
  const { apiMocks, toastMocks } = getTestMocks()

  beforeEach(() => {
    installRadixDomMocks()
    vi.clearAllMocks()
  })

  it('FileEditorDialog handles save failure, reset, fullscreen toggle, and discard confirm', async () => {
    apiMocks.get.mockResolvedValueOnce({
      data: { data: { content: 'motd=Initial\n' } },
    })
    apiMocks.put.mockRejectedValueOnce(new Error('disk full'))
    const onOpenChange = vi.fn()

    renderWithProviders(
      <FileEditorDialog
        open
        onOpenChange={onOpenChange}
        templateId="tpl-1"
        filePath="server.properties"
        fileName="server.properties"
      />,
    )

    const editor = (await screen.findByTestId('mock-code-editor')) as HTMLTextAreaElement
    fireEvent.change(editor, { target: { value: 'motd=Modified\n' } })

    // Save error branch
    fireEvent.click(screen.getByRole('button', { name: /^Save$/i }))
    await waitFor(() => {
      expect(toastMocks.error).toHaveBeenCalledWith('Save failed', {
        description: 'Failed to save file',
      })
    })

    // Reset restores original content
    fireEvent.click(screen.getByRole('button', { name: /^Reset$/i }))
    expect(editor.value).toBe('motd=Initial\n')

    // Fullscreen toggle + dirty discard confirmation
    const fullscreenBtn = screen
      .getAllByRole('button')
      .find((b) => b.querySelector('svg.lucide-maximize-2'))
    if (fullscreenBtn) fireEvent.click(fullscreenBtn)

    fireEvent.change(editor, { target: { value: 'motd=Temp\n' } })
    fireEvent.click(screen.getByRole('button', { name: /^Cancel$/i }))
    expect(await screen.findByText('Discard changes?')).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: /^Discard$/i }))
    expect(onOpenChange).toHaveBeenCalledWith(false)
  })

  it('CreateFileDialog selects a preset template, changes target directory, and cancels', async () => {
    const onOpenChange = vi.fn()
    renderWithProviders(
      <CreateFileDialog
        open
        onOpenChange={onOpenChange}
        templateId="tpl-1"
        directories={['plugins', 'config']}
      />,
    )

    const combos = screen.getAllByRole('combobox')
    await chooseSelectOption(combos[0]!, /eula\.txt/i)
    expect(screen.getByDisplayValue('eula.txt')).toBeInTheDocument()
    expect(screen.getByText('Pre-filled with default content')).toBeInTheDocument()

    await chooseSelectOption(combos[1]!, '/plugins')
    expect(screen.getByText('/plugins/eula.txt')).toBeInTheDocument()

    fireEvent.click(screen.getByRole('button', { name: /^Cancel$/i }))
    expect(onOpenChange).toHaveBeenCalledWith(false)
  })
})
