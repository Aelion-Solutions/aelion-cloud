import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { fireEvent, screen, waitFor } from '@testing-library/react'
import { renderWithProviders } from '../utils/render'
import { getTestMocks } from '../vitest.mocks'
import { installRadixDomMocks, makeFileAdapter } from '../w2-dialogs/helpers'
import type { FileBrowserEntry } from '@/components/file-browser/types'
import {
  createServerFileContentAdapter,
  createTemplateFileContentAdapter,
  type FileContentAdapter,
} from '@/components/file-browser/file-content-adapter'
import { filterFileTree, buildFileTree } from '@/components/file-browser/utils'
import { FileBrowser } from '@/components/file-browser/FileBrowser'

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

import { FileEditorDialog } from '@/components/dialogs/file-editor-dialog'

describe('FileContentAdapter factories & unified FileEditorDialog', () => {
  const { apiMocks, toastMocks } = getTestMocks()

  beforeEach(() => {
    installRadixDomMocks()
    vi.clearAllMocks()
    vi.stubGlobal('URL', {
      createObjectURL: vi.fn(() => 'blob:mock'),
      revokeObjectURL: vi.fn(),
    })
    vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(() => {})
  })

  afterEach(() => {
    vi.unstubAllGlobals()
    vi.restoreAllMocks()
  })

  it('creates template and server FileContentAdapters with expected endpoints and metadata', async () => {
    apiMocks.get.mockResolvedValueOnce({ data: { data: { content: 'motd=Tpl' } } })
    apiMocks.put.mockResolvedValueOnce({ data: { success: true } })

    const tplAdapter = createTemplateFileContentAdapter('tpl-9', 'server.properties')
    expect(tplAdapter.supportsTemplateVariables).toBe(true)
    expect(tplAdapter.downloadUrl).toBe('/api/templates/tpl-9/files/server.properties')
    expect(tplAdapter.invalidateKeys).toEqual([
      ['template', 'tpl-9'],
      ['template-files', 'tpl-9'],
    ])
    expect(await tplAdapter.loadContent()).toEqual({
      content: 'motd=Tpl',
      encoding: 'utf-8',
      isBinary: false,
    })
    await tplAdapter.saveContent('motd=Next')
    expect(apiMocks.put).toHaveBeenCalledWith(
      '/api/templates/tpl-9/files/server.properties/content',
      { content: 'motd=Next' },
    )

    apiMocks.get.mockResolvedValueOnce({
      data: { data: { path: 'world.dat', content: 'AQID', encoding: 'base64' } },
    })
    const srvDirectAdapter = createServerFileContentAdapter('srv-7', 'world.dat')
    expect(srvDirectAdapter.supportsTemplateVariables).toBe(false)
    expect(srvDirectAdapter.downloadUrl).toBe('/api/servers/srv-7/files/download?path=world.dat')
    expect(await srvDirectAdapter.loadContent()).toEqual({
      content: '',
      encoding: 'base64',
      isBinary: true,
    })

    apiMocks.put.mockResolvedValueOnce({ data: { success: true } })
    await srvDirectAdapter.saveContent('abc')
    expect(apiMocks.put).toHaveBeenCalledWith('/api/servers/srv-7/files/content', {
      path: 'world.dat',
      content: 'abc',
      encoding: 'base64',
    })
  })

  it('opens server file in unified Monaco FileEditorDialog with accessible DialogTitle, fullscreen aria-label, Ctrl+S, and no template variables UI', async () => {
    const adapter = makeFileAdapter([])
    vi.mocked(adapter.readContent).mockResolvedValueOnce({
      path: 'server.properties',
      content: 'pvp=true\n',
      encoding: 'utf-8',
    })
    const contentAdapter = createServerFileContentAdapter('srv-1', 'server.properties', adapter)

    renderWithProviders(
      <FileEditorDialog
        open
        onOpenChange={vi.fn()}
        adapter={contentAdapter}
        filePath="server.properties"
        fileName="server.properties"
      />,
    )

    const editor = (await screen.findByTestId('mock-code-editor')) as HTMLTextAreaElement
    expect(editor.value).toBe('pvp=true\n')

    // DialogTitle provides accessible dialog heading
    expect(screen.getByRole('heading', { name: /server\.properties/i })).toBeInTheDocument()

    // Fullscreen toggle has accessible aria-label
    const fsBtn = screen.getByRole('button', { name: 'Enter fullscreen' })
    fireEvent.click(fsBtn)
    expect(screen.getByRole('button', { name: 'Exit fullscreen' })).toBeInTheDocument()

    // Template variable controls hidden for server files
    expect(screen.queryByRole('button', { name: /Variables/i })).not.toBeInTheDocument()

    // Ctrl+S triggers save via adapter
    fireEvent.change(editor, { target: { value: 'pvp=false\n' } })
    fireEvent.keyDown(editor, { key: 's', ctrlKey: true })

    await waitFor(() => {
      expect(adapter.writeContent).toHaveBeenCalledWith('server.properties', 'pvp=false\n', 'utf-8')
    })
    expect(toastMocks.success).toHaveBeenCalledWith('File saved')
  })

  it('renders clean binary download card in FileEditorDialog for binary files and handles downloadFile + downloadUrl', async () => {
    const downloadFile = vi
      .fn()
      .mockResolvedValueOnce(undefined)
      .mockRejectedValueOnce(new Error('net'))
    const binaryAdapter: FileContentAdapter = {
      loadContent: vi.fn().mockResolvedValue({ content: '', encoding: 'base64', isBinary: true }),
      saveContent: vi.fn().mockResolvedValue(undefined),
      downloadFile,
      supportsTemplateVariables: false,
    }

    const view1 = renderWithProviders(
      <FileEditorDialog
        open
        onOpenChange={vi.fn()}
        adapter={binaryAdapter}
        filePath="icon.png"
        fileName="icon.png"
      />,
    )

    expect(await screen.findByText(/Binary file cannot be edited as text/i)).toBeInTheDocument()
    expect(screen.getByText('Binary')).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: /^Save$/i })).not.toBeInTheDocument()

    fireEvent.click(screen.getByRole('button', { name: /Download file/i }))
    await waitFor(() => {
      expect(downloadFile).toHaveBeenCalledTimes(1)
    })

    fireEvent.click(screen.getByRole('button', { name: /Download file/i }))
    await waitFor(() => {
      expect(toastMocks.error).toHaveBeenCalledWith('Download failed')
    })
    view1.unmount()

    // downloadUrl fallback when downloadFile is absent
    const urlOnlyAdapter: FileContentAdapter = {
      loadContent: vi.fn().mockResolvedValue({ content: '', encoding: 'base64', isBinary: true }),
      saveContent: vi.fn().mockResolvedValue(undefined),
      downloadUrl: '/api/servers/srv-1/files/download?path=icon.png',
    }
    renderWithProviders(
      <FileEditorDialog
        open
        onOpenChange={vi.fn()}
        adapter={urlOnlyAdapter}
        filePath="icon.png"
        fileName="icon.png"
      />,
    )
    expect(await screen.findByText(/Binary file cannot be edited as text/i)).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: /Download file/i }))
    expect(HTMLAnchorElement.prototype.click).toHaveBeenCalled()
  })
})

