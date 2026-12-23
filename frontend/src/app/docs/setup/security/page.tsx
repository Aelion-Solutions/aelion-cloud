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
          <Shield className="text-slate-400" />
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

        <Card className="border-slate-700 bg-slate-800/50">
          <CardContent className="p-4">
            <div className="flex items-start gap-3">
              <UserPlus className="h-5 w-5 text-slate-400 mt-0.5" />
              <div>
                <h3 className="font-medium text-white">Allow Registration</h3>
                <p className="text-sm text-slate-400 mt-1">
                  When enabled, visitors can create accounts. When disabled, administrators create users from Management - Users.
                </p>
              </div>
            </div>
          </CardContent>
        </Card>

        <Card className="border-slate-700 bg-slate-800/50">
          <CardContent className="p-4">
            <div className="flex items-start gap-3">
              <Mail className="h-5 w-5 text-slate-400 mt-0.5" />
              <div>
                <h3 className="font-medium text-white">Require Email Verification</h3>
                <p className="text-sm text-slate-400 mt-1">
                  This setting is stored, but email verification enforcement is not implemented yet.
                  Do not rely on it to block access for unverified users.
                </p>
                <Alert className="mt-3 bg-slate-800/60 border-slate-500">
                  <AlertTriangle className="h-4 w-4 text-amber-400" />
                  <AlertDescription className="text-slate-400 text-xs">
                    Treat email verification as planned behavior until enforcement ships.
                  </AlertDescription>
                </Alert>
              </div>
            </div>
          </CardContent>
        </Card>

        <h2 className="docs-section__title">Session defaults</h2>

        <div className="grid gap-4 md:grid-cols-3">
          <Card className="border-slate-700 bg-slate-800/50">
            <CardContent className="p-4">
              <div className="flex items-start gap-3">
                <Clock className="h-5 w-5 text-slate-400 mt-0.5" />
                <div>
                  <h3 className="font-medium text-white">Session Timeout</h3>
                  <p className="text-sm text-slate-400 mt-1">
                    Default: <span className="text-white">15 minutes</span> of inactivity.
                  </p>
                </div>
              </div>
            </CardContent>
          </Card>

          <Card className="border-slate-700 bg-slate-800/50">
            <CardContent className="p-4">
              <div className="flex items-start gap-3">
                <KeyRound className="h-5 w-5 text-slate-400 mt-0.5" />
                <div>
                  <h3 className="font-medium text-white">Access JWT</h3>
                  <p className="text-sm text-slate-400 mt-1">
                    Default <code className="bg-slate-900 px-1 rounded">JWT_EXPIRES_IN=15m</code>.
                  </p>
                </div>
              </div>
            </CardContent>
          </Card>

          <Card className="border-slate-700 bg-slate-800/50">
            <CardContent className="p-4">
              <div className="flex items-start gap-3">
                <Lock className="h-5 w-5 text-slate-300 mt-0.5" />
                <div>
                  <h3 className="font-medium text-white">Refresh Cookie</h3>
                  <p className="text-sm text-slate-400 mt-1">
                    Default refresh token validity is <span className="text-white">7 days</span>.
                  </p>
                </div>
              </div>
            </CardContent>
          </Card>
        </div>

        <h2 className="docs-section__title">Login protection</h2>

        <Card className="border-slate-700 bg-slate-800/50">
          <CardContent className="p-4 space-y-3">
            <div className="flex items-start gap-3">
              <Lock className="h-5 w-5 text-slate-400 mt-0.5" />
              <div>
                <h3 className="font-medium text-white">Max Login Attempts</h3>
                <p className="text-sm text-slate-400 mt-1">
                  Default: 5 failed attempts with a 15 minute lockout window.
                </p>
              </div>
            </div>
            <p className="text-sm text-slate-400">
              API rate limiting applies in production or when <code className="bg-slate-900 px-1 rounded">RATE_LIMIT_ENABLED</code> is set.
            </p>
          </CardContent>
        </Card>

        <Alert className="bg-slate-800/60 border-slate-600">
          <Lightbulb className="h-4 w-4 text-slate-300" />
          <AlertTitle className="text-slate-200">After setup</AlertTitle>
          <AlertDescription className="text-slate-400 space-y-2">
            <p>
              Log in with the admin account, then bring up your first Minecraft server in this order:
            </p>
            <ol className="list-decimal list-inside space-y-1 text-sm">
              <li>
                <Link href="/docs/nodes/setup" className="text-slate-300 underline-offset-2 hover:text-white hover:underline">
                  Add a node
                </Link>
                {' '}and register the daemon
              </li>
              <li>
                <Link href="/docs/servers/creating" className="text-slate-300 underline-offset-2 hover:text-white hover:underline">
                  Create a server
                </Link>
                {' '}on that online node
              </li>
              <li>
                Open the game port on the{' '}
                <Link href="/docs/networking" className="text-slate-300 underline-offset-2 hover:text-white hover:underline">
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
          <Button variant="ghost" className="text-slate-400 hover:text-white">
            <ArrowLeft className="h-4 w-4 mr-2" />
            Public Panel URL
          </Button>
        </Link>
        <Link href="/docs/setup">
          <Button variant="ghost" className="text-slate-400 hover:text-white">
            Setup Overview
          </Button>
        </Link>
      </div>
    </div>
  )
}
