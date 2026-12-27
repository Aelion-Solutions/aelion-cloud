'use client'

import { useEffect, useMemo } from 'react'
import { Palette, Code, RotateCcw } from 'lucide-react'
import {
  DEFAULT_COLORS,
  isDefaultColor,
  solveAccessibleBrandColors,
  type BrandColorRole,
} from '@/lib/color-utils'
import {
  ActionButton,
  Field,
  SkeletonBlock,
  StatusMark,
  Tag,
  TextAreaField,
} from '@/ui'
import { useAdminBrandingSettings } from './hooks'
import { BackendOfflineNotice } from './backend-offline-notice'
import { useSettingsContext } from './settings-context'
import { AdminPanel, AdminPanelBody, AdminPanelHeader } from './admin-surface'

interface BrandingTabProps {
  enabled: boolean
}

const COLOR_FIELDS: ReadonlyArray<{
  key: 'primaryColor' | 'accentColor' | 'successColor' | 'warningColor' | 'dangerColor'
  role: BrandColorRole
  label: string
  defaultHex: string
  hint: string
}> = [
  {
    key: 'primaryColor',
    role: 'primary',
    label: 'Primary Color',
    defaultHex: DEFAULT_COLORS.primary,
    hint: 'Primary action surface — defaults to Vantage neutral ink when unchanged',
  },
  {
    key: 'accentColor',
    role: 'accent',
    label: 'Accent Color',
    defaultHex: DEFAULT_COLORS.accent,
    hint: 'Sightline indicator, focus ring, and chart trace — defaults to Vantage Iris',
  },
  {
    key: 'successColor',
    role: 'success',
    label: 'Success Color',
    defaultHex: DEFAULT_COLORS.success,
    hint: 'Healthy / live operational status tint',
  },
  {
    key: 'warningColor',
    role: 'warning',
    label: 'Warning Color',
    defaultHex: DEFAULT_COLORS.warning,
    hint: 'Draining / degraded warning tint',
  },
  {
    key: 'dangerColor',
    role: 'danger',
    label: 'Danger Color',
    defaultHex: DEFAULT_COLORS.danger,
    hint: 'Fault and destructive confirmation tint',
  },
]

function BrandingTabSkeleton() {
  return (
    <div className="space-y-4">
      <AdminPanel>
        <AdminPanelHeader title={<SkeletonBlock className="h-4 w-28" />} />
        <AdminPanelBody className="grid gap-3 md:grid-cols-2">
          {Array.from({ length: 4 }).map((_, i) => (
            <SkeletonBlock key={i} className="h-14 w-full" />
          ))}
        </AdminPanelBody>
      </AdminPanel>
      <AdminPanel>
        <AdminPanelHeader title={<SkeletonBlock className="h-4 w-24" />} />
        <AdminPanelBody className="space-y-3">
          <SkeletonBlock className="h-24 w-full" />
          <div className="grid gap-3 md:grid-cols-2">
            {Array.from({ length: 4 }).map((_, i) => (
              <SkeletonBlock key={i} className="h-14 w-full" />
            ))}
          </div>
        </AdminPanelBody>
      </AdminPanel>
    </div>
  )
}

