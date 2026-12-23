import { beforeEach, describe, expect, it } from 'vitest'
import { screen, waitFor } from '@testing-library/react'
import { getTestMocks } from '../vitest.mocks'
import { renderWithProviders } from '../utils/render'
import { AccessTab } from '@/app/(dashboard)/servers/[id]/_components/access-tab'

const { apiMocks } = getTestMocks()

describe('AccessTab', () => {
  beforeEach(() => {
    apiMocks.get.mockReset()
    apiMocks.get.mockImplementation((url: string) => {
      if (url === '/api/servers/srv-1/members') {
        return Promise.resolve({
          data: {
            data: [
              {
                id: 'mem-1',
                serverId: 'srv-1',
                userId: 'user-1',
                level: 'operator',
                username: 'alex',
                email: 'alex@example.com',
              },
            ],
          },
        })
      }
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

  it('renders flattened member username and email from the members API', async () => {
    renderWithProviders(<AccessTab serverId="srv-1" />)

    await waitFor(() => {
      expect(screen.getByText('alex')).toBeInTheDocument()
    })
    expect(screen.getByText('alex@example.com')).toBeInTheDocument()
    expect(screen.getByText('operator')).toBeInTheDocument()
  })

  it('renders inherited group members from the flattened group members API', async () => {
    renderWithProviders(
      <AccessTab serverId="srv-1" inheritedFromGroup={{ id: 'grp-1', name: 'Lobbies' }} />,
    )

    await waitFor(() => {
      expect(screen.getByText('sam')).toBeInTheDocument()
    })
    expect(screen.getByText('sam@example.com')).toBeInTheDocument()
    expect(screen.getByText('alex')).toBeInTheDocument()
  })
})
