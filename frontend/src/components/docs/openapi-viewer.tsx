'use client'

import { useTheme } from 'next-themes'
import { ApiReferenceReact } from '@scalar/api-reference-react'
import '@scalar/api-reference-react/style.css'

import openapi from '@openapi/openapi.json'

export function OpenApiViewer() {
  const { resolvedTheme } = useTheme()
  const isDark = resolvedTheme === 'dark'

  return (
    <div className="openapi-viewer rounded-lg border border-border bg-card overflow-hidden min-h-[720px]">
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
          proxyUrl: '',
        }}
      />
    </div>
  )
}
