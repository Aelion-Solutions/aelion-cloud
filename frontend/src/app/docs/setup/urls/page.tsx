import { Metadata } from 'next'
import Link from 'next/link'
import { DocsUrl } from '@/components/docs'
import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert'
import { Card, CardContent } from '@/components/ui/card'
import { Button } from '@/components/ui/button'
import {
  Globe,
  AlertTriangle,
  Lightbulb,
  ArrowLeft,
  ArrowRight,
  Lock
} from 'lucide-react'

export const metadata: Metadata = {
  title: 'Public Panel URL - Setup Guide - Aelion Cloud Documentation',
  description: 'Set the public origin this panel instance will advertise',
}

export default function UrlsPage() {
  return (
    <div className="docs-page">
      <nav className="docs-breadcrumb" aria-label="Breadcrumb">
        <Link href="/docs/setup">Setup Guide</Link>
        <span>/</span>
        <span aria-current="page">Public Panel URL</span>
      </nav>

      <header className="docs-page-header">
        <div className="docs-page-header__icon" aria-hidden>
          <Globe className="text-muted-foreground" />
        </div>
        <div className="docs-page-header__text">
          <h1>Public panel URL</h1>
          <p>The origin daemons, plugins, and generated links should use</p>
        </div>
      </header>

      <p className="docs-lead">
        The dashboard, REST <code className="bg-muted text-foreground px-1 rounded">/api</code>, and Connect-RPC{' '}
        <code className="bg-muted text-foreground px-1 rounded">/rpc</code> share one origin. Setup asks for that
        public URL so the panel can advertise it - not so the browser can find a separate API host.
      </p>

      <div className="docs-body">
        <h2 className="docs-section__title">What to enter</h2>

        <Card className="border-border bg-card">
          <CardContent className="p-4 space-y-4">
            <div>
              <h3 className="font-medium text-foreground">Public panel URL</h3>
              <p className="text-sm text-muted-foreground mt-1">
                Prefill comes from the address in your browser. Local dashboard HMR on{' '}
                <code className="bg-muted text-foreground px-1 rounded">:3000</code> maps to the panel on{' '}
                <code className="bg-muted text-foreground px-1 rounded">:8080</code> because daemons cannot reach
                the Next.js port.
              </p>
              <div className="mt-2 space-y-1">
                <DocsUrl>http://localhost:8080</DocsUrl>
                <DocsUrl>https://panel.example.com</DocsUrl>
              </div>
            </div>
          </CardContent>
        </Card>

        <h2 className="docs-section__title">Common configurations</h2>

        <h3 className="text-lg font-medium text-foreground mt-4">Local development</h3>
        <Card className="border-border bg-card">
          <CardContent className="p-4">
            <div className="grid gap-2 text-sm">
              <div className="flex justify-between">
                <span className="text-muted-foreground">Dashboard HMR:</span>
                <DocsUrl variant="inline">http://localhost:3000</DocsUrl>
              </div>
              <div className="flex justify-between">
                <span className="text-muted-foreground">Advertised panel:</span>
                <DocsUrl variant="inline">http://localhost:8080</DocsUrl>
              </div>
            </div>
            <p className="text-xs text-muted-foreground mt-3">
              Cookie login works over HTTP on localhost and private-network hosts (RFC1918). Use HTTPS when the panel is on a public hostname.
            </p>
          </CardContent>
        </Card>

        <h3 className="text-lg font-medium text-foreground mt-4">LAN / remote IP</h3>
        <Card className="border-border bg-card">
          <CardContent className="p-4">
            <div className="grid gap-2 text-sm">
              <div className="flex justify-between gap-4">
                <span className="text-muted-foreground shrink-0">Panel:</span>
                <DocsUrl variant="inline">http://192.168.1.50:8080</DocsUrl>
              </div>
            </div>
            <p className="text-xs text-muted-foreground mt-3">
              Replace with your host IP. Do not leave <code className="bg-muted text-foreground px-1 rounded">localhost</code> if you open the panel from another device.
            </p>
          </CardContent>
        </Card>

        <h3 className="text-lg font-medium text-foreground mt-4">Production</h3>
        <Card className="border-border bg-card">
          <CardContent className="p-4">
            <div className="grid gap-2 text-sm">
              <div className="flex justify-between">
                <span className="text-muted-foreground">Panel:</span>
                <DocsUrl variant="inline">https://panel.example.com</DocsUrl>
              </div>
            </div>
            <p className="text-xs text-muted-foreground mt-2">
              One origin serves the dashboard, <code className="bg-muted text-foreground px-1 rounded">/api</code>, and <code className="bg-muted text-foreground px-1 rounded">/rpc</code>.
            </p>
          </CardContent>
        </Card>

        <Alert className="bg-muted/60 border-border mt-6">
          <Lock className="h-4 w-4 text-amber-600 dark:text-amber-400" />
          <AlertTitle className="text-amber-600 dark:text-amber-400">HTTPS on public hosts</AlertTitle>
          <AlertDescription className="text-muted-foreground">
            <p>
              Cookie-authenticated routes require HTTPS on public hostnames. Localhost and private-network
              HTTP are allowed. For production TLS and reverse proxy layout, see{' '}
              <Link href="/docs/deployment/expose" className="text-foreground/90 underline-offset-2 hover:text-foreground hover:underline">
                Expose the panel
              </Link>
              . Free certificates are available from Let&apos;s Encrypt.
            </p>
          </AlertDescription>
        </Alert>

        <Alert className="bg-muted/60 border-border">
          <Lightbulb className="h-4 w-4 text-foreground/90" />
          <AlertTitle className="text-foreground">Tip</AlertTitle>
          <AlertDescription className="text-muted-foreground">
            The wizard auto-detects the origin from how you open the page. That is fine for localhost;
            on a VPS or LAN hostname, confirm the field matches the address clients will use.
          </AlertDescription>
        </Alert>

        <Alert className="bg-muted/60 border-border mt-6">
          <AlertTriangle className="h-4 w-4 text-amber-600 dark:text-amber-400" />
          <AlertTitle className="text-amber-600 dark:text-amber-400">Wrong value</AlertTitle>
          <AlertDescription className="text-muted-foreground">
            A localhost URL on a public host, or HTTP on a public hostname, breaks daemon registration
            and cookie login. Fix it here or later in System Configuration.
          </AlertDescription>
        </Alert>
      </div>

      <div className="docs-pager">
        <Link href="/docs/setup/branding">
          <Button variant="ghost" className="text-muted-foreground hover:text-foreground">
            <ArrowLeft className="h-4 w-4 mr-2" />
            Branding
          </Button>
        </Link>
        <Link href="/docs/setup/security">
          <Button variant="ghost" className="text-muted-foreground hover:text-foreground">
            Security Settings
            <ArrowRight className="h-4 w-4 ml-2" />
          </Button>
        </Link>
      </div>
    </div>
  )
}
