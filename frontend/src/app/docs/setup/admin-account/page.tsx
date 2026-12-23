import { Metadata } from 'next'
import Link from 'next/link'
import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert'
import { Card, CardContent } from '@/components/ui/card'
import { Button } from '@/components/ui/button'
import { 
  User,
  AlertTriangle,
  Lightbulb,
  ArrowLeft,
  ArrowRight,
  Shield,
  Key,
  Copy
} from 'lucide-react'

export const metadata: Metadata = {
  title: 'Admin Account - Setup Guide - Aelion Cloud Documentation',
  description: 'Learn how to create the admin account in Aelion Cloud',
}

export default function AdminAccountPage() {
  return (
    <div className="docs-page">
      <nav className="docs-breadcrumb" aria-label="Breadcrumb">
        <Link href="/docs/setup">Setup Guide</Link>
        <span>/</span>
        <span aria-current="page">Admin Account</span>
      </nav>

      <header className="docs-page-header">
        <div className="docs-page-header__icon" aria-hidden>
          <User className="text-slate-400" />
        </div>
        <div className="docs-page-header__text">
          <h1>Admin Account</h1>
          <p>Create your administrator account</p>
        </div>
      </header>

      <p className="docs-lead">
        The admin account is the first user account created during setup. This account has full 
        administrative privileges and cannot be deleted.
      </p>

      <div className="docs-body">
        <h2 className="docs-section__title">Required Fields</h2>
        
        <Card className="border-slate-700 bg-slate-800/50">
          <CardContent className="p-4 space-y-4">
            <div>
              <h3 className="font-medium text-white flex items-center gap-2">
                <User className="h-4 w-4 text-slate-400" />
                Username
              </h3>
              <p className="text-sm text-slate-400 mt-1">
                The username you&apos;ll use to log in. Default is <code className="bg-slate-900 px-2 py-0.5 rounded">admin</code>.
                Choose something memorable but not easily guessable.
              </p>
            </div>
          </CardContent>
        </Card>

        <Card className="border-slate-700 bg-slate-800/50">
          <CardContent className="p-4 space-y-4">
            <div>
              <h3 className="font-medium text-white flex items-center gap-2">
                <span className="text-slate-400">@</span>
                Email Address
              </h3>
              <p className="text-sm text-slate-400 mt-1">
                A valid email address for account recovery and notifications. 
                This will also be used for any email-based features in the future.
              </p>
            </div>
          </CardContent>
        </Card>

        <h2 className="docs-section__title">Password Options</h2>
        
        <p className="text-slate-300">
          You have two options for setting your admin password:
        </p>

        <div className="grid gap-4 md:grid-cols-2">
          <Card className="border-slate-700 bg-slate-800/50">
            <CardContent className="p-4">
              <div className="flex items-center gap-2 mb-2">
                <Key className="h-5 w-5 text-slate-400" />
                <h3 className="font-medium text-white">Auto-Generated (Recommended)</h3>
              </div>
              <p className="text-sm text-slate-400">
                Let the system generate a strong, random password for you. 
                The password will be displayed on the completion screen for you to copy.
              </p>
              <div className="mt-3 p-2 rounded bg-slate-800/60 border border-slate-600">
                <p className="text-xs text-slate-200">
                  ✓ Cryptographically secure
                </p>
                <p className="text-xs text-slate-200">
                  ✓ Long and random
                </p>
              </div>
            </CardContent>
          </Card>

          <Card className="border-slate-700 bg-slate-800/50">
            <CardContent className="p-4">
              <div className="flex items-center gap-2 mb-2">
                <Shield className="h-5 w-5 text-slate-300" />
                <h3 className="font-medium text-white">Custom Password</h3>
              </div>
              <p className="text-sm text-slate-400">
                Set your own password. Must be at least 8 characters long.
                You&apos;ll need to confirm the password.
              </p>
              <div className="mt-3 p-2 rounded bg-slate-800/60 border border-slate-600">
                <p className="text-xs text-slate-300">
                  ⚠ Choose a strong password
                </p>
                <p className="text-xs text-slate-300">
                  ⚠ Don&apos;t reuse passwords
                </p>
              </div>
            </CardContent>
          </Card>
        </div>

        <Alert className="bg-slate-800/60 border-slate-600 mt-6">
          <AlertTriangle className="h-4 w-4 text-amber-400" />
          <AlertTitle className="text-amber-400">Important</AlertTitle>
          <AlertDescription className="text-slate-400">
            <p>
              <strong>Save your password immediately!</strong> The auto-generated password is only shown once 
              on the completion screen. If you lose it, you&apos;ll need to reset the database or use the 
              password recovery feature (if email is configured).
            </p>
          </AlertDescription>
        </Alert>

        <h2 className="docs-section__title">After Setup</h2>
        
        <Card className="border-slate-700 bg-slate-800/50">
          <CardContent className="p-4">
            <div className="flex items-start gap-3">
              <Copy className="h-5 w-5 text-slate-400 mt-0.5" />
              <div>
                <h3 className="font-medium text-white">Copy Your Credentials</h3>
                <p className="text-sm text-slate-400 mt-1">
                  On the completion screen, you&apos;ll see your username and password. 
                  Use the copy buttons to save them to a secure location like a password manager.
                </p>
              </div>
            </div>
          </CardContent>
        </Card>

        <Alert className="bg-slate-800/60 border-slate-600">
          <Lightbulb className="h-4 w-4 text-slate-300" />
          <AlertTitle className="text-slate-200">Best Practices</AlertTitle>
          <AlertDescription className="text-slate-400">
            <ul className="mt-2 space-y-1">
              <li>• Use a password manager to store your credentials</li>
              <li>• Create additional admin accounts as backup</li>
              <li>• Consider setting up 2FA after initial login (if available)</li>
              <li>• Don&apos;t share admin credentials - create separate accounts for each administrator</li>
            </ul>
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
        <Link href="/docs/setup/branding">
          <Button variant="ghost" className="text-slate-400 hover:text-white">
            Branding
            <ArrowRight className="h-4 w-4 ml-2" />
          </Button>
        </Link>
      </div>
    </div>
  )
}
