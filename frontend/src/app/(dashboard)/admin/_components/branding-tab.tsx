'use client'

import { useEffect } from 'react'
import { PanelShell, PanelToolbar, PanelBody } from '@/components/shell'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Textarea } from '@/components/ui/textarea'
import { Skeleton } from '@/components/ui/skeleton'
import { Palette, Code } from 'lucide-react'
import { useAdminBrandingSettings } from './hooks'
import { BackendOfflineNotice } from './backend-offline-notice'
import { useSettingsContext } from './settings-context'

interface BrandingTabProps {
  enabled: boolean
}

function BrandingTabSkeleton() {
  return (
    <div className="space-y-3">
      <PanelShell>
        <PanelToolbar>
          <Skeleton className="h-4 w-28" />
        </PanelToolbar>
        <PanelBody className="space-y-3">
          <div className="grid gap-3 md:grid-cols-2">
            <div className="space-y-2"><Skeleton className="h-3.5 w-20" /><Skeleton className="h-9 w-full" /></div>
            <div className="space-y-2"><Skeleton className="h-3.5 w-28" /><Skeleton className="h-9 w-full" /></div>
          </div>
          <div className="grid gap-3 md:grid-cols-2">
            <div className="space-y-2"><Skeleton className="h-3.5 w-16" /><Skeleton className="h-9 w-full" /></div>
            <div className="space-y-2"><Skeleton className="h-3.5 w-20" /><Skeleton className="h-9 w-full" /></div>
          </div>
        </PanelBody>
      </PanelShell>
      <PanelShell>
        <PanelToolbar>
          <Skeleton className="h-4 w-16" />
        </PanelToolbar>
        <PanelBody className="space-y-3">
          <Skeleton className="h-9 w-full max-w-xs" />
          <div className="grid grid-cols-1 md:grid-cols-2 gap-3">
            <Skeleton className="h-9 w-full" />
            <Skeleton className="h-9 w-full" />
            <Skeleton className="h-9 w-full" />
            <Skeleton className="h-9 w-full" />
          </div>
        </PanelBody>
      </PanelShell>
    </div>
  )
}

