'use client'

import { useState } from 'react'
import { useQuery, useMutation, useQueryClient } from '@tanstack/react-query'
import type { ApiResponse, Role, User } from '@aelion/shared'
import { api, getApiErrorMessage } from '@/lib/api'
import { PanelShell, PanelToolbar, PanelBody, PanelEmpty } from '@/components/shell'
import { Button } from '@/components/ui/button'
import { Badge } from '@/components/ui/badge'
import { Checkbox } from '@/components/ui/checkbox'
import { Label } from '@/components/ui/label'
import { Input } from '@/components/ui/input'
import { Alert, AlertDescription } from '@/components/ui/alert'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import {
  Accordion,
  AccordionContent,
  AccordionItem,
  AccordionTrigger,
} from '@/components/ui/accordion'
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
  Loader2,
  type LucideIcon,
} from 'lucide-react'
import { cn } from '@/lib/utils'
import { getUserRoleName } from '@/lib/user-role'
import { toast } from 'sonner'
import { Skeleton } from '@/components/ui/skeleton'
import { ConfirmDialog } from '@/components/dialogs/confirm-dialog'

interface RolesTabProps {
  enabled: boolean
}

// Icon mapping for permission categories (icons are stored as strings in DB)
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
    staleTime: Infinity, // Permissions are static, no need to refetch
  })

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
    mutationFn: async (data: { name: string; description?: string; color: string; hierarchy: number; permissions: string[] }) => {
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
      toast.error(getApiErrorMessage(error, 'Failed to create role'))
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
      toast.error(getApiErrorMessage(error, 'Failed to delete role'))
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
      toast.error(getApiErrorMessage(error, 'Failed to assign users'))
    },
  })

  const applySelectedRole = (role: Role) => {
    setSelectedRole(role)
    setEditedPermissions([...role.permissions])
    setHasChanges(false)
  }

  const handleSelectRole = (role: Role) => {
    if (hasChanges) {
      setPendingDiscardRole(role)
      return
    }
    applySelectedRole(role)
  }

  const handleTogglePermission = (permissionId: string) => {
    if (!selectedRole || selectedRole.slug === 'admin') return
    
    setEditedPermissions((prev) => {
      const newPerms = prev.includes(permissionId)
        ? prev.filter((p) => p !== permissionId)
        : [...prev, permissionId]
      return newPerms
    })
    setHasChanges(true)
  }

  const handleToggleCategory = (categorySlug: string) => {
    if (!selectedRole || selectedRole.slug === 'admin') return
    
    const category = permissionCategories.find((c) => c.slug === categorySlug)
    if (!category) return
    
    const categoryPerms = category.permissions.map((p) => p.key)
    const allChecked = categoryPerms.every((p) => editedPermissions.includes(p))
    
    setEditedPermissions((prev) => {
      if (allChecked) {
        return prev.filter((p) => !categoryPerms.includes(p))
      } else {
        return [...new Set([...prev, ...categoryPerms])]
      }
    })
    setHasChanges(true)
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

  // Open edit dialog (for role metadata, not permissions)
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
        permissions: [], // Start with no permissions
      })
    } else if (selectedRole) {
      api.put(`/api/roles/${selectedRole.id}`, {
        name: formData.name,
        description: formData.description,
        color: formData.color,
        hierarchy: formData.hierarchy,
      }).then(() => {
        void queryClient.invalidateQueries({ queryKey: ['roles'] })
        toast.success('Role updated successfully')
        setDialogOpen(false)
      }).catch((error) => {
        toast.error(error.response?.data?.error?.message || 'Failed to update role')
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
      prev.includes(userId)
        ? prev.filter((id) => id !== userId)
        : [...prev, userId]
    )
  }

  const handleSubmitUserAssignments = () => {
    if (!roleForAssignment || selectedUserIds.length === 0) return
    assignUsersMutation.mutate({
      roleId: roleForAssignment.id,
      userIds: selectedUserIds,
    })
  }

  const availableUsers = allUsers?.filter((user) => {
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
      <div className="space-y-3">
        <h2 className="sr-only">Role Management</h2>
        <div className="grid grid-cols-1 lg:grid-cols-3 gap-3">
          <PanelShell className="lg:col-span-1">
            <PanelToolbar>
              <Skeleton className="h-4 w-16" />
              <Skeleton className="h-8 w-24" />
            </PanelToolbar>
            <PanelBody className="space-y-2">
              {Array.from({ length: 4 }).map((_, i) => (
                <Skeleton key={i} className="h-12 w-full" />
              ))}
            </PanelBody>
          </PanelShell>
          <PanelShell className="lg:col-span-2">
            <PanelToolbar>
              <Skeleton className="h-4 w-32" />
            </PanelToolbar>
            <PanelBody className="space-y-3">
              {Array.from({ length: 5 }).map((_, i) => (
                <Skeleton key={i} className="h-10 w-full" />
              ))}
            </PanelBody>
          </PanelShell>
        </div>
      </div>
    )
  }

  return (
    <div className="space-y-3">
      <h2 className="sr-only">Role Management</h2>

      <div className="grid grid-cols-1 lg:grid-cols-3 gap-3">
        <PanelShell className="lg:col-span-1">
          <PanelToolbar>
            <p className="text-sm font-medium">Roles</p>
            <Button size="sm" onClick={handleOpenCreateDialog}>
              <Plus className="h-4 w-4 mr-1.5" />
              Create
            </Button>
          </PanelToolbar>
          <PanelBody className="space-y-1.5">
            {roles?.map((role) => (
              <div
                key={role.id}
                role="button"
                tabIndex={0}
                className={cn(
                  'flex items-center justify-between py-2 px-2 rounded-lg border cursor-pointer transition-colors',
                  selectedRole?.id === role.id
                    ? 'border-primary bg-primary/5'
                    : 'border-transparent hover:bg-muted/50'
                )}
                onClick={() => handleSelectRole(role)}
                onKeyDown={(e) => {
                  if (e.target === e.currentTarget && (e.key === 'Enter' || e.key === ' ')) {
                    e.preventDefault()
                    handleSelectRole(role)
                  }
                }}
              >
                <div className="flex items-center gap-2.5 min-w-0">
                  <div
                    className="w-2.5 h-2.5 rounded-full shrink-0"
                    style={{ backgroundColor: role.color }}
                  />
                  <div className="min-w-0">
                    <div className="flex items-center gap-1.5">
                      <span className="text-sm font-medium truncate">{role.name}</span>
                      {role.slug === 'admin' && (
                        <Crown className="h-3.5 w-3.5 text-warning shrink-0" />
                      )}
                      {role.isSystem && role.slug !== 'admin' && (
                        <Lock className="h-3 w-3 text-muted-foreground shrink-0" />
                      )}
                    </div>
                    <span className="text-xs text-muted-foreground">
                      {role.userCount || 0} users
                    </span>
                  </div>
                </div>
                <div className="flex gap-0.5 shrink-0">
                  <Button
                    variant="ghost"
                    size="icon"
                    className="h-7 w-7"
                    onClick={(e) => {
                      e.stopPropagation()
                      handleOpenAssignUsersDialog(role)
                    }}
                    title="Assign users to role"
                  >
                    <UserPlus className="h-3.5 w-3.5" />
                  </Button>
                  {!role.isSystem && (
                    <>
                      <Button
                        variant="ghost"
                        size="icon"
                        className="h-7 w-7"
                        onClick={(e) => {
                          e.stopPropagation()
                          handleSelectRole(role)
                          handleOpenEditDialog(role)
                        }}
                      >
                        <Edit2 className="h-3.5 w-3.5" />
                      </Button>
                      <Button
                        variant="ghost"
                        size="icon"
                        className="h-7 w-7 text-destructive"
                        onClick={(e) => {
                          e.stopPropagation()
                          handleOpenDeleteDialog(role)
                        }}
                      >
                        <Trash2 className="h-3.5 w-3.5" />
                      </Button>
                    </>
                  )}
                </div>
              </div>
            ))}
          </PanelBody>
        </PanelShell>

        <PanelShell className="lg:col-span-2">
          <PanelToolbar>
            <div className="flex flex-1 items-center justify-between gap-3">
              <p className="text-sm font-medium">
                {selectedRole ? (
                  <span className="flex items-center gap-2">
                    <span
                      className="inline-block w-2.5 h-2.5 rounded-full"
                      style={{ backgroundColor: selectedRole.color }}
                    />
                    {selectedRole.name} Permissions
                  </span>
                ) : (
                  'Permissions'
                )}
              </p>
              {selectedRole && hasChanges && (
                <div className="flex gap-2">
                  <Button variant="outline" size="sm" onClick={handleResetChanges}>
                    <RotateCcw className="h-4 w-4 mr-1" />
                    Reset
                  </Button>
                  <Button
                    size="sm"
                    onClick={handleSaveChanges}
                    disabled={updateRoleMutation.isPending}
                  >
                    {updateRoleMutation.isPending ? (
                      <Loader2 className="h-4 w-4 mr-1 animate-spin" />
                    ) : (
                      <Save className="h-4 w-4 mr-1" />
                    )}
                    Save
                  </Button>
                </div>
              )}
            </div>
          </PanelToolbar>
          <PanelBody>
            {!selectedRole ? (
              <PanelEmpty
                icon={Shield}
                title="Select a role"
                description="Choose a role from the list to manage permissions"
              />
            ) : selectedRole.slug === 'admin' ? (
              <PanelEmpty
                icon={ShieldCheck}
                title="Admin role"
                description="Admin role has all permissions by default and cannot be modified for security reasons."
              />
            ) : (
              <Accordion type="multiple" defaultValue={permissionCategories.map((c) => c.slug)}>
                {permissionCategories.map((category) => {
                  const CategoryIcon = categoryIcons[category.icon] || Shield
                  const categoryPerms = category.permissions.map((p) => p.key)
                  const checkedCount = categoryPerms.filter((p) =>
                    editedPermissions.includes(p)
                  ).length
                  const allChecked = checkedCount === categoryPerms.length
                  const someChecked = checkedCount > 0 && !allChecked

                  return (
                    <AccordionItem key={category.slug} value={category.slug}>
                      <div className="flex items-center gap-3 py-4">
                        <Checkbox
                          checked={allChecked ? true : someChecked ? 'indeterminate' : false}
                          onCheckedChange={() => handleToggleCategory(category.slug)}
                        />
                        <AccordionTrigger className="hover:no-underline flex-1 py-0">
                          <div className="flex items-center gap-3">
                            <CategoryIcon className="h-4 w-4" />
                            <div className="flex flex-col items-start">
                              <span>{category.name}</span>
                              {category.description && (
                                <span className="text-xs text-muted-foreground font-normal">
                                  {category.description}
                                </span>
                              )}
                            </div>
                            <Badge variant="secondary" className="ml-auto">
                              {checkedCount}/{categoryPerms.length}
                            </Badge>
                          </div>
                        </AccordionTrigger>
                      </div>
                      <AccordionContent>
                        <div className="grid grid-cols-1 sm:grid-cols-2 gap-3 pt-2 pl-8">
                          {category.permissions.map((permission) => (
                            <div
                              key={permission.key}
                              className="flex items-start gap-2 p-2 rounded hover:bg-muted/50"
                            >
                              <Checkbox
                                id={permission.key}
                                checked={editedPermissions.includes(permission.key)}
                                onCheckedChange={() => handleTogglePermission(permission.key)}
                              />
                              <div className="grid gap-0.5">
                                <Label
                                  htmlFor={permission.key}
                                  className="font-medium cursor-pointer"
                                >
                                  {permission.label}
                                </Label>
                                <span className="text-xs text-muted-foreground">
                                  {permission.description}
                                </span>
                              </div>
                            </div>
                          ))}
                        </div>
                      </AccordionContent>
                    </AccordionItem>
                  )
                })}
              </Accordion>
            )}
          </PanelBody>
        </PanelShell>
      </div>

      {/* Create/Edit Role Dialog */}
      <Dialog open={dialogOpen} onOpenChange={setDialogOpen}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>
              {dialogMode === 'create' ? 'Create New Role' : 'Edit Role'}
            </DialogTitle>
            <DialogDescription>
              {dialogMode === 'create'
                ? 'Create a custom role with specific permissions.'
                : 'Update role name, description, and appearance.'}
            </DialogDescription>
          </DialogHeader>
          <div className="space-y-4 py-4">
            <div className="space-y-2">
              <Label htmlFor="role-name">Role Name</Label>
              <Input
                id="role-name"
                value={formData.name}
                onChange={(e) => setFormData({ ...formData, name: e.target.value })}
                placeholder="e.g., Moderator"
              />
            </div>
            <div className="space-y-2">
              <Label htmlFor="role-description">Description</Label>
              <Input
                id="role-description"
                value={formData.description}
                onChange={(e) => setFormData({ ...formData, description: e.target.value })}
                placeholder="Brief description of this role"
              />
            </div>
            <div className="space-y-2">
              <Label>Color</Label>
              <div className="flex flex-wrap gap-2">
                {colorOptions.map((color) => (
                  <button
                    key={color.value}
                    type="button"
                    className={cn(
                      'w-8 h-8 rounded-full border-2 transition-all',
                      formData.color === color.value
                        ? 'border-primary scale-110'
                        : 'border-transparent hover:scale-105'
                    )}
                    style={{ backgroundColor: color.value }}
                    onClick={() => setFormData({ ...formData, color: color.value })}
                    title={color.label}
                  />
                ))}
              </div>
            </div>
            <div className="space-y-2">
              <Label htmlFor="role-hierarchy">
                Hierarchy Level ({formData.hierarchy})
              </Label>
              <p className="text-xs text-muted-foreground mb-2">
                Higher values = more powerful. Admin is always 1000.
              </p>
              <Input
                id="role-hierarchy"
                type="range"
                min={1}
                max={999}
                value={formData.hierarchy}
                onChange={(e) => setFormData({ ...formData, hierarchy: Number.parseInt(e.target.value) })}
                className="w-full"
              />
            </div>
          </div>
          <DialogFooter>
            <Button variant="outline" onClick={() => setDialogOpen(false)}>
              Cancel
            </Button>
            <Button
              onClick={handleSubmitDialog}
              disabled={!formData.name.trim() || createRoleMutation.isPending}
            >
              {dialogMode === 'create' ? 'Create Role' : 'Save Changes'}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>

      {/* Delete Confirmation Dialog */}
      <Dialog open={deleteDialogOpen} onOpenChange={setDeleteDialogOpen}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>Delete Role</DialogTitle>
            <DialogDescription>
              Are you sure you want to delete the role &quot;{roleToDelete?.name}&quot;?
              This action cannot be undone.
            </DialogDescription>
          </DialogHeader>
          {roleToDelete && (roleToDelete.userCount ?? 0) > 0 && (
            <Alert variant="destructive">
              <AlertDescription>
                This role has {roleToDelete.userCount} users assigned.
                You must reassign them to another role before deleting.
              </AlertDescription>
            </Alert>
          )}
          <DialogFooter>
            <Button variant="outline" onClick={() => setDeleteDialogOpen(false)}>
              Cancel
            </Button>
            <Button
              variant="destructive"
              onClick={() => roleToDelete && deleteRoleMutation.mutate(roleToDelete.id)}
              disabled={deleteRoleMutation.isPending || (roleToDelete?.userCount ?? 0) > 0}
            >
              Delete Role
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>

      {/* Assign Users Dialog */}
      <Dialog open={assignUsersDialogOpen} onOpenChange={setAssignUsersDialogOpen}>
        <DialogContent className="max-w-md">
          <DialogHeader>
            <DialogTitle className="flex items-center gap-2">
              <div
                className="w-3 h-3 rounded-full"
                style={{ backgroundColor: roleForAssignment?.color }}
              />
              Assign Users to {roleForAssignment?.name}
            </DialogTitle>
            <DialogDescription>
              Select users to assign to this role. Users will be moved from their current role.
            </DialogDescription>
          </DialogHeader>
          
          <div className="relative">
            <Search className="absolute left-3 top-1/2 -translate-y-1/2 h-4 w-4 text-muted-foreground" />
            <Input
              placeholder="Search users..."
              value={userSearchQuery}
              onChange={(e) => setUserSearchQuery(e.target.value)}
              className="pl-9"
            />
          </div>
          
          <div className="max-h-64 overflow-y-auto space-y-1 border rounded-md p-2">
            {usersLoading ? (
              <div className="flex items-center justify-center gap-2 py-8 text-sm text-muted-foreground">
                <Loader2 className="h-4 w-4 animate-spin" />
                Loading users...
              </div>
            ) : availableUsers.length === 0 ? (
              <div className="text-center py-8 text-muted-foreground text-sm">
                {userSearchQuery 
                  ? 'No users match your search'
                  : 'No users available to assign'}
              </div>
            ) : (
              availableUsers.map((user) => (
                <button
                  type="button"
                  key={user.id}
                  className={cn(
                    'flex w-full text-left items-center gap-3 p-2 rounded-md cursor-pointer transition-colors',
                    selectedUserIds.includes(user.id)
                      ? 'bg-primary/10 border border-primary/30'
                      : 'hover:bg-muted/50'
                  )}
                  onClick={() => handleToggleUserSelection(user.id)}
                >
                  <div className={cn(
                    'w-5 h-5 rounded border-2 flex items-center justify-center transition-colors',
                    selectedUserIds.includes(user.id)
                      ? 'bg-primary border-primary'
                      : 'border-muted-foreground/30'
                  )}>
                    {selectedUserIds.includes(user.id) && (
                      <Check className="h-3 w-3 text-primary-foreground" />
                    )}
                  </div>
                  <div className="flex-1 min-w-0">
                    <div className="font-medium truncate">
                      {user.firstName && user.lastName 
                        ? `${user.firstName} ${user.lastName}`
                        : user.username}
                    </div>
                    <div className="text-xs text-muted-foreground truncate">
                      {user.email}
                      {getUserRoleName(user) !== 'Unknown Role' && (
                        <span className="ml-2">• Current: {getUserRoleName(user)}</span>
                      )}
                    </div>
                  </div>
                </button>
              ))
            )}
          </div>
          
          {selectedUserIds.length > 0 && (
            <div className="text-sm text-muted-foreground">
              {selectedUserIds.length} user{selectedUserIds.length !== 1 ? 's' : ''} selected
            </div>
          )}
          
          <DialogFooter>
            <Button variant="outline" onClick={() => setAssignUsersDialogOpen(false)}>
              Cancel
            </Button>
            <Button
              onClick={handleSubmitUserAssignments}
              disabled={selectedUserIds.length === 0 || assignUsersMutation.isPending}
            >
              {assignUsersMutation.isPending ? (
                <Loader2 className="h-4 w-4 mr-2 animate-spin" />
              ) : (
                <UserPlus className="h-4 w-4 mr-2" />
              )}
              Assign {selectedUserIds.length > 0 ? `(${selectedUserIds.length})` : ''}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>

      <ConfirmDialog
        open={!!pendingDiscardRole}
        onOpenChange={(open) => {
          if (!open) setPendingDiscardRole(null)
        }}
        title="Discard unsaved changes?"
        description="You have unsaved permission changes. Discard them and switch roles?"
        confirmLabel="Discard"
        variant="destructive"
        onConfirm={() => {
          if (!pendingDiscardRole) return
          applySelectedRole(pendingDiscardRole)
          setPendingDiscardRole(null)
        }}
      />
    </div>
  )
}