describe('Upgraded FileBrowser breadcrumbs, search filter, and drag-and-drop overlay', () => {
  const files: FileBrowserEntry[] = [
    { name: 'plugins', path: 'plugins', isDirectory: true, size: 0 },
    { name: 'essentials', path: 'plugins/essentials', isDirectory: true, size: 0 },
    { name: 'config.yml', path: 'plugins/essentials/config.yml', isDirectory: false, size: 420 },
    { name: 'empty-dir', path: 'empty-dir', isDirectory: true, size: 0 },
    { name: 'server.properties', path: 'server.properties', isDirectory: false, size: 512 },
  ]

  beforeEach(() => {
    installRadixDomMocks()
    vi.clearAllMocks()
  })

  it('navigates directories via clickable breadcrumbs and returns to Root', async () => {
    const adapter = makeFileAdapter(files)
    renderWithProviders(<FileBrowser adapter={adapter} queryKey={['w3-fb-breadcrumbs']} />)

    expect(await screen.findByText('server.properties')).toBeInTheDocument()
    const nav = screen.getByRole('navigation', { name: 'File path' })
    expect(nav).toHaveTextContent('Root')

    // Expand plugins -> essentials -> click config.yml
    fireEvent.click(screen.getByText('plugins'))
    fireEvent.click(await screen.findByText('essentials'))
    fireEvent.click(await screen.findByText('config.yml'))

    expect(nav).toHaveTextContent('plugins')
    expect(nav).toHaveTextContent('essentials')

    // Click 'plugins' in breadcrumb to focus into plugins directory
    const pluginsCrumb = nav.querySelectorAll('button')[1]!
    fireEvent.click(pluginsCrumb)
    expect(screen.queryByText('server.properties')).not.toBeInTheDocument()
    expect(screen.getByText('essentials')).toBeInTheDocument()

    // Click 'Root' in breadcrumb to return to full tree
    fireEvent.click(screen.getByRole('button', { name: 'Root' }))
    expect(await screen.findByText('server.properties')).toBeInTheDocument()

    // Focus into empty-dir shows empty folder notice and Back to Root button
    fireEvent.click(screen.getByText('empty-dir'))
    const emptyCrumb = nav.querySelectorAll('button')[1]!
    fireEvent.click(emptyCrumb)
    expect(screen.getByText('This folder is empty')).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: 'Back to Root' }))
    expect(await screen.findByText('server.properties')).toBeInTheDocument()
  })

  it('filters files instantaneously, shows no-match empty state, and clears filter', async () => {
    const adapter = makeFileAdapter(files)
    renderWithProviders(<FileBrowser adapter={adapter} queryKey={['w3-fb-filter']} />)

    expect(await screen.findByText('server.properties')).toBeInTheDocument()

    const filterInput = screen.getByLabelText('Filter files')
    fireEvent.change(filterInput, { target: { value: 'config.yml' } })

    // Nested matching file auto-expands and non-matching siblings hide
    expect(await screen.findByText('config.yml')).toBeInTheDocument()
    expect(screen.queryByText('server.properties')).not.toBeInTheDocument()

    // Clear via icon button
    fireEvent.click(screen.getByRole('button', { name: 'Clear file filter' }))
    expect(screen.getByText('server.properties')).toBeInTheDocument()

    // Unmatched query renders "No files match" + Clear filter CTA
    fireEvent.change(filterInput, { target: { value: 'does-not-exist' } })
    expect(screen.getByText(/No files match/i)).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: 'Clear filter' }))
    expect(screen.getByText('server.properties')).toBeInTheDocument()

    // Pure helper test for directory self-match
    const tree = buildFileTree(files)
    const dirMatch = filterFileTree(tree, 'empty-dir')
    expect(dirMatch.nodes.map((n) => n.name)).toEqual(['empty-dir'])
  })

  it('shows visual drag-and-drop upload overlay only for external file drags and exposes icon aria-labels', async () => {
    const adapter = makeFileAdapter(files)
    renderWithProviders(<FileBrowser adapter={adapter} queryKey={['w3-fb-overlay']} />)

    expect(await screen.findByText('server.properties')).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Refresh files' })).toBeInTheDocument()

    // Open inline new folder input to verify Confirm / Cancel aria-labels
    fireEvent.click(screen.getByRole('button', { name: /New Folder/i }))
    expect(screen.getByRole('button', { name: 'Confirm new folder' })).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: 'Cancel new folder' }))

    const dropZone = screen.getByTestId('file-browser-dropzone')

    // Internal move drag does NOT trigger external upload overlay
    fireEvent.dragEnter(dropZone, {
      dataTransfer: { types: ['application/x-file-browser'] },
    })
    expect(screen.queryByTestId('file-browser-drop-overlay')).not.toBeInTheDocument()

    // External file drag DOES show upload overlay
    fireEvent.dragEnter(dropZone, {
      dataTransfer: { types: ['Files'] },
    })
    expect(screen.getByTestId('file-browser-drop-overlay')).toBeInTheDocument()
    expect(screen.getByText('Drop files or folders to upload')).toBeInTheDocument()

    fireEvent.dragLeave(dropZone, {
      dataTransfer: { types: ['Files'] },
    })
    expect(screen.queryByTestId('file-browser-drop-overlay')).not.toBeInTheDocument()
  })
})
