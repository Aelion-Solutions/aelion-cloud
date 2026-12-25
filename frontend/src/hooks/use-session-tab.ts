'use client'

import { useCallback, useEffect, useState } from 'react'
import { usePathname, useRouter, useSearchParams } from 'next/navigation'

export interface UseSessionTabOptions {
  allowedTabs?: readonly string[]
  paramName?: string
}

function isAllowedTab(
  candidate: string | null | undefined,
  allowedTabs?: readonly string[],
): candidate is string {
  if (!candidate) return false
  if (allowedTabs && allowedTabs.length > 0) {
    return allowedTabs.includes(candidate)
  }
  return true
}

function readWindowSearchParam(paramName: string): string | null {
  if (typeof window === 'undefined') return null
  try {
    return new URLSearchParams(window.location.search).get(paramName)
  } catch {
    return null
  }
}

function readSessionStorageTab(key: string): string | null {
  if (typeof window === 'undefined') return null
  try {
    return sessionStorage.getItem(key)
  } catch {
    return null
  }
}

function resolveTabValue(params: {
  urlTab: string | null
  storageKey: string
  defaultTab: string
  allowedTabs?: readonly string[]
}): string {
  const { urlTab, storageKey, defaultTab, allowedTabs } = params
  if (isAllowedTab(urlTab, allowedTabs)) {
    return urlTab
  }
  const stored = readSessionStorageTab(storageKey)
  if (isAllowedTab(stored, allowedTabs)) {
    return stored
  }
  return defaultTab
}

/**
 * Persist an active tab id in URL search params (?tab=) with sessionStorage fallback.
 * URL ?tab= takes precedence when valid; tab switches update both sessionStorage and URL
 * via router.replace while preserving other query parameters.
 */
export function useSessionTab(
  prefix: string,
  id: string,
  defaultTab: string,
  options?: UseSessionTabOptions,
): [string, (tab: string) => void] {
  const router = useRouter()
  const pathname = usePathname()
  const searchParams = useSearchParams()
  const paramName = options?.paramName ?? 'tab'
  const allowedTabs = options?.allowedTabs
  const allowedTabsKey = allowedTabs ? allowedTabs.join('\0') : ''
  const storageKey = id ? `${prefix}:${id}` : prefix

  const urlTab = searchParams?.get(paramName) ?? readWindowSearchParam(paramName)

  const [tab, setTabState] = useState(() =>
    resolveTabValue({ urlTab, storageKey, defaultTab, allowedTabs }),
  )

  useEffect(() => {
    const resolved = resolveTabValue({ urlTab, storageKey, defaultTab, allowedTabs })
    // eslint-disable-next-line react-hooks/set-state-in-effect -- Re-hydrate when entity id, URL ?tab=, or allowed tabs change
    setTabState(resolved)
    if (isAllowedTab(urlTab, allowedTabs)) {
      try {
        sessionStorage.setItem(storageKey, urlTab)
      } catch {
        // Ignore quota / private-mode failures
      }
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps -- allowedTabsKey tracks allowedTabs by value
  }, [storageKey, defaultTab, urlTab, allowedTabsKey])

  const setTab = useCallback(
    (next: string) => {
      const resolved = isAllowedTab(next, allowedTabs) ? next : defaultTab
      setTabState(resolved)
      try {
        sessionStorage.setItem(storageKey, resolved)
      } catch {
        // Ignore quota / private-mode failures
      }

      const rawSearch =
        searchParams?.toString() ||
        (typeof window !== 'undefined' ? window.location.search : '')
      const nextParams = new URLSearchParams(rawSearch)
      nextParams.set(paramName, resolved)
      const basePath =
        pathname || (typeof window !== 'undefined' ? window.location.pathname : '')
      const query = nextParams.toString()
      router.replace(query ? `${basePath}?${query}` : basePath, { scroll: false })
    },
    // eslint-disable-next-line react-hooks/exhaustive-deps -- allowedTabsKey tracks allowedTabs by value
    [storageKey, defaultTab, allowedTabsKey, paramName, pathname, router, searchParams],
  )

  return [tab, setTab]
}
