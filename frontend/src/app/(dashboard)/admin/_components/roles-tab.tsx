'use client'

import { useEffect, useState } from 'react'
import { useQuery, useMutation, useQueryClient } from '@tanstack/react-query'
import type { ApiResponse, Role, User } from '@aelion/shared'
import {
  Shield,
  ShieldCheck,
  Users,
  Server,
  Layers,
  Network,
  FileText,
  Settings,
  Plus,
  Edit2,
  Trash2,
  Save,
  RotateCcw,
  Crown,
  Lock,
  Key,
  ScrollText,
  UserPlus,
  Search,
  Check,
  ChevronDown,
  Loader2,
  type LucideIcon,
} from 'lucide-react'
import { toast } from 'sonner'
import { api } from '@/lib/api'
import { cn } from '@/lib/utils'
import { getUserRoleName } from '@/lib/user-role'
import {
  ActionButton,
  CheckboxControl,
  ConfirmModal,
  EmptyView,
  Field,
  InlineNotice,
  Sightline,
  SkeletonBlock,
  SplitDetail,
  Tag,
  VantageModal,
} from '@/ui'
import { AdminPanel, AdminPanelBody, AdminPanelHeader, formatAdminError } from './admin-surface'

interface RolesTabProps {
  enabled: boolean
}

const categoryIcons: Record<string, LucideIcon> = {
  Server,
  Layers,
  Network,
  FileText,
  Users,
  Key,
  ScrollText,
  Settings,
  Shield,
}

interface PermissionCategory {
  slug: string
  name: string
  description: string
  icon: string
  sortOrder: number
  permissions: {
    key: string
    label: string
    description: string
  }[]
}

const colorOptions = [
  { value: '#ef4444', label: 'Red' },
  { value: '#f97316', label: 'Orange' },
  { value: '#eab308', label: 'Yellow' },
  { value: '#22c55e', label: 'Green' },
  { value: '#14b8a6', label: 'Teal' },
  { value: '#3b82f6', label: 'Blue' },
  { value: '#8b5cf6', label: 'Purple' },
  { value: '#ec4899', label: 'Pink' },
  { value: '#6b7280', label: 'Gray' },
]

