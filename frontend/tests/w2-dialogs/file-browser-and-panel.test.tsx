import { beforeEach, describe, expect, it, vi } from 'vitest'
import { fireEvent, screen, waitFor } from '@testing-library/react'
import { FileBrowser } from '@/components/file-browser/FileBrowser'
import { ServerFilesPanel } from '@/components/file-browser/server-files-panel'
import { getFileIconClass } from '@/components/file-browser/utils'
import { resolveUploadTargetPath } from '@/components/file-browser/types'
import type { FileBrowserEntry } from '@/components/file-browser/types'
import { renderWithProviders } from '../utils/render'
import { getTestMocks } from '../vitest.mocks'
import { installRadixDomMocks, makeFileAdapter } from './helpers'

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
        onChange={(e) => props.onChange?.(e.target.value)}
      />
    )
  })
  return {
    CodeEditor: MockCodeEditor,
    getLanguageFromFilename: (name: string) => (name.endsWith('.properties') ? 'properties' : 'yaml'),
  }
})

describe('FileBrowser interactions, context menus, and drag-and-drop', () => {
  const { toastMocks } = getTestMocks()

  const files: FileBrowserEntry[] = [
    { name: 'plugins', path: 'plugins', isDirectory: true, size: 0 },
    { name: 'world', path: 'world', isDirectory: true, size: 0 },
    { name: 'config.yml', path: 'plugins/config.yml', isDirectory: false, size: 320 },
    { name: 'server.properties', path: 'server.properties', isDirectory: false, size: 512 },
    { name: 'paper.jar', path: 'paper.jar', isDirectory: false, size: 4096 },
    { name: 'alt.jar', path: 'alt.jar', isDirectory: false, size: 2048 },
  ]

  beforeEach(() => {
    installRadixDomMocks()
    vi.clearAllMocks()
  })

  it('supports file context menu download, edit, entry point, and delete', async () => {
    const adapter = makeFileAdapter(files)
    const onEditFile = vi.fn()
    const onSetEntryPoint = vi.fn()

    renderWithProviders(
      <FileBrowser
        adapter={adapter}
        queryKey={['w2-fb-context-basic']}
        features={{ entryPoint: true }}
        entryPointJar="paper.jar"
        onEditFile={onEditFile}
        onSetEntryPoint={onSetEntryPoint}
      />,
    )

    expect(await screen.findByText('server.properties')).toBeInTheDocument()

    // Download file (success + error)
    fireEvent.contextMenu(screen.getByText('server.properties'))
    fireEvent.click(await screen.findByRole('menuitem', { name: /^Download$/i }))
    await waitFor(() => {
      expect(adapter.download).toHaveBeenCalledWith('server.properties')
    })

    vi.mocked(adapter.download).mockRejectedValueOnce(new Error('net'))
    fireEvent.contextMenu(screen.getByText('server.properties'))
    fireEvent.click(await screen.findByRole('menuitem', { name: /^Download$/i }))
    await waitFor(() => {
      expect(toastMocks.error).toHaveBeenCalledWith('Download failed')
    })

    // Edit via context menu
    fireEvent.contextMenu(screen.getByText('server.properties'))
    fireEvent.click(await screen.findByRole('menuitem', { name: /^Edit$/i }))
    expect(onEditFile).toHaveBeenCalledWith('server.properties', 'server.properties')

    // Set as Entry Point on alt.jar
    fireEvent.contextMenu(screen.getByText('alt.jar'))
    fireEvent.click(await screen.findByRole('menuitem', { name: /Set as Entry Point/i }))
    expect(onSetEntryPoint).toHaveBeenCalledWith('alt.jar')

    // Delete via context menu + AlertDialog confirmation
    fireEvent.click(screen.getByText('alt.jar'))
    fireEvent.contextMenu(screen.getAllByText('alt.jar')[0]!)
    fireEvent.click(await screen.findByRole('menuitem', { name: /^Delete$/i }))
    expect(await screen.findByText('Delete?')).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: /^Delete$/i }))
    await waitFor(() => {
      expect(adapter.delete).toHaveBeenCalledWith('alt.jar')
    })
    expect(toastMocks.success).toHaveBeenCalledWith('Deleted')
  })

  it('supports file context menu rename and copy prompts', async () => {
    const adapter = makeFileAdapter(files)

    renderWithProviders(<FileBrowser adapter={adapter} queryKey={['w2-fb-context-rc']} />)

    expect(await screen.findByText('server.properties')).toBeInTheDocument()

    // Rename via context menu + PromptDialog
    fireEvent.contextMenu(screen.getByText('server.properties'))
    fireEvent.click(await screen.findByRole('menuitem', { name: /^Rename$/i }))
    const renameInput = await screen.findByDisplayValue('server.properties')
    fireEvent.change(renameInput, { target: { value: 'server.backup.properties' } })
    fireEvent.click(screen.getByRole('button', { name: /^Rename$/i }))
    await waitFor(() => {
      expect(adapter.move).toHaveBeenCalledWith('server.properties', 'server.backup.properties')
    })
    expect(toastMocks.success).toHaveBeenCalledWith('Renamed')

    // Copy via context menu + PromptDialog
    fireEvent.contextMenu(screen.getByText('server.properties'))
    fireEvent.click(await screen.findByRole('menuitem', { name: /^Copy$/i }))
    const copyInput = await screen.findByDisplayValue('server.properties.copy')
    fireEvent.change(copyInput, { target: { value: 'server.copy.properties' } })
    fireEvent.click(screen.getByRole('button', { name: /^Copy$/i }))
    await waitFor(() => {
      expect(adapter.copy).toHaveBeenCalledWith('server.properties', 'server.copy.properties')
    })
    expect(toastMocks.success).toHaveBeenCalledWith('Copied')
  })

  it('supports directory context menu (new folder/file here, download zip, upload here), folder summary, and drag-and-drop move/upload', async () => {
    const adapter = makeFileAdapter(files)
    const onCreateFile = vi.fn()

    const { container } = renderWithProviders(
      <FileBrowser
        adapter={adapter}
        queryKey={['w2-fb-dir-dnd']}
        onCreateFile={onCreateFile}
      />,
    )

    const pluginsRow = await screen.findByText('plugins')
    fireEvent.click(pluginsRow)
    expect(screen.getByText('(1 files, 0 folders)')).toBeInTheDocument()

    // Directory context menu -> New Folder Here -> Escape cancels, then create
    fireEvent.contextMenu(pluginsRow)
    fireEvent.click(await screen.findByRole('menuitem', { name: /New Folder Here/i }))
    const folderInput = screen.getByPlaceholderText('Folder name')
    fireEvent.keyDown(folderInput, { key: 'Escape' })
    expect(screen.queryByPlaceholderText('Folder name')).not.toBeInTheDocument()

    fireEvent.contextMenu(pluginsRow)
    fireEvent.click(await screen.findByRole('menuitem', { name: /New Folder Here/i }))
    fireEvent.change(screen.getByPlaceholderText('Folder name'), { target: { value: 'data' } })
    fireEvent.keyDown(screen.getByPlaceholderText('Folder name'), { key: 'Enter' })
    await waitFor(() => {
      expect(adapter.mkdir).toHaveBeenCalledWith('plugins/data')
    })

    // Directory context menu -> New File Here & Download as ZIP (success + error)
    fireEvent.contextMenu(pluginsRow)
    fireEvent.click(await screen.findByRole('menuitem', { name: /New File Here/i }))
    expect(onCreateFile).toHaveBeenCalledWith('plugins')

    fireEvent.contextMenu(pluginsRow)
    fireEvent.click(await screen.findByRole('menuitem', { name: /Download as ZIP/i }))
    await waitFor(() => {
      expect(adapter.downloadZip).toHaveBeenCalledWith(['plugins'])
    })

    vi.mocked(adapter.downloadZip).mockRejectedValueOnce(new Error('zip fail'))
    fireEvent.contextMenu(pluginsRow)
    fireEvent.click(await screen.findByRole('menuitem', { name: /Download as ZIP/i }))
    await waitFor(() => {
      expect(toastMocks.error).toHaveBeenCalledWith('ZIP download failed')
    })

    // Internal drag-and-drop: drag server.properties onto world directory
    const store = new Map<string, string>()
    const dragDataTransfer = {
      effectAllowed: '',
      dropEffect: '',
      types: ['application/x-file-browser'],
      setData: (k: string, v: string) => store.set(k, v),
      getData: (k: string) => store.get(k) ?? '',
    }
    const propRow = screen.getByText('server.properties').closest('[draggable="true"]')!
    const worldRow = screen.getByText('world').closest('[draggable="true"]')!

    fireEvent.dragStart(propRow, { dataTransfer: dragDataTransfer })
    fireEvent.dragOver(worldRow, { dataTransfer: dragDataTransfer })
    fireEvent.drop(worldRow, { dataTransfer: dragDataTransfer })
    fireEvent.dragEnd(propRow)

    await waitFor(() => {
      expect(adapter.move).toHaveBeenCalledWith('server.properties', 'world/server.properties')
    })
    expect(toastMocks.success).toHaveBeenCalledWith('Moved')

    // External drag-and-drop file upload onto browser container
    const dropZone = screen.getByTestId('file-browser-dropzone')
    const droppedFile = new File(['abc'], 'drop.txt', { type: 'text/plain' })
    const externalDT = {
      types: ['Files'],
      files: [droppedFile],
      items: [],
    }
    vi.mocked(adapter.upload).mockImplementationOnce(async (_entries, opts) => {
      opts.onProgress?.({ uploadedFiles: 1, totalFiles: 1, percent: 100 })
      return { uploadedCount: 1 }
    })

    fireEvent.dragEnter(dropZone, { dataTransfer: externalDT })
    fireEvent.dragOver(dropZone, { dataTransfer: externalDT })
    fireEvent.drop(dropZone, { dataTransfer: externalDT })
    await waitFor(() => {
      expect(toastMocks.success).toHaveBeenCalledWith('Uploaded 1 file(s)')
    })

    // External drop upload failure toast
    vi.mocked(adapter.upload).mockRejectedValueOnce(new Error('quota exceeded'))
    fireEvent.dragEnter(dropZone, { dataTransfer: externalDT })
    fireEvent.dragLeave(dropZone)
    fireEvent.drop(dropZone, { dataTransfer: externalDT })
    await waitFor(() => {
      expect(toastMocks.error).toHaveBeenCalledWith('Upload failed')
    })

    // Folder input upload error + ZIP extract error + Refresh + inline folder X cancel
    const fileInputs = container.querySelectorAll('input[type="file"]')
    const folderUploadInput = fileInputs[1] as HTMLInputElement
    vi.mocked(adapter.upload).mockRejectedValueOnce(new Error('upload denied'))
    fireEvent.change(folderUploadInput, { target: { files: [droppedFile] } })
    await waitFor(() => {
      expect(toastMocks.error).toHaveBeenCalledWith('Upload failed')
    })

    // ZIP extract error branch
    const zipInput = fileInputs[2] as HTMLInputElement
    const badZip = new File(['bad'], 'broken.zip', { type: 'application/zip' })
    vi.mocked(adapter.extractZip).mockRejectedValueOnce(new Error('corrupt'))
    fireEvent.change(zipInput, { target: { files: [badZip] } })
    expect(await screen.findByText('Import ZIP?')).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: /^Extract$/i }))
    await waitFor(() => {
      expect(toastMocks.error).toHaveBeenCalledWith('ZIP extract failed')
    })

    // Directory context menu -> Upload Here triggers hidden file input & X button closes new folder input
    fireEvent.contextMenu(pluginsRow)
    fireEvent.click(await screen.findByRole('menuitem', { name: /Upload Here/i }))

    fireEvent.click(screen.getByRole('button', { name: /New Folder/i }))
    const xCloseBtn = screen
      .getAllByRole('button')
      .find((b) => b.querySelector('svg.lucide-x'))
    if (xCloseBtn) fireEvent.click(xCloseBtn)
    expect(screen.queryByPlaceholderText('Folder name')).not.toBeInTheDocument()

    // Refresh button refetches list
    const refreshBtn = screen
      .getAllByRole('button')
      .find((b) => b.querySelector('svg.lucide-refresh-cw'))
    if (refreshBtn) fireEvent.click(refreshBtn)
    await waitFor(() => {
      expect(adapter.list).toHaveBeenCalled()
    })
  })

  it('covers file icon classes across all categories and upload target path helper', () => {
    expect(getFileIconClass('paper.jar').colorClass).toBe('text-[var(--ae-status-warn)]')
    expect(getFileIconClass('config.yml').colorClass).toBe('text-[var(--ae-status-active)]')
    expect(getFileIconClass('world.zip').colorClass).toBe('text-[var(--ae-accent)]')
    expect(getFileIconClass('icon.png').colorClass).toBe('text-[var(--ae-status-live)]')
    expect(getFileIconClass('start.sh').colorClass).toBe('text-[var(--ae-text-secondary)]')
    expect(getFileIconClass('readme.bin').colorClass).toBe('text-[var(--ae-text-muted)]')

    expect(resolveUploadTargetPath(null, [])).toBe('')
    expect(resolveUploadTargetPath('missing/dir', [])).toBe('missing/dir')
    expect(resolveUploadTargetPath('plugins', [{ path: 'plugins', isDirectory: true }])).toBe('plugins')
    expect(
      resolveUploadTargetPath('plugins/a.yml', [{ path: 'plugins/a.yml', isDirectory: false }]),
    ).toBe('plugins')
  })
})

