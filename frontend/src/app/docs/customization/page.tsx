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
          <Palette className="h-8 w-8 text-slate-400" />
          <h1 className="text-3xl font-bold text-white">Customization</h1>
        </div>
        <p className="text-slate-400">
          Configure shipped appearance, branding, layout, and deployment settings.
        </p>
      </div>

      <Card className="border-slate-700 bg-slate-800/50">
        <CardHeader>
          <CardTitle className="flex items-center gap-2 text-white">
            <Sun className="h-5 w-5 text-amber-400" />
            Themes
          </CardTitle>
          <CardDescription className="text-slate-400">Available theme modes</CardDescription>
        </CardHeader>
        <CardContent>
          <div className="grid gap-4 md:grid-cols-3">
            {['Light', 'Dark', 'System'].map((theme) => (
              <div key={theme} className="p-4 rounded-lg bg-slate-900/50 border border-slate-700">
                <h4 className="font-medium text-white mb-1">{theme}</h4>
                <p className="text-sm text-slate-400">
                  {theme === 'System' ? 'Follows the user device preference.' : `${theme} appearance mode.`}
                </p>
              </div>
            ))}
          </div>
        </CardContent>
      </Card>

      <Card className="border-slate-700 bg-slate-800/50">
        <CardHeader>
          <CardTitle className="flex items-center gap-2 text-white">
            <Layout className="h-5 w-5 text-slate-400" />
            Layouts
          </CardTitle>
          <CardDescription className="text-slate-400">Dashboard navigation chrome</CardDescription>
        </CardHeader>
        <CardContent>
          <div className="grid gap-4 md:grid-cols-2">
            {[
              { icon: PanelLeft, title: 'Sidebar', desc: 'Left navigation with full labels. Recently opened servers appear under Servers.' },
              { icon: Minimize2, title: 'Compact', desc: 'Icon rail. Toggle from the sidebar collapse button.' },
            ].map((item) => (
              <div key={item.title} className="p-4 rounded-lg bg-slate-900/50 border border-slate-700">
                <div className="flex items-center gap-2 mb-2">
                  <item.icon className="h-5 w-5 text-slate-400" />
                  <h4 className="font-medium text-white">{item.title}</h4>
                </div>
                <p className="text-sm text-slate-400">{item.desc}</p>
              </div>
            ))}
          </div>
        </CardContent>
      </Card>

      <Card className="border-slate-700 bg-slate-800/50">
        <CardHeader>
          <CardTitle className="flex items-center gap-2 text-white">
            <ImageIcon className="h-5 w-5 text-slate-400" />
            Branding settings
          </CardTitle>
          <CardDescription className="text-slate-400">Fields in BrandingSettings</CardDescription>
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
              <div key={setting} className="p-3 rounded-lg bg-slate-900/50 border border-slate-700">
                <code className="text-emerald-400">{setting}</code>
                <p className="text-sm text-slate-400 mt-1">{desc}</p>
              </div>
            ))}
          </div>
        </CardContent>
      </Card>

      <Card className="border-slate-700 bg-slate-800/50">
        <CardHeader>
          <CardTitle className="flex items-center gap-2 text-white">
            <Settings className="h-5 w-5 text-slate-400" />
            Panel settings
          </CardTitle>
        </CardHeader>
        <CardContent className="space-y-3 text-slate-400">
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

      <Card className="border-slate-700 bg-slate-800/50">
        <CardHeader>
          <CardTitle className="flex items-center gap-2 text-white">
            <Globe className="h-5 w-5 text-slate-400" />
            URL and environment configuration
          </CardTitle>
        </CardHeader>
        <CardContent className="space-y-4">
          <p className="text-slate-400">
            Configure the panel with environment variables appropriate for your deployment.
          </p>
          <DocsCode lang="env" code={`DATABASE_URL=postgresql://aelion:password@localhost:5432/aelion
CORS_ORIGINS=http://localhost:3000,https://panel.example.com
FRONTEND_URL=https://panel.example.com`} />
        </CardContent>
      </Card>

      <Card className="bg-slate-800/60 border-slate-600">
        <CardHeader>
          <CardTitle className="flex items-center gap-2 text-slate-400">
            <Type className="h-5 w-5 text-slate-400" />
            Advanced customization
          </CardTitle>
        </CardHeader>
        <CardContent className="text-sm text-slate-400">
          Deeper UI changes require source changes in the Next.js frontend. Keep those changes separate from instance-level branding settings.
        </CardContent>
      </Card>
    </div>
  )
}
