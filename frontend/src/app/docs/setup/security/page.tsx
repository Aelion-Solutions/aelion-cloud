import { Metadata } from 'next'
import Link from 'next/link'
import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert'
import { Card, CardContent } from '@/components/ui/card'
import { Button } from '@/components/ui/button'
import { AlertTriangle, ArrowLeft, Clock, KeyRound, Lightbulb, Lock, Mail, Shield, UserPlus } from 'lucide-react'

export const metadata: Metadata = {
  title: 'Security Settings - Setup Guide - Aelion Cloud Documentation',
  description: 'Configure setup security settings in Aelion Cloud',
}

export default function SecurityPage() {
  return (
    <div className="docs-page">
      <nav className="docs-breadcrumb" aria-label="Breadcrumb">
        <Link href="/docs/setup">Setup Guide</Link>
        <span>/</span>
        <span aria-current="page">Security Settings</span>
      </nav>

      <header className="docs-page-header">
        <div className="docs-page-header__icon" aria-hidden>
          <Shield className="text-muted-foreground" />
        </div>
        <div className="docs-page-header__text">
          <h1>Security Settings</h1>
          <p>Configure account creation, sessions, and login protection.</p>
        </div>
      </header>

      <p className="docs-lead">
        These settings are stored in the panel and can be changed later by administrators.
      </p>

      <div className="docs-body">
        <h2 className="docs-section__title">Registration</h2>

        <Card className="border-border bg-card">
          <CardContent className="p-4">
            <div className="flex items-start gap-3">
              <UserPlus className="h-5 w-5 text-muted-foreground mt-0.5" />
              <div>
                <h3 className="font-medium text-foreground">Allow Registration</h3>
                <p className="text-sm text-muted-foreground mt-1">
                  When enabled, visitors can create accounts. When disabled, administrators create users from Management - Users.
                </p>
              </div>
            </div>
          </CardContent>
        </Card>

        <Card className="border-border bg-card">
          <CardContent className="p-4">
            <div className="flex items-start gap-3">
              <Mail className="h-5 w-5 text-muted-foreground mt-0.5" />
              <div>
                <h3 className="font-medium text-foreground">Require Email Verification</h3>
                <p className="text-sm text-muted-foreground mt-1">
                  This setting is stored, but email verification enforcement is not implemented yet.
                  Do not rely on it to block access for unverified users.
                </p>
                <Alert className="mt-3 bg-muted/60 border-border">
                  <AlertTriangle className="h-4 w-4 text-amber-600 dark:text-amber-400" />
                  <AlertDescription className="text-muted-foreground text-xs">
                    Treat email verification as planned behavior until enforcement ships.
                  </AlertDescription>
                </Alert>
              </div>
            </div>
          </CardContent>
        </Card>

        <h2 className="docs-section__title">Session defaults</h2>

        <div className="grid gap-4 md:grid-cols-3">
          <Card className="border-border bg-card">
            <CardContent className="p-4">
              <div className="flex items-start gap-3">
                <Clock className="h-5 w-5 text-muted-foreground mt-0.5" />
                <div>
                  <h3 className="font-medium text-foreground">Session Timeout</h3>
                  <p className="text-sm text-muted-foreground mt-1">
                    Default: <span className="text-foreground">15 minutes</span> of inactivity.
                  </p>
                </div>
              </div>
            </CardContent>
          </Card>

          <Card className="border-border bg-card">
            <CardContent className="p-4">
              <div className="flex items-start gap-3">
                <KeyRound className="h-5 w-5 text-muted-foreground mt-0.5" />
                <div>
                  <h3 className="font-medium text-foreground">Access JWT</h3>
                  <p className="text-sm text-muted-foreground mt-1">
                    Default <code className="bg-muted text-foreground px-1 rounded">JWT_EXPIRES_IN=15m</code>.
                  </p>
                </div>
              </div>
            </CardContent>
          </Card>

          <Card className="border-border bg-card">
            <CardContent className="p-4">
              <div className="flex items-start gap-3">
                <Lock className="h-5 w-5 text-foreground/90 mt-0.5" />
                <div>
                  <h3 className="font-medium text-foreground">Refresh Cookie</h3>
                  <p className="text-sm text-muted-foreground mt-1">
                    Default refresh token validity is <span className="text-foreground">7 days</span>.
                  </p>
                </div>
              </div>
            </CardContent>
          </Card>
        </div>

        <h2 className="docs-section__title">Login protection</h2>

        <Card className="border-border bg-card">
          <CardContent className="p-4 space-y-3">
            <div className="flex items-start gap-3">
              <Lock className="h-5 w-5 text-muted-foreground mt-0.5" />
              <div>
                <h3 className="font-medium text-foreground">Max Login Attempts</h3>
                <p className="text-sm text-muted-foreground mt-1">
                  Default: 5 failed attempts with a 15 minute lockout window.
                </p>
              </div>
            </div>
            <p className="text-sm text-muted-foreground">
              API rate limiting applies in production or when <code className="bg-muted text-foreground px-1 rounded">RATE_LIMIT_ENABLED</code> is set.
            </p>
          </CardContent>
        </Card>

        <Alert className="bg-muted/60 border-border">
          <Lightbulb className="h-4 w-4 text-foreground/90" />
          <AlertTitle className="text-foreground">After setup</AlertTitle>
          <AlertDescription className="text-muted-foreground space-y-2">
            <p>
              Log in with the admin account, then bring up your first Minecraft server in this order:
            </p>
            <ol className="list-decimal list-inside space-y-1 text-sm">
              <li>
                <Link href="/docs/nodes/setup" className="text-foreground/90 underline-offset-2 hover:text-foreground hover:underline">
                  Add a node
                </Link>
                {' '}and register the daemon
              </li>
              <li>
                <Link href="/docs/servers/creating" className="text-foreground/90 underline-offset-2 hover:text-foreground hover:underline">
                  Create a server
                </Link>
                {' '}on that online node
              </li>
              <li>
                Open the game port on the{' '}
                <Link href="/docs/networking" className="text-foreground/90 underline-offset-2 hover:text-foreground hover:underline">
                  node firewall / networking
                </Link>
                {' '}(players connect to the node, not the panel)
              </li>
            </ol>
            <p className="text-sm">
              Manage users from Management - Users and API keys from admin settings. IP whitelist enforcement is not a shipped setup feature.
            </p>
          </AlertDescription>
        </Alert>
      </div>

      <div className="docs-pager">
        <Link href="/docs/setup/urls">
          <Button variant="ghost" className="text-muted-foreground hover:text-foreground">
            <ArrowLeft className="h-4 w-4 mr-2" />
            Public Panel URL
          </Button>
        </Link>
        <Link href="/docs/setup">
          <Button variant="ghost" className="text-muted-foreground hover:text-foreground">
            Setup Overview
          </Button>
        </Link>
      </div>
    </div>
  )
}
