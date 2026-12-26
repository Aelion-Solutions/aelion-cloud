'use client'

import { useQuery, useMutation, useQueryClient } from '@tanstack/react-query'
import { api, getApiErrorMessage } from '@/lib/api'
import { toast } from 'sonner'
import { useRuntimeSettingsStore } from '@/stores/runtime-settings'
import type {
  BrandingSettings,
  MailSettings,
  SecuritySettings,
  ServerDefaultSettings,
  NodeAuthSettings,
  DatabaseInfo,
  SystemHealth,
  SystemHaStatus,
} from './types'
import { normalizeServerDefaultSettings } from './types'

// Generic settings hook
function useSettingsCategory<T>(category: string, enabled: boolean) {
  return useQuery({
    queryKey: ['settings', category],
    queryFn: async () => {
      const response = await api.get(`/api/settings/category/${category}`)
      return response.data.data as T
    },
    enabled,
  })
}

// Branding settings
export function useAdminBrandingSettings(enabled: boolean) {
  const refetchRuntimeSettings = useRuntimeSettingsStore((state) => state.refetch)
  
  const query = useSettingsCategory<BrandingSettings>('branding', enabled)
  
  const mutation = useMutation({
    mutationFn: async (data: BrandingSettings) => {
      await api.put('/api/settings/category/branding', { settings: data })
    },
    onSuccess: () => {
      toast.success('Branding settings saved')
      void query.refetch()
      void refetchRuntimeSettings()
    },
    onError: (error: unknown) => {
      toast.error(getApiErrorMessage(error, 'Failed to save branding settings'))
    },
  })
  
  return { ...query, mutation }
}

// Mail settings
export function useMailSettings(enabled: boolean) {
  const query = useSettingsCategory<MailSettings>('mail', enabled)
  
  const mutation = useMutation({
    mutationFn: async (data: MailSettings) => {
      await api.put('/api/settings/category/mail', { settings: data })
    },
    onSuccess: () => {
      toast.success('Mail settings saved')
      void query.refetch()
    },
    onError: (error: unknown) => {
      toast.error(getApiErrorMessage(error, 'Failed to save mail settings'))
    },
  })
  
  const testMutation = useMutation({
    mutationFn: async (email: string) => {
      await api.post('/api/settings/test-email', { email })
    },
    onSuccess: () => {
      toast.success('Test email sent successfully')
    },
    onError: (error: unknown) => {
      toast.error(getApiErrorMessage(error, 'Failed to send test email'))
    },
  })
  
  return { ...query, mutation, testMutation }
}

// Security settings
export function useSecuritySettings(enabled: boolean) {
  const query = useSettingsCategory<SecuritySettings>('security', enabled)
  
  const mutation = useMutation({
    mutationFn: async (data: SecuritySettings) => {
      await api.put('/api/settings/category/security', { settings: data })
    },
    onSuccess: () => {
      toast.success('Security settings saved')
      void query.refetch()
    },
    onError: (error: unknown) => {
      toast.error(getApiErrorMessage(error, 'Failed to save security settings'))
    },
  })
  
  return { ...query, mutation }
}

// Server default settings
export function useServerDefaultSettings(enabled: boolean) {
  const queryClient = useQueryClient()
  const query = useQuery({
    queryKey: ['settings', 'servers'],
    queryFn: async () => {
      const response = await api.get('/api/settings/category/servers')
      return normalizeServerDefaultSettings(response.data.data)
    },
    enabled,
  })
  
  const mutation = useMutation({
    mutationFn: async (data: ServerDefaultSettings) => {
      await api.put('/api/settings/category/servers', { settings: data })
    },
    onSuccess: () => {
      toast.success('Server settings saved')
      void query.refetch()
      // Create server/template dialogs read starting resources from this key
      void queryClient.invalidateQueries({ queryKey: ['server-defaults'] })
    },
    onError: (error: unknown) => {
      toast.error(getApiErrorMessage(error, 'Failed to save server settings'))
    },
  })
  
  return { ...query, mutation }
}

// Database info
export function useDatabaseInfo(enabled: boolean) {
  return useQuery({
    queryKey: ['database-info'],
    queryFn: async () => {
      const response = await api.get('/api/settings/database/info')
      return response.data.data as DatabaseInfo
    },
    enabled,
    retry: 1, // Only retry once on failure
  })
}

// System health
export function useSystemHealth(enabled: boolean) {
  return useQuery({
    queryKey: ['system-health'],
    queryFn: async () => {
      const response = await api.get('/api/health/detailed')
      return response.data.data as SystemHealth
    },
    enabled,
    refetchInterval: 30000, // Refresh every 30 seconds
    retry: 1, // Only retry once on failure
  })
}

function parseSystemHaStatus(payload: unknown): SystemHaStatus | null {
  if (!payload || typeof payload !== 'object') return null
  const record = payload as Record<string, unknown>
  const candidate =
    (record.ha && typeof record.ha === 'object' ? record.ha : null) as Record<
      string,
      unknown
    > | null
  if (!candidate || typeof candidate.enabled !== 'boolean') return null
  return {
    enabled: candidate.enabled,
    instanceId: typeof candidate.instanceId === 'string' ? candidate.instanceId : '',
    activeLocks: Array.isArray(candidate.activeLocks)
      ? candidate.activeLocks.filter((lock): lock is string => typeof lock === 'string')
      : [],
  }
}

// Multi-panel HA status from GET /api/system/health (gracefully degrades when absent)
export function useSystemHaStatus(enabled: boolean) {
  return useQuery({
    queryKey: ['system-ha-health'],
    queryFn: async (): Promise<SystemHaStatus | null> => {
      try {
        const response = await api.get('/api/system/health')
        return parseSystemHaStatus(response.data?.data ?? response.data)
      } catch {
        return null
      }
    },
    enabled,
    refetchInterval: 30000,
    retry: false,
  })
}

// Node auth settings
export function useNodeSettings(enabled: boolean) {
  const query = useSettingsCategory<NodeAuthSettings>('nodes', enabled)
  
  const mutation = useMutation({
    mutationFn: async (data: NodeAuthSettings) => {
      await api.put('/api/settings/category/nodes', { settings: data })
    },
    onSuccess: () => {
      toast.success('Node authentication settings saved')
      void query.refetch()
    },
    onError: (error: unknown) => {
      toast.error(getApiErrorMessage(error, 'Failed to save node settings'))
    },
  })
  
  return { ...query, mutation }
}
