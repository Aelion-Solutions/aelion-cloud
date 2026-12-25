'use client'

import { Component, ReactNode } from 'react'
import Link from 'next/link'
import { RefreshCw, MonitorX, Wifi, Home } from 'lucide-react'
import { Button } from '@/components/ui/button'

interface Props {
  children: ReactNode
}

interface State {
  hasError: boolean
  error: Error | null
  isRetrying: boolean
  retryCount: number
}

// Error types that indicate UI server issues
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
  return UI_SERVER_ERRORS.some(e => message.includes(e) || name.includes(e))
}

export class UIErrorBoundary extends Component<Props, State> {
  private retryTimeoutRef: NodeJS.Timeout | null = null

  constructor(props: Props) {
    super(props)
    this.state = { 
      hasError: false, 
      error: null, 
      isRetrying: false,
      retryCount: 0
    }
  }

  static getDerivedStateFromError(error: Error): Partial<State> {
    return { hasError: true, error }
  }

  componentDidCatch(error: Error, errorInfo: React.ErrorInfo) {
    console.error('UI Error Boundary caught:', error, errorInfo)
    
    // Check if this looks like a UI server failure
    if (isUIServerError(error)) {
      console.warn('UI Server appears to be unavailable')
      // Auto-retry once after 3 seconds for chunk errors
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
      // Check if UI server is back
      const response = await fetch('/api/health/live', { 
        cache: 'no-store',
        signal: AbortSignal.timeout(5000)
      })
      
      if (response.ok) {
        // UI server is back, reload the page to get fresh chunks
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
    // Force a hard refresh to clear any cached chunks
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
        <div className="min-h-screen bg-background flex items-center justify-center p-4">
          <div className="max-w-md w-full text-center space-y-6">
            <div className="inline-flex items-center justify-center w-20 h-20 rounded-full bg-warning/10">
              {isServerError ? (
                <MonitorX className="h-10 w-10 text-warning" />
              ) : (
                <MonitorX className="h-10 w-10 text-destructive" />
              )}
            </div>
            
            <div className="space-y-2">
              <h1 className="text-2xl font-bold">
                {isServerError ? 'UI Server Unavailable' : 'Something Went Wrong'}
              </h1>
              <p className="text-muted-foreground">
                {isServerError 
                  ? "We're having trouble loading the interface. The Aelion Panel service may be restarting or temporarily unavailable."
                  : "An unexpected error occurred. This might be a temporary issue."}
              </p>
            </div>
            
            {this.state.retryCount > 0 && this.state.retryCount < 2 && (
              <p className="text-sm text-warning">
                Still having trouble connecting. The panel may be restarting or under maintenance.
              </p>
            )}
            
            {this.state.retryCount >= 2 && (
              <div className="p-4 rounded-lg bg-muted text-left space-y-2">
                <p className="text-sm font-medium">Troubleshooting tips:</p>
                <ul className="text-sm text-muted-foreground list-disc list-inside space-y-1">
                  <li>Verify that the Aelion Panel service is running and reachable</li>
                  <li>Check your network connection and reverse proxy settings</li>
                  <li>Clear your browser cache and reload the page</li>
                  <li>Check panel service logs or browser console for details</li>
                </ul>
              </div>
            )}
            
            <div className="flex flex-col gap-3">
              <Button 
                onClick={() => void this.handleRetry()} 
                disabled={this.state.isRetrying}
                className="w-full"
              >
                <RefreshCw className={`h-4 w-4 mr-2 ${this.state.isRetrying ? 'animate-spin' : ''}`} />
                {this.state.isRetrying ? 'Checking connection...' : 'Try Again'}
              </Button>
              
              <Button 
                variant="outline" 
                onClick={this.handleHardRefresh}
                className="w-full"
              >
                <Wifi className="h-4 w-4 mr-2" />
                Hard Refresh
              </Button>

              <Button
                variant="ghost"
                asChild
                className="w-full"
              >
                <Link href="/dashboard" onClick={this.handleReset}>
                  <Home className="h-4 w-4 mr-2" />
                  Go to Dashboard
                </Link>
              </Button>
            </div>
            
            {this.state.error && (
              <details className="text-left">
                <summary className="text-sm text-muted-foreground cursor-pointer hover:text-foreground">
                  Technical details
                </summary>
                <pre className="mt-2 p-3 rounded bg-muted text-xs overflow-auto max-h-32">
                  {this.state.error.message}
                </pre>
              </details>
            )}
          </div>
        </div>
      )
    }

    return this.props.children
  }
}
