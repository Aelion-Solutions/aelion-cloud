import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { fireEvent, screen, waitFor } from '@testing-library/react'
import { renderWithProviders } from '../utils/render'
import { getTestMocks } from '../vitest.mocks'

vi.mock('@/components/code-editor', async () => {
  const React = await import('react')
  const MockCodeEditor = React.forwardRef(function MockCodeEditor(
    props: {
      value: string
      onChange?: (val: string) => void
      readOnly?: boolean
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

import { FileEditorDialog } from '@/components/dialogs/file-editor-dialog'

describe('FileEditorDialog', () => {
  const { apiMocks, toastMocks } = getTestMocks()

  beforeEach(() => {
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

  it('loads file, validates edits, previews template variables, toggles diff, downloads, resets, and saves', async () => {
    apiMocks.get.mockResolvedValueOnce({
      data: { data: { content: 'motd={{SERVER_NAME}}\npvp=true\n' } },
    })
    apiMocks.put.mockResolvedValueOnce({ data: { success: true } })
    const onSaveSuccess = vi.fn()
    const onOpenChange = vi.fn()

    renderWithProviders(
      <FileEditorDialog
        open
        onOpenChange={onOpenChange}
        templateId="tpl-1"
        filePath="server.properties"
        fileName="server.properties"
        onSaveSuccess={onSaveSuccess}
      />,
    )

    const editor = (await screen.findByTestId('mock-code-editor')) as HTMLTextAreaElement
    expect(editor.value).toContain('motd={{SERVER_NAME}}')
    expect(screen.getByText('Valid')).toBeInTheDocument()

    // Preview mode substitutes template variables
    fireEvent.click(screen.getByRole('button', { name: /Preview/i }))
    expect(screen.getByText(/Preview mode/i)).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: /Exit Preview/i }))

    // Edit content to invalid properties -> shows error badge and Unsaved badge
    fireEvent.change(editor, { target: { value: 'motd={{SERVER_NAME}}\npvp=notbool\n' } })
    expect(screen.getByText('Unsaved')).toBeInTheDocument()
    expect(screen.getAllByText(/1 error/i).length).toBeGreaterThanOrEqual(1)

    // Open diff view and hide it
    fireEvent.click(screen.getByRole('button', { name: /^Review$/i }))
    expect(screen.getByText('Review Changes')).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: /Hide Diff/i }))

    // Download triggers blob download
    fireEvent.click(screen.getByRole('button', { name: /Download/i }))
    expect(URL.createObjectURL).toHaveBeenCalled()

    // Trying to close while dirty prompts Discard dialog
    fireEvent.click(screen.getByRole('button', { name: /^Cancel$/i }))
    expect(await screen.findByText('Discard changes?')).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: /Keep Editing/i }))

    // Fix value and save
    fireEvent.change(editor, { target: { value: 'motd={{SERVER_NAME}}\npvp=false\n' } })
    fireEvent.click(screen.getByRole('button', { name: /^Save$/i }))

    await waitFor(() => {
      expect(apiMocks.put).toHaveBeenCalledWith(
        '/api/templates/tpl-1/files/server.properties/content',
        { content: 'motd={{SERVER_NAME}}\npvp=false\n' },
      )
    })
    expect(toastMocks.success).toHaveBeenCalledWith('File saved')
    expect(onSaveSuccess).toHaveBeenCalledTimes(1)
  })

  it('shows load error with retry button and supports embedded readOnly mode', async () => {
    apiMocks.get
      .mockRejectedValueOnce(new Error('load err'))
      .mockResolvedValueOnce({ data: { data: { content: 'enabled: true\n' } } })

    renderWithProviders(
      <FileEditorDialog
        open
        embedded
        readOnly
        onOpenChange={vi.fn()}
        templateId="tpl-2"
        filePath="config.yml"
        fileName="config.yml"
      />,
    )

    expect(await screen.findByText('Failed to load file')).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: /Retry/i }))

    const editor = (await screen.findByTestId('mock-code-editor')) as HTMLTextAreaElement
    expect(editor.value).toBe('enabled: true\n')
    expect(screen.getByText('Read Only')).toBeInTheDocument()
  })
})
