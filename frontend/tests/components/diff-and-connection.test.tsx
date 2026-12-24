import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { act, fireEvent, render, screen, waitFor } from '@testing-library/react'
import { SimpleDiffView } from '@/components/simple-diff-view'
import {
  ConnectionMonitor,
  ConnectionStatusIndicator,
  ConnectionToast,
} from '@/components/connection-status'
import { useConnectionStore } from '@/stores/connection'

describe('SimpleDiffView', () => {
  it('shows no-changes state when contents are identical', () => {
    render(<SimpleDiffView originalContent="a=1\nb=2" modifiedContent="a=1\nb=2" />)
    expect(screen.getByText('No changes detected')).toBeInTheDocument()
  })

  it('computes added, removed, and unchanged diff lines with summary badges', () => {
    render(
      <SimpleDiffView
        originalContent={'line1\noldLine\nline3'}
        modifiedContent={'line1\nnewLine\nline3\naddedEnd'}
      />,
    )

    expect(screen.getByText('Changes')).toBeInTheDocument()
    expect(screen.getByText('2 added')).toBeInTheDocument()
    expect(screen.getByText('1 removed')).toBeInTheDocument()
    expect(screen.getByText('oldLine')).toBeInTheDocument()
    expect(screen.getByText('newLine')).toBeInTheDocument()
    expect(screen.getByText('addedEnd')).toBeInTheDocument()
  })
})

describe('ConnectionStatus components', () => {
  beforeEach(() => {
    vi.restoreAllMocks()
    useConnectionStore.setState({
      status: 'connected',
      lastChecked: null,
      consecutiveFailures: 0,
      errorMessage: null,
      retryTrigger: 0,
      isRetrying: false,
    })
  })

  afterEach(() => {
    vi.useRealTimers()
  })

  it('renders ConnectionStatusIndicator for non-connected states and hides when connected', () => {
    const { container, rerender } = render(<ConnectionStatusIndicator />)
    expect(container.textContent).toBe('')

    act(() => {
      useConnectionStore.setState({ status: 'connecting' })
    })
    rerender(<ConnectionStatusIndicator />)
    expect(screen.getByText('Connecting')).toBeInTheDocument()

    act(() => {
      useConnectionStore.setState({ status: 'disconnected' })
    })
    rerender(<ConnectionStatusIndicator />)
    expect(screen.getByText('Offline')).toBeInTheDocument()

    act(() => {
      useConnectionStore.setState({ status: 'error' })
    })
    rerender(<ConnectionStatusIndicator />)
    expect(screen.getByText('Error')).toBeInTheDocument()
  })

  it('renders ConnectionToast, expands error details, triggers retry, and can be dismissed', () => {
    useConnectionStore.setState({
      status: 'error',
      errorMessage: 'Unable to reach server',
      consecutiveFailures: 4,
      isRetrying: false,
    })

    const { container } = render(<ConnectionToast />)
    expect(screen.getByText('Server Unreachable')).toBeInTheDocument()

    const buttons = screen.getAllByRole('button')
    // First icon button expands details
    fireEvent.click(buttons[0])
    expect(screen.getByText('Unable to reach server')).toBeInTheDocument()
    expect(screen.getByText(/4 failed attempts/i)).toBeInTheDocument()

    // Click Retry Now
    fireEvent.click(screen.getByRole('button', { name: /Retry Now/i }))
    expect(useConnectionStore.getState().retryTrigger).toBe(1)

    // Dismiss button hides toast
    fireEvent.click(buttons[1])
    expect(container.textContent).toBe('')
  })

  it('polls /api/health/live in ConnectionMonitor and updates store on success and failure', async () => {
    useConnectionStore.setState({ status: 'connecting', consecutiveFailures: 0 })
    const fetchSpy = vi
      .spyOn(globalThis, 'fetch')
      .mockResolvedValue(new Response('ok', { status: 200 }))

    const { unmount } = render(<ConnectionMonitor />)
    await waitFor(() => {
      expect(useConnectionStore.getState().status).toBe('connected')
    })
    expect(fetchSpy).toHaveBeenCalledWith(
      expect.stringContaining('/api/health/live'),
      expect.objectContaining({ method: 'GET' }),
    )

    // Trigger manual retry that fails with network error
    fetchSpy.mockRejectedValue(new Error('Failed to fetch'))
    act(() => {
      useConnectionStore.getState().triggerRetry()
    })

    await waitFor(() => {
      expect(useConnectionStore.getState().status).toBe('disconnected')
      expect(useConnectionStore.getState().errorMessage).toBe('Unable to reach server')
    })

    // Trigger manual retry that fails with non-OK status
    fetchSpy.mockResolvedValue(new Response('err', { status: 503 }))
    const prevFailures = useConnectionStore.getState().consecutiveFailures
    act(() => {
      useConnectionStore.getState().triggerRetry()
    })
    await waitFor(() => {
      expect(useConnectionStore.getState().consecutiveFailures).toBeGreaterThan(prevFailures)
    })

    unmount()
  })
})
