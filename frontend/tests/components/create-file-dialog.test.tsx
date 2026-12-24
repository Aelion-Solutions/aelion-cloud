import { beforeEach, describe, expect, it, vi } from 'vitest'
import { fireEvent, screen, waitFor } from '@testing-library/react'
import { CreateFileDialog } from '@/components/dialogs/create-file-dialog'
import { renderWithProviders } from '../utils/render'
import { getTestMocks } from '../vitest.mocks'

describe('CreateFileDialog', () => {
  const { apiMocks, toastMocks } = getTestMocks()

  beforeEach(() => {
    vi.clearAllMocks()
  })

  it('validates file names and rejects traversal, bad chars, missing/unsupported extensions', async () => {
    renderWithProviders(
      <CreateFileDialog
        open
        onOpenChange={vi.fn()}
        templateId="tpl-1"
        directories={['plugins']}
      />,
    )

    const input = screen.getByLabelText(/File Name/i)
    const createBtn = screen.getByRole('button', { name: /Create File/i })

    fireEvent.change(input, { target: { value: 'bad<name>.yml' } })
    fireEvent.click(createBtn)
    expect(screen.getByText(/invalid characters/i)).toBeInTheDocument()

    fireEvent.change(input, { target: { value: '../secret.yml' } })
    fireEvent.click(createBtn)
    expect(screen.getByText(/Invalid file name/i)).toBeInTheDocument()

    fireEvent.change(input, { target: { value: 'noext' } })
    fireEvent.click(createBtn)
    expect(screen.getByText(/must have an extension/i)).toBeInTheDocument()

    fireEvent.change(input, { target: { value: 'plugin.jar' } })
    fireEvent.click(createBtn)
    expect(screen.getByText(/not supported/i)).toBeInTheDocument()
  })

  it('creates file in target directory and invokes callbacks on success and toasts on failure', async () => {
    apiMocks.put.mockResolvedValueOnce({ data: { success: true } })
    const onOpenChange = vi.fn()
    const onFileCreated = vi.fn()

    const { unmount } = renderWithProviders(
      <CreateFileDialog
        open
        onOpenChange={onOpenChange}
        templateId="tpl-1"
        currentPath="plugins"
        directories={['plugins']}
        onFileCreated={onFileCreated}
      />,
    )

    fireEvent.change(screen.getByLabelText(/File Name/i), { target: { value: 'settings.yml' } })
    expect(screen.getByText('/plugins/settings.yml')).toBeInTheDocument()

    fireEvent.click(screen.getByRole('button', { name: /Create File/i }))

    await waitFor(() => {
      expect(apiMocks.put).toHaveBeenCalledWith(
        '/api/templates/tpl-1/files/plugins/settings.yml/content',
        expect.objectContaining({ content: expect.stringContaining('settings.yml') }),
      )
    })
    expect(toastMocks.success).toHaveBeenCalledWith('File created')
    expect(onOpenChange).toHaveBeenCalledWith(false)
    expect(onFileCreated).toHaveBeenCalledWith('plugins/settings.yml', 'settings.yml')
    unmount()

    // Error toast branch
    apiMocks.put.mockRejectedValueOnce(new Error('disk full'))
    renderWithProviders(
      <CreateFileDialog
        open
        onOpenChange={vi.fn()}
        templateId="tpl-2"
        directories={[]}
      />,
    )
    fireEvent.change(screen.getByLabelText(/File Name/i), {
      target: { value: 'eula.txt' },
    })
    fireEvent.click(screen.getByRole('button', { name: /Create File/i }))
    await waitFor(() => {
      expect(toastMocks.error).toHaveBeenCalledWith('Creation failed', {
        description: 'Failed to create file',
      })
    })
  })
})
