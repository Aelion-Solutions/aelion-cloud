'use client'

import { useEffect, useMemo, useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { AlertCircle, CheckCircle2, Eye, Key, Plus, Search, Trash2, Users } from 'lucide-react'
import { toast } from 'sonner'
import { copyText } from '@/lib/clipboard'
import { PermissionChecklist, type PermissionCategory } from '@/components/permission-checklist'
import { api } from '@/lib/api'
import { formatDateTime, formatRelativeTime } from '@/lib/format-date'
import {
  ActionButton,
  ConfirmModal,
  EmptyView,
  Field,
  KeyValueRow,
  LedgerTable,
  SkeletonBlock,
  StatusMark,
  Tag,
  VantageModal,
  type LedgerColumn,
  type LedgerRowStatus,
  type StatusTone,
} from '@/ui'
import {
  AdminMetricRow,
  AdminPanel,
  AdminPanelBody,
  AdminPanelHeader,
  formatAdminError,
} from './admin-surface'

interface ApiKeyRecord {
  id: string
  name: string
  keyPrefix: string
  permissions: string[]
  userId: string
  user?: {
    id?: string
    username: string
    email: string
    role: string
    roleId?: string | null
  }
  createdAt: string
  lastUsedAt: string | null
  expiresAt: string | null
  isActive: boolean
}

interface CreatedAdminApiKey {
  id: string
  key: string
  name: string
  permissions: string[]
}

interface ApiKeyStats {
  total: number
  active: number
  expired: number
  neverUsed: number
}

interface ApiKeysManagerTabProps {
  enabled?: boolean
}

function getKeyStatusMeta(key: ApiKeyRecord): {
  label: string
  tone: StatusTone
  rowStatus: LedgerRowStatus
} {
  if (!key.isActive) return { label: 'Inactive', tone: 'neutral', rowStatus: 'muted' }
  if (key.expiresAt && new Date(key.expiresAt) <= new Date()) {
    return { label: 'Expired', tone: 'fault', rowStatus: 'fault' }
  }
  if (!key.lastUsedAt) return { label: 'Never Used', tone: 'warn', rowStatus: 'warn' }
  return { label: 'Active', tone: 'live', rowStatus: 'live' }
}

export function ApiKeysManagerTab({ enabled = true }: ApiKeysManagerTabProps) {
  const queryClient = useQueryClient()
  const [searchQuery, setSearchQuery] = useState('')
  const [selectedKey, setSelectedKey] = useState<ApiKeyRecord | null>(null)
  const [keyToDelete, setKeyToDelete] = useState<ApiKeyRecord | null>(null)
  const [createDialogOpen, setCreateDialogOpen] = useState(false)
  const [newKeyName, setNewKeyName] = useState('')
  const [newKeyExpiry, setNewKeyExpiry] = useState('')
  const [selectedPermissions, setSelectedPermissions] = useState<string[]>([])
  const [newlyCreatedKey, setNewlyCreatedKey] = useState<CreatedAdminApiKey | null>(null)

  const { data: apiKeys = [], isLoading } = useQuery<ApiKeyRecord[]>({
    queryKey: ['admin', 'api-keys'],
    queryFn: async () => {
      const { data } = await api.get('/api/users/api-keys')
      return data.data
    },
    refetchInterval: 10000,
    enabled,
  })

  const { data: permissionCategories = [], isLoading: permissionsLoading } = useQuery<PermissionCategory[]>({
    queryKey: ['api-key-permissions'],
    queryFn: async () => {
      const { data } = await api.get('/api/users/me/api-key-permissions')
      return data.data
    },
    enabled,
  })

  const allGrantablePermissions = useMemo(
    () => permissionCategories.flatMap((category) => category.permissions.map((permission) => permission.key)),
    [permissionCategories],
  )

  useEffect(() => {
    if (!createDialogOpen || selectedPermissions.length > 0 || allGrantablePermissions.length === 0) {
      return
    }
    setSelectedPermissions(allGrantablePermissions)
  }, [allGrantablePermissions, createDialogOpen, selectedPermissions.length])

  const stats: ApiKeyStats = {
    total: apiKeys.length,
    active: apiKeys.filter((key) => key.isActive && (!key.expiresAt || new Date(key.expiresAt) > new Date())).length,
    expired: apiKeys.filter((key) => key.expiresAt && new Date(key.expiresAt) <= new Date()).length,
    neverUsed: apiKeys.filter((key) => !key.lastUsedAt).length,
  }

  const deleteMutation = useMutation({
    mutationFn: async (keyId: string) => {
      await api.delete(`/api/users/api-keys/${keyId}`)
    },
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ['admin', 'api-keys'] })
      setKeyToDelete(null)
      toast.success('API key deleted successfully')
    },
    onError: (error: unknown) => {
      toast.error(formatAdminError(error, 'Failed to delete API key'))
    },
  })

  const createMutation = useMutation({
    mutationFn: async () => {
      const { data } = await api.post('/api/users/api-keys', {
        name: newKeyName,
        permissions: selectedPermissions,
        expiresAt: newKeyExpiry ? new Date(newKeyExpiry).toISOString() : null,
      })
      return data.data as CreatedAdminApiKey
    },
    onSuccess: (data) => {
      void queryClient.invalidateQueries({ queryKey: ['admin', 'api-keys'] })
      setNewlyCreatedKey(data)
      setCreateDialogOpen(false)
      setNewKeyName('')
      setNewKeyExpiry('')
      setSelectedPermissions(allGrantablePermissions)
      toast.success('Admin API key created successfully')
    },
    onError: (error: unknown) => {
      toast.error(formatAdminError(error, 'Failed to create admin API key'))
    },
  })

  const filteredKeys = useMemo(
    () =>
      apiKeys.filter((key) => {
        const query = searchQuery.toLowerCase()
        return (
          key.name.toLowerCase().includes(query) ||
          key.keyPrefix.toLowerCase().includes(query) ||
          key.user?.username.toLowerCase().includes(query) ||
          key.user?.email.toLowerCase().includes(query) ||
          key.permissions.some((permission) => permission.toLowerCase().includes(query))
        )
      }),
    [apiKeys, searchQuery],
  )

  const copyCreatedKey = async () => {
    if (!newlyCreatedKey) return
    if (await copyText(newlyCreatedKey.key)) {
      toast.success('Copied to clipboard')
    }
  }

  const columns = useMemo<LedgerColumn<ApiKeyRecord>[]>(
    () => [
      {
        id: 'name',
        header: 'Name',
        render: (key) => (
          <div className="min-w-0">
            <div className="truncate font-medium text-[var(--ae-text-primary)]">{key.name}</div>
            <code className="font-mono text-[0.75rem] text-[var(--ae-text-muted)]">
              {key.keyPrefix}
            </code>
          </div>
        ),
      },
      {
        id: 'user',
        header: 'Owner',
        render: (key) => (
          <div className="flex items-center gap-1.5 min-w-0">
            <Users size={14} strokeWidth={1.5} className="shrink-0 text-[var(--ae-text-muted)]" aria-hidden="true" />
            <div className="min-w-0">
              <div className="max-w-[140px] truncate font-medium text-[var(--ae-text-primary)]">
                {key.user?.username || 'Unknown'}
              </div>
              {key.user?.email ? (
                <div className="max-w-[160px] truncate text-[0.75rem] text-[var(--ae-text-muted)]">
                  {key.user.email}
                </div>
              ) : null}
            </div>
          </div>
        ),
      },
      {
        id: 'permissions',
        header: 'Permissions',
        render: (key) => (
          <div className="flex max-w-[190px] flex-wrap gap-1">
            {key.permissions.length > 0 ? (
              key.permissions.slice(0, 2).map((permission) => (
                <Tag key={permission} tone="mono">
                  {permission}
                </Tag>
              ))
            ) : (
              <Tag tone="neutral">None</Tag>
            )}
            {key.permissions.length > 2 ? (
              <Tag tone="neutral">+{key.permissions.length - 2}</Tag>
            ) : null}
          </div>
        ),
      },
      {
        id: 'status',
        header: 'Status',
        render: (key) => {
          const status = getKeyStatusMeta(key)
          if (status.tone === 'live') {
            return <Tag tone="live">{status.label}</Tag>
          }
          return <StatusMark tone={status.tone} variant="tag" label={status.label} />
        },
      },
      {
        id: 'last-used',
        header: 'Last used',
        numeric: true,
        render: (key) => (
          <span
            title={key.lastUsedAt ? formatDateTime(key.lastUsedAt) : undefined}
            className="text-[0.75rem] text-[var(--ae-text-muted)]"
          >
            {key.lastUsedAt ? formatRelativeTime(key.lastUsedAt) : 'Never'}
          </span>
        ),
      },
      {
        id: 'expires',
        header: 'Expires',
        numeric: true,
        className: 'hidden xl:table-cell',
        render: (key) => (
          <span
            title={key.expiresAt ? formatDateTime(key.expiresAt) : undefined}
            className="text-[0.75rem] text-[var(--ae-text-muted)]"
          >
            {key.expiresAt ? formatRelativeTime(key.expiresAt) : 'Never'}
          </span>
        ),
      },
      {
        id: 'actions',
        header: 'Actions',
        align: 'right',
        render: (key) => (
          <div className="inline-flex items-center justify-end gap-1">
            <ActionButton
              variant="ghost"
              size="icon"
              className="h-7 w-7"
              aria-label="View API key details"
              onClick={() => setSelectedKey(key)}
            >
              <Eye size={15} strokeWidth={1.5} aria-hidden="true" />
            </ActionButton>
            <ActionButton
              variant="ghost"
              size="icon"
              className="h-7 w-7 hover:text-[var(--ae-status-fault)]"
              aria-label="Delete API key"
              onClick={() => setKeyToDelete(key)}
              disabled={deleteMutation.isPending}
            >
              <Trash2 size={15} strokeWidth={1.5} aria-hidden="true" />
            </ActionButton>
          </div>
        ),
      },
    ],
    [deleteMutation.isPending],
  )

  if (isLoading) {
    return (
      <div className="space-y-4">
        <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-4">
          {Array.from({ length: 4 }).map((_, i) => (
            <SkeletonBlock key={i} className="h-[72px] w-full" radius="md" />
          ))}
        </div>
        <AdminPanel>
          <AdminPanelHeader title={<SkeletonBlock className="h-4 w-28" />} />
          <AdminPanelBody className="space-y-2">
            {Array.from({ length: 5 }).map((_, i) => (
              <SkeletonBlock key={i} className="h-10 w-full" />
            ))}
          </AdminPanelBody>
        </AdminPanel>
      </div>
    )
  }

  return (
    <div className="space-y-4">
      {newlyCreatedKey ? (
        <AdminPanel className="border-[var(--ae-status-live)]">
          <AdminPanelHeader
            title="Admin API key created"
            description="Copy this key now — it cannot be displayed again"
            badge={<Tag tone="live">Ready</Tag>}
          />
          <AdminPanelBody className="space-y-3">
            <code className="block break-all rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-console)] p-3 font-mono text-[0.8125rem] text-[var(--ae-console-text)]">
              {newlyCreatedKey.key}
            </code>
            <div className="flex flex-wrap gap-1.5">
              {newlyCreatedKey.permissions.length > 0 ? (
                newlyCreatedKey.permissions.map((permission) => (
                  <Tag key={permission} tone="mono">
                    {permission}
                  </Tag>
                ))
              ) : (
                <Tag tone="neutral">No permissions</Tag>
              )}
            </div>
            <div className="flex items-center gap-2">
              <ActionButton variant="outline" size="sm" onClick={() => void copyCreatedKey()}>
                Copy key
              </ActionButton>
              <ActionButton variant="ghost" size="sm" onClick={() => setNewlyCreatedKey(null)}>
                Dismiss
              </ActionButton>
            </div>
          </AdminPanelBody>
        </AdminPanel>
      ) : null}

      <AdminMetricRow
        items={[
          { key: 'total', label: 'Total keys', value: stats.total, icon: Key, tone: 'neutral' },
          { key: 'active', label: 'Active', value: stats.active, icon: CheckCircle2, tone: 'live' },
          { key: 'expired', label: 'Expired', value: stats.expired, icon: AlertCircle, tone: stats.expired > 0 ? 'fault' : 'neutral' },
          { key: 'never-used', label: 'Never Used', value: stats.neverUsed, icon: AlertCircle, tone: stats.neverUsed > 0 ? 'warn' : 'neutral' },
        ]}
      />

      <AdminPanel>
        <AdminPanelHeader
          icon={Key}
          title="API keys"
          description="Manage masked API key records across the control plane and issue admin-managed keys"
          actions={
            <ActionButton
              variant="primary"
              size="sm"
              leadingIcon={<Plus size={14} strokeWidth={1.5} />}
              onClick={() => setCreateDialogOpen(true)}
            >
              Create Admin Key
            </ActionButton>
          }
        />

        <div className="border-b border-[var(--ae-border-subtle)] bg-[var(--ae-bg-recessed)]/40 px-4 py-3">
          <Field
            wrapperClassName="max-w-md"
            leadingAdornment={<Search size={15} strokeWidth={1.5} aria-hidden="true" />}
            placeholder="Search by name, owner, prefix, or permission"
            value={searchQuery}
            onChange={(event) => setSearchQuery(event.target.value)}
          />
        </div>

        <AdminPanelBody className="p-0">
          <LedgerTable
            rows={filteredKeys}
            columns={columns}
            getRowKey={(key) => key.id}
            getRowStatus={(key) => getKeyStatusMeta(key).rowStatus}
            getRowDegradedLabel={(key) => {
              const s = getKeyStatusMeta(key)
              if (s.rowStatus === 'fault') return 'Expired'
              return undefined
            }}
            caption="API keys"
            className="rounded-none border-0"
            emptyState={
              <EmptyView
                icon={Key}
                title={
                  searchQuery
                    ? 'No API keys found matching your search'
                    : 'No API keys have been created yet'
                }
                className="rounded-none border-0 py-8"
              />
            }
          />
        </AdminPanelBody>
      </AdminPanel>

      <VantageModal
        open={!!selectedKey}
        onOpenChange={(open) => {
          if (!open) setSelectedKey(null)
        }}
        size="md"
        title="API Key Details"
        description="Masked metadata for this API key"
        footer={
          <ActionButton variant="outline" size="sm" onClick={() => setSelectedKey(null)}>
            Close
          </ActionButton>
        }
      >
        {selectedKey ? (
          <div className="space-y-4">
            <div className="rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-recessed)]/40 px-3">
              <KeyValueRow label="Name" value={selectedKey.name} />
              <KeyValueRow
                label="Owner"
                value={
                  selectedKey.user
                    ? `${selectedKey.user.username} (${selectedKey.user.email})`
                    : 'Unknown'
                }
              />
              <KeyValueRow label="Key prefix" value={selectedKey.keyPrefix} mono />
              <KeyValueRow
                label="Status"
                value={
                  <StatusMark
                    tone={getKeyStatusMeta(selectedKey).tone}
                    variant="tag"
                    label={getKeyStatusMeta(selectedKey).label}
                  />
                }
              />
              <KeyValueRow
                label="Created"
                value={formatDateTime(selectedKey.createdAt, { includeSeconds: true })}
                mono
              />
              <KeyValueRow
                label="Last used"
                value={
                  selectedKey.lastUsedAt
                    ? formatDateTime(selectedKey.lastUsedAt, { includeSeconds: true })
                    : 'Never'
                }
                mono
              />
              <KeyValueRow
                label="Expires"
                value={
                  selectedKey.expiresAt
                    ? formatDateTime(selectedKey.expiresAt, { includeSeconds: true })
                    : 'Never'
                }
                mono
              />
            </div>

            <div className="space-y-1.5">
              <p className="text-[0.8125rem] font-medium text-[var(--ae-text-secondary)]">
                Permissions
              </p>
              <div className="flex flex-wrap gap-1.5">
                {selectedKey.permissions.length > 0 ? (
                  selectedKey.permissions.map((permission) => (
                    <Tag key={permission} tone="mono">
                      {permission}
                    </Tag>
                  ))
                ) : (
                  <Tag tone="neutral">No permissions</Tag>
                )}
              </div>
            </div>
          </div>
        ) : null}
      </VantageModal>

      <VantageModal
        open={createDialogOpen}
        onOpenChange={setCreateDialogOpen}
        size="lg"
        title="Create Admin API Key"
        description="Issue a new API key with an explicit permission set"
        footer={
          <>
            <ActionButton variant="outline" size="sm" onClick={() => setCreateDialogOpen(false)}>
              Cancel
            </ActionButton>
            <ActionButton
              variant="primary"
              size="sm"
              loading={createMutation.isPending}
              disabled={!newKeyName.trim() || createMutation.isPending || permissionsLoading}
              onClick={() => createMutation.mutate()}
            >
              {createMutation.isPending ? 'Creating' : 'Create key'}
            </ActionButton>
          </>
        }
      >
        <div className="space-y-4">
          <div className="grid gap-4 sm:grid-cols-2">
            <Field
              id="admin-key-name"
              label="Key Name"
              value={newKeyName}
              onChange={(event) => setNewKeyName(event.target.value)}
              placeholder="Admin automation"
            />
            <Field
              id="admin-key-expiry"
              label="Expiration (optional)"
              type="date"
              value={newKeyExpiry}
              onChange={(event) => setNewKeyExpiry(event.target.value)}
            />
          </div>
          <div className="space-y-2">
            <span className="text-[0.8125rem] font-medium text-[var(--ae-text-primary)]">
              Permissions
            </span>
            {permissionsLoading ? (
              <SkeletonBlock className="h-24 w-full" radius="md" />
            ) : (
              <PermissionChecklist
                categories={permissionCategories}
                selectedPermissions={selectedPermissions}
                onChange={setSelectedPermissions}
                disabled={createMutation.isPending}
              />
            )}
          </div>
        </div>
      </VantageModal>

      <ConfirmModal
        open={!!keyToDelete}
        onOpenChange={(open) => {
          if (!open) setKeyToDelete(null)
        }}
        title="Delete API Key"
        description={`Delete the API key "${keyToDelete?.name ?? ''}" belonging to ${keyToDelete?.user?.username ?? 'this user'}? Access for any application using this key is revoked immediately.`}
        confirmLabel="Delete"
        destructive
        loading={deleteMutation.isPending}
        onConfirm={() => {
          if (keyToDelete) {
            deleteMutation.mutate(keyToDelete.id)
          }
        }}
      />
    </div>
  )
}
