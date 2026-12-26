'use client'

import { useEffect, useRef } from 'react'
import { useTheme } from 'next-themes'
import { ApiReferenceReact } from '@scalar/api-reference-react'
import '@scalar/api-reference-react/style.css'

import openapi from '@openapi/openapi.json'

const TRANSPARENT_PIXEL_DATA_URI =
  'data:image/gif;base64,R0lGODlhAQABAIAAAAAAAP///yH5BAEAAAAALAAAAAABAAEAAAIBRAA7'

function patchEmptyPlaceholderImages(root: HTMLElement): void {
  const placeholders = root.querySelectorAll<HTMLImageElement>('img:not([src]), img[src=""]')
  for (const img of placeholders) {
    img.setAttribute('src', TRANSPARENT_PIXEL_DATA_URI)
    if (!img.hasAttribute('alt')) {
      img.setAttribute('alt', '')
    }
  }
}

export function OpenApiViewer() {
  const { resolvedTheme } = useTheme()
  const isDark = resolvedTheme === 'dark'
  const containerRef = useRef<HTMLDivElement>(null)

  useEffect(() => {
    const container = containerRef.current
    if (!container) return

    patchEmptyPlaceholderImages(container)
    const observer = new MutationObserver(() => {
      patchEmptyPlaceholderImages(container)
    })
    observer.observe(container, { childList: true, subtree: true })
    return () => observer.disconnect()
  }, [isDark])

  return (
    <div
      ref={containerRef}
      className="openapi-viewer rounded-lg border border-border bg-card overflow-hidden min-h-[720px]"
    >
      <ApiReferenceReact
        key={isDark ? 'dark' : 'light'}
        configuration={{
          content: openapi,
          theme: 'kepler',
          darkMode: isDark,
          forceDarkModeState: isDark ? 'dark' : 'light',
          hideDarkModeToggle: true,
          hideModels: false,
          hideDownloadButton: false,
          withDefaultFonts: false,
          hideClientButton: true,
          hiddenClients: true,
          showDeveloperTools: 'never',
          telemetry: false,
          agent: { disabled: true },
          proxyUrl: '',
        }}
      />
    </div>
  )
}
