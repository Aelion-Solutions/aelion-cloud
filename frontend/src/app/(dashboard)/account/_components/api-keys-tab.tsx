'use client'

import { useState } from 'react'
import { formatDate } from '@/lib/format-date'
import {
  ActionButton,
  ConfirmModal,
  EmptyView,
  Field,
  SkeletonBlock,
  Tag,
} from '@/ui'
import { PermissionChecklist, type PermissionCategory } from '@/components/permission-checklist'
import { Copy, Key, Trash2 } from 'lucide-react'

export interface ApiKey {
  id: string
  name: string
  keyPrefix: string
  permissions: string[]
  expiresAt: string | null
  lastUsedAt: string | null
  createdAt: string
}

interface ApiKeysTabProps {
  apiKeys: ApiKey[]
  apiKeysLoading: boolean
  permissionCategories: PermissionCategory[]
  permissionCategoriesLoading: boolean
  selectedPermissions: string[]
  setSelectedPermissions: (permissions: string[]) => void
  newKeyName: string
  setNewKeyName: (value: string) => void
  newKeyExpiry: string
  setNewKeyExpiry: (value: string) => void
  newlyCreatedKey: string | null
  setNewlyCreatedKey: (value: string | null) => void
  creatingKey: boolean
  canRead?: boolean
  canCreate?: boolean
  canDelete?: boolean
  onCreateApiKey: () => void
  onDeleteApiKey: (keyId: string) => void
  copyToClipboard: (text: string) => void
}

