import { Metadata } from 'next'
import { DocsCode } from '@/components/docs'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'
import { Badge } from '@/components/ui/badge'
import { Globe, Image as ImageIcon, Layout, Minimize2, Palette, PanelLeft, Settings, Sun, Type } from 'lucide-react'

export const metadata: Metadata = {
  title: 'Customization - Aelion Cloud',
  description: 'Customize Aelion Cloud branding, theme, layout, and environment settings',
}

export default function CustomizationPage() {
  return (
    <div className="space-y-8">
      <div>
        <div className="flex items-center gap-3 mb-2">
          <Palette className="h-8 w-8 text-muted-foreground" />
          <h1 className="text-3xl font-bold text-foreground">Customization</h1>
        </div>
        <p className="text-muted-foreground">
          Configure shipped appearance, branding, layout, and deployment settings.
        </p>
      </div>

      <Card className="border-border bg-card">
        <CardHeader>
          <CardTitle className="flex items-center gap-2 text-foreground">
            <Sun className="h-5 w-5 text-amber-600 dark:text-amber-400" />
            Themes
          </CardTitle>
          <CardDescription className="text-muted-foreground">Available theme modes</CardDescription>
        </CardHeader>
        <CardContent>
          <div className="grid gap-4 md:grid-cols-3">
            {['Light', 'Dark', 'System'].map((theme) => (
              <div key={theme} className="p-4 rounded-lg bg-muted/50 border border-border">
                <h4 className="font-medium text-foreground mb-1">{theme}</h4>
                <p className="text-sm text-muted-foreground">
                  {theme === 'System' ? 'Follows the user device preference.' : `${theme} appearance mode.`}
                </p>
              </div>
            ))}
          </div>
        </CardContent>
      </Card>

      <Card className="border-border bg-card">
        <CardHeader>
          <CardTitle className="flex items-center gap-2 text-foreground">
            <Layout className="h-5 w-5 text-muted-foreground" />
            Layouts
          </CardTitle>
          <CardDescription className="text-muted-foreground">Dashboard navigation chrome</CardDescription>
        </CardHeader>
        <CardContent>
          <div className="grid gap-4 md:grid-cols-2">
            {[
              { icon: PanelLeft, title: 'Sidebar', desc: 'Left navigation with full labels. Recently opened servers appear under Servers.' },
              { icon: Minimize2, title: 'Compact', desc: 'Icon rail. Toggle from the sidebar collapse button.' },
            ].map((item) => (
              <div key={item.title} className="p-4 rounded-lg bg-muted/50 border border-border">
                <div className="flex items-center gap-2 mb-2">
                  <item.icon className="h-5 w-5 text-muted-foreground" />
                  <h4 className="font-medium text-foreground">{item.title}</h4>
                </div>
                <p className="text-sm text-muted-foreground">{item.desc}</p>
              </div>
            ))}
          </div>
        </CardContent>
      </Card>

      <Card className="border-border bg-card">
        <CardHeader>
          <CardTitle className="flex items-center gap-2 text-foreground">
            <ImageIcon className="h-5 w-5 text-muted-foreground" />
            Branding settings
          </CardTitle>
          <CardDescription className="text-muted-foreground">Fields in BrandingSettings</CardDescription>
        </CardHeader>
        <CardContent>
          <div className="grid gap-3 md:grid-cols-2">
            {[
              ['siteName', 'Name shown in the panel.'],
              ['siteDescription', 'Short description for the installation.'],
              ['logoUrl', 'Logo image URL.'],
              ['faviconUrl', 'Browser favicon URL.'],
              ['colors', 'Brand color settings.'],
              ['customCss', 'Custom CSS overrides.'],
            ].map(([setting, desc]) => (
              <div key={setting} className="p-3 rounded-lg bg-muted/50 border border-border">
                <code className="text-emerald-600 dark:text-emerald-400">{setting}</code>
                <p className="text-sm text-muted-foreground mt-1">{desc}</p>
              </div>
            ))}
          </div>
        </CardContent>
      </Card>

      <Card className="border-border bg-card">
        <CardHeader>
          <CardTitle className="flex items-center gap-2 text-foreground">
            <Settings className="h-5 w-5 text-muted-foreground" />
            Panel settings
          </CardTitle>
        </CardHeader>
        <CardContent className="space-y-3 text-muted-foreground">
          <p>
            The docs only cover shipped settings. Footer text, default language, and i18n configuration
            are not current BrandingSettings fields.
          </p>
          <div className="flex flex-wrap gap-2">
            <Badge variant="outline">themes</Badge>
            <Badge variant="outline">layouts</Badge>
            <Badge variant="outline">branding</Badge>
          </div>
        </CardContent>
      </Card>

      <Card className="border-border bg-card">
        <CardHeader>
          <CardTitle className="flex items-center gap-2 text-foreground">
            <Globe className="h-5 w-5 text-muted-foreground" />
            URL and environment configuration
          </CardTitle>
        </CardHeader>
        <CardContent className="space-y-4">
          <p className="text-muted-foreground">
            Configure the panel with environment variables appropriate for your deployment.
          </p>
          <DocsCode lang="env" code={`DATABASE_URL=postgresql://aelion:password@localhost:5432/aelion
CORS_ORIGINS=http://localhost:3000,https://panel.example.com
FRONTEND_URL=https://panel.example.com`} />
        </CardContent>
      </Card>

      <Card className="bg-muted/60 border-border">
        <CardHeader>
          <CardTitle className="flex items-center gap-2 text-muted-foreground">
            <Type className="h-5 w-5 text-muted-foreground" />
            Advanced customization
          </CardTitle>
        </CardHeader>
        <CardContent className="text-sm text-muted-foreground">
          Deeper UI changes require source changes in the Next.js frontend. Keep those changes separate from instance-level branding settings.
        </CardContent>
      </Card>
    </div>
  )
}
