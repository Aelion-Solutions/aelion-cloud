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
          <Globe className="text-slate-400" />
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
        <Alert className="bg-slate-800/60 border-slate-600 mb-6">
          <AlertTriangle className="h-4 w-4 text-amber-400" />
          <AlertTitle className="text-amber-400">Panel not installed yet?</AlertTitle>
          <AlertDescription className="text-slate-400">
            <p>
              Install and start the stack first (
              <Link href="/docs/quick-start" className="text-slate-300 underline-offset-2 hover:text-white hover:underline">
                Quick Start
              </Link>
              {' '}or{' '}
              <Link href="/docs/deployment/docker" className="text-slate-300 underline-offset-2 hover:text-white hover:underline">
                Docker deployment
              </Link>
              ), then open <code className="bg-slate-700 px-1 rounded">/setup</code> again.
            </p>
          </AlertDescription>
        </Alert>

        <h2 className="docs-section__title">When This Overlay Appears</h2>
        <p className="text-slate-300">
          The wizard shows this screen when <code className="bg-slate-800 px-2 py-0.5 rounded">/api/setup/status</code> does not answer:
        </p>
        <ul className="text-slate-300 space-y-2">
          <li>• The panel process is not running</li>
          <li>• PostgreSQL or Redis is not reachable</li>
          <li>• Local dashboard HMR is open on <code className="bg-slate-800 px-2 py-0.5 rounded">:3000</code> before <code className="bg-slate-800 px-2 py-0.5 rounded">yarn dev:backend</code> is up</li>
        </ul>

        <h2 className="docs-section__title">Status</h2>

        <div className="space-y-3">
          <div className="flex items-center gap-3 p-3 rounded-lg bg-slate-800/60 border border-slate-600">
            <CheckCircle2 className="h-5 w-5 text-emerald-400" />
            <div>
              <p className="font-medium text-emerald-400">Ready</p>
              <p className="text-sm text-slate-400">The panel answered. Continue with setup.</p>
            </div>
          </div>

          <div className="flex items-center gap-3 p-3 rounded-lg bg-slate-800/60 border border-slate-600">
            <XCircle className="h-5 w-5 text-red-400" />
            <div>
              <p className="font-medium text-red-400">Not ready</p>
              <p className="text-sm text-slate-400">Start the panel and its dependencies, then retry.</p>
            </div>
          </div>
        </div>

        <Alert className="bg-slate-800/60 border-slate-600 mt-6">
          <AlertTriangle className="h-4 w-4 text-amber-400" />
          <AlertTitle className="text-amber-400">Troubleshooting</AlertTitle>
          <AlertDescription className="text-slate-400">
            <ul className="mt-2 space-y-1">
              <li>• Confirm the panel (and PostgreSQL) were started</li>
              <li>• Check that the port is not blocked by a firewall</li>
              <li>• For HTTPS, ensure TLS certificates are valid</li>
              <li>• During local HMR, start <code className="bg-slate-700 px-1 rounded">yarn dev:backend</code> on :8080</li>
            </ul>
          </AlertDescription>
        </Alert>

        <Alert className="bg-slate-800/60 border-slate-600">
          <Lightbulb className="h-4 w-4 text-slate-300" />
          <AlertTitle className="text-slate-200">Tip</AlertTitle>
          <AlertDescription className="text-slate-400">
            You can test readiness by visiting <DocsUrl variant="inline">/api/health/ready</DocsUrl>
            {' '}in your browser. A healthy panel returns JSON with status information.
          </AlertDescription>
        </Alert>
      </div>

      <div className="docs-pager">
        <Link href="/docs/setup">
          <Button variant="ghost" className="text-slate-400 hover:text-white">
            <ArrowLeft className="h-4 w-4 mr-2" />
            Setup Overview
          </Button>
        </Link>
        <Link href="/docs/setup/admin-account">
          <Button variant="ghost" className="text-slate-400 hover:text-white">
            Admin Account
            <ArrowRight className="h-4 w-4 ml-2" />
          </Button>
        </Link>
      </div>
    </div>
  )
}