export function ApiKeysTab({
  apiKeys,
  apiKeysLoading,
  permissionCategories,
  permissionCategoriesLoading,
  selectedPermissions,
  setSelectedPermissions,
  newKeyName,
  setNewKeyName,
  newKeyExpiry,
  setNewKeyExpiry,
  newlyCreatedKey,
  setNewlyCreatedKey,
  creatingKey,
  canRead = true,
  canCreate = true,
  canDelete = true,
  onCreateApiKey,
  onDeleteApiKey,
  copyToClipboard,
}: ApiKeysTabProps) {
  const [keyToDelete, setKeyToDelete] = useState<ApiKey | null>(null)

  if (!canRead) {
    return (
      <EmptyView
        icon={Key}
        title="API keys unavailable"
        description="You do not have permission to view or manage personal API keys"
      />
    )
  }

  return (
    <div className="space-y-4">
      {canCreate ? (
      <section
        aria-label="Create API key"
        className="overflow-hidden rounded-[var(--ae-radius-md)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)]"
      >
        <div className="border-b border-[var(--ae-border-subtle)] px-5 py-3.5">
          <h2 className="text-[0.9375rem] font-medium text-[var(--ae-text-primary)]">
            Create API key
          </h2>
          <p className="mt-0.5 text-[0.75rem] text-[var(--ae-text-muted)]">
            Generate a scoped key for programmatic control plane access
          </p>
        </div>

        <div className="space-y-4 p-5">
          {newlyCreatedKey ? (
            <div className="space-y-2.5 rounded-[var(--ae-radius-sm)] border border-[var(--ae-status-live)] bg-[var(--ae-status-live-soft)] p-4 text-[var(--ae-status-live-soft-fg)]">
              <p className="text-[0.875rem] font-medium">
                API key created — copy it now because it will not be shown again
              </p>
              <div className="flex items-center gap-2">
                <code className="flex-1 break-all rounded-[var(--ae-radius-xs)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)] px-3 py-2 font-mono text-[0.8125rem] text-[var(--ae-text-primary)]">
                  {newlyCreatedKey}
                </code>
                <ActionButton
                  variant="secondary"
                  size="icon"
                  aria-label="Copy API key"
                  onClick={() => copyToClipboard(newlyCreatedKey)}
                >
                  <Copy size={15} strokeWidth={1.5} aria-hidden="true" />
                </ActionButton>
              </div>
              <ActionButton
                variant="ghost"
                size="sm"
                onClick={() => setNewlyCreatedKey(null)}
              >
                Dismiss
              </ActionButton>
            </div>
          ) : null}

          <div className="grid gap-4 sm:grid-cols-2">
            <Field
              id="keyName"
              label="Key name"
              value={newKeyName}
              onChange={(e) => setNewKeyName(e.target.value)}
              placeholder="CI deploy token"
            />
            <Field
              id="keyExpiry"
              label="Expiration (optional)"
              type="date"
              value={newKeyExpiry}
              onChange={(e) => setNewKeyExpiry(e.target.value)}
            />
          </div>

          <div className="space-y-2">
            <p className="text-[0.8125rem] font-medium text-[var(--ae-text-primary)]">
              Permissions
            </p>
            {permissionCategoriesLoading ? (
              <div className="space-y-2 rounded-[var(--ae-radius-sm)] border border-dashed border-[var(--ae-border-subtle)] p-4">
                <SkeletonBlock className="h-5 w-48" />
                <SkeletonBlock className="h-9 w-full" />
              </div>
            ) : (
              <PermissionChecklist
                categories={permissionCategories}
                selectedPermissions={selectedPermissions}
                onChange={setSelectedPermissions}
                disabled={creatingKey}
              />
            )}
            <p className="text-[0.75rem] text-[var(--ae-text-muted)]">
              API keys only receive the permissions selected here
            </p>
          </div>
        </div>

        <div className="flex items-center justify-end border-t border-[var(--ae-border-subtle)] bg-[var(--ae-bg-recessed)]/40 px-5 py-3">
          <ActionButton
            variant="primary"
            loading={creatingKey}
            disabled={creatingKey || permissionCategoriesLoading}
            leadingIcon={<Key size={15} strokeWidth={1.5} />}
            onClick={onCreateApiKey}
          >
            {creatingKey ? 'Creating' : 'Create API key'}
          </ActionButton>
        </div>
      </section>
      ) : null}

      <section
        aria-label="Your API keys"
        className="overflow-hidden rounded-[var(--ae-radius-md)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)]"
      >
        <div className="border-b border-[var(--ae-border-subtle)] px-5 py-3.5">
          <h2 className="text-[0.9375rem] font-medium text-[var(--ae-text-primary)]">
            Your API keys
          </h2>
          <p className="mt-0.5 text-[0.75rem] text-[var(--ae-text-muted)]">
            Manage active personal API keys
          </p>
        </div>

        <div className="divide-y divide-[var(--ae-border-subtle)]">
          {apiKeysLoading ? (
            <div className="space-y-2.5 p-5">
              <SkeletonBlock className="h-16 w-full" />
              <SkeletonBlock className="h-16 w-full" />
            </div>
          ) : apiKeys.length === 0 ? (
            <div className="p-5">
              <EmptyView
                icon={Key}
                title="No API keys yet"
                description="Create an API key above for programmatic access"
                className="border-0 bg-transparent py-6"
              />
            </div>
          ) : (
            apiKeys.map((key) => {
              const displayedPermissions = key.permissions.slice(0, 4)
              const remainingPermissions = Math.max(0, key.permissions.length - displayedPermissions.length)

              return (
                <div
                  key={key.id}
                  className="flex items-start justify-between gap-4 px-5 py-4 transition-[background-color] duration-[var(--ae-duration-fast)] ease-[var(--ae-ease)] hover:bg-[var(--ae-bg-hover)]"
                >
                  <div className="flex min-w-0 items-start gap-3.5">
                    <span className="mt-0.5 inline-flex h-9 w-9 shrink-0 items-center justify-center rounded-[var(--ae-radius-sm)] bg-[var(--ae-bg-elevated)] text-[var(--ae-text-secondary)]">
                      <Key size={16} strokeWidth={1.5} aria-hidden="true" />
                    </span>
                    <div className="min-w-0 space-y-1.5">
                      <div className="flex flex-wrap items-center gap-2">
                        <p className="text-[0.875rem] font-medium text-[var(--ae-text-primary)]">
                          {key.name}
                        </p>
                        <code className="rounded-[var(--ae-radius-xs)] bg-[var(--ae-bg-recessed)] px-1.5 py-0.5 font-mono text-[0.75rem] text-[var(--ae-text-secondary)]">
                          {key.keyPrefix}
                        </code>
                      </div>

                      <div className="flex flex-wrap gap-1.5">
                        {displayedPermissions.length > 0 ? (
                          <>
                            {displayedPermissions.map((permission) => (
                              <Tag key={permission} tone="mono">
                                {permission}
                              </Tag>
                            ))}
                            {remainingPermissions > 0 ? (
                              <Tag tone="neutral">+{remainingPermissions} more</Tag>
                            ) : null}
                          </>
                        ) : (
                          <Tag tone="neutral">No permissions</Tag>
                        )}
                      </div>

                      <p className="font-mono text-[0.75rem] tabular-nums text-[var(--ae-text-muted)]">
                        Created {formatDate(key.createdAt)}
                        {key.expiresAt ? ` · Expires ${formatDate(key.expiresAt)}` : ''}
                      </p>
                    </div>
                  </div>

                  {canDelete ? (
                    <ActionButton
                      variant="ghost"
                      size="icon"
                      aria-label={`Delete API key ${key.name}`}
                      onClick={() => setKeyToDelete(key)}
                      className="shrink-0 text-[var(--ae-status-fault)] hover:bg-[var(--ae-status-fault-soft)] hover:text-[var(--ae-status-fault)]"
                    >
                      <Trash2 size={15} strokeWidth={1.5} aria-hidden="true" />
                    </ActionButton>
                  ) : null}
                </div>
              )
            })
          )}
        </div>
      </section>

      <ConfirmModal
        open={!!keyToDelete}
        onOpenChange={(open) => !open && setKeyToDelete(null)}
        title="Delete API key"
        description={`Delete "${keyToDelete?.name ?? ''}"? Any applications using this key will lose access immediately.`}
        confirmLabel="Delete"
        onConfirm={() => {
          if (!keyToDelete) return
          const id = keyToDelete.id
          setKeyToDelete(null)
          onDeleteApiKey(id)
        }}
      />
    </div>
  )
}
