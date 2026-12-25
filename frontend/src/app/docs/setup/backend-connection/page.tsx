import { Metadata } from 'next'
import Link from 'next/link'
import { DocsUrl } from '@/components/docs'
import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import {
  Globe,
  AlertTriangle,
  Lightbulb,
  ArrowLeft,
  ArrowRight,
  CheckCircle2,
  XCircle,
} from 'lucide-react'

export const metadata: Metadata = {
  title: 'Panel Not Ready - Setup Guide - Aelion Cloud Documentation',
  description: 'What to do when the setup wizard cannot reach the panel',
}

export default function BackendConnectionPage() {
  return (
    <div className="docs-page">
      <nav className="docs-breadcrumb" aria-label="Breadcrumb">
        <Link href="/docs/setup">Setup Guide</Link>
        <span>/</span>
        <span aria-current="page">Panel Not Ready</span>
      </nav>

      <header className="docs-page-header">
        <div className="docs-page-header__icon" aria-hidden>
          <Globe className="text-muted-foreground" />
        </div>
        <div className="docs-page-header__text">
          <h1>Panel not ready</h1>
          <p>Start the panel and its dependencies, then retry</p>
        </div>
      </header>

      <p className="docs-lead">
        The setup wizard talks to the same origin it is served from. There is no separate API URL
        to configure. If this overlay appears, the panel process or its dependencies are not ready.
      </p>

      <div className="docs-body">
        <Alert className="bg-muted/60 border-border mb-6">
          <AlertTriangle className="h-4 w-4 text-amber-600 dark:text-amber-400" />
          <AlertTitle className="text-amber-600 dark:text-amber-400">Panel not installed yet?</AlertTitle>
          <AlertDescription className="text-muted-foreground">
            <p>
              Install and start the stack first (
              <Link href="/docs/quick-start" className="text-foreground/90 underline-offset-2 hover:text-foreground hover:underline">
                Quick Start
              </Link>
              {' '}or{' '}
              <Link href="/docs/deployment/docker" className="text-foreground/90 underline-offset-2 hover:text-foreground hover:underline">
                Docker deployment
              </Link>
              ), then open <code className="bg-muted text-foreground px-1 rounded">/setup</code> again.
            </p>
          </AlertDescription>
        </Alert>

        <h2 className="docs-section__title">When This Overlay Appears</h2>
        <p className="text-foreground/90">
          The wizard shows this screen when <code className="bg-muted text-foreground px-2 py-0.5 rounded">/api/setup/status</code> does not answer:
        </p>
        <ul className="text-foreground/90 space-y-2">
          <li>• The panel process is not running</li>
          <li>• PostgreSQL or Redis is not reachable</li>
          <li>• Local dashboard HMR is open on <code className="bg-muted text-foreground px-2 py-0.5 rounded">:3000</code> before <code className="bg-muted text-foreground px-2 py-0.5 rounded">yarn dev:backend</code> is up</li>
        </ul>

        <h2 className="docs-section__title">Status</h2>

        <div className="space-y-3">
          <div className="flex items-center gap-3 p-3 rounded-lg bg-muted/60 border border-border">
            <CheckCircle2 className="h-5 w-5 text-emerald-600 dark:text-emerald-400" />
            <div>
              <p className="font-medium text-emerald-600 dark:text-emerald-400">Ready</p>
              <p className="text-sm text-muted-foreground">The panel answered. Continue with setup.</p>
            </div>
          </div>

          <div className="flex items-center gap-3 p-3 rounded-lg bg-muted/60 border border-border">
            <XCircle className="h-5 w-5 text-destructive" />
            <div>
              <p className="font-medium text-destructive">Not ready</p>
              <p className="text-sm text-muted-foreground">Start the panel and its dependencies, then retry.</p>
            </div>
          </div>
        </div>

        <Alert className="bg-muted/60 border-border mt-6">
          <AlertTriangle className="h-4 w-4 text-amber-600 dark:text-amber-400" />
          <AlertTitle className="text-amber-600 dark:text-amber-400">Troubleshooting</AlertTitle>
          <AlertDescription className="text-muted-foreground">
            <ul className="mt-2 space-y-1">
              <li>• Confirm the panel (and PostgreSQL) were started</li>
              <li>• Check that the port is not blocked by a firewall</li>
              <li>• For HTTPS, ensure TLS certificates are valid</li>
              <li>• During local HMR, start <code className="bg-muted text-foreground px-1 rounded">yarn dev:backend</code> on :8080</li>
            </ul>
          </AlertDescription>
        </Alert>

        <Alert className="bg-muted/60 border-border">
          <Lightbulb className="h-4 w-4 text-foreground/90" />
          <AlertTitle className="text-foreground">Tip</AlertTitle>
          <AlertDescription className="text-muted-foreground">
            You can test readiness by visiting <DocsUrl variant="inline">/api/health/ready</DocsUrl>
            {' '}in your browser. A healthy panel returns JSON with status information.
          </AlertDescription>
        </Alert>
      </div>

      <div className="docs-pager">
        <Link href="/docs/setup">
          <Button variant="ghost" className="text-muted-foreground hover:text-foreground">
            <ArrowLeft className="h-4 w-4 mr-2" />
            Setup Overview
          </Button>
        </Link>
        <Link href="/docs/setup/admin-account">
          <Button variant="ghost" className="text-muted-foreground hover:text-foreground">
            Admin Account
            <ArrowRight className="h-4 w-4 ml-2" />
          </Button>
        </Link>
      </div>
    </div>
  )
}