export function BrandingTab({ enabled }: BrandingTabProps) {
  const { data, isLoading, isError, refetch, isFetching } = useAdminBrandingSettings(enabled)
  const { settings, updateSettings, setOriginalSettings } = useSettingsContext()
  const branding = settings.branding

  useEffect(() => {
    if (data) {
      setOriginalSettings('branding', data)
    }
  }, [data, setOriginalSettings])

  const customAccentActive = !isDefaultColor(
    branding.accentColor || '',
    DEFAULT_COLORS.accent,
    'accent',
  )
  const customPrimaryActive = !isDefaultColor(
    branding.primaryColor || '',
    DEFAULT_COLORS.primary,
    'primary',
  )
  const hasAnyCustomColor = COLOR_FIELDS.some(
    (field) => !isDefaultColor(branding[field.key] || '', field.defaultHex, field.role),
  )

  const solvedAccent = useMemo(
    () => (customAccentActive ? solveAccessibleBrandColors(branding.accentColor) : null),
    [customAccentActive, branding.accentColor],
  )
  const solvedPrimary = useMemo(
    () => (customPrimaryActive ? solveAccessibleBrandColors(branding.primaryColor) : null),
    [customPrimaryActive, branding.primaryColor],
  )

  if (isLoading) {
    return <BrandingTabSkeleton />
  }

  const handleChange = (field: string, value: string) => {
    updateSettings('branding', { [field]: value })
  }

  const resetColorsToVantage = () => {
    updateSettings('branding', {
      primaryColor: DEFAULT_COLORS.primary,
      accentColor: DEFAULT_COLORS.accent,
      successColor: DEFAULT_COLORS.success,
      warningColor: DEFAULT_COLORS.warning,
      dangerColor: DEFAULT_COLORS.danger,
    })
  }

  const previewLightAccent = solvedAccent?.light ?? '#5835C4'
  const previewDarkAccent = solvedAccent?.dark ?? '#A98FFF'
  const previewLightPrimary = solvedPrimary?.light ?? '#181A20'
  const previewLightPrimaryFg = solvedPrimary?.lightFg ?? '#FFFFFF'
  const previewDarkPrimary = solvedPrimary?.dark ?? '#EDEFF4'
  const previewDarkPrimaryFg = solvedPrimary?.darkFg ?? '#111318'

  return (
    <div className="space-y-4">
      <h2 className="sr-only">Branding</h2>

      {isError ? (
        <BackendOfflineNotice onRetry={() => void refetch()} isRetrying={isFetching} />
      ) : null}

      <AdminPanel>
        <AdminPanelHeader icon={Palette} title="Site Identity" />
        <AdminPanelBody className="space-y-4">
          <div className="grid gap-4 md:grid-cols-2">
            <Field
              id="siteName"
              label="Site Name"
              value={branding.siteName}
              onChange={(e) => handleChange('siteName', e.target.value)}
              placeholder="Aelion Cloud"
            />
            <Field
              id="siteDescription"
              label="Site Description"
              value={branding.siteDescription}
              onChange={(e) => handleChange('siteDescription', e.target.value)}
              placeholder="Cloud Infrastructure Manager for Minecraft Servers"
            />
          </div>
          <div className="grid gap-4 md:grid-cols-2">
            <Field
              id="logoUrl"
              label="Logo URL"
              value={branding.logoUrl}
              onChange={(e) => handleChange('logoUrl', e.target.value)}
              placeholder="https://example.com/logo.png"
            />
            <Field
              id="faviconUrl"
              label="Favicon URL"
              value={branding.faviconUrl}
              onChange={(e) => handleChange('faviconUrl', e.target.value)}
              placeholder="https://example.com/favicon.ico"
            />
          </div>
        </AdminPanelBody>
      </AdminPanel>

      <AdminPanel>
        <AdminPanelHeader
          icon={Palette}
          title="Colors"
          description="Vantage Iris is active by default; custom hex overrides are automatically contrast-clamped for Light and Dark modes"
          badge={
            hasAnyCustomColor ? (
              <StatusMark tone="active" variant="tag" label="Custom palette" />
            ) : (
              <Tag tone="accent">Vantage Iris default</Tag>
            )
          }
          actions={
            hasAnyCustomColor ? (
              <ActionButton
                variant="outline"
                size="sm"
                leadingIcon={<RotateCcw size={14} strokeWidth={1.5} />}
                onClick={resetColorsToVantage}
              >
                Reset to Vantage defaults
              </ActionButton>
            ) : undefined
          }
        />

        <AdminPanelBody className="space-y-5">
          {/* Vantage Iris Default vs Custom Brand Preview */}
          <div className="grid gap-3 md:grid-cols-2">
            <div className="rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[#F4F5F8] p-3 text-[#14161B]">
              <div className="flex items-center justify-between gap-2 pb-2">
                <span className="text-[0.75rem] font-medium text-[#494E5B]">Light preview</span>
                <span className="font-mono text-[0.75rem] text-[#575D6C]">
                  {customAccentActive ? previewLightAccent : 'Vantage Iris #5835C4'}
                </span>
              </div>
              <div className="flex items-center justify-between gap-3 rounded-[var(--ae-radius-sm)] border border-[#747B8C]/40 bg-[#FFFFFF] px-3 py-2.5">
                <div className="flex items-center gap-2">
                  <span
                    className="inline-block h-3.5 w-0.5 rounded-full"
                    style={{ backgroundColor: previewLightAccent }}
                    aria-hidden="true"
                  />
                  <span className="text-[0.8125rem] font-medium">Active tab</span>
                </div>
                <span
                  className="inline-flex h-7 items-center rounded-[var(--ae-radius-sm)] px-2.5 text-[0.75rem] font-medium"
                  style={{ backgroundColor: previewLightPrimary, color: previewLightPrimaryFg }}
                >
                  Primary action
                </span>
              </div>
            </div>

            <div className="rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[#111318] p-3 text-[#EDEFF4]">
              <div className="flex items-center justify-between gap-2 pb-2">
                <span className="text-[0.75rem] font-medium text-[#A6ACB9]">Dark preview</span>
                <span className="font-mono text-[0.75rem] text-[#8E95A5]">
                  {customAccentActive ? previewDarkAccent : 'Vantage Iris #A98FFF'}
                </span>
              </div>
              <div className="flex items-center justify-between gap-3 rounded-[var(--ae-radius-sm)] border border-[#6D7588]/50 bg-[#181B22] px-3 py-2.5">
                <div className="flex items-center gap-2">
                  <span
                    className="inline-block h-3.5 w-0.5 rounded-full"
                    style={{ backgroundColor: previewDarkAccent }}
                    aria-hidden="true"
                  />
                  <span className="text-[0.8125rem] font-medium">Active tab</span>
                </div>
                <span
                  className="inline-flex h-7 items-center rounded-[var(--ae-radius-sm)] px-2.5 text-[0.75rem] font-medium"
                  style={{ backgroundColor: previewDarkPrimary, color: previewDarkPrimaryFg }}
                >
                  Primary action
                </span>
              </div>
            </div>
          </div>

          <div className="grid gap-4 md:grid-cols-2">
            {COLOR_FIELDS.map((field, index) => {
              const value = branding[field.key]
              const isDefault = isDefaultColor(value || '', field.defaultHex, field.role)
              return (
                <div
                  key={field.key}
                  className={index === 0 ? 'space-y-1.5 md:col-span-2' : 'space-y-1.5'}
                >
                  <div className="flex items-center justify-between gap-2">
                    <label
                      htmlFor={field.key}
                      className="text-[0.8125rem] font-medium text-[var(--ae-text-primary)]"
                    >
                      {field.label}
                    </label>
                    <Tag tone={isDefault ? 'neutral' : 'accent'}>
                      {isDefault ? 'Default' : 'Custom'}
                    </Tag>
                  </div>
                  <div className="flex items-center gap-2">
                    <input
                      id={field.key}
                      type="color"
                      value={value}
                      onChange={(e) => handleChange(field.key, e.target.value)}
                      className="ae-hit-target h-9 w-12 shrink-0 cursor-pointer rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-control)] bg-[var(--ae-bg-elevated)] p-1"
                    />
                    <Field
                      wrapperClassName="flex-1"
                      aria-label={`${field.label} hex`}
                      value={value}
                      onChange={(e) => handleChange(field.key, e.target.value)}
                      placeholder={field.defaultHex}
                      className="font-mono"
                    />
                  </div>
                  <p className="text-[0.75rem] text-[var(--ae-text-muted)]">{field.hint}</p>
                </div>
              )
            })}
          </div>
        </AdminPanelBody>
      </AdminPanel>

      <AdminPanel>
        <AdminPanelHeader
          icon={Code}
          title="Custom CSS"
          description="Sanitized stylesheet injected immediately after saving"
        />
        <AdminPanelBody>
          <TextAreaField
            id="customCss"
            aria-label="Custom CSS"
            value={branding.customCss}
            onChange={(e) => handleChange('customCss', e.target.value)}
            placeholder={`/* Custom CSS styles */\n.my-custom-class {\n  color: var(--ae-accent);\n}`}
            rows={8}
            className="min-h-[180px] font-mono text-[0.8125rem]"
          />
        </AdminPanelBody>
      </AdminPanel>
    </div>
  )
}
