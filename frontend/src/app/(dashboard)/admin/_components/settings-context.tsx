'use client'

import { createContext, useContext, useState, useCallback, useEffect, ReactNode } from 'react'
import { useRouter } from 'next/navigation'
import { api, getApiErrorMessage } from '@/lib/api'
import { toast } from 'sonner'
import { useRuntimeSettingsStore } from '@/stores/runtime-settings'
import { useUnsavedChangesStore } from '@/stores/unsaved-changes'
import { useQueryClient } from '@tanstack/react-query'
import type {
  BrandingSettings,
  MailSettings,
  SecuritySettings,
  ServerDefaultSettings,
  NodeAuthSettings,
} from './types'
import {
  DEFAULT_BRANDING,
  DEFAULT_MAIL,
  DEFAULT_SECURITY,
  DEFAULT_SERVER_DEFAULTS,
  DEFAULT_NODE_AUTH,
  normalizeServerDefaultSettings,
} from './types'

type SettingsCategory = 'branding' | 'mail' | 'security' | 'serverDefaults' | 'nodes'

interface SettingsState {
  branding: BrandingSettings
  mail: MailSettings
  security: SecuritySettings
  serverDefaults: ServerDefaultSettings
  nodes: NodeAuthSettings
}

interface SettingsContextValue {
  // Current state
  settings: SettingsState
  originalSettings: SettingsState
  
  // Dirty tracking
  isDirty: boolean
  dirtyCategories: Set<SettingsCategory>
  
  // Loading states
  isLoading: boolean
  isSaving: boolean
  
  // Navigation blocking
  showUnsavedWarning: boolean
  pendingNavigation: string | null
  confirmNavigation: () => void
  cancelNavigation: () => void
  tryNavigate: (href: string) => boolean // Returns true if navigation allowed immediately
  
  // Actions
  updateSettings: <K extends keyof SettingsState>(category: K, data: Partial<SettingsState[K]>) => void
  saveAllSettings: () => Promise<void>
  discardChanges: () => void
  refreshSettings: () => Promise<void>
  
  // Individual category loaders (for initial load)
  setOriginalSettings: <K extends keyof SettingsState>(category: K, data: SettingsState[K]) => void
}

const SettingsContext = createContext<SettingsContextValue | null>(null)

export function useSettingsContext() {
  const context = useContext(SettingsContext)
  if (!context) {
    throw new Error('useSettingsContext must be used within a SettingsProvider')
  }
  return context
}

interface SettingsProviderProps {
  children: ReactNode
}

function mergeSavedSettings(
  previous: SettingsState,
  current: SettingsState,
  saved: SettingsCategory[]
): SettingsState {
  const next = { ...previous }

  for (const category of saved) {
    switch (category) {
      case 'branding':
        next.branding = current.branding
        break
      case 'mail':
        next.mail = current.mail
        break
      case 'security':
        next.security = current.security
        break
      case 'serverDefaults':
        next.serverDefaults = current.serverDefaults
        break
      case 'nodes':
        next.nodes = current.nodes
        break
    }
  }

  return next
}

