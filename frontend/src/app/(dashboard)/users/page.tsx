'use client'

import { useMemo, useState } from 'react'
import { useQuery } from '@tanstack/react-query'
import * as DropdownMenuPrimitive from '@radix-ui/react-dropdown-menu'
import { timestampDate, type Timestamp } from '@bufbuild/protobuf/wkt'
import type { ApiResponse, User } from '@aelion/shared'
import { api, getApiErrorMessage } from '@/lib/api'
import { formatDate, formatDateTime } from '@/lib/format-date'
import { formatError } from '@/lib/format-error'
import { getAssetUrl } from '@/lib/utils'
import { getUserRoleColor, getUserRoleName, getUserRoleSlug } from '@/lib/user-role'
import {
  ActionButton,
  Divider,
  EmptyView,
  Field,
  KeyValueRow,
  LedgerTable,
  PageBand,
  SelectField,
  SkeletonBlock,
  SplitDetail,
  Tag,
  type LedgerColumn,
  type TagTone,
} from '@/ui'
import {
  Plus,
  Users,
  MoreVertical,
  Shield,
  AlertTriangle,
  Search,
  User as UserIcon,
  Edit2,
  Trash2,
  X,
  ShieldX,
} from 'lucide-react'
import { CreateUserDialog } from '@/components/dialogs/create-user-dialog'
import { EditUserDialog } from '@/components/dialogs/edit-user-dialog'
import { DeleteUserDialog } from '@/components/dialogs/delete-user-dialog'
import { RefreshButton } from '@/components/refresh-button'
import { usePermission } from '@/hooks/use-permission'

const MENU_ITEM_CLASS =
  'relative flex cursor-pointer select-none items-center gap-2 rounded-[var(--ae-radius-sm)] px-2.5 py-1.5 text-[0.8125rem] text-[var(--ae-text-primary)] outline-none transition-[background-color] duration-[var(--ae-duration-fast)] ease-[var(--ae-ease)] data-[highlighted]:bg-[var(--ae-bg-elevated)] data-[disabled]:pointer-events-none data-[disabled]:opacity-45'

const MENU_DANGER_CLASS =
  'relative flex cursor-pointer select-none items-center gap-2 rounded-[var(--ae-radius-sm)] px-2.5 py-1.5 text-[0.8125rem] text-[var(--ae-status-fault)] outline-none transition-[background-color] duration-[var(--ae-duration-fast)] ease-[var(--ae-ease)] data-[highlighted]:bg-[var(--ae-status-fault-soft)] data-[disabled]:pointer-events-none data-[disabled]:opacity-45'

const FALLBACK_ROLE_COLORS: Record<string, string> = {
  admin: '#C22930',
  developer: '#945600',
  operator: '#945600',
  viewer: '#157347',
}

function getRelativeLuminance(hex: string): number | null {
  const match = /^#([0-9a-f]{6})$/i.exec(hex.trim())
  if (!match) return null
  const value = Number.parseInt(match[1], 16)
  const channels = [(value >> 16) & 255, (value >> 8) & 255, value & 255].map((channel) => {
    const srgb = channel / 255
    return srgb <= 0.03928 ? srgb / 12.92 : ((srgb + 0.055) / 1.055) ** 2.4
  })
  return 0.2126 * channels[0] + 0.7152 * channels[1] + 0.0722 * channels[2]
}

function getRolePresentation(user: User): {
  tone: TagTone
  avatarBg: string
  avatarFg: string
} {
  const slug = getUserRoleSlug(user).toLowerCase()
  const rawColor = getUserRoleColor(user) || FALLBACK_ROLE_COLORS[slug] || '#575D6C'
  const normalized = rawColor.toLowerCase()
  const luminance = getRelativeLuminance(normalized)
  const avatarFg = luminance != null && luminance > 0.45 ? '#14161B' : '#FFFFFF'

  let tone: TagTone = 'neutral'
  if (slug === 'admin' || normalized === '#ef4444') {
    tone = 'fault'
  } else if (
    slug === 'operator' ||
    slug === 'developer' ||
    normalized === '#eab308' ||
    normalized === '#f97316'
  ) {
    tone = 'warn'
  } else if (slug === 'viewer' || normalized === '#22c55e') {
    tone = 'live'
  } else {
    tone = 'neutral'
  }

  return {
    tone,
    avatarBg: rawColor,
    avatarFg,
  }
}

