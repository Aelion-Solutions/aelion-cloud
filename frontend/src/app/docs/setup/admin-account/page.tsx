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
          <User className="text-muted-foreground" />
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
        
        <Card className="border-border bg-card">
          <CardContent className="p-4 space-y-4">
            <div>
              <h3 className="font-medium text-foreground flex items-center gap-2">
                <User className="h-4 w-4 text-muted-foreground" />
                Username
              </h3>
              <p className="text-sm text-muted-foreground mt-1">
                The username you&apos;ll use to log in. Default is <code className="bg-muted text-foreground px-2 py-0.5 rounded">admin</code>.
                Choose something memorable but not easily guessable.
              </p>
            </div>
          </CardContent>
        </Card>

        <Card className="border-border bg-card">
          <CardContent className="p-4 space-y-4">
            <div>
              <h3 className="font-medium text-foreground flex items-center gap-2">
                <span className="text-muted-foreground">@</span>
                Email Address
              </h3>
              <p className="text-sm text-muted-foreground mt-1">
                A valid email address for account recovery and notifications. 
                This will also be used for any email-based features in the future.
              </p>
            </div>
          </CardContent>
        </Card>

        <h2 className="docs-section__title">Password Options</h2>
        
        <p className="text-foreground/90">
          You have two options for setting your admin password:
        </p>

        <div className="grid gap-4 md:grid-cols-2">
          <Card className="border-border bg-card">
            <CardContent className="p-4">
              <div className="flex items-center gap-2 mb-2">
                <Key className="h-5 w-5 text-muted-foreground" />
                <h3 className="font-medium text-foreground">Auto-Generated (Recommended)</h3>
              </div>
              <p className="text-sm text-muted-foreground">
                Let the system generate a strong, random password for you. 
                The password will be displayed on the completion screen for you to copy.
              </p>
              <div className="mt-3 p-2 rounded bg-muted/60 border border-border">
                <p className="text-xs text-foreground">
                  ✓ Cryptographically secure
                </p>
                <p className="text-xs text-foreground">
                  ✓ Long and random
                </p>
              </div>
            </CardContent>
          </Card>

          <Card className="border-border bg-card">
            <CardContent className="p-4">
              <div className="flex items-center gap-2 mb-2">
                <Shield className="h-5 w-5 text-foreground/90" />
                <h3 className="font-medium text-foreground">Custom Password</h3>
              </div>
              <p className="text-sm text-muted-foreground">
                Set your own password. Must be at least 8 characters long.
                You&apos;ll need to confirm the password.
              </p>
              <div className="mt-3 p-2 rounded bg-muted/60 border border-border">
                <p className="text-xs text-foreground/90">
                  ⚠ Choose a strong password
                </p>
                <p className="text-xs text-foreground/90">
                  ⚠ Don&apos;t reuse passwords
                </p>
              </div>
            </CardContent>
          </Card>
        </div>

        <Alert className="bg-muted/60 border-border mt-6">
          <AlertTriangle className="h-4 w-4 text-amber-600 dark:text-amber-400" />
          <AlertTitle className="text-amber-600 dark:text-amber-400">Important</AlertTitle>
          <AlertDescription className="text-muted-foreground">
            <p>
              <strong>Save your password immediately!</strong> The auto-generated password is only shown once 
              on the completion screen. If you lose it, you&apos;ll need to reset the database or use the 
              password recovery feature (if email is configured).
            </p>
          </AlertDescription>
        </Alert>

        <h2 className="docs-section__title">After Setup</h2>
        
        <Card className="border-border bg-card">
          <CardContent className="p-4">
            <div className="flex items-start gap-3">
              <Copy className="h-5 w-5 text-muted-foreground mt-0.5" />
              <div>
                <h3 className="font-medium text-foreground">Copy Your Credentials</h3>
                <p className="text-sm text-muted-foreground mt-1">
                  On the completion screen, you&apos;ll see your username and password. 
                  Use the copy buttons to save them to a secure location like a password manager.
                </p>
              </div>
            </div>
          </CardContent>
        </Card>

        <Alert className="bg-muted/60 border-border">
          <Lightbulb className="h-4 w-4 text-foreground/90" />
          <AlertTitle className="text-foreground">Best Practices</AlertTitle>
          <AlertDescription className="text-muted-foreground">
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
          <Button variant="ghost" className="text-muted-foreground hover:text-foreground">
            <ArrowLeft className="h-4 w-4 mr-2" />
            Setup Overview
          </Button>
        </Link>
        <Link href="/docs/setup/branding">
          <Button variant="ghost" className="text-muted-foreground hover:text-foreground">
            Branding
            <ArrowRight className="h-4 w-4 ml-2" />
          </Button>
        </Link>
      </div>
    </div>
  )
}
