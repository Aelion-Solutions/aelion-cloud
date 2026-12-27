import { describe, expect, it, vi } from 'vitest'
import { fireEvent, render, screen } from '@testing-library/react'
import { LayoutDashboard, Network, Server, Gamepad2, Layers, Settings } from 'lucide-react'
import {
  CommandDialog,
  CommandEmpty,
  CommandGroup,
  CommandInput,
  CommandItem,
  CommandList,
  CommandPlayerItem,
  CommandSeparator,
  CommandShortcut,
  ContextRail,
  ContextRailSlot,
  HorizonBar,
  MobileDock,
  MobileNavSheet,
  PageBand,
  VantageDeck,
  VantageDeckProvider,
  VigilCapsule,
  useContextRail,
} from '@/ui'
import { ensureRadixDomMocks } from '../w2-admin/helpers'

describe('@/ui deck components', () => {
  it('renders VantageDeck, mounts a single ContextRail via ContextRailSlot, and exposes useContextRail', () => {
    function RailProbe() {
      const { rail } = useContextRail()
      return <span data-testid="rail-state">{rail ? 'mounted' : 'empty'}</span>
    }

    function DeepRoute() {
      return (
        <>
          <ContextRailSlot>
            <ContextRail
              title="Fleet servers"
              sections={[
                {
                  id: 'servers',
                  title: 'Active',
                  items: [
                    { id: 'lobby-01', label: 'lobby-01', href: '/servers/1', status: 'live', meta: '48/100', active: true, mono: true },
                    { id: 'bedwars-04', label: 'bedwars-04', href: '/servers/2', status: 'warn' },
                    { id: 'skyblock-02', label: 'skyblock-02', onClick: vi.fn(), status: 'fault' },
                    { id: 'staging-01', label: 'staging-01', onClick: vi.fn(), status: 'muted', meta: '0/20' },
                    { id: 'settings', label: 'Settings', icon: Settings, active: true, onClick: vi.fn() },
                  ],
                },
                { id: 'empty-section', title: 'Empty', items: [] },
              ]}
              footer={<span>Rail footer</span>}
            />
          </ContextRailSlot>
          <RailProbe />
          <div>Deep content</div>
        </>
      )
    }

    const { rerender } = render(
      <VantageDeckProvider>
        <VantageDeck
          horizonBar={<div data-testid="hb">Bar</div>}
          mobileDock={<div data-testid="dock">Dock</div>}
        >
          <DeepRoute />
        </VantageDeck>
      </VantageDeckProvider>,
    )

    expect(screen.getByTestId('rail-state')).toHaveTextContent('mounted')
    expect(screen.getByText('Fleet servers')).toBeInTheDocument()
    expect(screen.getByText('lobby-01')).toBeInTheDocument()
    expect(screen.getByText('48/100')).toBeInTheDocument()
    // Degraded states expose explicit non-color text words (Fault / Drain); healthy stays dot-free
    expect(screen.getByText('Drain')).toBeInTheDocument()
    expect(screen.getByText('Fault')).toBeInTheDocument()
    expect(screen.getByText('Rail footer')).toBeInTheDocument()

    // Collapse & expand ContextRail
    const collapseBtn = screen.getByRole('button', { name: 'Collapse context rail' })
    fireEvent.click(collapseBtn)
    expect(screen.getByRole('button', { name: 'Expand context rail' })).toHaveAttribute('aria-expanded', 'false')
    expect(screen.queryByText('Rail footer')).not.toBeInTheDocument()

    // Unmounting DeepRoute clears the slot cleanly
    rerender(
      <VantageDeckProvider>
        <VantageDeck horizonBar={<div data-testid="hb">Bar</div>}>
          <RailProbe />
        </VantageDeck>
      </VantageDeckProvider>,
    )
    expect(screen.getByTestId('rail-state')).toHaveTextContent('empty')
  })

  it('throws when useContextRail is called outside VantageDeckProvider and supports standalone VantageDeck', () => {
    function BadConsumer() {
      useContextRail()
      return null
    }
    vi.spyOn(console, 'error').mockImplementation(() => {})
    expect(() => render(<BadConsumer />)).toThrow(/VantageDeckProvider/)
    vi.restoreAllMocks()

    render(
      <VantageDeck
        horizonBar={<span>Top</span>}
        contextRail={
          <ContextRail
            collapsed
            onCollapsedChange={vi.fn()}
            sections={[
              {
                id: 's',
                items: [{ id: 'a', label: 'Alpha', icon: Server, onClick: vi.fn() }],
              },
            ]}
          />
        }
      >
        <span>Standalone body</span>
      </VantageDeck>,
    )
    expect(screen.getByText('Standalone body')).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Expand context rail' })).toBeInTheDocument()
  })

  it('renders HorizonBar with sliding pill indicator (zero bottom Sightline), search, VigilCapsule, and Administration', () => {
    const onOpenCommand = vi.fn()
    const onMobileToggle = vi.fn()
    const onNavigate = vi.fn((e: React.MouseEvent<HTMLAnchorElement>) => e.preventDefault())

    // Mock ResizeObserver to confirm no-op resize passes never cancel an active glide animation
    const resizeCallbacks: Array<() => void> = []
    const origResizeObserver = globalThis.ResizeObserver
    globalThis.ResizeObserver = class MockResizeObserver {
      constructor(cb: ResizeObserverCallback) {
        resizeCallbacks.push(() => cb([], this as unknown as ResizeObserver))
      }
      observe() {}
      unobserve() {}
      disconnect() {}
    } as unknown as typeof ResizeObserver

    try {
      const { rerender } = render(
        <HorizonBar
          brand={<span>Aelion</span>}
          items={[
            { id: 'overview', label: 'Overview', href: '/dashboard', active: true },
            { id: 'servers', label: 'Servers', href: '/servers' },
          ]}
          onNavigate={onNavigate}
          onOpenCommand={onOpenCommand}
          vigilSlot={<VigilCapsule onlineNodes={2} totalNodes={2} onlinePlayers={258} status="live" />}
          adminHref="/admin"
          adminActive
          jobsSlot={<button type="button">Jobs</button>}
          accountSlot={<button type="button">Account</button>}
          mobileMenuOpen={false}
          onMobileMenuToggle={onMobileToggle}
        />,
      )

      const overviewLink = screen.getByRole('link', { name: 'Overview' })
      const serversLink = screen.getByRole('link', { name: 'Servers' })
      expect(overviewLink).toHaveAttribute('aria-current', 'page')
      expect(document.querySelector('[data-slot="horizon-bar"] [data-slot="sightline"]')).toBeNull()

      // In jsdom (offsetWidth === 0), pill stays gracefully hidden and active link keeps fallback styling
      const pill = document.querySelector('[data-slot="horizon-pill"]') as HTMLElement
      expect(pill).not.toBeNull()
      expect(pill).toHaveAttribute('data-ready', 'false')

      // Simulate real layout measurements and verify initial snap (no slide from 0px) then animated glide
      Object.defineProperty(overviewLink, 'offsetLeft', { configurable: true, value: 3 })
      Object.defineProperty(overviewLink, 'offsetWidth', { configurable: true, value: 84 })
      Object.defineProperty(serversLink, 'offsetLeft', { configurable: true, value: 89 })
      Object.defineProperty(serversLink, 'offsetWidth', { configurable: true, value: 76 })

      rerender(
        <HorizonBar
          brand={<span>Aelion</span>}
          items={[
            { id: 'overview', label: 'Overview', href: '/dashboard', active: true },
            { id: 'servers', label: 'Servers', href: '/servers' },
          ]}
          onNavigate={onNavigate}
          onOpenCommand={onOpenCommand}
          vigilSlot={<VigilCapsule onlineNodes={2} totalNodes={2} onlinePlayers={258} status="live" />}
          adminHref="/admin"
          adminActive
          jobsSlot={<button type="button">Jobs</button>}
          accountSlot={<button type="button">Account</button>}
          mobileMenuOpen={false}
          onMobileMenuToggle={onMobileToggle}
        />,
      )

      expect(pill).toHaveAttribute('data-ready', 'true')
      expect(pill).toHaveAttribute('data-animate', 'false')
      expect(pill.style.width).toBe('84px')
      expect(pill.style.transform).toBe('translate3d(3px, 0, 0)')

      // Switch active tab from Overview -> Servers -> smooth animated glide
      rerender(
        <HorizonBar
          brand={<span>Aelion</span>}
          items={[
            { id: 'overview', label: 'Overview', href: '/dashboard' },
            { id: 'servers', label: 'Servers', href: '/servers', active: true },
          ]}
          onNavigate={onNavigate}
          onOpenCommand={onOpenCommand}
          vigilSlot={<VigilCapsule onlineNodes={2} totalNodes={2} onlinePlayers={258} status="live" />}
          adminHref="/admin"
          adminActive={false}
          jobsSlot={<button type="button">Jobs</button>}
          accountSlot={<button type="button">Account</button>}
          mobileMenuOpen={false}
          onMobileMenuToggle={onMobileToggle}
        />,
      )

      expect(pill).toHaveAttribute('data-ready', 'true')
      expect(pill).toHaveAttribute('data-animate', 'true')
      expect(pill.style.width).toBe('76px')
      expect(pill.style.transform).toBe('translate3d(89px, 0, 0)')

      // No-op ResizeObserver callback must NOT reset data-animate="true"
      for (const cb of resizeCallbacks) cb()
      expect(pill).toHaveAttribute('data-animate', 'true')

      // Actual width resize snaps to the new geometry cleanly
      Object.defineProperty(serversLink, 'offsetWidth', { configurable: true, value: 82 })
      for (const cb of resizeCallbacks) cb()
      expect(pill).toHaveAttribute('data-animate', 'false')
      expect(pill.style.width).toBe('82px')

      // Navigating away from primary items hides pill cleanly
      rerender(
        <HorizonBar
          brand={<span>Aelion</span>}
          items={[
            { id: 'overview', label: 'Overview', href: '/dashboard' },
            { id: 'servers', label: 'Servers', href: '/servers' },
          ]}
          onNavigate={onNavigate}
          onOpenCommand={onOpenCommand}
          vigilSlot={<VigilCapsule onlineNodes={2} totalNodes={2} onlinePlayers={258} status="live" />}
          adminHref="/admin"
          adminActive
          jobsSlot={<button type="button">Jobs</button>}
          accountSlot={<button type="button">Account</button>}
          mobileMenuOpen={false}
          onMobileMenuToggle={onMobileToggle}
        />,
      )
      expect(pill).toHaveAttribute('data-ready', 'false')

      fireEvent.click(screen.getByRole('link', { name: 'Servers' }))
      expect(onNavigate).toHaveBeenCalled()

      fireEvent.click(screen.getByRole('button', { name: 'Search (Cmd+K)' }))
      expect(onOpenCommand).toHaveBeenCalledTimes(1)

      fireEvent.click(screen.getByRole('button', { name: 'Toggle navigation menu' }))
      expect(onMobileToggle).toHaveBeenCalledTimes(1)

      const adminLink = screen.getByRole('link', { name: 'Administration' })
      expect(adminLink).toHaveAttribute('href', '/admin')
      expect(adminLink).toHaveAttribute('aria-current', 'page')
      expect(adminLink.querySelector('[data-slot="sightline"]')).toBeNull()
      expect(screen.getByText('2/2')).toBeInTheDocument()
      expect(screen.getByText('258')).toBeInTheDocument()
    } finally {
      globalThis.ResizeObserver = origResizeObserver
    }
  })

  it('applies .ae-route-stage transition keyed by routeKey on VantageDeck', () => {
    const { rerender } = render(
      <VantageDeck horizonBar={<span>Top</span>} routeKey="dashboard">
        <span>Overview page</span>
      </VantageDeck>,
    )

    const stage1 = document.querySelector('[data-slot="vantage-route-stage"]') as HTMLElement
    expect(stage1).not.toBeNull()
    expect(stage1).toHaveAttribute('data-route-key', 'dashboard')
    expect(stage1.className).toContain('ae-route-stage')

    rerender(
      <VantageDeck horizonBar={<span>Top</span>} routeKey="servers">
        <span>Servers page</span>
      </VantageDeck>,
    )

    const stage2 = document.querySelector('[data-slot="vantage-route-stage"]') as HTMLElement
    expect(stage2).toHaveAttribute('data-route-key', 'servers')
    expect(stage2).not.toBe(stage1)
  })

  it('renders MobileDock strictly capped to 4 pure nav tabs (zero More tab) and MobileNavSheet with Escape/backdrop close', () => {
    const onClose = vi.fn()
    const onAction = vi.fn()
    const onNavigate = vi.fn((e: React.MouseEvent<HTMLAnchorElement>) => e.preventDefault())

    const { rerender } = render(
      <>
        <MobileDock
          items={[
            { id: 'ov', label: 'Overview', href: '/dashboard', icon: LayoutDashboard, active: true },
            { id: 'sv', label: 'Servers', href: '/servers', icon: Server },
            { id: 'pl', label: 'Players', href: '/players', icon: Gamepad2 },
            { id: 'nd', label: 'Nodes', href: '/nodes', icon: Network },
            { id: 'extra', label: 'More', href: '/more', icon: Layers },
          ]}
          onNavigate={onNavigate}
        />
        <MobileNavSheet
          open
          onClose={onClose}
          title="Aelion"
          onNavigate={onNavigate}
          sections={[
            {
              id: 'sec',
              title: 'Platform',
              items: [
                { id: 'groups', label: 'Groups', href: '/groups', icon: Layers, active: true },
                { id: 'signout', label: 'Sign out', onClick: onAction, tone: 'fault' },
              ],
            },
            { id: 'empty', items: [] },
          ]}
          footer={<span>Theme controls</span>}
        />
      </>,
    )

    // Strictly 4 tabs; 5th item ("More") is excluded, and zero Sightline dashes rendered
    const dockNav = screen.getByRole('navigation', { name: 'Mobile navigation' })
    expect(dockNav.querySelectorAll('a')).toHaveLength(4)
    expect(screen.queryByRole('link', { name: 'More' })).not.toBeInTheDocument()
    expect(dockNav.querySelector('[data-slot="sightline"]')).toBeNull()
    fireEvent.click(screen.getByRole('link', { name: 'Servers' }))
    expect(onNavigate).toHaveBeenCalled()

    // Sheet interactions
    fireEvent.click(screen.getByRole('button', { name: 'Sign out' }))
    expect(onAction).toHaveBeenCalledTimes(1)
    expect(onClose).toHaveBeenCalledTimes(1)

    fireEvent.click(screen.getByRole('link', { name: 'Groups' }))
    expect(onNavigate).toHaveBeenCalled()

    fireEvent.keyDown(document, { key: 'Escape' })
    expect(onClose).toHaveBeenCalledTimes(2)

    fireEvent.click(screen.getByRole('button', { name: 'Close navigation menu' }))
    expect(onClose).toHaveBeenCalledTimes(3)

    // Closed sheet renders nothing
    rerender(<MobileNavSheet open={false} onClose={onClose} sections={[]} />)
    expect(screen.queryByRole('button', { name: 'Close navigation menu' })).not.toBeInTheDocument()
  })

  it('renders VigilCapsule degraded tones, PageBand with breadcrumbs, and CommandDialog with 20px PlayerHead results', () => {
    ensureRadixDomMocks()
    const onSelectPlayer = vi.fn()

    const { unmount } = render(
      <>
        <VigilCapsule onlineNodes={1} totalNodes={2} onlinePlayers={42} status="fault" issueCount={2} />
        <VigilCapsule onlineNodes={2} totalNodes={2} status="warn" issueCount={1} />
        <VigilCapsule onlineNodes={2} totalNodes={2} label="All nominal" status="live" />
        <PageBand
          title="skyblock-02"
          description="Paper 1.21.4 runtime console and configuration"
          breadcrumbs={[
            { label: 'Servers', href: '/servers' },
            { label: 'skyblock-02' },
          ]}
          meta={<span>20.0 TPS</span>}
          actions={<button type="button">Restart</button>}
        />
      </>,
    )

    expect(screen.getByText('All nominal')).toBeInTheDocument()
    expect(screen.getByText('2 alerts')).toBeInTheDocument()
    expect(screen.getByText('1 alert')).toBeInTheDocument()
    // Healthy VigilCapsule omits unnecessary green dot; degraded capsules show warn/fault StatusMark
    const capsules = document.querySelectorAll('[data-slot="vigil-capsule"]')
    expect(capsules[0]?.querySelector('[data-slot="status-mark"]')).not.toBeNull()
    expect(capsules[1]?.querySelector('[data-slot="status-mark"]')).not.toBeNull()
    expect(capsules[2]?.querySelector('[data-slot="status-mark"]')).toBeNull()
    expect(screen.getByRole('heading', { name: 'skyblock-02' })).toBeInTheDocument()
    expect(screen.getByRole('navigation', { name: 'Breadcrumb' })).toBeInTheDocument()
    unmount()

    render(
      <CommandDialog open onOpenChange={vi.fn()}>
        <CommandInput />
        <CommandList>
          <CommandEmpty>No results</CommandEmpty>
          <CommandGroup heading="Players">
            <CommandPlayerItem
              uuid="550e8400-e29b-41d4-a716-446655440000"
              username="AlexPvP"
              subtitle="lobby-01 · 24ms"
              value="player AlexPvP"
              onSelect={onSelectPlayer}
            />
          </CommandGroup>
          <CommandSeparator />
          <CommandGroup heading="Actions">
            <CommandItem value="toggle theme" onSelect={vi.fn()}>
              <span>Toggle Theme</span>
              <CommandShortcut>Light</CommandShortcut>
            </CommandItem>
          </CommandGroup>
        </CommandList>
      </CommandDialog>,
    )

    // CommandDialog renders PlayerHead (20px sm) on player result
    const playerHead = document.querySelector('[data-slot="player-head"]')
    expect(playerHead).not.toBeNull()
    expect(playerHead).toHaveAttribute('width', '20')
    expect(playerHead).toHaveAttribute('height', '20')

    fireEvent.click(screen.getByText('AlexPvP'))
    expect(onSelectPlayer).toHaveBeenCalledTimes(1)
  })
})
