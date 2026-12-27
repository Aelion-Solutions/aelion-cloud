import { beforeEach, describe, expect, it, vi } from 'vitest'
import { fireEvent, render, screen } from '@testing-library/react'
import { renderWithProviders } from '../utils/render'
import { resetAuthStore, seedAuthUser } from '../utils/auth'
import { testAdmin } from '../utils/fixtures'
import DocsLayout from '@/app/docs/layout'
import {
  DocsAlert,
  DocsAlertDescription,
  DocsAlertTitle,
  DocsCard,
  DocsCardContent,
  DocsCardDescription,
  DocsCardHeader,
  DocsCardTitle,
  DocsTable,
  DocsTableBody,
  DocsTableCell,
  DocsTableHead,
  DocsTableHeader,
  DocsTableRow,
} from '@/components/docs'
import { OpenApiViewer } from '@/components/docs/openapi-viewer'

const mockState = vi.hoisted(() => ({ pathname: '/docs' }))

vi.mock('next/navigation', () => ({
  usePathname: () => mockState.pathname,
  useRouter: () => ({ push: vi.fn(), replace: vi.fn() }),
  useSearchParams: () => new URLSearchParams(),
}))

vi.mock('next/link', () => ({
  default: ({ children, href, ...props }: { children: React.ReactNode; href: string }) => (
    <a href={href} {...props}>
      {children}
    </a>
  ),
}))

vi.mock('@scalar/api-reference-react', () => ({
  ApiReferenceReact: ({ configuration }: { configuration: { customCss?: string; darkMode?: boolean } }) => (
    <div data-testid="scalar-mock" data-dark={String(configuration.darkMode)}>
      {/* eslint-disable-next-line @next/next/no-img-element */}
      <img alt="" />
      <span>{configuration.customCss?.includes('--ae-bg-surface') ? 'vantage-themed' : 'unthemed'}</span>
    </div>
  ),
}))

describe('Vantage DocsLayout and Docs components', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    resetAuthStore()
    mockState.pathname = '/docs'
  })

  it('renders Vantage HorizonBar + collapsible ContextRail, filters docs via live search and / shortcut, and toggles mobile drawer', () => {
    seedAuthUser(testAdmin)
    renderWithProviders(
      <DocsLayout>
        <h1>Introduction Content</h1>
      </DocsLayout>,
    )

    expect(screen.getByText('Introduction Content')).toBeInTheDocument()
    expect(screen.getAllByText('Dashboard').length).toBeGreaterThan(0)

    // Collapse & expand ContextRail
    const collapseBtn = screen.getByRole('button', { name: /Collapse context rail/i })
    fireEvent.click(collapseBtn)
    expect(screen.getByRole('button', { name: /Expand context rail/i })).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: /Expand context rail/i }))

    // Press '/' shortcut to focus searchbox
    const searchInput = screen.getByRole('searchbox', { name: /Search documentation/i })
    fireEvent.keyDown(document, { key: '/' })
    expect(document.activeElement).toBe(searchInput)

    // Search for a matching doc entry
    fireEvent.change(searchInput, { target: { value: 'docker' } })
    expect(screen.getByRole('list', { name: /Search results/i })).toBeInTheDocument()
    expect(screen.getByText('Docker Deployment')).toBeInTheDocument()

    // Press Escape to clear search
    fireEvent.keyDown(searchInput, { key: 'Escape' })
    expect(searchInput).toHaveValue('')

    // Search for non-existent query -> empty state + reset button
    fireEvent.change(searchInput, { target: { value: 'xyzzynonexistentdoc999' } })
    expect(screen.getByText(/No docs found/i)).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: /Reset search/i }))
    expect(searchInput).toHaveValue('')

    // Type again and use clear 'X' button
    fireEvent.change(searchInput, { target: { value: 'api' } })
    fireEvent.click(screen.getByRole('button', { name: /Clear search/i }))
    expect(searchInput).toHaveValue('')

    // Open mobile drawer and close with Escape
    fireEvent.click(screen.getByRole('button', { name: /Toggle documentation menu/i }))
    expect(screen.getByRole('complementary', { name: /Documentation navigation/i })).toBeInTheDocument()
    fireEvent.keyDown(document, { key: 'Escape' })
    expect(screen.queryByRole('complementary', { name: /Documentation navigation/i })).not.toBeInTheDocument()
  })

  it('shows Login link when unauthenticated in DocsLayout', () => {
    mockState.pathname = '/docs/api'
    renderWithProviders(
      <DocsLayout>
        <p>API Docs</p>
      </DocsLayout>,
    )
    expect(screen.getAllByText('Login').length).toBeGreaterThan(0)
  })

  it('renders DocsCard, DocsAlert tones, DocsTable, and Vantage-themed OpenApiViewer', () => {
    render(
      <div>
        <DocsCard>
          <DocsCardHeader>
            <DocsCardTitle>Overview</DocsCardTitle>
            <DocsCardDescription>Summary text</DocsCardDescription>
          </DocsCardHeader>
          <DocsCardContent>Body</DocsCardContent>
        </DocsCard>
        <DocsAlert tone="warn">
          <DocsAlertTitle>Warning</DocsAlertTitle>
          <DocsAlertDescription>Check config</DocsAlertDescription>
        </DocsAlert>
        <DocsTable>
          <DocsTableHeader>
            <DocsTableRow>
              <DocsTableHead>Col</DocsTableHead>
            </DocsTableRow>
          </DocsTableHeader>
          <DocsTableBody>
            <DocsTableRow>
              <DocsTableCell>Val</DocsTableCell>
            </DocsTableRow>
          </DocsTableBody>
        </DocsTable>
      </div>,
    )

    expect(screen.getByText('Overview')).toBeInTheDocument()
    expect(screen.getByText('Check config')).toBeInTheDocument()
    expect(screen.getByText('Val')).toBeInTheDocument()

    renderWithProviders(<OpenApiViewer />)
    expect(screen.getByTestId('scalar-mock')).toHaveTextContent('vantage-themed')
  })
})
