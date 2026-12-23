import { beforeEach, describe, expect, it } from 'vitest'
import { screen, waitFor } from '@testing-library/react'
import { getTestMocks } from '../vitest.mocks'
import { renderWithProviders } from '../utils/render'
import { GroupAccessDialog } from '@/components/dialogs/group-access-dialog'

const { apiMocks } = getTestMocks()

describe('GroupAccessDialog', () => {
  beforeEach(() => {
    apiMocks.get.mockReset()
    apiMocks.get.mockImplementation((url: string) => {
      if (url === '/api/groups/grp-1/members') {
        return Promise.resolve({
          data: {
            data: [
              {
                id: 'gmem-1',
                groupId: 'grp-1',
                userId: 'user-2',
                level: 'viewer',
                username: 'sam',
                email: 'sam@example.com',
              },
            ],
          },
        })
      }
      if (url === '/api/users') {
        return Promise.resolve({ data: { data: [] } })
      }
      return Promise.resolve({ data: { data: [] } })
    })
  })

  it('renders flattened group member username and email', async () => {
    renderWithProviders(
      <GroupAccessDialog groupId="grp-1" groupName="Lobbies" open onOpenChange={() => {}} />,
    )

    await waitFor(() => {
      expect(screen.getByText('sam')).toBeInTheDocument()
    })
    expect(screen.getByText('sam@example.com')).toBeInTheDocument()
  })
})
