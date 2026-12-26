import { describe, expect, it, vi } from 'vitest'
import { render, waitFor } from '@testing-library/react'

const scalarMock = vi.hoisted(() => ({
  lastConfig: null as Record<string, unknown> | null,
}))

vi.mock('next-themes', () => ({
  useTheme: () => ({
    theme: 'light',
    resolvedTheme: 'light',
    setTheme: vi.fn(),
  }),
}))

vi.mock('@scalar/api-reference-react/style.css', () => ({}))

vi.mock('@scalar/api-reference-react', () => ({
  ApiReferenceReact: ({ configuration }: { configuration: Record<string, unknown> }) => {
    scalarMock.lastConfig = configuration
    return (
      <div data-testid="scalar-mock">
        {/* eslint-disable-next-line @next/next/no-img-element */}
        <img className="cm-widgetBuffer" aria-hidden="true" alt="" />
      </div>
    )
  },
}))

import { OpenApiViewer } from '@/components/docs/openapi-viewer'

describe('OpenApiViewer', () => {
  it('disables Scalar Agent/AI and remote fonts/telemetry and patches empty widgetBuffer images', async () => {
    const { container } = render(<OpenApiViewer />)

    expect(scalarMock.lastConfig).toMatchObject({
      withDefaultFonts: false,
      telemetry: false,
      agent: { disabled: true },
      proxyUrl: '',
      hideClientButton: true,
      hiddenClients: true,
      showDeveloperTools: 'never',
    })

    // Append a dynamic img with empty src to verify the MutationObserver path
    const dynamicImg = document.createElement('img')
    dynamicImg.setAttribute('src', '')
    container.querySelector('[data-testid="scalar-mock"]')?.appendChild(dynamicImg)

    await waitFor(() => {
      const imgs = container.querySelectorAll('img')
      expect(imgs).toHaveLength(2)
      for (const img of imgs) {
        expect(img.getAttribute('src')).toMatch(/^data:image\/gif;base64,/)
      }
    })
  })
})
