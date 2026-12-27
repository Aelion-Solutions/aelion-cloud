import { create } from 'zustand'
import { buildApiUrl } from '@/lib/api-url'
import { randomUuid } from '@/lib/random-uuid'
import { useAuthStore } from '@/stores/auth'

interface ClientHealthEventInput {
  eventType: string
  statusCode?: number
  endpoint?: string
  errorCode?: string
  errorMessage?: string
  pageUrl?: string
  duration?: number
  timestamp?: string
}

interface ClientHealthState {
  pendingEvents: ClientHealthEventInput[]
  sessionId: string
  isEnabled: boolean
  isFlushing: boolean
  lastFlush: number
  
  trackError: (error: {
    statusCode?: number
    endpoint?: string
    errorCode?: string
    errorMessage?: string
    duration?: number
  }) => void
  trackWarning: (warning: {
    statusCode?: number
    endpoint?: string
    errorCode?: string
    errorMessage?: string
  }) => void
  trackNetworkError: (error: {
    endpoint?: string
    errorMessage?: string
    duration?: number
  }) => void
  
  flush: () => Promise<void>
  setEnabled: (enabled: boolean) => void
}

function generateSessionId(): string {
  return randomUuid()
}

const FLUSH_INTERVAL = 30000
const MAX_PENDING_EVENTS = 50

export const useClientHealthStore = create<ClientHealthState>((set, get) => {
  let flushTimer: ReturnType<typeof setTimeout> | null = null
  
  const scheduleFlush = () => {
    if (flushTimer) return
    flushTimer = setTimeout(async () => {
      flushTimer = null
      await get().flush()
    }, FLUSH_INTERVAL)
  }
  
  return {
    pendingEvents: [],
    sessionId: typeof window !== 'undefined' ? generateSessionId() : '',
    isEnabled: true,
    isFlushing: false,
    lastFlush: Date.now(),
    
    trackError: (error) => {
      if (!get().isEnabled) return
      
      const event: ClientHealthEventInput = {
        eventType: 'error',
        statusCode: error.statusCode,
        endpoint: error.endpoint,
        errorCode: error.errorCode,
        errorMessage: error.errorMessage?.substring(0, 500),
        pageUrl: typeof window !== 'undefined' ? window.location.pathname : undefined,
        duration: error.duration,
        timestamp: new Date().toISOString(),
      }
      
      set(state => ({
        pendingEvents: [...state.pendingEvents, event].slice(-MAX_PENDING_EVENTS),
      }))

      scheduleFlush()

      if (get().pendingEvents.length >= 10 && !get().isFlushing) {
        void get().flush()
      }
    },

    trackWarning: (warning) => {
      if (!get().isEnabled) return

      const event: ClientHealthEventInput = {
        eventType: 'warning',
        statusCode: warning.statusCode,
        endpoint: warning.endpoint,
        errorCode: warning.errorCode,
        errorMessage: warning.errorMessage?.substring(0, 500),
        pageUrl: typeof window !== 'undefined' ? window.location.pathname : undefined,
        timestamp: new Date().toISOString(),
      }

      set(state => ({
        pendingEvents: [...state.pendingEvents, event].slice(-MAX_PENDING_EVENTS),
      }))

      scheduleFlush()

      if (get().pendingEvents.length >= 10 && !get().isFlushing) {
        void get().flush()
      }
    },

    trackNetworkError: (error) => {
      if (!get().isEnabled) return

      const event: ClientHealthEventInput = {
        eventType: 'network',
        endpoint: error.endpoint,
        errorMessage: error.errorMessage?.substring(0, 500),
        pageUrl: typeof window !== 'undefined' ? window.location.pathname : undefined,
        duration: error.duration,
        timestamp: new Date().toISOString(),
      }

      set(state => ({
        pendingEvents: [...state.pendingEvents, event].slice(-MAX_PENDING_EVENTS),
      }))

      scheduleFlush()

      if (get().pendingEvents.length >= 10 && !get().isFlushing) {
        void get().flush()
      }
    },

    flush: async () => {
      const { pendingEvents, sessionId, isFlushing } = get()
      if (pendingEvents.length === 0 || isFlushing) return

      // Ingest endpoints require auth - skip until the session has a token
      const accessToken = useAuthStore.getState().accessToken
      if (!accessToken) return

      const eventsToSend = [...pendingEvents]
      set({ pendingEvents: [], lastFlush: Date.now(), isFlushing: true })

      try {
        const response = await fetch(buildApiUrl('/api/client-health/batch'), {
          method: 'POST',
          headers: {
            'Content-Type': 'application/json',
            Authorization: `Bearer ${accessToken}`,
          },
          body: JSON.stringify({
            events: eventsToSend.map(e => ({ ...e, sessionId })),
          }),
          credentials: 'include',
        })
        if (!response.ok) {
          throw new Error(`Client health batch failed with status ${response.status}`)
        }
      } catch {
        set(state => ({
          pendingEvents: [...eventsToSend, ...state.pendingEvents].slice(-MAX_PENDING_EVENTS),
        }))
      } finally {
        set({ isFlushing: false })
      }
    },
    
    setEnabled: (enabled) => set({ isEnabled: enabled }),
  }
})

if (typeof window !== 'undefined') {
  window.addEventListener('beforeunload', () => {
    const store = useClientHealthStore.getState()
    const accessToken = useAuthStore.getState().accessToken
    if (store.pendingEvents.length === 0 || !accessToken) return

    const body = JSON.stringify({
      events: store.pendingEvents.map(e => ({ ...e, sessionId: store.sessionId })),
    })

    // sendBeacon cannot set Authorization; use keepalive fetch instead
    void fetch(buildApiUrl('/api/client-health/batch'), {
      method: 'POST',
      headers: {
        'Content-Type': 'application/json',
        Authorization: `Bearer ${accessToken}`,
      },
      body,
      keepalive: true,
      credentials: 'include',
    })
  })
}
