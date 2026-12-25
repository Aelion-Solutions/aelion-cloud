import { beforeEach, describe, expect, it, vi } from 'vitest'
import { fireEvent, screen, waitFor } from '@testing-library/react'
import { FileBrowser } from '@/components/file-browser/FileBrowser'
import { ServerFilesPanel } from '@/components/file-browser/server-files-panel'
import { NodeAuthDialog } from '@/components/dialogs/node-auth-dialog'
import { CreateNodeDialog } from '@/components/dialogs/create-node-dialog'
import { EditNodeDialog } from '@/components/dialogs/edit-node-dialog'
import { CreateGroupDialog } from '@/components/dialogs/create-group-dialog'
import { SnapshotsTab } from '@/app/(dashboard)/servers/[id]/_components/snapshots-tab'
import { MultiConsoleContent } from '@/app/(dashboard)/servers/multi-console/multi-console-content'
import type { FileBrowserEntry } from '@/components/file-browser/types'
import { renderWithProviders } from '../utils/render'
import { makeServer } from '../utils/fixtures'
import { getTestMocks } from '../vitest.mocks'
import {
  chooseSelectOption,
  installRadixDomMocks,
  makeDialogNode,
  makeFileAdapter,
} from '../w2-dialogs/helpers'

const multiConsoleMocks = vi.hoisted(() => ({
  sendConsoleCommand: vi.fn(),
  snapshotApi: {
    getSettings: vi.fn(),
    updateSettings: vi.fn(),
    getSnapshots: vi.fn(),
    createSnapshot: vi.fn(),
    deleteSnapshot: vi.fn(),
    getSnapshotStats: vi.fn(),
    restoreSnapshot: vi.fn(),
  },
}))

vi.mock('@/lib/api', async () => {
  const { getTestMocks: getMocks } = await import('../vitest.mocks')
  const { apiMocks } = getMocks()
  return {
    api: {
      get: apiMocks.get,
      post: apiMocks.post,
      put: apiMocks.put,
      delete: apiMocks.delete,
    },
    snapshotApi: multiConsoleMocks.snapshotApi,
    getApiErrorMessage: (_error: unknown, fallback: string) => fallback,
  }
})

vi.mock('@/components/code-editor', async () => {
  const React = await import('react')
  const MockCodeEditor = React.forwardRef(function MockCodeEditor(
    props: {
      value: string
      onChange?: (val: string) => void
      readOnly?: boolean
      onSave?: () => void
    },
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
        onKeyDown={(e) => {
          if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 's') {
            e.preventDefault()
            props.onSave?.()
          }
        }}
        onChange={(e) => props.onChange?.(e.target.value)}
      />
    )
  })
  return {
    CodeEditor: MockCodeEditor,
    getLanguageFromFilename: (name: string) => (name.endsWith('.properties') ? 'properties' : 'yaml'),
  }
})

vi.mock('@/lib/rpc', async (importOriginal) => {
  const actual = await importOriginal<typeof import('@/lib/rpc')>()
  return {
    ...actual,
    usePanelSubscription: vi.fn(),
    useConsoleStream: () => ({ status: 'connected' as const, reconnect: vi.fn() }),
    sendConsoleCommand: (...args: unknown[]) => multiConsoleMocks.sendConsoleCommand(...args),
  }
})