function normalizeDate(value: string | Date | Timestamp | null | undefined): string | null | undefined {
  if (value == null) return value
  if (value instanceof Date) {
    return value.toISOString()
  }
  if (typeof value === 'object' && 'seconds' in value) {
    return timestampDate(value as Timestamp).toISOString()
  }
  return value
}

function formatUserDate(value: string | Date | Timestamp | null | undefined): string {
  const iso = normalizeDate(value)
  if (!iso) return 'Never'
  return formatDate(iso)
}

function formatUserDateTime(value: string | Date | Timestamp | null | undefined): string {
  const iso = normalizeDate(value)
  if (!iso) return 'Never'
  return formatDateTime(iso)
}

function getInitials(user: User): string {
  if (user.firstName && user.lastName) {
    return `${user.firstName[0]}${user.lastName[0]}`.toUpperCase()
  }
  if (user.firstName) {
    return user.firstName.substring(0, 2).toUpperCase()
  }
  return user.username.substring(0, 2).toUpperCase()
}

function getDisplayName(user: User): string {
  if (user.firstName && user.lastName) {
    return `${user.firstName} ${user.lastName}`
  }
  if (user.firstName) {
    return user.firstName
  }
  return user.username
}

function UserAvatar({
  user,
  size = 'md',
}: {
  user: User
  size?: 'md' | 'lg'
}) {
  const [imgFailed, setImgFailed] = useState(false)
  const presentation = getRolePresentation(user)
  const dimClass = size === 'lg' ? 'h-16 w-16 text-[1.125rem]' : 'h-9 w-9 text-[0.75rem]'

  return (
    <span
      className={`inline-flex shrink-0 items-center justify-center overflow-hidden rounded-full border border-[var(--ae-border-subtle)] font-medium ${dimClass}`}
      style={{ backgroundColor: presentation.avatarBg, color: presentation.avatarFg }}
    >
      {user.avatarUrl && !imgFailed ? (
        // eslint-disable-next-line @next/next/no-img-element
        <img
          src={getAssetUrl(user.avatarUrl)}
          alt={getDisplayName(user)}
          className="h-full w-full object-cover"
          onError={() => setImgFailed(true)}
        />
      ) : (
        <span aria-hidden="true">{getInitials(user)}</span>
      )}
    </span>
  )
}

