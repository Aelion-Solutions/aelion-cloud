'use client'

import axios from 'axios'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { useState, useEffect, createContext, useContext } from 'react'
import { ThemeProvider } from 'next-themes'
import { InlineToast, TooltipProvider } from '@/ui'
import { useAuthStore } from '@/stores/auth'
import { useRuntimeSettingsStore } from '@/stores/runtime-settings'
import { useConnectionStore } from '@/stores/connection'
import { DynamicHead } from '@/components/dynamic-head'
import { BrandingStyles } from '@/components/branding-styles'
import { setupGlobalErrorHandler } from '@/lib/client-logger'
import { ConnectionMonitor, ConnectionToast } from '@/components/connection-status'
import { UnsavedChangesDialog } from '@/components/unsaved-changes-dialog'
import { DevConsoleEasterEgg } from '@/components/dev-console-easter-egg'
import { LocaleSync } from '@/components/language-switcher'

interface AuthContextValue {
  isReady: boolean
}

const AuthContext = createContext<AuthContextValue>({ isReady: false })

export function useAuthReady() {
  return useContext(AuthContext)
}

function AuthProvider({ children }: { children: React.ReactNode }) {
  const [isReady, setIsReady] = useState(false)
  const isHydrated = useAuthStore((state) => state.isHydrated)
  const isAuthenticated = useAuthStore((state) => state.isAuthenticated)
  const validateSession = useAuthStore((state) => state.validateSession)
  const refreshAccessToken = useAuthStore((state) => state.refreshAccessToken)
  const initializeSettings = useRuntimeSettingsStore((state) => state.initialize)
  const refetchSettings = useRuntimeSettingsStore((state) => state.refetch)
  const settingsBackendOnline = useRuntimeSettingsStore((state) => state.backendOnline)
  const connectionStatus = useConnectionStore((state) => state.status)

  useEffect(() => {
    void initializeSettings()

    // Setup global error handler for client-side logging
    setupGlobalErrorHandler()
  }, [initializeSettings])

  useEffect(() => {
    if (!isHydrated) return

    // Once hydrated, validate the session if user appears to be logged in
    if (isAuthenticated) {
      void validateSession().finally(() => {
        queueMicrotask(() => {
          setIsReady(true)
        })
      })
    } else {
      queueMicrotask(() => {
        setIsReady(true)
      })
    }
  }, [isHydrated, isAuthenticated, validateSession])

  useEffect(() => {
    if (!isAuthenticated) return

    const handleVisibility = () => {
      if (document.visibilityState !== 'visible') return
      void refreshAccessToken()
    }

    document.addEventListener('visibilitychange', handleVisibility)
    return () => document.removeEventListener('visibilitychange', handleVisibility)
  }, [isAuthenticated, refreshAccessToken])

  useEffect(() => {
    if (settingsBackendOnline || connectionStatus !== 'connected') return
    void refetchSettings()
  }, [settingsBackendOnline, connectionStatus, refetchSettings])

  return (
    <AuthContext.Provider value={{ isReady }}>
      {children}
    </AuthContext.Provider>
  )
}

export function Providers({ children }: { children: React.ReactNode }) {
  const [queryClient] = useState(
    () =>
      new QueryClient({
        defaultOptions: {
          queries: {
            staleTime: 60 * 1000,
            refetchOnWindowFocus: false,
            retry: (failureCount, error: unknown) => {
              if (!axios.isAxiosError(error)) {
                return failureCount < 2
              }

              const status = error.response?.status
              // Don't retry auth, missing routes, or other client errors.
              if (status && status >= 400 && status < 500 && status !== 408 && status !== 429) {
                return false
              }
              // Don't retry on network errors (connection status handles this)
              if (!error.response) {
                return false
              }
              return failureCount < 2
            },
          },
          mutations: {
            retry: false, // Don't retry mutations
            onError: () => {
              // Errors are handled by individual mutation handlers
              // This just prevents unhandled promise rejections
            },
          },
        },
      }),
  )

  return (
    <QueryClientProvider client={queryClient}>
      <ThemeProvider
        attribute="class"
        defaultTheme="system"
        enableSystem
        disableTransitionOnChange
      >
        <TooltipProvider delayDuration={300}>
          <AuthProvider>
            <ConnectionMonitor />
            <ConnectionToast />
            <DynamicHead />
            <BrandingStyles />
            <UnsavedChangesDialog />
            <DevConsoleEasterEgg />
            <LocaleSync />
            {children}
            <InlineToast />
          </AuthProvider>
        </TooltipProvider>
      </ThemeProvider>
    </QueryClientProvider>
  )
}
