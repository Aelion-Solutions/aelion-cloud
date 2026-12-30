import { beforeEach, describe, expect, it, vi } from 'vitest'
import { fireEvent, screen, waitFor } from '@testing-library/react'
import { FileBrowser } from '@/components/file-browser/FileBrowser'
import type { FileBrowserAdapter, FileBrowserEntry } from '@/components/file-browser/types'
import { renderWithProviders } from '../utils/render'
import { getTestMocks } from '../vitest.mocks'

function makeAdapter(files: FileBrowserEntry[]): FileBrowserAdapter {
  return {
    list: vi.fn().mockResolvedValue({
      files,
      fileCount: files.filter((f) => !f.isDirectory).length,
      totalSize: files.reduce((sum, f) => sum + (f.isDirectory ? 0 : f.size), 0),
    }),
    readContent: vi.fn().mockResolvedValue({ content: 'motd=Hello' }),
    writeContent: vi.fn().mockResolvedValue(undefined),
    mkdir: vi.fn().mockResolvedValue(undefined),
    move: vi.fn().mockResolvedValue(undefined),
    copy: vi.fn().mockResolvedValue(undefined),
    delete: vi.fn().mockResolvedValue(undefined),
    upload: vi.fn().mockResolvedValue({ uploadedCount: 1 }),
    download: vi.fn().mockResolvedValue(undefined),
    downloadZip: vi.fn().mockResolvedValue(undefined),
    extractZip: vi.fn().mockResolvedValue(undefined),
  }
}

