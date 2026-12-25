import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { act, fireEvent, render, screen } from '@testing-library/react'
import { PermissionChecklist, type PermissionCategory } from '@/components/permission-checklist'
import { UIErrorBoundary } from '@/components/ui-error-boundary'
import { tokenizeUrl } from '@/components/docs/docs-url'
import { DEFAULT_FILE_BROWSER_FEATURES, joinPath } from '@/components/file-browser/types'
import { deriveDebugSourceFromPath } from '@/lib/debug-request-source'
import { TemplateVariablesPanel } from '@/components/template-variables-panel'
import { FileTreeItem } from '@/components/file-browser/file-tree-item'
import type { FileTreeNode } from '@/components/file-browser/utils'
import { LayoutSidebar } from '@/components/layout/layout-sidebar'
import { useAuthStore } from '@/stores/auth'
import { renderWithProviders } from '../utils/render'
import { testAdmin } from '../utils/fixtures'
import { ensureRadixDomMocks, stubClipboard } from '../w2-admin/helpers'

const sampleCategories: PermissionCategory[] = [
  {
    slug: 'servers',
    name: 'Servers',
    description: 'Manage game servers',
    icon: 'server',
    sortOrder: 1,
    permissions: [
      { key: 'servers.read', label: 'Read Servers', description: 'View server list' },
      { key: 'servers.console', label: 'Server Console', description: 'Run console commands' },
    ],
  },
  {
    slug: 'nodes',
    name: 'Nodes',
    description: 'Manage daemon hosts',
    icon: 'cpu',
    sortOrder: 2,
    permissions: [
      { key: 'nodes.read', label: 'Read Nodes', description: 'Inspect node health' },
    ],
  },
]

describe('PermissionChecklist search regression and interactions', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    ensureRadixDomMocks()
  })

  it('filters by category and permission without triggering an infinite update loop', () => {
    const onChange = vi.fn()
    renderWithProviders(
      <PermissionChecklist
        categories={sampleCategories}
        selectedPermissions={['servers.read']}
        onChange={onChange}
      />,
    )

    const searchInput = screen.getByPlaceholderText('Search permissions or categories...')

    // Search matching a specific permission auto-expands its category without looping
    fireEvent.change(searchInput, { target: { value: 'console' } })
    expect(screen.getByText('1 matching')).toBeInTheDocument()
    expect(screen.getByText('Server Console')).toBeInTheDocument()
    expect(screen.queryByText('Read Nodes')).not.toBeInTheDocument()

    // Search matching a category name includes all permissions in that category
    fireEvent.change(searchInput, { target: { value: 'nodes' } })
    expect(screen.getByText('1 matching')).toBeInTheDocument()
    expect(screen.getByText('Read Nodes')).toBeInTheDocument()

    // Search matching nothing displays the empty search message
    fireEvent.change(searchInput, { target: { value: 'nonexistent-perm-xyz' } })
    expect(screen.getByText('0 matching')).toBeInTheDocument()
    expect(screen.getByText('No permissions match your search.')).toBeInTheDocument()

    // Clearing search restores full list and hides matching badge
    fireEvent.change(searchInput, { target: { value: '' } })
    expect(screen.queryByText(/matching/)).not.toBeInTheDocument()
    expect(screen.getByText('Servers')).toBeInTheDocument()
    expect(screen.getByText('Nodes')).toBeInTheDocument()
  })

  it('supports accordion toggling via user click on trigger', () => {
    renderWithProviders(
      <PermissionChecklist
        categories={sampleCategories}
        selectedPermissions={[]}
        onChange={vi.fn()}
      />,
    )

    fireEvent.click(screen.getByText('Servers'))
    expect(screen.getByText('Read Servers')).toBeInTheDocument()
    fireEvent.click(screen.getByText('Servers'))
  })
})

