import { useEffect, useMemo, useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import {
  supportsProxyMode,
  type ApiResponse,
  type Node,
  type RestProxyRelationRole,
  type RestServerGroup,
  type SoftwareVersionOption,
} from '@aelion/shared'
import { api, getApiErrorMessage } from '@/lib/api'
import {
  DEFAULT_PROXY_ROLE,
  readProxyRegistrationRole,
} from '@/components/proxy-registration-fields'
import { toast } from 'sonner'
import {
  getInitialServerFormData,
  isGroupManaged,
  softwareKey,
  type EditableServer,
  type EditServerFormData,
} from './edit-server-types'

interface ProxyParentRow {
  parentId: string
  role?: string
}

export function useEditServerDialogState(server: EditableServer | null) {
  const queryClient = useQueryClient()
  const [formData, setFormData] = useState<EditServerFormData>(() => getInitialServerFormData(server))
  const software = softwareKey(server)
  const groupManaged = isGroupManaged(server)
  const isCustom = software === 'custom'

  const { data: nodes } = useQuery<Node[]>({
    queryKey: ['nodes'],
    queryFn: async () => {
      const response = await api.get<ApiResponse<Node[]>>('/api/nodes')
      return response.data.data || []
    },
  })

  const { data: groups } = useQuery<RestServerGroup[]>({
    queryKey: ['groups'],
    queryFn: async () => {
      const response = await api.get<ApiResponse<RestServerGroup[]>>('/api/groups')
      return response.data.data || []
    },
    enabled: groupManaged && Boolean(server?.groupId),
  })

  const { data: availableVersions, isLoading: versionsLoading } = useQuery<SoftwareVersionOption[]>({
    queryKey: ['software-versions', software],
    queryFn: async () => {
      const response = await api.get<ApiResponse<SoftwareVersionOption[]>>(`/api/software-versions/${software}`)
      return response.data.data || []
    },
    enabled: !isCustom && !groupManaged,
  })

  const { data: proxyParents = [] } = useQuery({
    queryKey: ['proxy-parents', server?.id],
    enabled: Boolean(server?.id) && Boolean(server && supportsProxyMode(server.software)),
    queryFn: async () => {
      const response = await api.get<ApiResponse<ProxyParentRow[]>>(`/api/servers/${server!.id}/proxy-parents`)
      return response.data.data ?? []
    },
  })

  const initialProxy = useMemo(() => {
    const parent = proxyParents[0]
    if (!parent?.parentId) {
      return { proxyServerId: '', proxyRole: DEFAULT_PROXY_ROLE as RestProxyRelationRole }
    }
    return {
      proxyServerId: parent.parentId,
      proxyRole: parent.role
        ? readProxyRegistrationRole(parent.role)
        : DEFAULT_PROXY_ROLE,
    }
  }, [proxyParents])

  useEffect(() => {
    setFormData((prev) => ({
      ...prev,
      proxyServerId: initialProxy.proxyServerId,
      proxyRole: initialProxy.proxyRole,
    }))
  }, [initialProxy.proxyServerId, initialProxy.proxyRole, server?.id])

  useEffect(() => {
    if (isCustom || !availableVersions?.length) return
    const hasSelected = availableVersions.some((v) => v.version === formData.version)
    if (!hasSelected && server?.version) return
    if (!hasSelected) {
      setFormData((prev) => ({ ...prev, version: availableVersions[0].version }))
    }
  }, [availableVersions, formData.version, isCustom, server?.version])

  const selectedNode = useMemo(() => {
    if (!formData.nodeId || !nodes) return null
    const node = nodes.find((currentNode) => currentNode.id === formData.nodeId)
    if (!node) return null
    const resources = node.resources || { memory: 0, cpu: 0, disk: 0 }
    const allocated = node.allocatedResources || { memory: 0, cpu: 0, disk: 0 }
    const currentServerMemory = server?.memory || 0
    return {
      name: node.name,
      totalMemory: resources.memory || 0,
      allocatedMemory: allocated.memory || 0,
      availableMemory: Math.max(0, (resources.memory || 0) - (allocated.memory || 0) + currentServerMemory),
    }
  }, [formData.nodeId, nodes, server?.memory])

  const currentGroupName = useMemo(
    () => (groups ?? []).find((group) => group.id === server?.groupId)?.name,
    [groups, server?.groupId],
  )

  const versionChanged = useMemo(() => {
    if (!server || groupManaged) return false
    if (isCustom) {
      return Boolean(formData.customJarUrl.trim()) && formData.customJarUrl.trim() !== (server.customJarUrl || '')
    }
    return Boolean(formData.version.trim()) && formData.version.trim() !== (server.version || '')
  }, [formData.customJarUrl, formData.version, groupManaged, isCustom, server])

  const updateMutation = useMutation({
    mutationFn: async (data: EditServerFormData) => {
      if (!server) throw new Error('No server selected')
      if (versionChanged) {
        await api.post(`/api/servers/${server.id}/change-version`, {
          version: isCustom ? undefined : data.version.trim(),
          customJarUrl: isCustom ? data.customJarUrl.trim() : undefined,
          startAfter: data.startAfterVersionChange,
        })
      }

      const canRegister = supportsProxyMode(server.software)
      const previousProxyId = initialProxy.proxyServerId
      const previousRole = initialProxy.proxyRole
      const nextProxyId = canRegister ? data.proxyServerId : ''
      const nextRole = data.proxyRole
      const proxyMode = Boolean(nextProxyId)

      const response = await api.put(`/api/servers/${server.id}`, {
        name: data.name,
        nodeId: data.nodeId || undefined,
        proxyMode,
        memory: data.memory,
        port: data.port,
        maxPlayers: data.maxPlayers,
      })

      if (canRegister) {
        if (previousProxyId && previousProxyId !== nextProxyId) {
          await api.delete(`/api/servers/${previousProxyId}/proxy-children/${server.id}`)
        }
        if (nextProxyId) {
          if (previousProxyId === nextProxyId) {
            if (previousRole !== nextRole) {
              await api.patch(`/api/servers/${nextProxyId}/proxy-children/${server.id}`, {
                role: nextRole,
              })
            }
          } else {
            await api.post(`/api/servers/${nextProxyId}/proxy-children`, {
              childId: server.id,
              role: nextRole,
            })
          }
        }
      }

      return response.data
    },
    onSuccess: () => {
      if (!server) return
      toast.success(versionChanged ? 'Server updated and JAR version changed' : 'Server updated successfully')
      void queryClient.invalidateQueries({ queryKey: ['servers'] })
      void queryClient.invalidateQueries({ queryKey: ['server', server.id] })
      void queryClient.invalidateQueries({ queryKey: ['proxy-parents', server.id] })
      void queryClient.invalidateQueries({ queryKey: ['proxy-children'] })
    },
    onError: (error: unknown) => {
      toast.error(getApiErrorMessage(error, 'Failed to update server'))
    },
  })

  return {
    formData,
    setFormData,
    software,
    groupManaged,
    isCustom,
    nodes,
    availableVersions,
    versionsLoading,
    selectedNode,
    currentGroupName,
    versionChanged,
    updateMutation,
  }
}