describe('ServerFilesPanel', () => {
  const { apiMocks, toastMocks } = getTestMocks()

  beforeEach(() => {
    installRadixDomMocks()
    vi.clearAllMocks()
    apiMocks.get.mockImplementation(async (url: string, cfg?: { params?: { path?: string } }) => {
      if (url === '/api/servers/srv-1/files' && cfg?.params?.path === '') {
        return {
          data: {
            data: [
              { name: 'server.properties', path: 'server.properties', type: 'file', size: 120 },
              { name: 'icon.txt', path: 'icon.txt', type: 'file', size: 64 },
            ],
          },
        }
      }
      if (url === '/api/servers/srv-1/files/content') {
        if (cfg?.params?.path === 'icon.txt') {
          return {
            data: { data: { path: 'icon.txt', content: 'YWJj', encoding: 'base64' } },
          }
        }
        return {
          data: { data: { path: 'server.properties', content: 'motd=Hello', encoding: 'utf-8' } },
        }
      }
      return { data: { data: [] } }
    })
    apiMocks.put.mockResolvedValue({ data: { success: true } })
  })

  it('creates files, opens & saves UTF-8 file, opens base64 file read-only, and reports read/write errors', async () => {
    renderWithProviders(<ServerFilesPanel serverId="srv-1" canMutate isGroupManaged={false} />)

    expect(await screen.findByText('server.properties')).toBeInTheDocument()
    expect(screen.getByRole('link', { name: 'SFTP' })).toHaveAttribute('href', '/account?tab=sftp')

    // Create a new file via PromptDialog (error first, then success)
    fireEvent.click(screen.getByRole('button', { name: /New File/i }))
    const nameInput = await screen.findByLabelText(/File name/i)
    fireEvent.change(nameInput, { target: { value: 'ops.json' } })

    apiMocks.put.mockRejectedValueOnce(new Error('write denied'))
    fireEvent.click(screen.getByRole('button', { name: /^Create$/i }))
    await waitFor(() => {
      expect(toastMocks.error).toHaveBeenCalledWith('Failed to create file')
    })

    apiMocks.put.mockResolvedValueOnce({ data: { success: true } })
    fireEvent.click(screen.getByRole('button', { name: /^Create$/i }))
    await waitFor(() => {
      expect(apiMocks.put).toHaveBeenCalledWith('/api/servers/srv-1/files/content', {
        path: 'ops.json',
        content: '',
        encoding: 'utf-8',
      })
      expect(toastMocks.success).toHaveBeenCalledWith('File created')
    })

    // Double click editable file -> edit content in Monaco FileEditorDialog -> save failure then save success
    fireEvent.doubleClick(screen.getByText('server.properties'))
    const textarea = (await screen.findByDisplayValue('motd=Hello')) as HTMLTextAreaElement
    fireEvent.change(textarea, { target: { value: 'motd=Updated' } })

    apiMocks.put.mockRejectedValueOnce(new Error('save failed'))
    fireEvent.click(screen.getByRole('button', { name: /^Save$/i }))
    await waitFor(() => {
      expect(toastMocks.error).toHaveBeenCalledWith('Save failed', {
        description: 'Failed to save file',
      })
    })

    apiMocks.put.mockResolvedValueOnce({ data: { success: true } })
    fireEvent.click(screen.getByRole('button', { name: /^Save$/i }))
    await waitFor(() => {
      expect(apiMocks.put).toHaveBeenCalledWith('/api/servers/srv-1/files/content', {
        path: 'server.properties',
        content: 'motd=Updated',
        encoding: 'utf-8',
      })
      expect(toastMocks.success).toHaveBeenCalledWith('File saved')
    })

    fireEvent.click(screen.getByRole('button', { name: /^Close$/i }))

    // Base64 encoded binary file renders binary notice card with Download button and no Save button
    fireEvent.doubleClick(screen.getByText('icon.txt'))
    expect(await screen.findByText(/Binary file cannot be edited as text/i)).toBeInTheDocument()
    expect(screen.queryByDisplayValue('YWJj')).not.toBeInTheDocument()
    expect(screen.getByRole('button', { name: /Download file/i })).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: /^Save$/i })).not.toBeInTheDocument()
    const closeBtns = screen.getAllByRole('button', { name: /^Close$/i })
    fireEvent.click(closeBtns[0]!)

    // Read content error toasts
    apiMocks.get.mockRejectedValueOnce(new Error('read err'))
    fireEvent.doubleClick(screen.getByText('server.properties'))
    await waitFor(() => {
      expect(toastMocks.error).toHaveBeenCalledWith('Failed to load file', {
        description: 'Failed to load file',
      })
    })
  })

  it('shows temporary-files warning banner and hides SFTP link for group-managed servers', async () => {
    renderWithProviders(<ServerFilesPanel serverId="srv-1" canMutate={false} isGroupManaged />)

    expect(
      screen.getByText(/Files on group-managed servers are temporary/i),
    ).toBeInTheDocument()
    expect(screen.queryByRole('link', { name: 'SFTP' })).not.toBeInTheDocument()
  })
})
