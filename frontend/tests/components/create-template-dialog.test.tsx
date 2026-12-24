import { beforeEach, describe, expect, it, vi } from 'vitest'
import { fireEvent, screen, waitFor } from '@testing-library/react'
import { CreateTemplateDialog } from '@/components/dialogs/create-template-dialog'
import { renderWithProviders } from '../utils/render'
import { getTestMocks } from '../vitest.mocks'

describe('CreateTemplateDialog', () => {
  const { apiMocks, toastMocks } = getTestMocks()

  beforeEach(() => {
    vi.clearAllMocks()
    apiMocks.get.mockImplementation(async (url: string) => {
      if (url === '/api/servers/defaults') {
        return { data: { data: {} } }
      }
      if (url.startsWith('/api/software-versions/')) {
        return {
          data: {
            data: [
              { version: '1.21.4', label: 'Minecraft 1.21.4' },
              { version: '1.21.1', label: 'Minecraft 1.21.1' },
            ],
          },
        }
      }
      if (url === '/api/nodes') {
        return { data: { data: [{ id: 'node-1', name: 'Edge-01' }] } }
      }
      return { data: { data: [] } }
    })
  })

  it('loads versions and nodes, submits a new template, and handles errors', async () => {
    apiMocks.post.mockResolvedValueOnce({ data: { success: true } })
    const onOpenChange = vi.fn()

    renderWithProviders(<CreateTemplateDialog open onOpenChange={onOpenChange} />)

    await waitFor(() => {
      expect(apiMocks.get).toHaveBeenCalledWith('/api/software-versions/paper')
    })

    fireEvent.change(screen.getByLabelText(/Template Name/i), {
      target: { value: 'Lobby Paper 1.21.4' },
    })
    fireEvent.change(screen.getByLabelText(/Description/i), {
      target: { value: 'Base lobby image' },
    })
    fireEvent.change(screen.getByLabelText(/Default JVM Arguments/i), {
      target: { value: '-XX:+UseG1GC -Xmx2G' },
    })

    fireEvent.click(screen.getByRole('button', { name: /Create Template/i }))

    await waitFor(() => {
      expect(apiMocks.post).toHaveBeenCalledWith(
        '/api/templates',
        expect.objectContaining({
          name: 'Lobby Paper 1.21.4',
          description: 'Base lobby image',
          serverSoftware: 'paper',
          minecraftVersion: '1.21.4',
          category: 'game',
          defaultConfig: expect.objectContaining({
            jvmArgs: ['-XX:+UseG1GC', '-Xmx2G'],
          }),
        }),
      )
    })
    expect(toastMocks.success).toHaveBeenCalledWith('Template created successfully')
    expect(onOpenChange).toHaveBeenCalledWith(false)

    // Failure branch
    apiMocks.post.mockRejectedValueOnce(new Error('conflict'))
    fireEvent.change(screen.getByLabelText(/Template Name/i), {
      target: { value: 'Duplicate' },
    })
    fireEvent.click(screen.getByRole('button', { name: /Create Template/i }))
    await waitFor(() => {
      expect(toastMocks.error).toHaveBeenCalledWith('Failed to create template')
    })
  })
})
