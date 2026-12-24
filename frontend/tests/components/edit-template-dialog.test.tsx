import { beforeEach, describe, expect, it, vi } from 'vitest'
import { fireEvent, screen, waitFor } from '@testing-library/react'
import { EditTemplateDialog } from '@/components/dialogs/edit-template-dialog'
import { renderWithProviders } from '../utils/render'
import { getTestMocks } from '../vitest.mocks'

describe('EditTemplateDialog', () => {
  const { apiMocks, toastMocks } = getTestMocks()

  const template = {
    id: 'tpl-1',
    name: 'Lobby Paper',
    description: 'Standard lobby',
    serverSoftware: 'paper',
    minecraftVersion: '1.21.1',
    category: 'lobby',
    allowedNodeIds: ['node-1'],
    defaultConfig: {
      memory: 2048,
      maxPlayers: 40,
      jvmArgs: ['-XX:+UseG1GC'],
    },
  } as never

  beforeEach(() => {
    vi.clearAllMocks()
    apiMocks.get.mockImplementation(async (url: string) => {
      if (url.startsWith('/api/software-versions/')) {
        return { data: { data: [{ version: '1.21.4', label: 'Minecraft 1.21.4' }] } }
      }
      if (url === '/api/nodes') {
        return { data: { data: [{ id: 'node-1', name: 'Edge-01' }] } }
      }
      return { data: { data: [] } }
    })
  })

  it('populates existing template data, updates fields, saves, and handles errors', async () => {
    apiMocks.put.mockResolvedValueOnce({ data: { success: true } })
    const onOpenChange = vi.fn()

    renderWithProviders(<EditTemplateDialog template={template} open onOpenChange={onOpenChange} />)

    expect(await screen.findByDisplayValue('Lobby Paper')).toBeInTheDocument()
    expect(screen.getByText('1 node(s) selected')).toBeInTheDocument()

    fireEvent.change(screen.getByLabelText(/Template Name/i), {
      target: { value: 'Lobby Paper v2' },
    })
    fireEvent.change(screen.getByLabelText(/Description/i), {
      target: { value: 'Updated lobby' },
    })
    fireEvent.change(screen.getByLabelText(/Default JVM Arguments/i), {
      target: { value: '-XX:+UseG1GC -Xms1G' },
    })

    fireEvent.click(screen.getByRole('button', { name: /Save Changes/i }))

    await waitFor(() => {
      expect(apiMocks.put).toHaveBeenCalledWith(
        '/api/templates/tpl-1',
        expect.objectContaining({
          name: 'Lobby Paper v2',
          description: 'Updated lobby',
          minecraftVersion: '1.21.1',
          allowedNodeIds: ['node-1'],
          defaultConfig: expect.objectContaining({
            memory: 2048,
            maxPlayers: 40,
            jvmArgs: ['-XX:+UseG1GC', '-Xms1G'],
          }),
        }),
      )
    })
    expect(toastMocks.success).toHaveBeenCalledWith('Template updated successfully')
    expect(onOpenChange).toHaveBeenCalledWith(false)

    // Error branch
    apiMocks.put.mockRejectedValueOnce(new Error('save err'))
    fireEvent.click(screen.getByRole('button', { name: /Save Changes/i }))
    await waitFor(() => {
      expect(toastMocks.error).toHaveBeenCalledWith('Failed to update template')
    })
  })
})
