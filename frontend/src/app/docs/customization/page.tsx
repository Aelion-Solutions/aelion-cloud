import { DocsCard, DocsCardContent, DocsCardDescription, DocsCardHeader, DocsCardTitle, DocsCode } from '@/components/docs'
import { Tag } from '@/ui'
import { Metadata } from 'next'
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
          <Palette strokeWidth={1.5} className="h-8 w-8 text-[var(--ae-text-secondary)]" />
          <h1 className="text-3xl font-medium text-[var(--ae-text-primary)]">Customization</h1>
        </div>
        <p className="text-[var(--ae-text-secondary)]">
          Configure shipped appearance, branding, layout, and deployment settings.
        </p>
      </div>

      <DocsCard className="border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)]">
        <DocsCardHeader>
          <DocsCardTitle className="flex items-center gap-2 text-[var(--ae-text-primary)]">
            <Sun strokeWidth={1.5} className="h-5 w-5 text-[var(--ae-status-warn)]" />
            Themes
          </DocsCardTitle>
          <DocsCardDescription className="text-[var(--ae-text-secondary)]">Available theme modes</DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent>
          <div className="grid gap-4 md:grid-cols-3">
            {['Light', 'Dark', 'System'].map((theme) => (
              <div key={theme} className="p-4 rounded-lg bg-[var(--ae-bg-elevated)] border border-[var(--ae-border-subtle)]">
                <h4 className="font-medium text-[var(--ae-text-primary)] mb-1">{theme}</h4>
                <p className="text-sm text-[var(--ae-text-secondary)]">
                  {theme === 'System' ? 'Follows the user device preference.' : `${theme} appearance mode.`}
                </p>
              </div>
            ))}
          </div>
        </DocsCardContent>
      </DocsCard>

      <DocsCard className="border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)]">
        <DocsCardHeader>
          <DocsCardTitle className="flex items-center gap-2 text-[var(--ae-text-primary)]">
            <Layout strokeWidth={1.5} className="h-5 w-5 text-[var(--ae-text-secondary)]" />
            Layouts
          </DocsCardTitle>
          <DocsCardDescription className="text-[var(--ae-text-secondary)]">Dashboard navigation chrome</DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent>
          <div className="grid gap-4 md:grid-cols-2">
            {[
              { icon: PanelLeft, title: 'Sidebar', desc: 'Left navigation with full labels. Recently opened servers appear under Servers.' },
              { icon: Minimize2, title: 'Compact', desc: 'Icon rail. Toggle from the sidebar collapse button.' },
            ].map((item) => (
              <div key={item.title} className="p-4 rounded-lg bg-[var(--ae-bg-elevated)] border border-[var(--ae-border-subtle)]">
                <div className="flex items-center gap-2 mb-2">
                  <item.icon className="h-5 w-5 text-[var(--ae-text-secondary)]" />
                  <h4 className="font-medium text-[var(--ae-text-primary)]">{item.title}</h4>
                </div>
                <p className="text-sm text-[var(--ae-text-secondary)]">{item.desc}</p>
              </div>
            ))}
          </div>
        </DocsCardContent>
      </DocsCard>

      <DocsCard className="border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)]">
        <DocsCardHeader>
          <DocsCardTitle className="flex items-center gap-2 text-[var(--ae-text-primary)]">
            <ImageIcon strokeWidth={1.5} className="h-5 w-5 text-[var(--ae-text-secondary)]" />
            Branding settings
          </DocsCardTitle>
          <DocsCardDescription className="text-[var(--ae-text-secondary)]">Fields in BrandingSettings</DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent>
          <div className="grid gap-3 md:grid-cols-2">
            {[
              ['siteName', 'Name shown in the panel.'],
              ['siteDescription', 'Short description for the installation.'],
              ['logoUrl', 'Logo image URL.'],
              ['faviconUrl', 'Browser favicon URL.'],
              ['colors', 'Brand color settings.'],
              ['customCss', 'Custom CSS overrides.'],
            ].map(([setting, desc]) => (
              <div key={setting} className="p-3 rounded-lg bg-[var(--ae-bg-elevated)] border border-[var(--ae-border-subtle)]">
                <code className="text-[var(--ae-status-live)]">{setting}</code>
                <p className="text-sm text-[var(--ae-text-secondary)] mt-1">{desc}</p>
              </div>
            ))}
          </div>
        </DocsCardContent>
      </DocsCard>

      <DocsCard className="border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)]">
        <DocsCardHeader>
          <DocsCardTitle className="flex items-center gap-2 text-[var(--ae-text-primary)]">
            <Settings strokeWidth={1.5} className="h-5 w-5 text-[var(--ae-text-secondary)]" />
            Panel settings
          </DocsCardTitle>
        </DocsCardHeader>
        <DocsCardContent className="space-y-3 text-[var(--ae-text-secondary)]">
          <p>
            The docs only cover shipped settings. Footer text, default language, and i18n configuration
            are not current BrandingSettings fields.
          </p>
          <div className="flex flex-wrap gap-2">
            <Tag tone="neutral">themes</Tag>
            <Tag tone="neutral">layouts</Tag>
            <Tag tone="neutral">branding</Tag>
          </div>
        </DocsCardContent>
      </DocsCard>

      <DocsCard className="border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)]">
        <DocsCardHeader>
          <DocsCardTitle className="flex items-center gap-2 text-[var(--ae-text-primary)]">
            <Globe strokeWidth={1.5} className="h-5 w-5 text-[var(--ae-text-secondary)]" />
            URL and environment configuration
          </DocsCardTitle>
        </DocsCardHeader>
        <DocsCardContent className="space-y-4">
          <p className="text-[var(--ae-text-secondary)]">
            Configure the panel with environment variables appropriate for your deployment.
          </p>
          <DocsCode lang="env" code={`DATABASE_URL=postgresql://aelion:password@localhost:5432/aelion
CORS_ORIGINS=http://localhost:3000,https://panel.example.com
FRONTEND_URL=https://panel.example.com`} />
        </DocsCardContent>
      </DocsCard>

      <DocsCard className="bg-[var(--ae-bg-elevated)] border-[var(--ae-border-subtle)]">
        <DocsCardHeader>
          <DocsCardTitle className="flex items-center gap-2 text-[var(--ae-text-secondary)]">
            <Type strokeWidth={1.5} className="h-5 w-5 text-[var(--ae-text-secondary)]" />
            Advanced customization
          </DocsCardTitle>
        </DocsCardHeader>
        <DocsCardContent className="text-sm text-[var(--ae-text-secondary)]">
          Deeper UI changes require source changes in the Next.js frontend. Keep those changes separate from instance-level branding settings.
        </DocsCardContent>
      </DocsCard>
    </div>
  )
}
