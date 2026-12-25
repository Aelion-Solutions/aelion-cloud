import { Metadata } from 'next'
import Link from 'next/link'
import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert'
import { Card, CardContent } from '@/components/ui/card'
import { Button } from '@/components/ui/button'
import { 
  Palette,
  Lightbulb,
  ArrowLeft,
  ArrowRight,
  Type,
  FileText,
  Image as ImageIcon
} from 'lucide-react'

export const metadata: Metadata = {
  title: 'Branding - Setup Guide - Aelion Cloud Documentation',
  description: 'Learn how to customize branding in Aelion Cloud',
}

export default function BrandingPage() {
  return (
    <div className="docs-page">
      <nav className="docs-breadcrumb" aria-label="Breadcrumb">
        <Link href="/docs/setup">Setup Guide</Link>
        <span>/</span>
        <span aria-current="page">Branding</span>
      </nav>

      <header className="docs-page-header">
        <div className="docs-page-header__icon" aria-hidden>
          <Palette className="text-muted-foreground" />
        </div>
        <div className="docs-page-header__text">
          <h1>Branding</h1>
          <p>Customize your panel&apos;s appearance and identity</p>
        </div>
      </header>

      <p className="docs-lead">
        Personalize your Aelion Cloud installation with custom branding. 
        These settings affect how your panel appears to users.
      </p>

      <div className="docs-body">
        <h2 className="docs-section__title">Branding Options</h2>
        
        <Card className="border-border bg-card">
          <CardContent className="p-4 space-y-4">
            <div className="flex items-start gap-3">
              <Type className="h-5 w-5 text-muted-foreground mt-0.5" />
              <div>
                <h3 className="font-medium text-foreground">Site Name</h3>
                <p className="text-sm text-muted-foreground mt-1">
                  The name displayed in the header, browser title, and various UI elements.
                  Default is &quot;Aelion Cloud&quot;.
                </p>
                <div className="mt-2 p-2 rounded bg-muted text-sm">
                  <span className="text-muted-foreground">Example:</span>
                  <span className="text-foreground ml-2">My Gaming Network</span>
                </div>
              </div>
            </div>
          </CardContent>
        </Card>

        <Card className="border-border bg-card">
          <CardContent className="p-4 space-y-4">
            <div className="flex items-start gap-3">
              <FileText className="h-5 w-5 text-muted-foreground mt-0.5" />
              <div>
                <h3 className="font-medium text-foreground">Site Description</h3>
                <p className="text-sm text-muted-foreground mt-1">
                  A short description shown on the login page and used for SEO purposes.
                  Keep it brief and descriptive.
                </p>
                <div className="mt-2 p-2 rounded bg-muted text-sm">
                  <span className="text-muted-foreground">Example:</span>
                  <span className="text-foreground ml-2">Premium Minecraft Server Hosting</span>
                </div>
              </div>
            </div>
          </CardContent>
        </Card>

        <h2 className="docs-section__title">Where Branding Appears</h2>
        
        <ul className="text-foreground/90 space-y-2">
          <li>• <strong>Login Page:</strong> Site name and description are prominently displayed</li>
          <li>• <strong>Browser Tab:</strong> Site name appears in the page title</li>
          <li>• <strong>Sidebar:</strong> Site name shown in the navigation header</li>
          <li>• <strong>Emails:</strong> Used in notification emails (if configured)</li>
        </ul>

        <h2 className="docs-section__title">Advanced Customization</h2>
        
        <Alert className="bg-muted/60 border-border">
          <ImageIcon className="h-4 w-4 text-muted-foreground" />
          <AlertTitle className="text-foreground">Logo & Colors</AlertTitle>
          <AlertDescription className="text-muted-foreground">
            Additional branding options like custom logos and color themes can be configured 
            in the System Configuration panel after setup. Navigate to Settings → Branding 
            to upload a logo and customize colors.
          </AlertDescription>
        </Alert>

        <Alert className="bg-muted/60 border-border">
          <Lightbulb className="h-4 w-4 text-foreground/90" />
          <AlertTitle className="text-foreground">Tip</AlertTitle>
          <AlertDescription className="text-muted-foreground">
            All branding settings can be changed later in the System Configuration panel. 
            The setup wizard just configures the essential settings to get you started.
          </AlertDescription>
        </Alert>
      </div>

      <div className="docs-pager">
        <Link href="/docs/setup/admin-account">
          <Button variant="ghost" className="text-muted-foreground hover:text-foreground">
            <ArrowLeft className="h-4 w-4 mr-2" />
            Admin Account
          </Button>
        </Link>
        <Link href="/docs/setup/urls">
          <Button variant="ghost" className="text-muted-foreground hover:text-foreground">
            Public Panel URL
            <ArrowRight className="h-4 w-4 ml-2" />
          </Button>
        </Link>
      </div>
    </div>
  )
}
