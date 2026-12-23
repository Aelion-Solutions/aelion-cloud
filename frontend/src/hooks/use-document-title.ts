'use client'

import { useEffect } from 'react'
import { useBrandingStore } from '@/stores/branding'
import { PRODUCT_NAME_SHORT, PRODUCT_CONSOLE } from '@aelion/shared'

/**
 * Custom hook to set the document title dynamically
 * Uses the branding store to get the site name for the suffix
 */
export function useDocumentTitle(title: string) {
  const { branding } = useBrandingStore()
  const siteName = branding.siteName || PRODUCT_NAME_SHORT
  
  useEffect(() => {
    const previousTitle = document.title
    document.title = title ? `${title} · ${siteName} · ${PRODUCT_CONSOLE}` : siteName + ' · ' + PRODUCT_CONSOLE
    
    return () => {
      document.title = previousTitle
    }
  }, [title, siteName])
}

/**
 * Helper to generate page title based on route
 */
export const pageTitles: Record<string, string> = {
  '/dashboard': 'Dashboard',
  '/servers': 'Servers',
  '/groups': 'Game Server Groups',
  '/nodes': 'Nodes',
  '/templates': 'Templates',
  '/users': 'Users',
  '/admin': 'Administration',
  '/account': 'Account Settings',
  '/login': 'Sign In',
  '/setup': 'Setup',
}

export function getPageTitle(pathname: string): string {
  // Check for exact match first
  if (pageTitles[pathname]) {
    return pageTitles[pathname]
  }
  
  // Check for partial matches (e.g., /servers/123)
  for (const [route, title] of Object.entries(pageTitles)) {
    if (pathname.startsWith(route + '/')) {
      return title
    }
  }
  
  return ''
}
