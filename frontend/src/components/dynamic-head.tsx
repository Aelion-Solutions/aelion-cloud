'use client'

import { useEffect } from 'react'
import { useBrandingSettings } from '@/stores/runtime-settings'

export function DynamicHead() {
  const branding = useBrandingSettings()
  const { siteName, siteDescription, faviconUrl } = branding

  useEffect(() => {
    if (siteName) {
      document.title = siteName
    }

    if (faviconUrl) {
      const existingLinks = document.querySelectorAll('link[rel*="icon"]')
      existingLinks.forEach(link => link.remove())

      const link = document.createElement('link')
      link.rel = 'icon'
      link.href = faviconUrl
      document.head.appendChild(link)
    }

    if (siteDescription) {
      let metaDescription = document.querySelector('meta[name="description"]')
      if (!metaDescription) {
        metaDescription = document.createElement('meta')
        metaDescription.setAttribute('name', 'description')
        document.head.appendChild(metaDescription)
      }
      metaDescription.setAttribute('content', siteDescription)
    }
  }, [siteName, siteDescription, faviconUrl])

  return null
}
