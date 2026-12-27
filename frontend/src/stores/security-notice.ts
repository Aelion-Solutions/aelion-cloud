'use client'

import { create } from 'zustand'

export const SECURITY_NOTICE_DISMISSED_KEY = 'aelion-security-notice-dismissed'

function readPermanentDismissal(): boolean {
  if (typeof window === 'undefined') return false
  try {
    return window.localStorage.getItem(SECURITY_NOTICE_DISMISSED_KEY) === 'true'
  } catch {
    return false
  }
}

function writePermanentDismissal(dismissed: boolean): void {
  if (typeof window === 'undefined') return
  try {
    if (dismissed) {
      window.localStorage.setItem(SECURITY_NOTICE_DISMISSED_KEY, 'true')
    } else {
      window.localStorage.removeItem(SECURITY_NOTICE_DISMISSED_KEY)
    }
  } catch {
    // Ignore storage quota / privacy mode errors
  }
}

interface SecurityNoticeState {
  dismissedForSession: boolean
  dismissedPermanently: boolean
  dismissForSession: () => void
  dismissPermanently: () => void
  syncFromStorage: () => void
  reset: () => void
}

export const useSecurityNoticeStore = create<SecurityNoticeState>((set) => ({
  dismissedForSession: false,
  dismissedPermanently: false,
  dismissForSession: () => set({ dismissedForSession: true }),
  dismissPermanently: () => {
    writePermanentDismissal(true)
    set({ dismissedPermanently: true })
  },
  syncFromStorage: () => {
    set({ dismissedPermanently: readPermanentDismissal() })
  },
  reset: () => {
    writePermanentDismissal(false)
    set({ dismissedForSession: false, dismissedPermanently: false })
  },
}))