describe('Destructive confirmation & error safety (FileBrowser, NodeAuthDialog)', () => {
  const { apiMocks, toastMocks } = getTestMocks()

  beforeEach(() => {
    installRadixDomMocks()
    vi.clearAllMocks()
  })

  it('gates FileBrowser multi-select Delete (N) behind AlertDialog and handles partial failure cleanly', async () => {
    const entries: FileBrowserEntry[] = [
      { name: 'a.txt', path: 'a.txt', isDirectory: false, size: 10 },
      { name: 'b.txt', path: 'b.txt', isDirectory: false, size: 20 },
    ]
    const adapter = makeFileAdapter(entries)

    renderWithProviders(<FileBrowser adapter={adapter} queryKey={['dx-w1-fb-bulk']} />)
    expect(await screen.findByText('a.txt')).toBeInTheDocument()

    // Enter multi-select mode and select both files
    fireEvent.click(screen.getByRole('button', { name: /^Select$/i }))
    const checkboxes = screen.getAllByRole('checkbox')
    fireEvent.click(checkboxes[0]!)
    fireEvent.click(checkboxes[1]!)

    // Clicking Delete (2) opens confirmation dialog and does NOT delete yet
    fireEvent.click(screen.getByRole('button', { name: /Delete \(2\)/i }))
    expect(await screen.findByText('Delete 2 items?')).toBeInTheDocument()
    expect(adapter.delete).not.toHaveBeenCalled()

    // Cancel aborts deletion
    fireEvent.click(screen.getByRole('button', { name: /^Cancel$/i }))
    expect(adapter.delete).not.toHaveBeenCalled()

    // Reopen and confirm with partial failure (a.txt succeeds, b.txt rejects)
    vi.mocked(adapter.delete)
      .mockResolvedValueOnce(undefined)
      .mockRejectedValueOnce(new Error('Permission denied'))

    fireEvent.click(screen.getByRole('button', { name: /Delete \(2\)/i }))
    expect(await screen.findByText('Delete 2 items?')).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: /Delete 2 items/i }))

    await waitFor(() => {
      expect(adapter.delete).toHaveBeenCalledTimes(2)
      expect(toastMocks.error).toHaveBeenCalledWith(expect.stringContaining('failed to delete 1'))
    })

    // Remaining failed item -> confirm full failure toast
    vi.mocked(adapter.delete).mockRejectedValueOnce(new Error('Locked'))
    fireEvent.click(screen.getByRole('button', { name: /Delete \(1\)/i }))
    fireEvent.click(await screen.findByRole('button', { name: /Delete 1 item/i }))
    await waitFor(() => {
      expect(toastMocks.error).toHaveBeenCalledWith('Failed to delete b.txt')
    })
  })

  it('shows overflow summary for >5 items in bulk delete and succeeds when all deletes resolve', async () => {
    const sixFiles: FileBrowserEntry[] = Array.from({ length: 6 }, (_, i) => ({
      name: `file-${i + 1}.txt`,
      path: `file-${i + 1}.txt`,
      isDirectory: false,
      size: 16,
    }))
    const adapter = makeFileAdapter(sixFiles)

    renderWithProviders(<FileBrowser adapter={adapter} queryKey={['dx-w1-fb-bulk-6']} />)
    expect(await screen.findByText('file-1.txt')).toBeInTheDocument()

    fireEvent.click(screen.getByRole('button', { name: /^Select$/i }))
    for (const cb of screen.getAllByRole('checkbox')) {
      fireEvent.click(cb)
    }

    fireEvent.click(screen.getByRole('button', { name: /Delete \(6\)/i }))
    expect(await screen.findByText('Delete 6 items?')).toBeInTheDocument()
    expect(screen.getByText('and 1 more…')).toBeInTheDocument()

    fireEvent.click(screen.getByRole('button', { name: /Delete 6 items/i }))
    await waitFor(() => {
      expect(adapter.delete).toHaveBeenCalledTimes(6)
      expect(toastMocks.success).toHaveBeenCalledWith('Deleted 6 items')
    })
  })

  it('renders an actionable Retry state when FileBrowser list query fails', async () => {
    const adapter = makeFileAdapter([])
    vi.mocked(adapter.list).mockRejectedValueOnce(new Error('Daemon unreachable'))

    renderWithProviders(<FileBrowser adapter={adapter} queryKey={['dx-w1-fb-err']} />)
    expect(await screen.findByText('Failed to load files')).toBeInTheDocument()
    expect(screen.queryByText('No files yet')).not.toBeInTheDocument()

    vi.mocked(adapter.list).mockResolvedValueOnce({ files: [], fileCount: 0, totalSize: 0 })
    fireEvent.click(screen.getByRole('button', { name: /^Retry$/i }))
    expect(await screen.findByText('No files yet')).toBeInTheDocument()
  })

  it('gates NodeAuthDialog Revoke Registration behind AlertDialog confirmation', async () => {
    apiMocks.get.mockResolvedValue({
      data: {
        data: {
          nodeId: 'node-1',
          nodeName: 'Edge-01',
          isRegistered: true,
          keyFingerprint: 'sha256:abcdef0123456789',
          keyCreatedAt: '2026-01-01T00:00:00.000Z',
          keyRotationDue: null,
          keyRotationOverdue: false,
          lastAuthAt: null,
          authFailures: 0,
          isLocked: false,
          lockedUntil: null,
          hasPendingToken: false,
          tokenExpiresAt: null,
        },
      },
    })
    apiMocks.post.mockResolvedValueOnce({ data: { success: true } })

    renderWithProviders(
      <NodeAuthDialog
        node={{ id: 'node-1', name: 'Edge-01', hostname: 'node-01.example.com' }}
        open
        onOpenChange={vi.fn()}
      />,
    )

    fireEvent.click(await screen.findByRole('button', { name: /Revoke Registration/i }))
    expect(await screen.findByText('Revoke node registration?')).toBeInTheDocument()
    expect(apiMocks.post).not.toHaveBeenCalled()

    // Cancel keeps node registered
    fireEvent.click(screen.getByRole('button', { name: /^Cancel$/i }))
    expect(apiMocks.post).not.toHaveBeenCalled()

    // Confirm triggers POST /api/nodes/node-1/revoke
    fireEvent.click(screen.getByRole('button', { name: /Revoke Registration/i }))
    fireEvent.click(await screen.findByRole('button', { name: /Confirm Revoke/i }))
    await waitFor(() => {
      expect(apiMocks.post).toHaveBeenCalledWith('/api/nodes/node-1/revoke')
    })
  })
})