export default function UsersPage() {
  const [createOpen, setCreateOpen] = useState(false)
  const [editUser, setEditUser] = useState<User | null>(null)
  const [deleteUser, setDeleteUser] = useState<User | null>(null)
  const [selectedUser, setSelectedUser] = useState<User | null>(null)
  const [searchQuery, setSearchQuery] = useState('')
  const [roleFilter, setRoleFilter] = useState('all')

  const { hasAccess, isLoading: permissionLoading, checkPermission } = usePermission({
    requiredPermission: 'users.read',
    redirectOnFail: false,
  })

  const canCreate = checkPermission('users.create')
  const canUpdate = checkPermission('users.update')
  const canDelete = checkPermission('users.delete')

  const { data: users, isLoading, isError, error, refetch, isFetching } = useQuery({
    queryKey: ['users'],
    queryFn: async () => {
      const response = await api.get<ApiResponse<User[]>>('/api/users')
      return response.data.data || []
    },
    enabled: hasAccess,
    retry: 1,
  })

  const userList = useMemo(() => users ?? [], [users])

  const roleOptions = useMemo(() => {
    const roleMap = new Map<string, { name: string; count: number }>()
    for (const user of userList) {
      const slug = getUserRoleSlug(user).toLowerCase() || 'unknown'
      const name = getUserRoleName(user)
      const existing = roleMap.get(slug)
      if (existing) {
        existing.count += 1
      } else {
        roleMap.set(slug, { name, count: 1 })
      }
    }
    const entries = Array.from(roleMap.entries()).sort((a, b) =>
      a[1].name.localeCompare(b[1].name),
    )
    return [
      { value: 'all', label: `All roles (${entries.length})` },
      ...entries.map(([slug, info]) => ({
        value: slug,
        label: `${info.name.charAt(0).toUpperCase()}${info.name.slice(1)} (${info.count})`,
      })),
    ]
  }, [userList])

  const filteredUsers = useMemo(() => {
    const query = searchQuery.trim().toLowerCase()
    return userList.filter((user) => {
      if (roleFilter !== 'all') {
        const slug = getUserRoleSlug(user).toLowerCase() || 'unknown'
        if (slug !== roleFilter) return false
      }
      if (!query) return true
      return (
        user.username.toLowerCase().includes(query) ||
        user.email.toLowerCase().includes(query) ||
        (user.firstName?.toLowerCase() || '').includes(query) ||
        (user.lastName?.toLowerCase() || '').includes(query) ||
        getUserRoleName(user).toLowerCase().includes(query)
      )
    })
  }, [userList, searchQuery, roleFilter])

  const hasActiveFilters = searchQuery.trim().length > 0 || roleFilter !== 'all'

  const columns = useMemo<LedgerColumn<User>[]>(
    () => [
      {
        id: 'user',
        header: 'User',
        render: (user) => (
          <div className="flex min-w-0 items-center gap-3">
            <UserAvatar user={user} size="md" />
            <div className="min-w-0">
              <p className="truncate font-medium text-[var(--ae-text-primary)]">
                {getDisplayName(user)}
              </p>
              <p className="truncate text-[0.75rem] text-[var(--ae-text-muted)]">
                @{user.username}
              </p>
            </div>
          </div>
        ),
      },
      {
        id: 'role',
        header: 'Role',
        render: (user) => {
          const presentation = getRolePresentation(user)
          return (
            <Tag tone={presentation.tone} className="capitalize">
              <Shield size={12} strokeWidth={1.5} aria-hidden="true" />
              <span>{getUserRoleName(user)}</span>
            </Tag>
          )
        },
      },
      {
        id: 'status',
        header: 'Status',
        render: (user) => (
          <span
            className={
              user.isActive
                ? 'text-[0.8125rem] font-medium text-[var(--ae-text-primary)]'
                : 'text-[0.8125rem] text-[var(--ae-text-muted)]'
            }
          >
            {user.isActive ? 'Active' : 'Inactive'}
          </span>
        ),
      },
      {
        id: 'lastLogin',
        header: 'Last login',
        numeric: true,
        render: (user) => (
          <span className="text-[var(--ae-text-secondary)]">{formatUserDate(user.lastLogin)}</span>
        ),
      },
      {
        id: 'actions',
        header: 'Actions',
        align: 'right',
        className: 'w-14',
        render: (user) => (
          <DropdownMenuPrimitive.Root>
            <DropdownMenuPrimitive.Trigger asChild>
              <ActionButton
                variant="ghost"
                size="icon"
                aria-label={`Actions for ${user.username}`}
                className="h-8 w-8"
                onClick={(e) => e.stopPropagation()}
              >
                <MoreVertical size={15} strokeWidth={1.5} aria-hidden="true" />
              </ActionButton>
            </DropdownMenuPrimitive.Trigger>
            <DropdownMenuPrimitive.Portal>
              <DropdownMenuPrimitive.Content
                align="end"
                sideOffset={4}
                className="z-50 min-w-[152px] rounded-[var(--ae-radius-md)] border border-[var(--ae-border-control)] bg-[var(--ae-bg-overlay)] p-1 text-[var(--ae-text-primary)] shadow-lg outline-none"
              >
                <DropdownMenuPrimitive.Item
                  className={MENU_ITEM_CLASS}
                  disabled={!canUpdate}
                  onSelect={() => setEditUser(user)}
                >
                  <Edit2 size={14} strokeWidth={1.5} className="text-[var(--ae-text-secondary)]" aria-hidden="true" />
                  <span>Edit</span>
                </DropdownMenuPrimitive.Item>
                <DropdownMenuPrimitive.Separator className="my-1 h-px bg-[var(--ae-border-subtle)]" />
                <DropdownMenuPrimitive.Item
                  className={MENU_DANGER_CLASS}
                  disabled={!canDelete}
                  onSelect={() => setDeleteUser(user)}
                >
                  <Trash2 size={14} strokeWidth={1.5} aria-hidden="true" />
                  <span>Delete</span>
                </DropdownMenuPrimitive.Item>
              </DropdownMenuPrimitive.Content>
            </DropdownMenuPrimitive.Portal>
          </DropdownMenuPrimitive.Root>
        ),
      },
    ],
    [canUpdate, canDelete],
  )

  if (permissionLoading) {
    return (
      <div className="space-y-4">
        <div className="flex items-center justify-between gap-4 pb-2">
          <div className="flex items-center gap-2.5">
            <SkeletonBlock className="h-7 w-24" />
            <SkeletonBlock className="h-5 w-16" />
          </div>
          <SkeletonBlock className="h-9 w-28" />
        </div>
        <div className="space-y-2 rounded-[var(--ae-radius-md)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)] p-4">
          {Array.from({ length: 5 }).map((_, idx) => (
            <SkeletonBlock key={idx} className="h-12 w-full" />
          ))}
        </div>
      </div>
    )
  }

  if (!hasAccess) {
    return (
      <div className="space-y-4">
        <PageBand title="Users" className="pb-0" />
        <EmptyView
          icon={ShieldX}
          title="Access denied"
          description="Only administrators can manage user accounts"
        />
      </div>
    )
  }

  const primaryPane = (
    <div className="space-y-3">
      <div className="flex flex-col gap-2 sm:flex-row sm:flex-wrap sm:items-center">
        <Field
          wrapperClassName="w-full sm:max-w-xs sm:flex-1"
          leadingAdornment={<Search size={15} strokeWidth={1.5} aria-hidden="true" />}
          placeholder="Filter users"
          aria-label="Filter users"
          value={searchQuery}
          onChange={(e) => setSearchQuery(e.target.value)}
        />
        <SelectField
          aria-label="Filter by role"
          className="w-full sm:w-[172px]"
          value={roleFilter}
          onValueChange={setRoleFilter}
          options={roleOptions}
          placeholder={`All roles (${Math.max(0, roleOptions.length - 1)})`}
        />
        {hasActiveFilters ? (
          <ActionButton
            variant="ghost"
            size="sm"
            onClick={() => {
              setSearchQuery('')
              setRoleFilter('all')
            }}
          >
            Clear filters
          </ActionButton>
        ) : null}
      </div>

      {isLoading ? (
        <div className="space-y-2 rounded-[var(--ae-radius-md)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)] p-4">
          {Array.from({ length: 5 }).map((_, idx) => (
            <SkeletonBlock key={idx} className="h-12 w-full" />
          ))}
        </div>
      ) : isError ? (
        <EmptyView
          icon={AlertTriangle}
          title="Failed to load users"
          description={formatError(
            getApiErrorMessage(error, 'Unable to connect to the server'),
            'Unable to connect to the server',
          )}
          action={
            <ActionButton variant="secondary" onClick={() => void refetch()}>
              Try again
            </ActionButton>
          }
        />
      ) : userList.length === 0 ? (
        <EmptyView
          icon={Users}
          title="No users found"
          action={
            <ActionButton
              variant="primary"
              leadingIcon={<Plus size={15} strokeWidth={1.5} />}
              onClick={() => setCreateOpen(true)}
              disabled={!canCreate}
            >
              Add your first user
            </ActionButton>
          }
        />
      ) : filteredUsers.length === 0 ? (
        <EmptyView icon={Search} title="No users match your search" />
      ) : (
        <LedgerTable
          caption="User accounts"
          rows={filteredUsers}
          columns={columns}
          getRowKey={(user) => user.id}
          getRowStatus={(user) => (user.isActive ? 'live' : 'muted')}
          selectedRowKey={selectedUser?.id ?? null}
          onRowClick={(user) => setSelectedUser(user)}
        />
      )}
    </div>
  )

  const secondaryPane = (
    <aside
      aria-label="User details"
      className="sticky top-6 overflow-hidden rounded-[var(--ae-radius-md)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)]"
    >
      {selectedUser ? (
        <>
          <div className="flex items-center justify-between border-b border-[var(--ae-border-subtle)] px-4 py-3">
            <h2 className="text-[0.875rem] font-medium text-[var(--ae-text-primary)]">
              User details
            </h2>
            <ActionButton
              variant="ghost"
              size="icon"
              aria-label="Close user details"
              className="h-8 w-8"
              onClick={() => setSelectedUser(null)}
            >
              <X size={15} strokeWidth={1.5} aria-hidden="true" />
            </ActionButton>
          </div>

          <div className="space-y-4 p-4">
            <div className="flex flex-col items-center text-center">
              <UserAvatar user={selectedUser} size="lg" />
              <h3 className="mt-3 text-[1rem] font-medium text-[var(--ae-text-primary)]">
                {getDisplayName(selectedUser)}
              </h3>
              <p className="text-[0.8125rem] text-[var(--ae-text-muted)]">
                @{selectedUser.username}
              </p>
              <div className="mt-3 flex items-center gap-2">
                <Tag tone={getRolePresentation(selectedUser).tone} className="capitalize">
                  <Shield size={12} strokeWidth={1.5} aria-hidden="true" />
                  <span>{getUserRoleName(selectedUser)}</span>
                </Tag>
                <Tag tone={selectedUser.isActive ? 'live' : 'neutral'}>
                  {selectedUser.isActive ? 'Active' : 'Inactive'}
                </Tag>
              </div>
            </div>

            <Divider />

            <div>
              <KeyValueRow label="Email" value={selectedUser.email} />
              {(selectedUser.firstName || selectedUser.lastName) ? (
                <KeyValueRow
                  label="Full name"
                  value={[selectedUser.firstName, selectedUser.lastName].filter(Boolean).join(' ')}
                />
              ) : null}
              <KeyValueRow
                label="Last login"
                value={formatUserDateTime(selectedUser.lastLogin)}
                mono
              />
              <KeyValueRow
                label="Created"
                value={formatUserDateTime(selectedUser.createdAt)}
                mono
              />
            </div>

            <Divider />

            <div className="flex flex-col gap-2">
              <ActionButton
                variant="secondary"
                className="w-full justify-start"
                leadingIcon={<Edit2 size={14} strokeWidth={1.5} />}
                onClick={() => setEditUser(selectedUser)}
                disabled={!canUpdate}
              >
                Edit user
              </ActionButton>
              <ActionButton
                variant="danger-outline"
                className="w-full justify-start"
                leadingIcon={<Trash2 size={14} strokeWidth={1.5} />}
                onClick={() => setDeleteUser(selectedUser)}
                disabled={!canDelete}
              >
                Delete user
              </ActionButton>
            </div>
          </div>
        </>
      ) : (
        <div className="p-4">
          <EmptyView
            icon={UserIcon}
            title="Select a user to view details"
            className="border-0 bg-transparent px-2 py-8"
          />
        </div>
      )}
    </aside>
  )

  return (
    <div className="space-y-4">
      <PageBand
        title="Users"
        className="pb-0"
        meta={
          <Tag tone="mono">
            {userList.length} {userList.length === 1 ? 'user' : 'users'}
          </Tag>
        }
        actions={
          <>
            <RefreshButton
              iconOnly
              label="Refresh"
              onRefresh={() => refetch()}
              isRefreshing={isFetching}
            />
            <ActionButton
              variant="primary"
              leadingIcon={<Plus size={15} strokeWidth={1.5} />}
              onClick={() => setCreateOpen(true)}
              disabled={!canCreate}
            >
              Add user
            </ActionButton>
          </>
        }
      />

      <SplitDetail ratio="8/4" primary={primaryPane} secondary={secondaryPane} />

      <CreateUserDialog open={createOpen} onOpenChange={setCreateOpen} />
      {editUser ? (
        <EditUserDialog
          user={editUser}
          open={!!editUser}
          onOpenChange={(open: boolean) => !open && setEditUser(null)}
        />
      ) : null}
      {deleteUser ? (
        <DeleteUserDialog
          user={deleteUser}
          open={!!deleteUser}
          onOpenChange={(open: boolean) => !open && setDeleteUser(null)}
        />
      ) : null}
    </div>
  )
}