export function SettingsProvider({ children }: SettingsProviderProps) {
  const router = useRouter()
  const queryClient = useQueryClient()
  const refetchRuntimeSettings = useRuntimeSettingsStore((state) => state.refetch)
  
  // Track original loaded settings
  const [originalSettings, setOriginalSettingsState] = useState<SettingsState>({
    branding: DEFAULT_BRANDING,
    mail: DEFAULT_MAIL,
    security: DEFAULT_SECURITY,
    serverDefaults: DEFAULT_SERVER_DEFAULTS,
    nodes: DEFAULT_NODE_AUTH,
  })
  
  // Current edited settings
  const [settings, setSettings] = useState<SettingsState>({
    branding: DEFAULT_BRANDING,
    mail: DEFAULT_MAIL,
    security: DEFAULT_SECURITY,
    serverDefaults: DEFAULT_SERVER_DEFAULTS,
    nodes: DEFAULT_NODE_AUTH,
  })
  
  // Dirty tracking
  const [dirtyCategories, setDirtyCategories] = useState<Set<SettingsCategory>>(new Set())
  
  // Loading states
  const [isLoading, setIsLoading] = useState(false)
  const [isSaving, setIsSaving] = useState(false)
  
  // Navigation blocking
  const [showUnsavedWarning, setShowUnsavedWarning] = useState(false)
  const [pendingNavigation, setPendingNavigation] = useState<string | null>(null)
  
  const isDirty = dirtyCategories.size > 0
  
  // Global unsaved changes store for sidebar navigation blocking
  const setGlobalUnsavedChanges = useUnsavedChangesStore((state) => state.setUnsavedChanges)
  const clearGlobalUnsavedChanges = useUnsavedChangesStore((state) => state.clearUnsavedChanges)
  
  // Sync dirty state with global store
  useEffect(() => {
    const categoryNames: Record<string, string> = {
      branding: 'Branding',
      mail: 'Mail',
      security: 'Security',
      serverDefaults: 'Server Defaults',
      nodes: 'Node Authentication',
    }
    const changedList = Array.from(dirtyCategories).map(c => categoryNames[c] || c)
    setGlobalUnsavedChanges(isDirty, changedList)
    
    return () => {
      clearGlobalUnsavedChanges()
    }
  }, [isDirty, dirtyCategories, setGlobalUnsavedChanges, clearGlobalUnsavedChanges])
  
  // Block browser navigation (refresh, close tab) when dirty
  useEffect(() => {
    const handleBeforeUnload = (e: BeforeUnloadEvent) => {
      if (isDirty) {
        e.preventDefault()
        e.returnValue = ''
        return ''
      }
    }
    
    window.addEventListener('beforeunload', handleBeforeUnload)
    return () => window.removeEventListener('beforeunload', handleBeforeUnload)
  }, [isDirty])
  
  // Navigation confirmation handlers
  const confirmNavigation = useCallback(() => {
    if (pendingNavigation) {
      setShowUnsavedWarning(false)
      const target = pendingNavigation
      setPendingNavigation(null)
      setDirtyCategories(new Set())
      router.push(target)
    }
  }, [pendingNavigation, router])
  
  const cancelNavigation = useCallback(() => {
    setShowUnsavedWarning(false)
    setPendingNavigation(null)
  }, [])
  
  // Try to navigate - returns true if allowed, false if blocked
  const tryNavigate = useCallback((href: string): boolean => {
    if (!isDirty) {
      return true // Allow navigation
    }
    // Block and show warning
    setPendingNavigation(href)
    setShowUnsavedWarning(true)
    return false
  }, [isDirty])
  
  const updateSettings = useCallback(<K extends keyof SettingsState>(
    category: K, 
    data: Partial<SettingsState[K]>
  ) => {
    setSettings(prev => ({
      ...prev,
      [category]: { ...prev[category], ...data },
    }))
    setDirtyCategories(prev => new Set(prev).add(category as SettingsCategory))
  }, [])
  
  const setOriginalSettings = useCallback(<K extends keyof SettingsState>(
    category: K,
    data: SettingsState[K]
  ) => {
    setOriginalSettingsState(prev => ({ ...prev, [category]: data }))
    setSettings(prev => ({ ...prev, [category]: data }))
    setDirtyCategories(prev => {
      const next = new Set(prev)
      next.delete(category as SettingsCategory)
      return next
    })
  }, [])
  
  const saveAllSettings = useCallback(async () => {
    if (!isDirty) return
    
    setIsSaving(true)
    const errors: string[] = []
    const saved: SettingsCategory[] = []
    
    try {
      for (const category of dirtyCategories) {
        try {
          const categoryMapping: Record<SettingsCategory, string> = {
            branding: 'branding',
            mail: 'mail',
            security: 'security',
            serverDefaults: 'servers',
            nodes: 'nodes',
          }
          const apiCategory = categoryMapping[category]
          await api.put(`/api/settings/category/${apiCategory}`, {
            settings: settings[category],
          })
          saved.push(category)
        } catch (error: unknown) {
          errors.push(`${category}: ${getApiErrorMessage(error, 'Failed to save')}`)
        }
      }
      
      if (errors.length > 0) {
        toast.error(`Some settings failed to save:\n${errors.join('\n')}`)
      } else {
        toast.success('All settings saved successfully')
      }
      
      if (saved.length > 0) {
        setOriginalSettingsState(prev => mergeSavedSettings(prev, settings, saved))
        setDirtyCategories(prev => {
          const next = new Set(prev)
          for (const cat of saved) {
            next.delete(cat)
          }
          return next
        })
        // Refetch runtime settings if branding was saved
        if (saved.includes('branding')) {
          void refetchRuntimeSettings()
        }
        if (saved.includes('serverDefaults')) {
          void queryClient.invalidateQueries({ queryKey: ['server-defaults'] })
          void queryClient.invalidateQueries({ queryKey: ['settings', 'servers'] })
        }
      }
    } finally {
      setIsSaving(false)
    }
  }, [isDirty, dirtyCategories, settings, refetchRuntimeSettings, queryClient])
  
  // Discard all changes
  const discardChanges = useCallback(() => {
    setSettings(originalSettings)
    setDirtyCategories(new Set())
  }, [originalSettings])
  
  // Refresh all settings from API
  const refreshSettings = useCallback(async () => {
    setIsLoading(true)
    try {
      const [brandingRes, mailRes, securityRes, serversRes, nodesRes] = await Promise.all([
        api.get('/api/settings/category/branding'),
        api.get('/api/settings/category/mail'),
        api.get('/api/settings/category/security'),
        api.get('/api/settings/category/servers'),
        api.get('/api/settings/category/nodes'),
      ])
      
      const newSettings: SettingsState = {
        branding: brandingRes.data.data,
        mail: mailRes.data.data,
        security: securityRes.data.data,
        serverDefaults: normalizeServerDefaultSettings(serversRes.data.data),
        nodes: nodesRes.data.data,
      }
      
      setOriginalSettingsState(newSettings)
      setSettings(newSettings)
      setDirtyCategories(new Set())
    } catch (error) {
      console.error('Failed to load settings:', error)
      toast.error('Failed to load settings')
    } finally {
      setIsLoading(false)
    }
  }, [])
  
  return (
    <SettingsContext.Provider
      value={{
        settings,
        originalSettings,
        isDirty,
        dirtyCategories,
        isLoading,
        isSaving,
        showUnsavedWarning,
        pendingNavigation,
        confirmNavigation,
        cancelNavigation,
        tryNavigate,
        updateSettings,
        saveAllSettings,
        discardChanges,
        refreshSettings,
        setOriginalSettings,
      }}
    >
      {children}
    </SettingsContext.Provider>
  )
}