describe('Node & Group dialog workflow hardening', () => {
  const { apiMocks, toastMocks } = getTestMocks()

  beforeEach(() => {
    installRadixDomMocks()
    vi.clearAllMocks()
  })

  it('prevents CreateNodeDialog Step 2 Back from creating duplicate nodes and prevents NaN inputs', async () => {
    apiMocks.post
      .mockResolvedValueOnce({
        data: { data: { id: 'node-42', name: 'Edge-01', hostname: 'node-01.example.com' } },
      })
      .mockResolvedValueOnce({
        data: { data: { token: 'reg-tok-1', expiresAt: '2026-12-26T00:00:00.000Z' } },
      })
    apiMocks.put.mockResolvedValueOnce({ data: { success: true } })

    renderWithProviders(<CreateNodeDialog open onOpenChange={vi.fn()} />)

    fireEvent.change(screen.getByLabelText(/Node Name/i), { target: { value: 'Edge-01' } })
    fireEvent.change(screen.getByLabelText(/Hostname \/ IP/i), {
      target: { value: 'node-01.example.com' },
    })
    // Clearing numeric inputs falls back cleanly instead of producing NaN
    fireEvent.change(screen.getByLabelText(/Memory \(MB\)/i), { target: { value: '' } })
    fireEvent.change(screen.getByLabelText(/Disk \(MB\)/i), { target: { value: '' } })
    expect(screen.getByLabelText(/Memory \(MB\)/i)).toHaveValue(512)
    expect(screen.getByLabelText(/Disk \(MB\)/i)).toHaveValue(1024)

    fireEvent.click(screen.getByRole('button', { name: /Create & Continue/i }))
    expect(await screen.findByText(/This token can only be used once/i)).toBeInTheDocument()

    // Going Back and submitting again updates via PUT instead of creating a duplicate POST
    fireEvent.click(screen.getByRole('button', { name: /Back/i }))
    fireEvent.change(screen.getByLabelText(/Node Name/i), { target: { value: 'Edge-01-Renamed' } })
    fireEvent.click(screen.getByRole('button', { name: /Save & Continue/i }))

    await waitFor(() => {
      expect(apiMocks.put).toHaveBeenCalledWith(
        '/api/nodes/node-42',
        expect.objectContaining({ name: 'Edge-01-Renamed' }),
      )
    })
    expect(apiMocks.post.mock.calls.filter(([url]) => url === '/api/nodes')).toHaveLength(1)
    expect(toastMocks.success).toHaveBeenCalledWith('Node details updated')

    // Going Back again and hitting a PUT error shows error toast
    apiMocks.put.mockRejectedValueOnce(new Error('update failed'))
    fireEvent.click(screen.getByRole('button', { name: /Back/i }))
    fireEvent.click(screen.getByRole('button', { name: /Save & Continue/i }))
    await waitFor(() => {
      expect(toastMocks.error).toHaveBeenCalledWith('Failed to update node')
    })
  })

  it('prevents NaN when clearing numeric fields in EditNodeDialog', () => {
    renderWithProviders(<EditNodeDialog node={makeDialogNode()} open onOpenChange={vi.fn()} />)
    fireEvent.change(screen.getByLabelText(/Memory \(MB\)/i), { target: { value: '' } })
    fireEvent.change(screen.getByLabelText(/Disk \(MB\)/i), { target: { value: '' } })
    expect(screen.getByLabelText(/Memory \(MB\)/i)).toHaveValue(512)
    expect(screen.getByLabelText(/Disk \(MB\)/i)).toHaveValue(1024)
  })

  it('validates CreateGroupDialog min<=max, scaleDown<scaleUp, NaN fallback, and empty-template CTA', async () => {
    // 1. Empty templates list displays helpful CTA link to /templates
    apiMocks.get.mockResolvedValue({ data: { data: [] } })
    const { unmount } = renderWithProviders(<CreateGroupDialog open onOpenChange={vi.fn()} />)
    const createLink = await screen.findByRole('link', { name: /Create a template first/i })
    expect(createLink).toHaveAttribute('href', '/templates')
    unmount()

    // 2. Scaling cross-field validation & NaN guards
    apiMocks.get.mockImplementation(async (url: string) => {
      if (url === '/api/templates') {
        return { data: { data: [{ id: 'tpl-1', name: 'Paper Lobby' }] } }
      }
      return { data: { data: [] } }
    })

    renderWithProviders(<CreateGroupDialog open onOpenChange={vi.fn()} />)
    await waitFor(() => expect(apiMocks.get).toHaveBeenCalledWith('/api/templates'))

    await chooseSelectOption(screen.getAllByRole('combobox')[1]!, 'Paper Lobby')
    fireEvent.click(screen.getByLabelText(/Scaling off/i))

    const minInput = screen.getByLabelText(/Min Instances/i)
    const maxInput = screen.getByLabelText(/Max Instances/i)
    const upInput = screen.getByLabelText(/Scale Up Threshold/i)
    const downInput = screen.getByLabelText(/Scale Down Threshold/i)

    // Clearing numeric inputs falls back cleanly without NaN
    fireEvent.change(minInput, { target: { value: '' } })
    fireEvent.change(maxInput, { target: { value: '' } })
    expect(minInput).toHaveValue(0)
    expect(maxInput).toHaveValue(1)

    // min > max shows alert and disables submit
    fireEvent.change(minInput, { target: { value: '8' } })
    fireEvent.change(maxInput, { target: { value: '3' } })
    expect(screen.getByText(/Min instances cannot exceed max instances/i)).toBeInTheDocument()
    expect(screen.getByRole('button', { name: /Create Group/i })).toBeDisabled()

    // scaleDown >= scaleUp shows alert
    fireEvent.change(minInput, { target: { value: '1' } })
    fireEvent.change(upInput, { target: { value: '40' } })
    fireEvent.change(downInput, { target: { value: '50' } })
    expect(
      screen.getByText(/Scale down threshold must be lower than scale up threshold/i),
    ).toBeInTheDocument()
    expect(screen.getByRole('button', { name: /Create Group/i })).toBeDisabled()

    // Fixing both re-enables submit, and clearing remaining numeric fields uses safe fallbacks
    fireEvent.change(downInput, { target: { value: '20' } })
    fireEvent.change(screen.getByLabelText(/Min Servers With Players/i), { target: { value: '' } })
    fireEvent.change(screen.getByLabelText(/Evaluation Period/i), { target: { value: '' } })
    fireEvent.change(screen.getByLabelText(/Cooldown Period/i), { target: { value: '' } })
    fireEvent.change(screen.getByLabelText(/Scale Up By/i), { target: { value: '' } })
    fireEvent.change(screen.getByLabelText(/Scale Down By/i), { target: { value: '' } })
    expect(screen.getByLabelText(/Min Servers With Players/i)).toHaveValue(0)
    expect(screen.getByLabelText(/Evaluation Period/i)).toHaveValue(30)
    expect(screen.getByLabelText(/Cooldown Period/i)).toHaveValue(30)
    expect(screen.getByLabelText(/Scale Up By/i)).toHaveValue(1)
    expect(screen.getByLabelText(/Scale Down By/i)).toHaveValue(1)
    expect(screen.getByRole('button', { name: /Create Group/i })).not.toBeDisabled()
  })
})

