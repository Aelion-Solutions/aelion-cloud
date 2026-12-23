'use client'

import { ApiReferenceReact } from '@scalar/api-reference-react'
import '@scalar/api-reference-react/style.css'

import openapi from '@openapi/openapi.json'

export function OpenApiViewer() {
  return (
    <div className="openapi-viewer rounded-lg border border-slate-700 overflow-hidden min-h-[720px] [&_.scalar-app]:!bg-slate-900">
      <ApiReferenceReact
        configuration={{
          content: openapi,
          theme: 'kepler',
          darkMode: true,
          hideModels: false,
          hideDownloadButton: false,
        }}
      />
    </div>
  )
}
