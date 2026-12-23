'use client'

import { useCallback, useEffect, useState } from 'react'

function readSessionTab(key: string, defaultTab: string): string {
  if (typeof window === 'undefined') return defaultTab
  try {
    return sessionStorage.getItem(key) ?? defaultTab
  } catch {
    return defaultTab
  }
}

/**
 * Persist an active tab id in sessionStorage for the current browser tab.
 * Keys are scoped by prefix + entity id so deleted entities leave no long-lived localStorage orphans.
 */
export function useSessionTab(
  prefix: string,
  id: string,
  defaultTab: string
): [string, (tab: string) => void] {
  const storageKey = `${prefix}:${id}`
  const [tab, setTabState] = useState(() => readSessionTab(storageKey, defaultTab))

  useEffect(() => {
    // eslint-disable-next-line react-hooks/set-state-in-effect -- Re-hydrate when navigating between entity ids
    setTabState(readSessionTab(storageKey, defaultTab))
  }, [storageKey, defaultTab])

  const setTab = useCallback(
    (next: string) => {
      setTabState(next)
      try {
        sessionStorage.setItem(storageKey, next)
      } catch {
        // Ignore quota / private-mode failures
      }
    },
    [storageKey]
  )

  return [tab, setTab]
}