describe('MultiConsole focused target, ServerFilesPanel unsaved/binary, and SnapshotsTab UX', () => {
  const { apiMocks, navigationMocks, toastMocks } = getTestMocks()

  beforeEach(() => {
    installRadixDomMocks()
    vi.clearAllMocks()
    multiConsoleMocks.sendConsoleCommand.mockResolvedValue(undefined)
  })

  it('sends commands ONLY to the focused server unless explicit Broadcast mode is enabled', async () => {
    navigationMocks.searchParams = new URLSearchParams('ids=srv-1,srv-3')
    apiMocks.get.mockResolvedValue({
      data: {
        data: [
          makeServer({ id: 'srv-1', name: 'Lobby', status: 'running', managementType: 'standalone' }),
          makeServer({ id: 'srv-3', name: 'Skyblock', status: 'running', managementType: 'group' }),
        ],
      },
    })

    renderWithProviders(<MultiConsoleContent />)
    fireEvent.click(await screen.findByRole('button', { name: /Skyblock/i }))
    expect(await screen.findByText(/Focused: Skyblock/i)).toBeInTheDocument()

    // Default in focused view: sends ONLY to Skyblock (srv-3), NOT Lobby (srv-1)
    fireEvent.change(screen.getByLabelText('Console command'), { target: { value: 'save-all' } })
    fireEvent.click(screen.getByRole('button', { name: 'Send command' }))
    await waitFor(() => {
      expect(multiConsoleMocks.sendConsoleCommand).toHaveBeenCalledTimes(1)
      expect(multiConsoleMocks.sendConsoleCommand).toHaveBeenCalledWith('srv-3', 'save-all')
    })

    // Explicitly toggling Broadcast all sends to both running servers
    multiConsoleMocks.sendConsoleCommand.mockClear()
    fireEvent.click(screen.getByRole('button', { name: /Broadcast all \(2\)/i }))
    fireEvent.change(screen.getByLabelText('Console command'), { target: { value: 'say maintenance' } })
    fireEvent.click(screen.getByRole('button', { name: 'Send command' }))

    await waitFor(() => {
      expect(multiConsoleMocks.sendConsoleCommand).toHaveBeenCalledTimes(2)
      expect(multiConsoleMocks.sendConsoleCommand).toHaveBeenCalledWith('srv-1', 'say maintenance')
      expect(multiConsoleMocks.sendConsoleCommand).toHaveBeenCalledWith('srv-3', 'say maintenance')
    })

    // Switching back to Focused single target + handling command failure on focused server
    multiConsoleMocks.sendConsoleCommand.mockRejectedValueOnce(new Error('offline'))
    fireEvent.click(screen.getByRole('button', { name: /Focused \(Skyblock\)/i }))
    fireEvent.change(screen.getByLabelText('Console command'), { target: { value: 'stop' } })
    fireEvent.click(screen.getByRole('button', { name: 'Send command' }))
    await waitFor(() => {
      expect(toastMocks.error).toHaveBeenCalledWith('Command failed on focused server')
    })

    // Clicking Merged returns to broadcast merged view
    fireEvent.click(screen.getByRole('button', { name: /^Merged$/i }))
    expect(screen.getByText('Merged console feed')).toBeInTheDocument()
  })

  it('disables command input when focused on a stopped server in MultiConsole', async () => {
    navigationMocks.searchParams = new URLSearchParams('ids=srv-1,srv-2')
    apiMocks.get.mockResolvedValue({
      data: {
        data: [
          makeServer({ id: 'srv-1', name: 'Lobby', status: 'running', managementType: 'standalone' }),
          makeServer({ id: 'srv-2', name: 'Survival', status: 'stopped', managementType: 'standalone' }),
        ],
      },
    })

    renderWithProviders(<MultiConsoleContent />)
    fireEvent.click(await screen.findByRole('button', { name: /Survival/i }))
    expect(screen.getByPlaceholderText('Survival is not running')).toBeDisabled()
  })

  it('guards unsaved edits in ServerFilesPanel on Close and renders binary files cleanly without raw base64', async () => {
    apiMocks.get.mockImplementation(async (url: string, cfg?: { params?: { path?: string } }) => {
      if (url === '/api/servers/srv-1/files' && cfg?.params?.path === '') {
        return {
          data: {
            data: [
              { name: 'server.properties', path: 'server.properties', type: 'file', size: 120 },
              { name: 'binary.txt', path: 'binary.txt', type: 'file', size: 2048 },
            ],
          },
        }
      }
      if (url === '/api/servers/srv-1/files/content') {
        if (cfg?.params?.path === 'binary.txt') {
          return { data: { data: { path: 'binary.txt', content: 'iVBORw0KGgo=', encoding: 'base64' } } }
        }
        return { data: { data: { path: 'server.properties', content: 'motd=Old', encoding: 'utf-8' } } }
      }
      return { data: { data: [] } }
    })

    renderWithProviders(<ServerFilesPanel serverId="srv-1" canMutate isGroupManaged={false} />)
    expect(await screen.findByText('server.properties')).toBeInTheDocument()

    // Edit text file in unified Monaco FileEditorDialog -> dirty -> Cancel prompts discard confirmation
    fireEvent.doubleClick(screen.getByText('server.properties'))
    const textarea = await screen.findByDisplayValue('motd=Old')
    fireEvent.change(textarea, { target: { value: 'motd=Edited' } })
    expect(screen.getByText('Unsaved')).toBeInTheDocument()

    fireEvent.click(screen.getByRole('button', { name: /^Cancel$/i }))
    expect(await screen.findByText('Discard changes?')).toBeInTheDocument()

    // Keep editing retains content, and Ctrl+S saves cleanly
    fireEvent.click(screen.getByRole('button', { name: /Keep Editing/i }))
    const keptTextarea = screen.getByDisplayValue('motd=Edited')
    apiMocks.put.mockResolvedValueOnce({ data: { success: true } })
    fireEvent.keyDown(keptTextarea, { key: 's', ctrlKey: true })
    await waitFor(() => {
      expect(toastMocks.success).toHaveBeenCalledWith('File saved')
    })

    // Close clean dialog, reopen, edit again, and Discard closes editor
    fireEvent.click(screen.getByRole('button', { name: /^Close$/i }))
    fireEvent.doubleClick(screen.getByText('server.properties'))
    fireEvent.change(await screen.findByDisplayValue('motd=Old'), { target: { value: 'motd=Discard' } })
    fireEvent.click(screen.getByRole('button', { name: /^Cancel$/i }))
    fireEvent.click(await screen.findByRole('button', { name: /^Discard$/i }))
    expect(screen.queryByDisplayValue('motd=Discard')).not.toBeInTheDocument()

    // Binary file renders notice card with Download button instead of raw base64 text
    fireEvent.doubleClick(screen.getByText('binary.txt'))
    expect(await screen.findByText(/Binary file cannot be edited as text/i)).toBeInTheDocument()
    expect(screen.queryByDisplayValue('iVBORw0KGgo=')).not.toBeInTheDocument()
    const downloadBtn = screen.getByRole('button', { name: /Download file/i })
    expect(downloadBtn).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: /^Save$/i })).not.toBeInTheDocument()

    apiMocks.get.mockRejectedValueOnce(new Error('download boom'))
    fireEvent.click(downloadBtn)
    await waitFor(() => {
      expect(toastMocks.error).toHaveBeenCalledWith('Download failed')
    })
  })

  it('uses RotateCcw restore icon, formats missing dates safely, and renders Retry on snapshot fetch error', async () => {
    multiConsoleMocks.snapshotApi.getSnapshots.mockResolvedValueOnce({
      data: {
        data: [
          {
            id: 'snap-1',
            timestamp: '',
            size: 1024,
            status: 'completed',
          },
        ],
      },
    })
    multiConsoleMocks.snapshotApi.getSettings.mockResolvedValue({
      data: { data: { scheduleEnabled: false, intervalMinutes: 60 } },
    })
    multiConsoleMocks.snapshotApi.getSnapshotStats.mockResolvedValue({
      data: { data: { totalSize: 1024, lastBackup: null } },
    })

    const { unmount } = renderWithProviders(<SnapshotsTab serverId="srv-1" />)
    const restoreBtn = await screen.findByRole('button', { name: /Restore snapshot/i })
    expect(restoreBtn.querySelector('svg.lucide-rotate-ccw')).not.toBeNull()
    expect(restoreBtn.querySelector('svg.lucide-download')).toBeNull()
    expect(screen.getByText('Unknown')).toBeInTheDocument()
    expect(screen.queryByText('Invalid Date')).not.toBeInTheDocument()
    unmount()

    // Error state shows Retry instead of "No snapshots yet", and Retry loads empty state with Create CTA
    multiConsoleMocks.snapshotApi.getSnapshots
      .mockRejectedValueOnce(new Error('Storage offline'))
      .mockResolvedValueOnce({ data: { data: [] } })
    renderWithProviders(<SnapshotsTab serverId="srv-err" />)
    expect(await screen.findByText('Failed to load snapshots')).toBeInTheDocument()
    expect(screen.queryByText('No snapshots yet')).not.toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: /^Retry$/i }))
    expect(await screen.findByText('No snapshots yet')).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: /Create Snapshot/i }))
    expect(await screen.findByRole('dialog')).toBeInTheDocument()
    expect(toastMocks.error).not.toHaveBeenCalled()
  })
})
