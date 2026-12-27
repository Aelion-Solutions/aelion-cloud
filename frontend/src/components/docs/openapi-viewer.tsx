'use client'

import { useEffect, useRef } from 'react'
import { useTheme } from 'next-themes'
import { ApiReferenceReact } from '@scalar/api-reference-react'
import '@scalar/api-reference-react/style.css'

import openapi from '@openapi/openapi.json'

const TRANSPARENT_PIXEL_DATA_URI =
  'data:image/gif;base64,R0lGODlhAQABAIAAAAAAAP///yH5BAEAAAAALAAAAAABAAEAAAIBRAA7'

const VANTAGE_SCALAR_CSS = `
.openapi-viewer .scalar-app,
.openapi-viewer {
  --scalar-font: var(--ae-font-sans);
  --scalar-font-code: var(--ae-font-mono);
  --scalar-background-1: var(--ae-bg-surface);
  --scalar-background-2: var(--ae-bg-recessed);
  --scalar-background-3: var(--ae-bg-elevated);
  --scalar-background-accent: var(--ae-accent-soft);
  --scalar-color-1: var(--ae-text-primary);
  --scalar-color-2: var(--ae-text-secondary);
  --scalar-color-3: var(--ae-text-muted);
  --scalar-color-accent: var(--ae-accent);
  --scalar-border-color: var(--ae-border-subtle);
  --scalar-radius: var(--ae-radius-sm);
  --scalar-radius-lg: var(--ae-radius-md);
  --scalar-button-1: var(--ae-action-primary-bg);
  --scalar-button-1-color: var(--ae-action-primary-fg);
  --scalar-button-1-hover: var(--ae-action-primary-hover);
  --scalar-color-green: var(--ae-status-live);
  --scalar-color-orange: var(--ae-status-warn);
  --scalar-color-red: var(--ae-status-fault);
  --scalar-color-blue: var(--ae-status-active);
  --scalar-color-purple: var(--ae-accent);
}
.openapi-viewer pre,
.openapi-viewer code {
  font-family: var(--ae-font-mono);
}
`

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
      data-slot="openapi-viewer"
      className="openapi-viewer min-h-[720px] overflow-hidden rounded-[var(--ae-radius-md)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)] text-[var(--ae-text-primary)]"
    >
      <ApiReferenceReact
        key={isDark ? 'dark' : 'light'}
        configuration={{
          content: openapi,
          theme: 'kepler',
          customCss: VANTAGE_SCALAR_CSS,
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