export function RolesTab({ enabled }: RolesTabProps) {
  const queryClient = useQueryClient()
  const [selectedRole, setSelectedRole] = useState<Role | null>(null)
  const [editedPermissions, setEditedPermissions] = useState<string[]>([])
  const [hasChanges, setHasChanges] = useState(false)
  const [expandedCategories, setExpandedCategories] = useState<string[]>([])

  const [dialogOpen, setDialogOpen] = useState(false)
  const [dialogMode, setDialogMode] = useState<'create' | 'edit'>('create')
  const [formData, setFormData] = useState({
    name: '',
    description: '',
    color: '#6b7280',
    hierarchy: 50,
  })

  const [deleteDialogOpen, setDeleteDialogOpen] = useState(false)
  const [roleToDelete, setRoleToDelete] = useState<Role | null>(null)

  const [assignUsersDialogOpen, setAssignUsersDialogOpen] = useState(false)
  const [roleForAssignment, setRoleForAssignment] = useState<Role | null>(null)
  const [selectedUserIds, setSelectedUserIds] = useState<string[]>([])
  const [userSearchQuery, setUserSearchQuery] = useState('')
  const [pendingDiscardRole, setPendingDiscardRole] = useState<Role | null>(null)

  const { data: permissionCategories = [], isLoading: categoriesLoading } = useQuery<PermissionCategory[]>({
    queryKey: ['permission-categories'],
    queryFn: async () => {
      const response = await api.get('/api/roles/permission-categories')
      return response.data.data
    },
    enabled,
    staleTime: Infinity,
  })

  useEffect(() => {
    if (permissionCategories.length > 0 && expandedCategories.length === 0) {
      setExpandedCategories(permissionCategories.map((c) => c.slug))
    }
  }, [permissionCategories, expandedCategories.length])

  const { data: roles, isLoading: rolesLoading } = useQuery<Role[]>({
    queryKey: ['roles'],
    queryFn: async () => {
      const response = await api.get('/api/roles')
      return response.data.data
    },
    enabled,
  })

  const isLoading = categoriesLoading || rolesLoading

  const updateRoleMutation = useMutation({
    mutationFn: async ({ id, permissions }: { id: string; permissions: string[] }) => {
      const response = await api.put(`/api/roles/${id}`, { permissions })
      return response.data
    },
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ['roles'] })
      toast.success('Role permissions updated')
      setHasChanges(false)
    },
    onError: () => {
      toast.error('Failed to update role permissions')
    },
  })

  const createRoleMutation = useMutation({
    mutationFn: async (data: {
      name: string
      description?: string
      color: string
      hierarchy: number
      permissions: string[]
    }) => {
      const response = await api.post('/api/roles', data)
      return response.data
    },
    onSuccess: (data) => {
      void queryClient.invalidateQueries({ queryKey: ['roles'] })
      toast.success('Role created successfully')
      setDialogOpen(false)
      setSelectedRole(data.data)
      setEditedPermissions(data.data.permissions)
    },
    onError: (error: unknown) => {
      toast.error(formatAdminError(error, 'Failed to create role'))
    },
  })

  const deleteRoleMutation = useMutation({
    mutationFn: async (id: string) => {
      const response = await api.delete(`/api/roles/${id}`)
      return response.data
    },
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ['roles'] })
      toast.success('Role deleted successfully')
      setDeleteDialogOpen(false)
      setRoleToDelete(null)
      if (selectedRole?.id === roleToDelete?.id) {
        setSelectedRole(null)
        setEditedPermissions([])
      }
    },
    onError: (error: unknown) => {
      toast.error(formatAdminError(error, 'Failed to delete role'))
    },
  })

  const { data: allUsers, isLoading: usersLoading } = useQuery<User[]>({
    queryKey: ['users'],
    queryFn: async () => {
      const response = await api.get<ApiResponse<User[]>>('/api/users')
      return response.data.data || []
    },
    enabled: assignUsersDialogOpen,
  })

  const { data: roleUsers } = useQuery<User[]>({
    queryKey: ['role-users', roleForAssignment?.id],
    queryFn: async () => {
      if (!roleForAssignment) return []
      const response = await api.get<ApiResponse<User[]>>(`/api/roles/${roleForAssignment.id}/users`)
      return response.data.data || []
    },
    enabled: !!roleForAssignment && assignUsersDialogOpen,
  })

  const assignUsersMutation = useMutation({
    mutationFn: async ({ roleId, userIds }: { roleId: string; userIds: string[] }) => {
      const response = await api.put(`/api/roles/${roleId}/users`, { userIds })
      return response.data
    },
    onSuccess: (data) => {
      void queryClient.invalidateQueries({ queryKey: ['roles'] })
      void queryClient.invalidateQueries({ queryKey: ['role-users'] })
      void queryClient.invalidateQueries({ queryKey: ['users'] })
      toast.success(data.message || 'Users assigned successfully')
      setAssignUsersDialogOpen(false)
      setRoleForAssignment(null)
      setSelectedUserIds([])
    },
    onError: (error: unknown) => {
      toast.error(formatAdminError(error, 'Failed to assign users'))
    },
  })

  const applySelectedRole = (role: Role) => {
    setSelectedRole(role)
    setEditedPermissions([...role.permissions])
    setHasChanges(false)
  }

  const handleSelectRole = (role: Role) => {
    if (selectedRole?.id === role.id) return
    if (hasChanges) {
      setPendingDiscardRole(role)
      return
    }
    applySelectedRole(role)
  }

  const handleTogglePermission = (permissionId: string) => {
    if (!selectedRole || selectedRole.slug === 'admin') return

    setEditedPermissions((prev) =>
      prev.includes(permissionId)
        ? prev.filter((p) => p !== permissionId)
        : [...prev, permissionId],
    )
    setHasChanges(true)
  }

  const handleToggleCategory = (categorySlug: string) => {
    if (!selectedRole || selectedRole.slug === 'admin') return

    const category = permissionCategories.find((c) => c.slug === categorySlug)
    if (!category) return

    const categoryPerms = category.permissions.map((p) => p.key)
    const allChecked = categoryPerms.every((p) => editedPermissions.includes(p))

    setEditedPermissions((prev) =>
      allChecked
        ? prev.filter((p) => !categoryPerms.includes(p))
        : [...new Set([...prev, ...categoryPerms])],
    )
    setHasChanges(true)
  }

  const toggleCategoryExpand = (slug: string) => {
    setExpandedCategories((prev) =>
      prev.includes(slug) ? prev.filter((item) => item !== slug) : [...prev, slug],
    )
  }

  const handleSaveChanges = () => {
    if (!selectedRole) return
    updateRoleMutation.mutate({ id: selectedRole.id, permissions: editedPermissions })
  }

  const handleResetChanges = () => {
    if (!selectedRole) return
    setEditedPermissions([...selectedRole.permissions])
    setHasChanges(false)
  }

  const handleOpenCreateDialog = () => {
    setDialogMode('create')
    setFormData({ name: '', description: '', color: '#6b7280', hierarchy: 50 })
    setDialogOpen(true)
  }

  const handleOpenEditDialog = (role: Role) => {
    setDialogMode('edit')
    setFormData({
      name: role.name,
      description: role.description || '',
      color: role.color,
      hierarchy: role.hierarchy,
    })
    setDialogOpen(true)
  }

  const handleSubmitDialog = () => {
    if (dialogMode === 'create') {
      createRoleMutation.mutate({
        ...formData,
        permissions: [],
      })
    } else if (selectedRole) {
      api
        .put(`/api/roles/${selectedRole.id}`, {
          name: formData.name,
          description: formData.description,
          color: formData.color,
          hierarchy: formData.hierarchy,
        })
        .then(() => {
          void queryClient.invalidateQueries({ queryKey: ['roles'] })
          toast.success('Role updated successfully')
          setDialogOpen(false)
        })
        .catch((error: { response?: { data?: { error?: { message?: string } } } }) => {
          const serverMsg = error?.response?.data?.error?.message
          toast.error(
            serverMsg
              ? formatAdminError(new Error(serverMsg), serverMsg)
              : formatAdminError(error, 'Failed to update role'),
          )
        })
    }
  }

  const handleOpenDeleteDialog = (role: Role) => {
    setRoleToDelete(role)
    setDeleteDialogOpen(true)
  }

  const handleOpenAssignUsersDialog = (role: Role) => {
    setRoleForAssignment(role)
    setSelectedUserIds([])
    setUserSearchQuery('')
    setAssignUsersDialogOpen(true)
  }

  const handleToggleUserSelection = (userId: string) => {
    setSelectedUserIds((prev) =>
      prev.includes(userId) ? prev.filter((id) => id !== userId) : [...prev, userId],
    )
  }

  const handleSubmitUserAssignments = () => {
    if (!roleForAssignment || selectedUserIds.length === 0) return
    assignUsersMutation.mutate({
      roleId: roleForAssignment.id,
      userIds: selectedUserIds,
    })
  }

  const availableUsers =
    allUsers?.filter((user) => {
      if (roleUsers?.some((roleUser) => roleUser.id === user.id)) return false
      if (userSearchQuery) {
        const query = userSearchQuery.toLowerCase()
        return (
          user.username.toLowerCase().includes(query) ||
          user.email.toLowerCase().includes(query) ||
          (user.firstName?.toLowerCase() || '').includes(query) ||
          (user.lastName?.toLowerCase() || '').includes(query)
        )
      }
      return true
    }) || []

  if (!enabled) return null

  if (isLoading) {
    return (
      <div className="space-y-4">
        <h2 className="sr-only">Role Management</h2>
        <SplitDetail
          ratio="sidebar"
          primary={
            <AdminPanel>
              <AdminPanelHeader
                title={<SkeletonBlock className="h-4 w-16" />}
                actions={<SkeletonBlock className="h-8 w-20" />}
              />
              <AdminPanelBody className="space-y-2">
                {Array.from({ length: 4 }).map((_, i) => (
                  <SkeletonBlock key={i} className="h-12 w-full" />
                ))}
              </AdminPanelBody>
            </AdminPanel>
          }
          secondary={
            <AdminPanel>
              <AdminPanelHeader title={<SkeletonBlock className="h-4 w-32" />} />
              <AdminPanelBody className="space-y-3">
                {Array.from({ length: 5 }).map((_, i) => (
                  <SkeletonBlock key={i} className="h-10 w-full" />
                ))}
              </AdminPanelBody>
            </AdminPanel>
          }
        />
      </div>
    )
  }

  const hasAssignedUsers = (roleToDelete?.userCount ?? 0) > 0

  return (
    <div className="space-y-4">
      <h2 className="sr-only">Role Management</h2>

      <SplitDetail
        ratio="sidebar"
        primary={
          <AdminPanel>
            <AdminPanelHeader
              title="Roles"
              actions={
                <ActionButton
                  variant="primary"
                  size="sm"
                  leadingIcon={<Plus size={14} strokeWidth={1.5} />}
                  onClick={handleOpenCreateDialog}
                >
                  Create
                </ActionButton>
              }
            />
            <AdminPanelBody className="space-y-1 p-2">
              {roles?.map((role) => {
                const isSelected = selectedRole?.id === role.id
                return (
                  <div
                    key={role.id}
                    role="button"
                    tabIndex={0}
                    data-active={isSelected ? 'true' : undefined}
                    className={cn(
                      'ae-status-row relative flex items-center justify-between gap-2 rounded-[var(--ae-radius-sm)] border py-2 pl-4 pr-2 cursor-pointer',
                      'transition-[background-color,border-color] duration-[var(--ae-duration-fast)] ease-[var(--ae-ease)]',
                      isSelected
                        ? 'border-[var(--ae-border-control)] bg-[var(--ae-bg-elevated)]'
                        : 'border-transparent hover:bg-[var(--ae-bg-hover)]',
                    )}
                    onClick={() => handleSelectRole(role)}
                    onKeyDown={(e) => {
                      if (e.target === e.currentTarget && (e.key === 'Enter' || e.key === ' ')) {
                        e.preventDefault()
                        handleSelectRole(role)
                      }
                    }}
                  >
                    {isSelected ? <Sightline orientation="status-line" tone="accent" /> : null}
                    <div className="flex min-w-0 items-center gap-2.5">
                      <span
                        className="h-2.5 w-2.5 shrink-0 rounded-full"
                        style={{ backgroundColor: role.color }}
                        aria-hidden="true"
                      />
                      <div className="min-w-0">
                        <div className="flex items-center gap-1.5">
                          <span className="truncate text-[0.875rem] font-medium text-[var(--ae-text-primary)]">
                            {role.name}
                          </span>
                          {role.slug === 'admin' ? (
                            <Crown
                              size={13}
                              strokeWidth={1.5}
                              className="shrink-0 text-[var(--ae-status-warn)]"
                              aria-hidden="true"
                            />
                          ) : null}
                          {role.isSystem && role.slug !== 'admin' ? (
                            <Lock
                              size={12}
                              strokeWidth={1.5}
                              className="shrink-0 text-[var(--ae-text-muted)]"
                              aria-hidden="true"
                            />
                          ) : null}
                        </div>
                        <span className="font-mono text-[0.75rem] tabular-nums text-[var(--ae-text-muted)]">
                          {role.userCount || 0} users
                        </span>
                      </div>
                    </div>

                    <div className="flex shrink-0 items-center gap-0.5">
                      <ActionButton
                        variant="ghost"
                        size="icon"
                        className="h-7 w-7"
                        onClick={(e) => {
                          e.stopPropagation()
                          handleOpenAssignUsersDialog(role)
                        }}
                        title="Assign users to role"
                        aria-label={`Assign users to ${role.name}`}
                      >
                        <UserPlus size={14} strokeWidth={1.5} aria-hidden="true" />
                      </ActionButton>
                      {!role.isSystem ? (
                        <>
                          <ActionButton
                            variant="ghost"
                            size="icon"
                            className="h-7 w-7"
                            aria-label={`Edit ${role.name}`}
                            onClick={(e) => {
                              e.stopPropagation()
                              handleSelectRole(role)
                              handleOpenEditDialog(role)
                            }}
                          >
                            <Edit2 size={14} strokeWidth={1.5} aria-hidden="true" />
                          </ActionButton>
                          <ActionButton
                            variant="ghost"
                            size="icon"
                            className="h-7 w-7 hover:text-[var(--ae-status-fault)]"
                            aria-label={`Delete ${role.name}`}
                            onClick={(e) => {
                              e.stopPropagation()
                              handleOpenDeleteDialog(role)
                            }}
                          >
                            <Trash2 size={14} strokeWidth={1.5} aria-hidden="true" />
                          </ActionButton>
                        </>
                      ) : null}
                    </div>
                  </div>
                )
              })}
            </AdminPanelBody>
          </AdminPanel>
        }
        secondary={
          <AdminPanel>
            <AdminPanelHeader
              title={
                selectedRole ? (
                  <span className="inline-flex items-center gap-2">
                    <span
                      className="inline-block h-2.5 w-2.5 rounded-full"
                      style={{ backgroundColor: selectedRole.color }}
                      aria-hidden="true"
                    />
                    <span>{selectedRole.name} Permissions</span>
                  </span>
                ) : (
                  'Permissions'
                )
              }
              actions={
                selectedRole && hasChanges ? (
                  <>
                    <ActionButton
                      variant="outline"
                      size="sm"
                      leadingIcon={<RotateCcw size={14} strokeWidth={1.5} />}
                      onClick={handleResetChanges}
                    >
                      Reset
                    </ActionButton>
                    <ActionButton
                      variant="primary"
                      size="sm"
                      loading={updateRoleMutation.isPending}
                      leadingIcon={<Save size={14} strokeWidth={1.5} />}
                      onClick={handleSaveChanges}
                    >
                      Save
                    </ActionButton>
                  </>
                ) : undefined
              }
            />
            <AdminPanelBody>
              {!selectedRole ? (
                <EmptyView
                  icon={Shield}
                  title="Select a role"
                  description="Choose a role from the list to manage permissions"
                  className="border-0 py-8"
                />
              ) : selectedRole.slug === 'admin' ? (
                <EmptyView
                  icon={ShieldCheck}
                  title="Admin role"
                  description="Admin role has all permissions by default and cannot be modified for security reasons"
                  className="border-0 py-8"
                />
              ) : (
                <div className="divide-y divide-[var(--ae-border-subtle)] rounded-[var(--ae-radius-md)] border border-[var(--ae-border-subtle)]">
                  {permissionCategories.map((category) => {
                    const CategoryIcon = categoryIcons[category.icon] || Shield
                    const categoryPerms = category.permissions.map((p) => p.key)
                    const checkedCount = categoryPerms.filter((p) =>
                      editedPermissions.includes(p),
                    ).length
                    const allChecked = checkedCount === categoryPerms.length
                    const someChecked = checkedCount > 0 && !allChecked
                    const isOpen = expandedCategories.includes(category.slug)

                    return (
                      <div key={category.slug}>
                        <div className="flex items-center gap-3 px-4 py-3">
                          <CheckboxControl
                            aria-label={`Toggle all ${category.name} permissions`}
                            checked={allChecked ? true : someChecked ? 'indeterminate' : false}
                            onCheckedChange={() => handleToggleCategory(category.slug)}
                          />
                          <button
                            type="button"
                            aria-expanded={isOpen}
                            onClick={() => toggleCategoryExpand(category.slug)}
                            className="flex flex-1 items-center justify-between gap-3 text-left"
                          >
                            <div className="flex min-w-0 items-center gap-2.5">
                              <CategoryIcon
                                size={15}
                                strokeWidth={1.5}
                                className="shrink-0 text-[var(--ae-text-secondary)]"
                                aria-hidden="true"
                              />
                              <div className="min-w-0">
                                <span className="block text-[0.875rem] font-medium text-[var(--ae-text-primary)]">
                                  {category.name}
                                </span>
                                {category.description ? (
                                  <span className="block text-[0.75rem] text-[var(--ae-text-muted)]">
                                    {category.description}
                                  </span>
                                ) : null}
                              </div>
                            </div>
                            <div className="flex shrink-0 items-center gap-2">
                              <Tag tone="mono">
                                {checkedCount}/{categoryPerms.length}
                              </Tag>
                              <ChevronDown
                                size={15}
                                strokeWidth={1.5}
                                aria-hidden="true"
                                className={cn(
                                  'text-[var(--ae-text-muted)] transition-[transform] duration-[var(--ae-duration-fast)] ease-[var(--ae-ease)]',
                                  isOpen ? 'rotate-180' : undefined,
                                )}
                              />
                            </div>
                          </button>
                        </div>

                        {isOpen ? (
                          <div className="grid grid-cols-1 gap-2 border-t border-[var(--ae-border-subtle)] bg-[var(--ae-bg-recessed)]/40 px-4 py-3 sm:grid-cols-2">
                            {category.permissions.map((permission) => (
                              <div
                                key={permission.key}
                                className="flex items-start gap-2.5 rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)] p-2.5"
                              >
                                <div className="pt-0.5">
                                  <CheckboxControl
                                    id={permission.key}
                                    checked={editedPermissions.includes(permission.key)}
                                    onCheckedChange={() => handleTogglePermission(permission.key)}
                                  />
                                </div>
                                <div className="min-w-0">
                                  <label
                                    htmlFor={permission.key}
                                    className="cursor-pointer text-[0.8125rem] font-medium text-[var(--ae-text-primary)]"
                                  >
                                    {permission.label}
                                  </label>
                                  <p className="text-[0.75rem] text-[var(--ae-text-muted)]">
                                    {permission.description}
                                  </p>
                                </div>
                              </div>
                            ))}
                          </div>
                        ) : null}
                      </div>
                    )
                  })}
                </div>
              )}
            </AdminPanelBody>
          </AdminPanel>
        }
      />

      <VantageModal
        open={dialogOpen}
        onOpenChange={setDialogOpen}
        size="sm"
        title={dialogMode === 'create' ? 'Create New Role' : 'Edit Role'}
        description={
          dialogMode === 'create'
            ? 'Create a custom role with explicit permission grants'
            : 'Update role name, description, and hierarchy level'
        }
        footer={
          <>
            <ActionButton variant="outline" size="sm" onClick={() => setDialogOpen(false)}>
              Cancel
            </ActionButton>
            <ActionButton
              variant="primary"
              size="sm"
              loading={createRoleMutation.isPending}
              disabled={!formData.name.trim() || createRoleMutation.isPending}
              onClick={handleSubmitDialog}
            >
              {dialogMode === 'create' ? 'Create Role' : 'Save Changes'}
            </ActionButton>
          </>
        }
      >
        <div className="space-y-4">
          <Field
            id="role-name"
            label="Role Name"
            value={formData.name}
            onChange={(e) => setFormData({ ...formData, name: e.target.value })}
            placeholder="Moderator"
          />
          <Field
            id="role-description"
            label="Description"
            value={formData.description}
            onChange={(e) => setFormData({ ...formData, description: e.target.value })}
            placeholder="Brief description of this role"
          />
          <div className="space-y-1.5">
            <span className="text-[0.8125rem] font-medium text-[var(--ae-text-primary)]">
              Color
            </span>
            <div className="flex flex-wrap gap-2">
              {colorOptions.map((color) => {
                const selected = formData.color === color.value
                return (
                  <button
                    key={color.value}
                    type="button"
                    aria-pressed={selected}
                    className={cn(
                      'h-8 w-8 rounded-full border-2 transition-[border-color,opacity] duration-[var(--ae-duration-fast)] ease-[var(--ae-ease)]',
                      selected
                        ? 'border-[var(--ae-text-primary)] ring-2 ring-[var(--ae-accent)] ring-offset-2 ring-offset-[var(--ae-bg-overlay)]'
                        : 'border-transparent opacity-85 hover:opacity-100',
                    )}
                    style={{ backgroundColor: color.value }}
                    onClick={() => setFormData({ ...formData, color: color.value })}
                    title={color.label}
                  />
                )
              })}
            </div>
          </div>
          <div className="space-y-1.5">
            <label
              htmlFor="role-hierarchy"
              className="text-[0.8125rem] font-medium text-[var(--ae-text-primary)]"
            >
              Hierarchy Level ({formData.hierarchy})
            </label>
            <p className="text-[0.75rem] text-[var(--ae-text-muted)]">
              Higher values grant greater precedence; Admin is fixed at 1000
            </p>
            <input
              id="role-hierarchy"
              type="range"
              min={1}
              max={999}
              value={formData.hierarchy}
              onChange={(e) =>
                setFormData({ ...formData, hierarchy: Number.parseInt(e.target.value, 10) })
              }
              className="w-full accent-[var(--ae-accent)]"
            />
          </div>
        </div>
      </VantageModal>

      <ConfirmModal
        open={deleteDialogOpen}
        onOpenChange={setDeleteDialogOpen}
        title="Delete role"
        description={`Delete the role "${roleToDelete?.name ?? ''}"? This action cannot be undone.`}
        confirmLabel="Delete Role"
        destructive
        loading={deleteRoleMutation.isPending}
        disabled={hasAssignedUsers}
        onConfirm={() => {
          if (roleToDelete) {
            deleteRoleMutation.mutate(roleToDelete.id)
          }
        }}
      >
        {roleToDelete && hasAssignedUsers ? (
          <InlineNotice
            tone="fault"
            title={`This role has ${roleToDelete.userCount} users assigned`}
            description="Reassign those users to another role before deleting"
          />
        ) : null}
      </ConfirmModal>

      <VantageModal
        open={assignUsersDialogOpen}
        onOpenChange={setAssignUsersDialogOpen}
        size="sm"
        title={
          <span className="inline-flex items-center gap-2">
            <span
              className="h-3 w-3 rounded-full"
              style={{ backgroundColor: roleForAssignment?.color }}
              aria-hidden="true"
            />
            <span>Assign Users to {roleForAssignment?.name}</span>
          </span>
        }
        description="Select users to move from their current role to this role"
        footer={
          <>
            <ActionButton
              variant="outline"
              size="sm"
              onClick={() => setAssignUsersDialogOpen(false)}
            >
              Cancel
            </ActionButton>
            <ActionButton
              variant="primary"
              size="sm"
              loading={assignUsersMutation.isPending}
              disabled={selectedUserIds.length === 0 || assignUsersMutation.isPending}
              leadingIcon={<UserPlus size={14} strokeWidth={1.5} />}
              onClick={handleSubmitUserAssignments}
            >
              Assign {selectedUserIds.length > 0 ? `(${selectedUserIds.length})` : ''}
            </ActionButton>
          </>
        }
      >
        <div className="space-y-3">
          <Field
            leadingAdornment={<Search size={15} strokeWidth={1.5} aria-hidden="true" />}
            placeholder="Search users"
            value={userSearchQuery}
            onChange={(e) => setUserSearchQuery(e.target.value)}
          />

          <div className="max-h-64 space-y-1 overflow-y-auto rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-recessed)]/40 p-2">
            {usersLoading ? (
              <div className="flex items-center justify-center gap-2 py-8 text-[0.8125rem] text-[var(--ae-text-muted)]">
                <Loader2 size={15} strokeWidth={1.5} className="animate-spin" aria-hidden="true" />
                <span>Loading users</span>
              </div>
            ) : availableUsers.length === 0 ? (
              <div className="py-8 text-center text-[0.8125rem] text-[var(--ae-text-muted)]">
                {userSearchQuery
                  ? 'No users match your search'
                  : 'No users available to assign'}
              </div>
            ) : (
              availableUsers.map((user) => {
                const selected = selectedUserIds.includes(user.id)
                return (
                  <button
                    type="button"
                    key={user.id}
                    className={cn(
                      'flex w-full items-center gap-3 rounded-[var(--ae-radius-sm)] border p-2 text-left',
                      'transition-[background-color,border-color] duration-[var(--ae-duration-fast)] ease-[var(--ae-ease)]',
                      selected
                        ? 'border-[var(--ae-border-control)] bg-[var(--ae-bg-surface)]'
                        : 'border-transparent hover:bg-[var(--ae-bg-hover)]',
                    )}
                    onClick={() => handleToggleUserSelection(user.id)}
                  >
                    <span
                      className={cn(
                        'inline-flex h-4 w-4 shrink-0 items-center justify-center rounded-[var(--ae-radius-xs)] border',
                        selected
                          ? 'border-[var(--ae-action-primary-bg)] bg-[var(--ae-action-primary-bg)] text-[var(--ae-action-primary-fg)]'
                          : 'border-[var(--ae-border-control)] bg-[var(--ae-bg-elevated)]',
                      )}
                    >
                      {selected ? <Check size={12} strokeWidth={1.5} aria-hidden="true" /> : null}
                    </span>
                    <div className="min-w-0 flex-1">
                      <div className="truncate text-[0.875rem] font-medium text-[var(--ae-text-primary)]">
                        {user.firstName && user.lastName
                          ? `${user.firstName} ${user.lastName}`
                          : user.username}
                      </div>
                      <div className="truncate text-[0.75rem] text-[var(--ae-text-muted)]">
                        {user.email}
                        {getUserRoleName(user) !== 'Unknown Role' ? (
                          <span className="ml-2">· Current: {getUserRoleName(user)}</span>
                        ) : null}
                      </div>
                    </div>
                  </button>
                )
              })
            )}
          </div>

          {selectedUserIds.length > 0 ? (
            <p className="text-[0.8125rem] tabular-nums text-[var(--ae-text-secondary)]">
              {selectedUserIds.length} user{selectedUserIds.length !== 1 ? 's' : ''} selected
            </p>
          ) : null}
        </div>
      </VantageModal>

      <ConfirmModal
        open={!!pendingDiscardRole}
        onOpenChange={(open) => {
          if (!open) setPendingDiscardRole(null)
        }}
        title="Discard unsaved changes?"
        description="You have unsaved permission changes. Discard them and switch roles?"
        confirmLabel="Discard"
        destructive
        onConfirm={() => {
          if (!pendingDiscardRole) return
          applySelectedRole(pendingDiscardRole)
          setPendingDiscardRole(null)
        }}
      />
    </div>
  )
}
