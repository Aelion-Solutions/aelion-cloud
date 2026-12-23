import { describe, expect, it, vi } from 'vitest'
import { fireEvent, screen, waitFor } from '@testing-library/react'
import { DeleteGroupDialog } from '@/components/dialogs/delete-group-dialog'
import { renderWithProviders } from '../utils/render'

vi.mock('@/lib/api', () => ({
  api: {
    post: vi.fn(),
    delete: vi.fn(),
  },
  getApiErrorMessage: (_error: unknown, fallback: string) => fallback,
}))

describe('DeleteGroupDialog', () => {
  it('enables delete after live server count drops to zero', async () => {
    const group = {
      id: 'group-1',
      name: 'lobbies',
      servers: [{ id: 'srv-1' }],
    }

    const { rerender } = renderWithProviders(
      <DeleteGroupDialog group={group as never} serverCount={1} open onOpenChange={() => {}} />,
    )

    expect(screen.getByRole('button', { name: 'Delete' })).toBeDisabled()
    expect(screen.getByText(/still has 1 server assigned/i)).toBeInTheDocument()

    rerender(
      <DeleteGroupDialog group={group as never} serverCount={0} open onOpenChange={() => {}} />,
    )

    await waitFor(() => {
      expect(screen.getByRole('button', { name: 'Delete' })).not.toBeDisabled()
    })
    expect(screen.getByText(/Are you sure you want to delete/i)).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: 'Release all servers' })).not.toBeInTheDocument()
  })

  it('calls release endpoint when releasing servers', async () => {
    const { api } = await import('@/lib/api')
    vi.mocked(api.post).mockResolvedValue({ data: {} })

    const group = { id: 'group-1', name: 'lobbies', servers: [{ id: 'srv-1' }] }
    renderWithProviders(
      <DeleteGroupDialog group={group as never} serverCount={1} open onOpenChange={() => {}} />,
    )

    fireEvent.click(screen.getByRole('button', { name: 'Release all servers' }))

    await waitFor(() => {
      expect(api.post).toHaveBeenCalledWith('/api/groups/group-1/release-servers')
    })
  })
})