export function BrandingTab({ enabled }: BrandingTabProps) {
  const { data, isLoading, isError, refetch, isFetching } = useAdminBrandingSettings(enabled)
  const { settings, updateSettings, setOriginalSettings } = useSettingsContext()
  const branding = settings.branding
  
  // Sync loaded data to context
  useEffect(() => {
    if (data) {
      setOriginalSettings('branding', data)
    }
  }, [data, setOriginalSettings])
  
  if (isLoading) {
    return <BrandingTabSkeleton />
  }

  const handleChange = (field: string, value: string) => {
    updateSettings('branding', { [field]: value })
  }

  return (
    <div className="space-y-3">
      <h2 className="sr-only">Branding</h2>
      
      {isError && (
        <BackendOfflineNotice onRetry={() => refetch()} isRetrying={isFetching} />
      )}
      
      <PanelShell>
        <PanelToolbar>
          <p className="flex items-center gap-2 text-sm font-medium">
            <Palette className="h-4 w-4" />
            Site Identity
          </p>
        </PanelToolbar>
        <PanelBody className="space-y-3">
          <div className="grid gap-3 md:grid-cols-2">
            <div className="space-y-2">
              <Label htmlFor="siteName">Site Name</Label>
              <Input
                id="siteName"
                value={branding.siteName}
                onChange={(e) => handleChange('siteName', e.target.value)}
                placeholder="Aelion Cloud"
              />
            </div>
            <div className="space-y-2">
              <Label htmlFor="siteDescription">Site Description</Label>
              <Input
                id="siteDescription"
                value={branding.siteDescription}
                onChange={(e) => handleChange('siteDescription', e.target.value)}
                placeholder="Cloud Infrastructure Manager for Minecraft Servers"
              />
            </div>
          </div>
          <div className="grid gap-3 md:grid-cols-2">
            <div className="space-y-2">
              <Label htmlFor="logoUrl">Logo URL</Label>
              <Input
                id="logoUrl"
                value={branding.logoUrl}
                onChange={(e) => handleChange('logoUrl', e.target.value)}
                placeholder="https://example.com/logo.png"
              />
            </div>
            <div className="space-y-2">
              <Label htmlFor="faviconUrl">Favicon URL</Label>
              <Input
                id="faviconUrl"
                value={branding.faviconUrl}
                onChange={(e) => handleChange('faviconUrl', e.target.value)}
                placeholder="https://example.com/favicon.ico"
              />
            </div>
          </div>
        </PanelBody>
      </PanelShell>
      
      <PanelShell>
        <PanelToolbar>
          <p className="flex items-center gap-2 text-sm font-medium">
            <Palette className="h-4 w-4" />
            Colors
          </p>
        </PanelToolbar>
        <PanelBody className="space-y-3">
          <div className="space-y-2">
            <Label htmlFor="primaryColor">Primary Color</Label>
            <div className="flex gap-2">
              <Input
                id="primaryColor"
                type="color"
                value={branding.primaryColor}
                onChange={(e) => handleChange('primaryColor', e.target.value)}
                className="w-16 h-10 p-1 cursor-pointer"
              />
              <Input
                value={branding.primaryColor}
                onChange={(e) => handleChange('primaryColor', e.target.value)}
                placeholder="#3b82f6"
                className="flex-1"
              />
            </div>
            <p className="text-xs text-muted-foreground">
              Main brand color for buttons, links, and primary actions
            </p>
          </div>
          
          <div className="grid grid-cols-1 md:grid-cols-2 gap-3">
            <div className="space-y-2">
              <Label htmlFor="accentColor">Accent Color</Label>
              <div className="flex gap-2">
                <Input
                  id="accentColor"
                  type="color"
                  value={branding.accentColor}
                  onChange={(e) => handleChange('accentColor', e.target.value)}
                  className="w-12 h-9 p-1 cursor-pointer"
                />
                <Input
                  value={branding.accentColor}
                  onChange={(e) => handleChange('accentColor', e.target.value)}
                  placeholder="#8b5cf6"
                  className="flex-1"
                />
              </div>
            </div>
            
            <div className="space-y-2">
              <Label htmlFor="successColor">Success Color</Label>
              <div className="flex gap-2">
                <Input
                  id="successColor"
                  type="color"
                  value={branding.successColor}
                  onChange={(e) => handleChange('successColor', e.target.value)}
                  className="w-12 h-9 p-1 cursor-pointer"
                />
                <Input
                  value={branding.successColor}
                  onChange={(e) => handleChange('successColor', e.target.value)}
                  placeholder="#22c55e"
                  className="flex-1"
                />
              </div>
            </div>
            
            <div className="space-y-2">
              <Label htmlFor="warningColor">Warning Color</Label>
              <div className="flex gap-2">
                <Input
                  id="warningColor"
                  type="color"
                  value={branding.warningColor}
                  onChange={(e) => handleChange('warningColor', e.target.value)}
                  className="w-12 h-9 p-1 cursor-pointer"
                />
                <Input
                  value={branding.warningColor}
                  onChange={(e) => handleChange('warningColor', e.target.value)}
                  placeholder="#f59e0b"
                  className="flex-1"
                />
              </div>
            </div>
            
            <div className="space-y-2">
              <Label htmlFor="dangerColor">Danger Color</Label>
              <div className="flex gap-2">
                <Input
                  id="dangerColor"
                  type="color"
                  value={branding.dangerColor}
                  onChange={(e) => handleChange('dangerColor', e.target.value)}
                  className="w-12 h-9 p-1 cursor-pointer"
                />
                <Input
                  value={branding.dangerColor}
                  onChange={(e) => handleChange('dangerColor', e.target.value)}
                  placeholder="#ef4444"
                  className="flex-1"
                />
              </div>
            </div>
          </div>
        </PanelBody>
      </PanelShell>
      
      <PanelShell>
        <PanelToolbar>
          <p className="flex items-center gap-2 text-sm font-medium">
            <Code className="h-4 w-4" />
            Custom CSS
          </p>
        </PanelToolbar>
        <PanelBody>
          <Textarea
            id="customCss"
            value={branding.customCss}
            onChange={(e) => handleChange('customCss', e.target.value)}
            placeholder={`/* Custom CSS styles */\n.my-custom-class {\n  color: red;\n}`}
            className="font-mono text-sm min-h-[200px]"
          />
          <p className="text-xs text-muted-foreground mt-2">
            Add custom CSS to further customize the appearance. Changes are applied immediately after saving.
          </p>
        </PanelBody>
      </PanelShell>
    </div>
  )
}
