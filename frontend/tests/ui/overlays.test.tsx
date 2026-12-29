import { describe, expect, it, vi } from 'vitest'
import { fireEvent, render, screen } from '@testing-library/react'
import { ConfirmModal, InlineToast, VantageDrawer, VantageModal } from '@/ui'
import { ensureRadixDomMocks } from '../w2-admin/helpers'

vi.mock('sonner', () => ({
  Toaster: ({ position }: { position?: string }) => (
    <div data-testid="sonner-toaster" data-position={position} />
  ),
  toast: Object.assign(vi.fn(), {
    success: vi.fn(),
    error: vi.fn(),
    info: vi.fn(),
    warning: vi.fn(),
  }),
}))

describe('@/ui overlays', () => {
  it('renders VantageModal with 16px outer radius, max-h-[90vh] scroll frame, close button, and sticky footer', () => {
    ensureRadixDomMocks()
    const onOpenChange = vi.fn()

    render(
      <VantageModal
        open
        onOpenChange={onOpenChange}
        size="lg"
        title="Edit configuration"
        description="Update server runtime settings"
        footer={<button type="button">Save</button>}
      >
        <p>Modal content body</p>
      </VantageModal>,
    )

    const dialog = screen.getByRole('dialog')
    expect(dialog.className).toContain('rounded-[var(--ae-radius-lg)]')
    expect(dialog.className).toContain('max-h-[90vh]')
    expect(dialog.className).toContain('overflow-hidden')
    expect(screen.getByText('Edit configuration')).toBeInTheDocument()
    expect(screen.getByText('Modal content body')).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Save' })).toBeInTheDocument()

    fireEvent.click(screen.getByRole('button', { name: 'Close' }))
    expect(onOpenChange).toHaveBeenCalledWith(false)
  })

  it('renders VantageDrawer across sizes with trigger, headerExtra, scrollable body, and footer', () => {
    ensureRadixDomMocks()
    const onOpenChange = vi.fn()

    render(
      <VantageDrawer
        open
        onOpenChange={onOpenChange}
        size="4xl"
        title="File editor"
        description="server.properties"
        headerExtra={<span>Saved</span>}
        footer={<button type="button">Apply</button>}
      >
        <div>Editor workspace</div>
      </VantageDrawer>,
    )

    const drawer = screen.getByRole('dialog')
    expect(drawer.className).toContain('sm:max-w-4xl')
    expect(screen.getByText('File editor')).toBeInTheDocument()
    expect(screen.getByText('Saved')).toBeInTheDocument()
    expect(screen.getByText('Editor workspace')).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Apply' })).toBeInTheDocument()

    fireEvent.click(screen.getByRole('button', { name: 'Close' }))
    expect(onOpenChange).toHaveBeenCalledWith(false)
  })

  it('ignores a second click on confirm while ConfirmModal fades out', () => {
    ensureRadixDomMocks()
    // A running exit animation keeps the closed dialog in the page.
    const original = window.getComputedStyle.bind(window)
    vi.stubGlobal('getComputedStyle', (el: Element, pseudo?: string | null) => {
      const style = original(el, pseudo)
      return new Proxy(style, {
        get: (target, key) => {
          if (key === 'animationName') {
            return el.getAttribute('data-state') === 'closed' ? 'fade-out' : 'fade-in'
          }
          const value: unknown = Reflect.get(target, key)
          return typeof value === 'function' ? value.bind(target) : value
        },
      })
    })
    const onConfirm = vi.fn()
    const modal = (open: boolean) => (
      <ConfirmModal
        open={open}
        onOpenChange={vi.fn()}
        title="Delete group"
        description="This cannot be undone."
        confirmLabel="Delete"
        onConfirm={onConfirm}
      />
    )
    const { rerender } = render(modal(true))
    const button = screen.getByText('Delete').closest('button')!
    fireEvent.click(button)
    rerender(modal(false))
    expect(button).toBeInTheDocument()
    fireEvent.click(button)
    expect(onConfirm).toHaveBeenCalledTimes(1)
    vi.unstubAllGlobals()
  })

  it('renders ConfirmModal with safe default focus on Cancel and solid crimson Danger button', () => {
    ensureRadixDomMocks()
    const onConfirm = vi.fn()
    const onOpenChange = vi.fn()

    const { rerender } = render(
      <ConfirmModal
        open
        onOpenChange={onOpenChange}
        title="Force stop skyblock-02?"
        description="Sends SIGKILL immediately."
        confirmLabel="Force stop"
        metadata={[
          { label: 'Node', value: 'eu-central-01' },
          { label: 'Last snapshot', value: '20:23:09' },
        ]}
        onConfirm={onConfirm}
      />,
    )

    const cancelBtn = screen.getByRole('button', { name: 'Cancel' })
    const confirmBtn = screen.getByRole('button', { name: 'Force stop' })

    // Safe default focus lands on Cancel, NEVER on destructive Force stop
    expect(document.activeElement).toBe(cancelBtn)
    expect(confirmBtn).toHaveAttribute('data-variant', 'danger')
    expect(screen.getByText('eu-central-01')).toBeInTheDocument()
    expect(screen.getByText('20:23:09')).toBeInTheDocument()

    fireEvent.click(confirmBtn)
    expect(onConfirm).toHaveBeenCalledTimes(1)

    fireEvent.click(cancelBtn)
    expect(onOpenChange).toHaveBeenCalledWith(false)

    // Non-destructive ConfirmModal uses neutral primary CTA
    rerender(
      <ConfirmModal
        open
        onOpenChange={onOpenChange}
        title="Restart lobby-01?"
        description="Players will be drained first."
        confirmLabel="Restart"
        destructive={false}
        onConfirm={onConfirm}
      />,
    )
    expect(screen.getByRole('button', { name: 'Restart' })).toHaveAttribute('data-variant', 'primary')
  })

  it('mounts InlineToast positioned bottom-right', () => {
    render(<InlineToast />)
    expect(screen.getByTestId('sonner-toaster')).toHaveAttribute('data-position', 'bottom-right')
  })
})
