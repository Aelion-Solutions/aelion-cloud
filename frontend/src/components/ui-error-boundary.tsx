'use client'

import { Component, ReactNode } from 'react'
import Link from 'next/link'
import { RefreshCw, MonitorX, Wifi, Home } from 'lucide-react'
import { ActionButton } from '@/ui'

interface Props {
  children: ReactNode
}

interface State {
  hasError: boolean
  error: Error | null
  isRetrying: boolean
  retryCount: number
}

const UI_SERVER_ERRORS = [
  'ChunkLoadError',
  'Loading chunk',
  'Failed to fetch dynamically imported module',
  'Unable to preload CSS',
  'Failed to load resource',
  'NetworkError when attempting to fetch resource',
]

function isUIServerError(error: Error): boolean {
  const message = error.message || ''
  const name = error.name || ''
  return UI_SERVER_ERRORS.some((e) => message.includes(e) || name.includes(e))
}

export class UIErrorBoundary extends Component<Props, State> {
  private retryTimeoutRef: NodeJS.Timeout | null = null

  constructor(props: Props) {
    super(props)
    this.state = {
      hasError: false,
      error: null,
      isRetrying: false,
      retryCount: 0,
    }
  }

  static getDerivedStateFromError(error: Error): Partial<State> {
    return { hasError: true, error }
  }

  componentDidCatch(error: Error, errorInfo: React.ErrorInfo) {
    console.error('UI Error Boundary caught:', error, errorInfo)

    if (isUIServerError(error)) {
      console.warn('UI Server appears to be unavailable')
      if (this.state.retryCount < 1) {
        this.scheduleAutoRetry()
      }
    }
  }

  componentWillUnmount() {
    if (this.retryTimeoutRef) {
      clearTimeout(this.retryTimeoutRef)
    }
  }

  scheduleAutoRetry = () => {
    this.retryTimeoutRef = setTimeout(() => {
      void this.handleRetry()
    }, 3000)
  }

  handleRetry = async () => {
    this.setState({ isRetrying: true })

    try {
      const response = await fetch('/api/health/live', {
        cache: 'no-store',
        signal: AbortSignal.timeout(5000),
      })

      if (response.ok) {
        window.location.reload()
      } else {
        this.setState((prev) => ({
          isRetrying: false,
          retryCount: prev.retryCount + 1,
        }))
      }
    } catch {
      this.setState((prev) => ({
        isRetrying: false,
        retryCount: prev.retryCount + 1,
      }))
    }
  }

  handleHardRefresh = () => {
    window.location.reload()
  }

  handleReset = () => {
    this.setState({
      hasError: false,
      error: null,
      isRetrying: false,
      retryCount: 0,
    })
  }

  render() {
    if (this.state.hasError) {
      const isServerError = this.state.error && isUIServerError(this.state.error)

      return (
        <div className="flex min-h-screen items-center justify-center bg-[var(--ae-bg-canvas)] p-4 text-[var(--ae-text-primary)]">
          <div className="w-full max-w-md space-y-6 rounded-[var(--ae-radius-md)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)] p-6 text-center">
            <div
              className={
                isServerError
                  ? 'mx-auto inline-flex h-16 w-16 items-center justify-center rounded-[var(--ae-radius-md)] bg-[var(--ae-status-warn-soft)] text-[var(--ae-status-warn)]'
                  : 'mx-auto inline-flex h-16 w-16 items-center justify-center rounded-[var(--ae-radius-md)] bg-[var(--ae-status-fault-soft)] text-[var(--ae-status-fault)]'
              }
            >
              <MonitorX size={32} strokeWidth={1.5} aria-hidden="true" />
            </div>

            <div className="space-y-2">
              <h1 className="text-[var(--ae-type-title)] font-medium leading-tight tracking-[-0.015em]">
                {isServerError ? 'UI Server Unavailable' : 'Something Went Wrong'}
              </h1>
              <p className="text-[0.875rem] text-[var(--ae-text-secondary)]">
                {isServerError
                  ? "We're having trouble loading the interface. The Aelion Panel service may be restarting or temporarily unavailable."
                  : 'An unexpected error occurred. This might be a temporary issue.'}
              </p>
            </div>

            {this.state.retryCount > 0 && this.state.retryCount < 2 ? (
              <p className="text-[0.8125rem] text-[var(--ae-status-warn)]">
                Still having trouble connecting. The panel may be restarting or under maintenance.
              </p>
            ) : null}

            {this.state.retryCount >= 2 ? (
              <div className="space-y-2 rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-recessed)] p-4 text-left">
                <p className="text-[0.8125rem] font-medium text-[var(--ae-text-primary)]">
                  Troubleshooting tips:
                </p>
                <ul className="list-inside list-disc space-y-1 text-[0.8125rem] text-[var(--ae-text-secondary)]">
                  <li>Verify that the Aelion Panel service is running and reachable</li>
                  <li>Check your network connection and reverse proxy settings</li>
                  <li>Clear your browser cache and reload the page</li>
                  <li>Check panel service logs or browser console for details</li>
                </ul>
              </div>
            ) : null}

            <div className="flex flex-col gap-2.5">
              <ActionButton
                variant="primary"
                onClick={() => void this.handleRetry()}
                disabled={this.state.isRetrying}
                leadingIcon={
                  <RefreshCw
                    size={15}
                    strokeWidth={1.5}
                    className={this.state.isRetrying ? 'animate-spin' : undefined}
                  />
                }
                className="w-full"
              >
                {this.state.isRetrying ? 'Checking connection' : 'Try Again'}
              </ActionButton>

              <ActionButton
                variant="outline"
                onClick={this.handleHardRefresh}
                leadingIcon={<Wifi size={15} strokeWidth={1.5} />}
                className="w-full"
              >
                Hard Refresh
              </ActionButton>

              <ActionButton variant="ghost" asChild className="w-full">
                <Link href="/dashboard" onClick={this.handleReset}>
                  <Home size={15} strokeWidth={1.5} aria-hidden="true" />
                  <span>Go to Dashboard</span>
                </Link>
              </ActionButton>
            </div>

            {this.state.error ? (
              <details className="text-left">
                <summary className="cursor-pointer text-[0.8125rem] text-[var(--ae-text-muted)] hover:text-[var(--ae-text-primary)]">
                  Technical details
                </summary>
                <pre className="mt-2 max-h-32 overflow-auto rounded-[var(--ae-radius-sm)] bg-[var(--ae-bg-recessed)] p-3 font-mono text-[0.75rem] text-[var(--ae-text-secondary)]">
                  {this.state.error.message}
                </pre>
              </details>
            ) : null}
          </div>
        </div>
      )
    }

    return this.props.children
  }
}
