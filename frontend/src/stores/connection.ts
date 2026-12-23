'use client'

import { create } from 'zustand'
import { config } from '@/config'

export type ConnectionStatus = 'connected' | 'connecting' | 'disconnected' | 'error'

interface ConnectionState {
  // Backend API connection status
  status: ConnectionStatus
  lastChecked: Date | null
  consecutiveFailures: number
  errorMessage: string | null
  
  // Manual retry trigger (incrementing this triggers a check)
  retryTrigger: number
  isRetrying: boolean
  
  // Actions
  setStatus: (status: ConnectionStatus, error?: string) => void
  recordFailure: () => void
  recordSuccess: () => void
  triggerRetry: () => void
  setRetrying: (isRetrying: boolean) => void
}

export const useConnectionStore = create<ConnectionState>((set, get) => ({
  status: 'connecting',
  lastChecked: null,
  consecutiveFailures: 0,
  errorMessage: null,
  retryTrigger: 0,
  isRetrying: false,
  
  setStatus: (status, error) => set({ 
    status, 
    errorMessage: error || null,
    lastChecked: new Date(),
  }),
  
  recordFailure: () => {
    const failures = get().consecutiveFailures + 1
    set({ 
      consecutiveFailures: failures,
      status: failures >= config.connection.failuresBeforeError ? 'error' : 'disconnected',
      lastChecked: new Date(),
      isRetrying: false,
    })
  },
  
  recordSuccess: () => set({ 
    consecutiveFailures: 0, 
    status: 'connected',
    errorMessage: null,
    lastChecked: new Date(),
    isRetrying: false,
  }),
  
  triggerRetry: () => set((state) => ({ 
    retryTrigger: state.retryTrigger + 1,
    isRetrying: true,
  })),
  
  setRetrying: (isRetrying) => set({ isRetrying }),
}))
