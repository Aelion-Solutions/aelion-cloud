import { beforeEach, describe, expect, it, vi } from 'vitest'
import { act, renderHook, waitFor } from '@testing-library/react'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import type { ReactNode } from 'react'
import { ServerManagementType, ServerSoftware } from '@aelion/shared'
import { getTestMocks } from '../vitest.mocks'

const patchMock = vi.hoisted(() => vi.fn())

vi.mock('@/lib/api', () => {
  const { apiMocks } = getTestMocks()
  return {
    api: {
      get: apiMocks.get,
      post: apiMocks.post,
      put: apiMocks.put,
      delete: apiMocks.delete,
      patch: patchMock,
    },
    getApiErrorMessage: (_e: unknown, fallback: string) => fallback,
  }
})

import { useEditServerDialogState } from '@/components/dialogs/use-edit-server-dialog'

function makeWrapper() {
  const queryClient = new QueryClient({
    defaultOptions: { queries: { retry: false, gcTime: 0 }, mutations: { retry: false } },
  })
  return function Wrapper({ children }: { children: ReactNode }) {
    return <QueryClientProvider client={queryClient}>{children}</QueryClientProvider>
  }
}

describe('useEditServerDialogState', () => {
  const { apiMocks, toastMocks } = getTestMocks()

  const baseServer = {
    id: 'srv-1',
    name: 'Survival-01',
    nodeId: 'node-1',
    software: ServerSoftware.PAPER,
    version: '1.21.1',
    memory: 2048,
    port: 25565,
    maxPlayers: 40,
    managementType: 'standalone',
  } as never

  beforeEach(() => {
    vi.clearAllMocks()
    apiMocks.get.mockImplementation(async (url: string) => {
      if (url === '/api/nodes') {
        return {
          data: {
            data: [
              {
                id: 'node-1',
                name: 'Edge-01',
                resources: { memory: 16384, cpu: 8, disk: 500000 },
                allocatedResources: { memory: 4096, cpu: 2, disk: 50000 },
              },
            ],
          },
        }
      }
      if (url.startsWith('/api/software-versions/')) {
        return { data: { data: [{ version: '1.21.4', label: '1.21.4' }] } }
      }
      if (url === '/api/servers/srv-1/proxy-parents') {
        return { data: { data: [{ parentId: 'proxy-1', role: 'backend' }] } }
      }
      if (url === '/api/groups') {
        return { data: { data: [{ id: 'grp-1', name: 'Lobby Fleet' }] } }
      }
      return { data: { data: [] } }
    })
    apiMocks.post.mockResolvedValue({ data: { success: true } })
    apiMocks.put.mockResolvedValue({ data: { success: true } })
    apiMocks.delete.mockResolvedValue({ data: { success: true } })
    patchMock.mockResolvedValue({ data: { success: true } })
  })

  it('loads node capacity & proxy parents, changes version and switches proxy parent', async () => {
    const { result } = renderHook(() => useEditServerDialogState(baseServer), {
      wrapper: makeWrapper(),
    })

    await waitFor(() => {
      expect(result.current.selectedNode?.name).toBe('Edge-01')
      expect(result.current.formData.proxyServerId).toBe('proxy-1')
    })
    // available = 16384 - 4096 + 2048 = 14336
    expect(result.current.selectedNode?.availableMemory).toBe(14336)

    // Change version + switch proxy parent
    act(() => {
      result.current.setFormData((prev) => ({
        ...prev,
        name: 'Survival-02',
        version: '1.21.4',
        proxyServerId: 'proxy-2',
        proxyRole: 'lobby',
      }))
    })
    expect(result.current.versionChanged).toBe(true)

    await act(async () => {
      await result.current.updateMutation.mutateAsync(result.current.formData)
    })

    expect(apiMocks.post).toHaveBeenCalledWith(
      '/api/servers/srv-1/change-version',
      expect.objectContaining({ version: '1.21.4' }),
    )
    expect(apiMocks.put).toHaveBeenCalledWith(
      '/api/servers/srv-1',
      expect.objectContaining({ name: 'Survival-02', proxyMode: true }),
    )
    expect(apiMocks.delete).toHaveBeenCalledWith('/api/servers/proxy-1/proxy-children/srv-1')
    expect(apiMocks.post).toHaveBeenCalledWith('/api/servers/proxy-2/proxy-children', {
      childId: 'srv-1',
      role: 'lobby',
    })
    expect(toastMocks.success).toHaveBeenCalledWith('Server updated and JAR version changed')
  })

  it('patches proxy role when parent is unchanged and resolves group-managed server group name', async () => {
    const { result } = renderHook(() => useEditServerDialogState(baseServer), {
      wrapper: makeWrapper(),
    })

    await waitFor(() => {
      expect(result.current.formData.proxyServerId).toBe('proxy-1')
    })

    act(() => {
      result.current.setFormData((prev) => ({ ...prev, proxyRole: 'try' }))
    })
    await act(async () => {
      await result.current.updateMutation.mutateAsync(result.current.formData)
    })
    expect(patchMock).toHaveBeenCalledWith('/api/servers/proxy-1/proxy-children/srv-1', {
      role: 'try',
    })

    const groupServer = {
      id: 'srv-g',
      name: 'Lobby-1',
      software: ServerSoftware.PAPER,
      managementType: ServerManagementType.GROUP,
      groupId: 'grp-1',
      memory: 1024,
      port: 25566,
      maxPlayers: 20,
    } as never
    const { result: grpResult } = renderHook(() => useEditServerDialogState(groupServer), {
      wrapper: makeWrapper(),
    })
    await waitFor(() => {
      expect(grpResult.current.currentGroupName).toBe('Lobby Fleet')
    })
    expect(grpResult.current.groupManaged).toBe(true)
    expect(grpResult.current.versionChanged).toBe(false)
  })
})