describe('FileBrowser', () => {
  const { toastMocks } = getTestMocks()

  const sampleFiles: FileBrowserEntry[] = [
    { name: 'plugins', path: 'plugins', isDirectory: true, size: 0 },
    { name: 'config.yml', path: 'plugins/config.yml', isDirectory: false, size: 256 },
    { name: 'server.properties', path: 'server.properties', isDirectory: false, size: 512 },
    { name: 'paper.jar', path: 'paper.jar', isDirectory: false, size: 4096 },
  ]

  beforeEach(() => {
    vi.clearAllMocks()
  })

  it('renders tree, expands folders, opens editable file on double-click, and creates folder/file', async () => {
    const adapter = makeAdapter(sampleFiles)
    const onEditFile = vi.fn()
    const onCreateFile = vi.fn()
    const onChanged = vi.fn()

    renderWithProviders(
      <FileBrowser
        adapter={adapter}
        queryKey={['test-files']}
        entryPointJar="paper.jar"
        onEditFile={onEditFile}
        onCreateFile={onCreateFile}
        onChanged={onChanged}
        updatedAtLabel="Updated 1m ago"
      />,
    )

    expect(await screen.findByText('server.properties')).toBeInTheDocument()
    expect(screen.getByText('Entry Point')).toBeInTheDocument()
    expect(screen.getByText('Updated 1m ago')).toBeInTheDocument()

    // Click directory to expand and see nested child
    fireEvent.click(screen.getByText('plugins'))
    expect(await screen.findByText('config.yml')).toBeInTheDocument()

    // Double-click editable file opens editor callback
    fireEvent.doubleClick(screen.getByText('config.yml'))
    expect(onEditFile).toHaveBeenCalledWith('plugins/config.yml', 'config.yml')

    // Click New File passes parent dir of selected file (plugins)
    fireEvent.click(screen.getByText('config.yml'))
    fireEvent.click(screen.getByRole('button', { name: /New File/i }))
    expect(onCreateFile).toHaveBeenCalledWith('plugins')

    // Create a new folder via inline input
    fireEvent.click(screen.getByRole('button', { name: /New Folder/i }))
    const folderInput = screen.getByPlaceholderText('Folder name')
    fireEvent.change(folderInput, { target: { value: 'sub' } })
    fireEvent.keyDown(folderInput, { key: 'Enter' })

    await waitFor(() => {
      expect(adapter.mkdir).toHaveBeenCalledWith('plugins/sub')
    })
    expect(toastMocks.success).toHaveBeenCalledWith('Folder created')
    expect(onChanged).toHaveBeenCalled()
  })

  it('supports multi-select ZIP download and bulk delete, file upload, and ZIP import confirmation', async () => {
    const adapter = makeAdapter(sampleFiles)
    const { container } = renderWithProviders(
      <FileBrowser adapter={adapter} queryKey={['test-files-bulk']} />,
    )

    expect(await screen.findByText('server.properties')).toBeInTheDocument()

    // Enable multi-select mode and select a file
    fireEvent.click(screen.getByRole('button', { name: /^Select$/i }))
    fireEvent.click(screen.getByText('server.properties'))

    const zipBtn = await screen.findByRole('button', { name: /ZIP \(1\)/i })
    fireEvent.click(zipBtn)
    await waitFor(() => {
      expect(adapter.downloadZip).toHaveBeenCalledWith(['server.properties'])
    })

    const deleteBtn = screen.getByRole('button', { name: /Delete \(1\)/i })
    fireEvent.click(deleteBtn)
    expect(await screen.findByText('Delete 1 item?')).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: /Delete 1 item/i }))
    await waitFor(() => {
      expect(adapter.delete).toHaveBeenCalledWith('server.properties')
    })

    // File upload via hidden file input
    const fileInputs = container.querySelectorAll('input[type="file"]')
    const singleFileInput = fileInputs[0] as HTMLInputElement
    const uploadedFile = new File(['hello'], 'motd.txt', { type: 'text/plain' })
    fireEvent.change(singleFileInput, { target: { files: [uploadedFile] } })
    await waitFor(() => {
      expect(adapter.upload).toHaveBeenCalled()
    })

    // Import ZIP opens confirmation dialog and extracts when confirmed
    const zipInput = fileInputs[2] as HTMLInputElement
    const zipFile = new File(['zip'], 'pack.zip', { type: 'application/zip' })
    fireEvent.change(zipInput, { target: { files: [zipFile] } })
    expect(await screen.findByText('Import ZIP?')).toBeInTheDocument()

    fireEvent.click(screen.getByLabelText(/Replace existing files/i))
    fireEvent.click(screen.getByRole('button', { name: /^Extract$/i }))
    await waitFor(() => {
      expect(adapter.extractZip).toHaveBeenCalledWith(zipFile, '', { clearExisting: true })
    })
  })

  it('uploads the chosen files although resetting the input empties its live list', async () => {
    const adapter = makeAdapter(sampleFiles)
    const { container } = renderWithProviders(
      <FileBrowser adapter={adapter} queryKey={['test-files-live-list']} />,
    )
    expect(await screen.findByText('server.properties')).toBeInTheDocument()

    const inputs = Array.from(container.querySelectorAll<HTMLInputElement>('input[type="file"]')).slice(0, 2)
    for (const input of inputs) {
      const live = [new File(['hello'], 'motd.txt', { type: 'text/plain' })]
      Object.defineProperty(input, 'files', { configurable: true, get: () => live })
      Object.defineProperty(input, 'value', {
        configurable: true,
        get: () => '',
        set: () => {
          live.length = 0
        },
      })
      vi.mocked(adapter.upload).mockClear()
      fireEvent.change(input)
      await waitFor(() => expect(adapter.upload).toHaveBeenCalled())
      expect(vi.mocked(adapter.upload).mock.calls[0]?.[0]).toHaveLength(1)
    }
  })

  it('renders empty state and hides mutation toolbar in read-only mode', async () => {
    const adapter = makeAdapter([])
    renderWithProviders(
      <FileBrowser
        adapter={adapter}
        queryKey={['test-files-empty']}
        features={{ canMutate: false }}
      />,
    )

    expect(await screen.findByText('No files yet')).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: /Upload Files/i })).not.toBeInTheDocument()
  })
})
