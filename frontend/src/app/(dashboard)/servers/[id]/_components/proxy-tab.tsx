'use client'

import { useEffect, useMemo, useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import type { ApiResponse } from '@aelion/shared'
import { api, getApiErrorMessage } from '@/lib/api'
import { toast } from 'sonner'
import { ProxyBackendView } from './proxy-backend-view'
import { ProxyParentView } from './proxy-parent-view'
import { isRunningOrStarting, softwareIsProxy } from './proxy-tab-helpers'
import type {
  OccupiedBackend,
  ProxyChildrenPayload,
  ProxyRole,
  ProxySyncResult,
  ProxyTabProps,
  ServerListItem,
  ServerRelationRow,
} from './proxy-tab-types'

export function ProxyTab({ serverId, software }: ProxyTabProps) {
  const queryClient = useQueryClient()
  const isProxy = softwareIsProxy(software)
  const [liveApplyFailed, setLiveApplyFailed] = useState(false)

  // Soft-nav can reuse this component; clear stale warnings from a previous server.
  useEffect(() => {
    setLiveApplyFailed(false)
  }, [serverId])

  const childrenQuery = useQuery({
    queryKey: ['proxy-children', serverId],
    enabled: isProxy,
    queryFn: async () => {
      const response = await api.get<ApiResponse<ProxyChildrenPayload | ServerRelationRow[]>>(
        `/api/servers/${serverId}/proxy-children`,
      )
      const payload = response.data.data
      if (Array.isArray(payload)) {
        return {
          children: payload,
          occupiedBackends: [],
        } satisfies ProxyChildrenPayload
      }
      return (
        payload ?? {
          children: [],
          occupiedBackends: [],
        }
      )
    },
  })

  const parentsQuery = useQuery({
    queryKey: ['proxy-parents', serverId],
    enabled: !isProxy,
    queryFn: async () => {
      const response = await api.get<ApiResponse<ServerRelationRow[]>>(
        `/api/servers/${serverId}/proxy-parents`,
      )
      return response.data.data ?? []
    },
  })

  const serversQuery = useQuery({
    queryKey: ['servers', 'proxy-attach-candidates'],
    enabled: isProxy,
    queryFn: async () => {
      const response = await api.get<ApiResponse<ServerListItem[]>>('/api/servers')
      return response.data.data ?? []
    },
  })

  const occupiedByChild = useMemo(() => {
    const map = new Map<string, OccupiedBackend>()
    for (const row of childrenQuery.data?.occupiedBackends ?? []) {
      map.set(row.childId, row)
    }
    return map
  }, [childrenQuery.data?.occupiedBackends])

  const attachedChildIds = useMemo(
    () => new Set((childrenQuery.data?.children ?? []).map((r) => r.childId)),
    [childrenQuery.data?.children],
  )

  const attachCandidates = useMemo(() => {
    const rows = serversQuery.data ?? []
    return rows.filter((s) => {
      if (s.id === serverId) return false
      if (attachedChildIds.has(s.id)) return false
      if (softwareIsProxy(s.software)) return false
      const occupied = occupiedByChild.get(s.id)
      if (occupied && occupied.parentId !== serverId) return false
      return true
    })
  }, [serversQuery.data, serverId, attachedChildIds, occupiedByChild])

  const invalidate = () => {
    void queryClient.invalidateQueries({ queryKey: ['proxy-children', serverId] })
    void queryClient.invalidateQueries({ queryKey: ['proxy-parents', serverId] })
    void queryClient.invalidateQueries({ queryKey: ['server', serverId] })
  }

  const notifyProxySync = (baseMessage: string, result?: ProxySyncResult | null) => {
    // aeroApplied is omitted when the proxy was offline (nothing to hot-apply).
    // false means the process was active but Aero live apply failed.
    if (result?.aeroApplied === false) {
      setLiveApplyFailed(true)
      toast.error(
        `${baseMessage}. Live registry not applied - Aero plugin missing or unreachable. Force resync after Aero is loaded.`,
        { duration: 14_000 },
      )
    } else {
      if (result?.aeroApplied === true) {
        setLiveApplyFailed(false)
      }
      toast.success(baseMessage)
    }
    invalidate()
  }

  const resyncMutation = useMutation({
    mutationFn: async () => {
      const response = await api.post<ApiResponse<ProxySyncResult>>(
        `/api/servers/${serverId}/proxy-resync`,
      )
      return response.data.data
    },
    onSuccess: (data) => {
      const attached = data?.count ?? childrenQuery.data?.children.length ?? 0
      const active = data?.activeCount ?? 0
      notifyProxySync(`Force-resynced backends (${attached} registered, ${active} running)`, data)
    },
    onError: (error) => {
      toast.error(getApiErrorMessage(error, 'Failed to resync proxy'))
    },
  })

  const attachMutation = useMutation({
    mutationFn: async (payload: { childId: string; role: ProxyRole; configName: string }) => {
      const response = await api.post<ApiResponse<ProxySyncResult>>(
        `/api/servers/${serverId}/proxy-children`,
        {
          childId: payload.childId,
          role: payload.role,
          configName: payload.configName.trim() || undefined,
        },
      )
      return response.data.data
    },
    onSuccess: (data) => {
      notifyProxySync('Backend attached', data)
    },
    onError: (error) => {
      toast.error(getApiErrorMessage(error, 'Failed to attach backend'))
    },
  })

  const detachMutation = useMutation({
    mutationFn: async ({ proxyId, childId }: { proxyId: string; childId: string }) => {
      const response = await api.delete<ApiResponse<ProxySyncResult>>(
        `/api/servers/${proxyId}/proxy-children/${childId}`,
      )
      return response.data.data
    },
    onSuccess: (data) => {
      notifyProxySync('Backend detached', data)
    },
    onError: (error) => {
      toast.error(getApiErrorMessage(error, 'Failed to detach backend'))
    },
  })

  if (isProxy) {
    const children = childrenQuery.data?.children ?? []
    const runningEligible = children.filter((c) => isRunningOrStarting(c.childStatus)).length

    return (
      <ProxyBackendView
        serverId={serverId}
        backends={children}
        liveApplyFailed={liveApplyFailed}
        isLoading={childrenQuery.isLoading}
        attachCandidates={attachCandidates}
        runningEligible={runningEligible}
        resyncPending={resyncMutation.isPending}
        attachPending={attachMutation.isPending}
        detachPending={detachMutation.isPending}
        onResync={() => resyncMutation.mutate()}
        onAttach={(payload) => attachMutation.mutate(payload)}
        onDetach={(childId) => detachMutation.mutate({ proxyId: serverId, childId })}
        onRelationSaved={(result) => notifyProxySync('Backend relation updated', result)}
      />
    )
  }

  return (
    <ProxyParentView
      serverId={serverId}
      parents={parentsQuery.data ?? []}
      isLoading={parentsQuery.isLoading}
      detachPending={detachMutation.isPending}
      onDetach={(proxyId) => detachMutation.mutate({ proxyId, childId: serverId })}
    />
  )
}
