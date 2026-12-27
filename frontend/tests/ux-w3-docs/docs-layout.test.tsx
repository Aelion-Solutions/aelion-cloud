import { beforeEach, describe, expect, it, vi } from 'vitest'
import { fireEvent, render, screen, within } from '@testing-library/react'
import { renderToStaticMarkup } from 'react-dom/server'
import { useAuthStore } from '@/stores/auth'

const navState = vi.hoisted(() => ({
  pathname: '/docs',
}))

const themeState = vi.hoisted(() => ({
  setTheme: vi.fn(),
}))

vi.mock('next/navigation', () => ({
  usePathname: () => navState.pathname,
  useRouter: () => ({
    push: vi.fn(),
    replace: vi.fn(),
    back: vi.fn(),
    forward: vi.fn(),
    refresh: vi.fn(),
    prefetch: vi.fn(),
  }),
  useSearchParams: () => new URLSearchParams(),
}))

vi.mock('next-themes', () => ({
  useTheme: () => ({
    theme: 'light',
    resolvedTheme: 'light',
    setTheme: themeState.setTheme,
  }),
}))

import DocsLayout from '@/app/docs/layout'

describe('DocsLayout', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    navState.pathname = '/docs'
    useAuthStore.setState({
      user: null,
      isAuthenticated: false,
      isHydrated: true,
      requiresTwoFactorSetup: false,
    })
  })

  it('renders ThemeToggle controls, page children, and auth-aware back link', () => {
    const view = render(
      <DocsLayout>
        <h1>Docs Content</h1>
      </DocsLayout>,
    )

    expect(screen.getByText('Docs Content')).toBeInTheDocument()
    const themeToggles = screen.getAllByRole('button', { name: /toggle theme/i })
    expect(themeToggles.length).toBeGreaterThanOrEqual(2)
    expect(screen.getAllByRole('link', { name: /login/i }).length).toBeGreaterThanOrEqual(1)
    view.unmount()

    useAuthStore.setState({ isAuthenticated: true })
    // SSR / initial prerender HTML MUST match unauthenticated fallback (Login) before client mount
    // and normalize trailingSlash:true pathnames ('/docs/' === '/docs') so hydration never throws #418.
    navState.pathname = '/docs/'
    const ssrHtml = renderToStaticMarkup(
      <DocsLayout>
        <h1>SSR Authed Docs</h1>
      </DocsLayout>,
    )
    expect(ssrHtml).toContain('href="/login"')
    expect(ssrHtml).not.toContain('href="/dashboard"')
    expect(ssrHtml).toContain('aria-current="page"')
    navState.pathname = '/docs'

    render(
      <DocsLayout>
        <h1>Authed Docs</h1>
      </DocsLayout>,
    )
    expect(screen.getAllByRole('link', { name: /dashboard/i }).length).toBeGreaterThanOrEqual(1)
  })

  it('filters documentation routes live, shows section badges, and supports clearing search', () => {
    render(
      <DocsLayout>
        <div>Body</div>
      </DocsLayout>,
    )

    const searchInput = screen.getByRole('searchbox', { name: /search documentation/i })
    expect(screen.getByRole('navigation', { name: /documentation/i })).toBeInTheDocument()

    fireEvent.change(searchInput, { target: { value: 'upgrading' } })

    expect(screen.queryByRole('navigation', { name: /documentation/i })).not.toBeInTheDocument()
    const resultsList = screen.getByRole('list', { name: /search results/i })
    expect(resultsList).toBeInTheDocument()
    expect(within(resultsList).getByText('Upgrading Aelion Cloud')).toBeInTheDocument()
    expect(within(resultsList).getByText('Deployment')).toBeInTheDocument()

    const clearButton = screen.getByRole('button', { name: /clear search/i })
    fireEvent.click(clearButton)

    expect(searchInput).toHaveValue('')
    expect(screen.getByRole('navigation', { name: /documentation/i })).toBeInTheDocument()
  })

  it('renders a helpful empty state with reset action when no docs match', () => {
    render(
      <DocsLayout>
        <div>Body</div>
      </DocsLayout>,
    )

    const searchInput = screen.getByRole('searchbox', { name: /search documentation/i })
    fireEvent.change(searchInput, { target: { value: 'zzzz-unknown-topic' } })

    expect(screen.getByText(/No docs found for/i)).toBeInTheDocument()
    expect(screen.getByText(/Try keywords like/i)).toBeInTheDocument()

    const resetButton = screen.getByRole('button', { name: /^reset search$/i })
    fireEvent.click(resetButton)

    expect(searchInput).toHaveValue('')
    expect(screen.getByRole('navigation', { name: /documentation/i })).toBeInTheDocument()
  })

  it('focuses the search input with the / keyboard shortcut and clears on Escape', () => {
    render(
      <DocsLayout>
        <div>Body</div>
      </DocsLayout>,
    )

    const searchInput = screen.getByRole('searchbox', { name: /search documentation/i })
    expect(document.activeElement).not.toBe(searchInput)

    fireEvent.keyDown(document, { key: '/' })
    expect(document.activeElement).toBe(searchInput)

    fireEvent.change(searchInput, { target: { value: 'daemon' } })
    expect(searchInput).toHaveValue('daemon')

    fireEvent.keyDown(searchInput, { key: 'Escape' })
    expect(searchInput).toHaveValue('')
  })

  it('opens and closes the mobile menu drawer via button, backdrop, result click, and Escape', () => {
    render(
      <DocsLayout>
        <div>Body</div>
      </DocsLayout>,
    )

    const toggleButton = screen.getByRole('button', { name: /toggle documentation menu/i })
    expect(toggleButton).toHaveAttribute('aria-expanded', 'false')

    // Open and close via Escape
    fireEvent.click(toggleButton)
    expect(toggleButton).toHaveAttribute('aria-expanded', 'true')
    expect(screen.getByRole('button', { name: /close documentation menu/i })).toBeInTheDocument()

    fireEvent.keyDown(document, { key: 'Escape' })
    expect(toggleButton).toHaveAttribute('aria-expanded', 'false')

    // Open and close via backdrop click
    fireEvent.click(toggleButton)
    fireEvent.click(screen.getByRole('button', { name: /close documentation menu/i }))
    expect(toggleButton).toHaveAttribute('aria-expanded', 'false')

    // Open, search, click a result link, and confirm drawer closes
    fireEvent.click(toggleButton)
    const searchInput = screen.getByRole('searchbox', { name: /search documentation/i })
    fireEvent.change(searchInput, { target: { value: 'quick start' } })
    fireEvent.click(screen.getByText('Quick Start'))
    expect(toggleButton).toHaveAttribute('aria-expanded', 'false')
  })
})