describe('Reliability fixes regression suite', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    ensureRadixDomMocks()
  })

  afterEach(() => {
    vi.useRealTimers()
    vi.restoreAllMocks()
  })

  it('handles UIErrorBoundary auto-retry timer, successful reload, and hard refresh', async () => {
    vi.useFakeTimers()
    vi.spyOn(console, 'error').mockImplementation(() => {})
    vi.spyOn(console, 'warn').mockImplementation(() => {})
    const reloadSpy = vi.fn()
    const origLocation = window.location
    Object.defineProperty(window, 'location', {
      configurable: true,
      value: { ...origLocation, reload: reloadSpy },
    })

    const fetchSpy = vi
      .spyOn(globalThis, 'fetch')
      .mockResolvedValueOnce(new Response(null, { status: 200 }))

    function ThrowChunk(): React.ReactNode {
      throw new Error('ChunkLoadError: Loading chunk 99 failed')
    }

    const { unmount } = render(
      <UIErrorBoundary>
        <ThrowChunk />
      </UIErrorBoundary>,
    )

    // Click Hard Refresh button -> invokes window.location.reload()
    fireEvent.click(screen.getByRole('button', { name: /Hard Refresh/i }))
    expect(reloadSpy).toHaveBeenCalledTimes(1)

    // Advance auto-retry timer (3s) -> fetches /api/health/live -> ok -> reloads
    await act(async () => {
      vi.advanceTimersByTime(3000)
      await Promise.resolve()
    })
    expect(fetchSpy).toHaveBeenCalledWith('/api/health/live', expect.any(Object))
    expect(reloadSpy).toHaveBeenCalledTimes(2)

    unmount()
    Object.defineProperty(window, 'location', { configurable: true, value: origLocation })
  })

  it('tokenizes URLs safely across edge cases without ReDoS', () => {
    expect(tokenizeUrl('http://')).toEqual([{ kind: 'plain', value: 'http://' }])
    expect(tokenizeUrl('https://example.com:')).toEqual([
      { kind: 'plain', value: 'https://example.com:' },
    ])
    expect(tokenizeUrl('HTTPS://panel.example.com:8443/api?v=2#sec')).toEqual([
      { kind: 'scheme', value: 'HTTPS' },
      { kind: 'sep', value: '://' },
      { kind: 'host', value: 'panel.example.com' },
      { kind: 'sep', value: ':' },
      { kind: 'port', value: '8443' },
      { kind: 'path', value: '/api' },
      { kind: 'query', value: '?v=2' },
      { kind: 'query', value: '#sec' },
    ])
  })

  it('trims trailing slashes and edge dashes linearly', () => {
    expect(joinPath('plugins///', '///test.jar')).toBe('plugins/test.jar')
    expect(joinPath('', '/root.yml')).toBe('root.yml')
    expect(deriveDebugSourceFromPath('/---servers---/12345/')).toBe('servers-detail-page')
  })

  it('supports keyboard activation on TemplateVariablesPanel and FileTreeItem', () => {
    stubClipboard()
    const onInsert = vi.fn()
    const panelView = renderWithProviders(
      <TemplateVariablesPanel content="motd={{SERVER_NAME}}" onInsert={onInsert} />,
    )

    fireEvent.click(screen.getByRole('button', { name: /Variables/i }))
    const insertBtn = screen
      .getAllByText('{{SERVER_NAME}}')
      .map((el) => el.closest('button'))
      .find((btn): btn is HTMLButtonElement => btn !== null)
    expect(insertBtn).toBeDefined()
    fireEvent.click(insertBtn!)
    expect(onInsert).toHaveBeenCalledWith('{{SERVER_NAME}}')
    panelView.unmount()

    const onSelect = vi.fn()
    const onToggleExpand = vi.fn()
    const onToggleMultiSelect = vi.fn()
    const dirNode: FileTreeNode = {
      name: 'plugins',
      path: 'plugins',
      isDirectory: true,
      children: [],
    }
    const fileNode: FileTreeNode = {
      name: 'server.properties',
      path: 'server.properties',
      isDirectory: false,
      file: { name: 'server.properties', path: 'server.properties', isDirectory: false, size: 12 },
      children: [],
    }

    const dirView = renderWithProviders(
      <FileTreeItem
        node={dirNode}
        level={0}
        selectedPath={null}
        expandedPaths={new Set()}
        directories={[]}
        draggedPath={null}
        dropTargetPath={null}
        features={DEFAULT_FILE_BROWSER_FEATURES}
        onSelect={onSelect}
        onToggleExpand={onToggleExpand}
        onDelete={vi.fn()}
        onDownload={vi.fn()}
      />,
    )
    const dirBtn = screen.getByRole('button')
    fireEvent.keyDown(dirBtn, { key: 'Enter' })
    expect(onSelect).toHaveBeenCalledWith('plugins')
    expect(onToggleExpand).toHaveBeenCalledWith('plugins')
    dirView.unmount()

    const fileView = renderWithProviders(
      <FileTreeItem
        node={fileNode}
        level={0}
        selectedPath={null}
        expandedPaths={new Set()}
        directories={[]}
        draggedPath={null}
        dropTargetPath={null}
        features={DEFAULT_FILE_BROWSER_FEATURES}
        isMultiSelectMode
        onSelect={onSelect}
        onToggleExpand={onToggleExpand}
        onDelete={vi.fn()}
        onDownload={vi.fn()}
        onToggleMultiSelect={onToggleMultiSelect}
      />,
    )
    const fileBtn = screen.getAllByRole('button').find((el) => el.getAttribute('tabindex') === '0')!
    fireEvent.keyDown(fileBtn, { key: ' ' })
    expect(onToggleMultiSelect).toHaveBeenCalledWith('server.properties')
    fileView.unmount()
  })

  it('opens and closes mobile navigation drawer backdrop in LayoutSidebar', () => {
    useAuthStore.setState({
      user: testAdmin,
      isAuthenticated: true,
      isHydrated: true,
    })

    renderWithProviders(
      <LayoutSidebar>
        <div>Body content</div>
      </LayoutSidebar>,
    )

    // Open mobile menu via mobile menu trigger button
    const buttons = screen.getAllByRole('button')
    const menuTrigger = buttons.find((b) => b.parentElement?.className.includes('lg:hidden'))
    expect(menuTrigger).toBeDefined()
    fireEvent.click(menuTrigger!)

    const closeBackdrop = screen.getByRole('button', { name: 'Close navigation menu' })
    expect(closeBackdrop).toBeInTheDocument()
    fireEvent.click(closeBackdrop)
    expect(screen.queryByRole('button', { name: 'Close navigation menu' })).not.toBeInTheDocument()
  })
})
