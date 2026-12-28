'use client'

import { useRef, useState } from 'react'
import { ActionButton, Divider, Field, Tag } from '@/ui'
import { Check, Camera, Globe, Loader2, X, Upload } from 'lucide-react'
import { LanguageSwitcher } from '@/components/language-switcher'
import { useT } from '@/lib/i18n'
import { getAssetUrl } from '@/lib/utils'

interface User {
  id: string
  username: string
  email: string
  role: string
  avatarUrl?: string | null
}

export interface ProfileTabProps {
  user: User | null
  profile: { username: string; email: string }
  setProfile: (profile: { username: string; email: string }) => void
  profileLoading: boolean
  avatarUploading: boolean
  onProfileSave: () => Promise<void>
  onAvatarUpload: (e: React.ChangeEvent<HTMLInputElement>) => Promise<void>
  onAvatarDelete: () => Promise<void>
}

export function ProfileTab({
  user,
  profile,
  setProfile,
  profileLoading,
  avatarUploading,
  onProfileSave,
  onAvatarUpload,
  onAvatarDelete,
}: ProfileTabProps) {
  const t = useT()
  const avatarInputRef = useRef<HTMLInputElement>(null)
  const [avatarError, setAvatarError] = useState(false)

  const avatarSrc = user?.avatarUrl && !avatarError ? getAssetUrl(user.avatarUrl) : null

  return (
    <section
      aria-label={t('account.profile.title')}
      className="overflow-hidden rounded-[var(--ae-radius-md)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)]"
    >
      <div className="border-b border-[var(--ae-border-subtle)] px-5 py-3.5">
        <h2 className="text-[0.9375rem] font-medium text-[var(--ae-text-primary)]">
          {t('account.profile.title')}
        </h2>
        <p className="mt-0.5 text-[0.75rem] text-[var(--ae-text-muted)]">
          {t('account.profile.description')}
        </p>
      </div>

      <div className="space-y-5 p-5">
        {/* Avatar Section */}
        <div className="flex flex-wrap items-start gap-4">
          <div className="group relative">
            <div className="flex h-16 w-16 items-center justify-center overflow-hidden rounded-full border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-elevated)] text-[1.125rem] font-medium text-[var(--ae-text-primary)]">
              {avatarSrc ? (
                // eslint-disable-next-line @next/next/no-img-element
                <img
                  src={avatarSrc}
                  alt={user?.username || 'Avatar'}
                  className="h-full w-full object-cover"
                  onError={() => setAvatarError(true)}
                />
              ) : (
                <span aria-hidden="true">{user?.username?.[0]?.toUpperCase() || 'U'}</span>
              )}
            </div>

            <button
              type="button"
              aria-label={t('account.profile.uploadAvatar')}
              className="absolute inset-0 flex cursor-pointer items-center justify-center rounded-full bg-[var(--ae-action-primary-bg)]/70 text-[var(--ae-action-primary-fg)] opacity-0 transition-[opacity] duration-[var(--ae-duration-fast)] ease-[var(--ae-ease)] group-hover:opacity-100 focus-visible:opacity-100"
              onClick={() => avatarInputRef.current?.click()}
              disabled={avatarUploading}
            >
              {avatarUploading ? (
                <Loader2 size={16} strokeWidth={1.5} className="animate-spin" aria-hidden="true" />
              ) : (
                <Camera size={16} strokeWidth={1.5} aria-hidden="true" />
              )}
            </button>

            <input
              ref={avatarInputRef}
              type="file"
              accept="image/jpeg,image/png,image/gif,image/webp"
              className="hidden"
              onChange={(e) => {
                setAvatarError(false)
                void onAvatarUpload(e)
              }}
              disabled={avatarUploading}
            />
          </div>

          <div className="min-w-0 flex-1 space-y-2.5">
            <div className="flex flex-wrap items-center gap-2">
              <p className="text-[0.9375rem] font-medium text-[var(--ae-text-primary)]">
                {user?.username}
              </p>
              {user?.role ? (
                <Tag tone="neutral" className="capitalize">
                  {user.role}
                </Tag>
              ) : null}
            </div>

            <div className="flex flex-wrap items-center gap-2">
              <ActionButton
                variant="secondary"
                size="sm"
                loading={avatarUploading}
                leadingIcon={<Upload size={14} strokeWidth={1.5} />}
                onClick={() => avatarInputRef.current?.click()}
              >
                {t('account.profile.uploadPhoto')}
              </ActionButton>
              {user?.avatarUrl ? (
                <ActionButton
                  variant="danger-outline"
                  size="sm"
                  disabled={avatarUploading}
                  leadingIcon={<X size={14} strokeWidth={1.5} />}
                  onClick={() => void onAvatarDelete()}
                >
                  {t('common.remove')}
                </ActionButton>
              ) : null}
            </div>

            <p className="text-[0.75rem] text-[var(--ae-text-muted)]">
              {t('account.profile.imageHint')}
            </p>
          </div>
        </div>

        <Divider />

        <div className="grid max-w-xl gap-4">
          <Field
            id="username"
            label={t('account.profile.username')}
            value={profile.username}
            disabled
            hint={t('account.profile.usernameHint')}
          />

          <Field
            id="email"
            label={t('account.profile.email')}
            type="email"
            value={profile.email}
            onChange={(e) => setProfile({ ...profile, email: e.target.value })}
            placeholder="name@example.com"
          />

          <div className="space-y-1.5">
            <div className="flex items-center gap-1.5 text-[0.75rem] text-[var(--ae-text-muted)]">
              <Globe size={13} strokeWidth={1.5} aria-hidden="true" />
              <span>{t('nav.language')}</span>
            </div>
            <LanguageSwitcher variant="select" id="account-profile-language" />
          </div>
        </div>
      </div>

      <div className="flex items-center justify-end border-t border-[var(--ae-border-subtle)] bg-[var(--ae-bg-recessed)]/40 px-5 py-3">
        <ActionButton
          variant="primary"
          loading={profileLoading}
          leadingIcon={<Check size={15} strokeWidth={1.5} />}
          onClick={() => void onProfileSave()}
        >
          {profileLoading ? t('common.saving') : t('common.saveChanges')}
        </ActionButton>
      </div>
    </section>
  )
}
