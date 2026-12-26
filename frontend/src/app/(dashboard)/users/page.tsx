'use client'

import { useState } from 'react'
import { useQuery } from '@tanstack/react-query'
import type { ApiResponse, User } from '@aelion/shared'
import { api, getApiErrorMessage } from '@/lib/api'
import { PageHeader, PanelShell, PanelToolbar, PanelBody, PanelEmpty } from '@/components/shell'
import { Button } from '@/components/ui/button'
import { Badge } from '@/components/ui/badge'
import { Input } from '@/components/ui/input'
import { Separator } from '@/components/ui/separator'
import { 
  Plus, 
  Users, 
  MoreVertical, 
  Shield, 
  AlertTriangle,
  Search,
  Mail,
  Calendar,
  Clock,
  User as UserIcon,
  Edit2,
  Trash2,
  X,
  CheckCircle2,
  XCircle,
} from 'lucide-react'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table'
import { Avatar, AvatarFallback, AvatarImage } from '@/components/ui/avatar'
import { CreateUserDialog } from '@/components/dialogs/create-user-dialog'
import { EditUserDialog } from '@/components/dialogs/edit-user-dialog'
import { DeleteUserDialog } from '@/components/dialogs/delete-user-dialog'
import { usePermission } from '@/hooks/use-permission'
import { ListSkeleton } from '@/components/ui/table-skeleton'
import { Skeleton } from '@/components/ui/skeleton'
import { ForbiddenState } from '@/components/forbidden-state'
import { getAssetUrl } from '@/lib/utils'
import { cn } from '@/lib/utils'
import { getUserRoleColor, getUserRoleName, getUserRoleSlug } from '@/lib/user-role'

// Fallback role colors (used if roleColor not provided by API)
const fallbackRoleColors: Record<string, string> = {
  admin: '#ef4444',
  developer: '#f97316',
  operator: '#eab308',
  viewer: '#22c55e',
}

// High-contrast light/dark Tailwind classes for standard role colors (WCAG >=4.5:1)
const PRESET_ROLE_BADGE_CLASSES: Record<string, string> = {
  admin: 'border-red-500/40 bg-red-500/10 text-red-700 dark:text-red-400',
  '#ef4444': 'border-red-500/40 bg-red-500/10 text-red-700 dark:text-red-400',
  developer: 'border-orange-500/40 bg-orange-500/10 text-orange-700 dark:text-orange-400',
  '#f97316': 'border-orange-500/40 bg-orange-500/10 text-orange-700 dark:text-orange-400',
  operator: 'border-amber-600/40 bg-amber-500/15 text-amber-800 dark:border-amber-400/40 dark:text-amber-300',
  '#eab308': 'border-amber-600/40 bg-amber-500/15 text-amber-800 dark:border-amber-400/40 dark:text-amber-300',
  viewer: 'border-emerald-600/40 bg-emerald-500/10 text-emerald-700 dark:border-emerald-400/40 dark:text-emerald-400',
  '#22c55e': 'border-emerald-600/40 bg-emerald-500/10 text-emerald-700 dark:border-emerald-400/40 dark:text-emerald-400',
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

function getRoleBadgePresentation(user: User): {
  className: string
  style?: React.CSSProperties
  avatarBg: string
  avatarTextClass: string
} {
  const slug = getUserRoleSlug(user).toLowerCase()
  const rawColor = getUserRoleColor(user) || fallbackRoleColors[slug] || '#6b7280'
  const normalizedHex = rawColor.toLowerCase()
  const presetClass = PRESET_ROLE_BADGE_CLASSES[normalizedHex] ?? PRESET_ROLE_BADGE_CLASSES[slug]
  const luminance = getRelativeLuminance(normalizedHex)
  const avatarTextClass = luminance != null && luminance > 0.45 ? 'text-zinc-950' : 'text-white'

  if (presetClass) {
    return {
      className: presetClass,
      avatarBg: rawColor,
      avatarTextClass,
    }
  }

  // Custom high-luminance colors (e.g. yellow/lime/cyan) need darkening on light surfaces.
  const isBright = luminance != null && luminance > 0.35
  return {
    className: isBright ? 'bg-muted/60 text-foreground' : '',
    style: isBright
      ? { borderColor: rawColor }
      : { borderColor: rawColor, color: rawColor },
    avatarBg: rawColor,
    avatarTextClass,
  }
}

import { timestampDate, type Timestamp } from '@bufbuild/protobuf/wkt'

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

// Format date helper
function formatDate(date: string | null | undefined): string {
  if (!date) return 'Never'
  return new Date(date).toLocaleDateString('en-US', {
    year: 'numeric',
    month: 'short',
    day: 'numeric',
  })
}

function formatDateTime(date: string | null | undefined): string {
  if (!date) return 'Never'
  return new Date(date).toLocaleString('en-US', {
    year: 'numeric',
    month: 'short',
    day: 'numeric',
    hour: '2-digit',
    minute: '2-digit',
  })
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

export default function UsersPage() {
  const [createOpen, setCreateOpen] = useState(false)
  const [editUser, setEditUser] = useState<User | null>(null)
  const [deleteUser, setDeleteUser] = useState<User | null>(null)
  const [selectedUser, setSelectedUser] = useState<User | null>(null)
  const [searchQuery, setSearchQuery] = useState('')
  
  // Permission-based access control
  const { hasAccess, isLoading: permissionLoading, checkPermission } = usePermission({
    requiredPermission: 'users.read',
    redirectOnFail: false,
  })
  
  const canCreate = checkPermission('users.create')
  const canUpdate = checkPermission('users.update')
  const canDelete = checkPermission('users.delete')

  const { data: users, isLoading, isError, error, refetch } = useQuery({
    queryKey: ['users'],
    queryFn: async () => {
      const response = await api.get<ApiResponse<User[]>>('/api/users')
      return response.data.data || []
    },
    enabled: hasAccess,
    retry: 1,
  })
  const userList = users ?? []

  // Filter users based on search query
  const filteredUsers = userList.filter((user) => {
    if (!searchQuery) return true
    const query = searchQuery.toLowerCase()
    return (
      user.username.toLowerCase().includes(query) ||
      user.email.toLowerCase().includes(query) ||
      (user.firstName?.toLowerCase() || '').includes(query) ||
      (user.lastName?.toLowerCase() || '').includes(query) ||
      getUserRoleName(user).toLowerCase().includes(query)
    )
  })

  // Permission loading skeleton
  if (permissionLoading) {
    return (
      <div className="space-y-4">
        <div className="flex items-center justify-between">
          <div className="space-y-2">
            <Skeleton className="h-7 w-32" />
            <Skeleton className="h-5 w-64" />
          </div>
          <Skeleton className="h-10 w-28" />
        </div>
        <ListSkeleton items={5} showAvatar showBadge />
      </div>
    )
  }
  
  if (!hasAccess) {
    return (
      <div className="space-y-4">
        <PageHeader
          title="User Management"
          description="Manage user accounts and permissions"
        />
        <ForbiddenState
          resource="User Management"
          description="Only administrators can manage user accounts."
        />
      </div>
    )
  }

  return (
    <div className="space-y-4">
      <PageHeader
        title="Users"
        description={`Manage user accounts and permissions • ${userList.length} total users`}
        actions={
          <Button onClick={() => setCreateOpen(true)} disabled={!canCreate}>
            <Plus className="h-4 w-4 mr-2" />
            Add User
          </Button>
        }
      />

      {/* Main Content */}
      <div className="grid grid-cols-1 lg:grid-cols-3 gap-4">
        {/* User List - Takes 2 columns */}
        <div className="lg:col-span-2">
          <PanelShell>
            <PanelToolbar>
              <div>
                <p className="text-sm font-medium">All Users</p>
                <p className="text-xs text-muted-foreground">Click on a user to view details</p>
              </div>
              <div className="relative w-64">
                <Search className="absolute left-3 top-1/2 -translate-y-1/2 h-4 w-4 text-muted-foreground" />
                <Input
                  placeholder="Search users..."
                  value={searchQuery}
                  onChange={(e) => setSearchQuery(e.target.value)}
                  className="pl-9"
                />
              </div>
            </PanelToolbar>
            <PanelBody className="p-0">
              {/* Loading State */}
              {isLoading && (
                <div className="p-6">
                  <ListSkeleton items={5} showAvatar showBadge />
                </div>
              )}
              
              {/* Error State */}
              {isError && !isLoading && (
                <PanelEmpty
                  icon={AlertTriangle}
                  title="Failed to load users"
                  description={getApiErrorMessage(error, 'Unable to connect to the server')}
                  action={
                    <Button variant="outline" onClick={() => refetch()}>
                      Try Again
                    </Button>
                  }
                />
              )}
              
              {/* Empty State */}
              {!isLoading && !isError && userList.length === 0 && (
                <PanelEmpty
                  icon={Users}
                  title="No users found"
                  action={
                    <Button onClick={() => setCreateOpen(true)} disabled={!canCreate}>
                      <Plus className="h-4 w-4 mr-2" />
                      Add your first user
                    </Button>
                  }
                />
              )}

              {/* No Search Results */}
              {!isLoading && !isError && userList.length > 0 && filteredUsers.length === 0 && (
                <PanelEmpty
                  icon={Search}
                  title="No users match your search"
                />
              )}
              
              {/* User Table */}
              {!isLoading && !isError && filteredUsers.length > 0 && (
                <Table>
                  <TableHeader>
                    <TableRow>
                      <TableHead className="w-[300px]">User</TableHead>
                      <TableHead>Role</TableHead>
                      <TableHead>Status</TableHead>
                      <TableHead>Last Login</TableHead>
                      <TableHead className="text-right">Actions</TableHead>
                    </TableRow>
                  </TableHeader>
                  <TableBody>
                    {filteredUsers.map((user) => {
                      const roleBadge = getRoleBadgePresentation(user)
                      const isSelected = selectedUser?.id === user.id
                      
                      return (
                        <TableRow 
                          key={user.id}
                          className={cn(
                            'cursor-pointer transition-colors',
                            isSelected && 'bg-primary/5'
                          )}
                          onClick={() => setSelectedUser(user)}
                        >
                          <TableCell>
                            <div className="flex items-center gap-3">
                              <Avatar className="h-9 w-9">
                                {user.avatarUrl && <AvatarImage src={getAssetUrl(user.avatarUrl)} />}
                                <AvatarFallback
                                  className={roleBadge.avatarTextClass}
                                  style={{ backgroundColor: roleBadge.avatarBg }}
                                >
                                  {getInitials(user)}
                                </AvatarFallback>
                              </Avatar>
                              <div className="flex flex-col">
                                <span className="font-medium">{getDisplayName(user)}</span>
                                <span className="text-xs text-muted-foreground">@{user.username}</span>
                              </div>
                            </div>
                          </TableCell>
                          <TableCell>
                            <Badge 
                              variant="outline" 
                              className={cn('capitalize', roleBadge.className)}
                              style={roleBadge.style}
                            >
                              <Shield className="h-3 w-3 mr-1" />
                              {getUserRoleName(user)}
                            </Badge>
                          </TableCell>
                          <TableCell>
                            {user.isActive ? (
                              <Badge variant="default" className="bg-success hover:bg-success/90">
                                <CheckCircle2 className="h-3 w-3 mr-1" />
                                Active
                              </Badge>
                            ) : (
                              <Badge variant="secondary">
                                <XCircle className="h-3 w-3 mr-1" />
                                Inactive
                              </Badge>
                            )}
                          </TableCell>
                          <TableCell className="text-muted-foreground text-sm">
                            {formatDate(normalizeDate(user.lastLogin))}
                          </TableCell>
                          <TableCell className="text-right">
                            <DropdownMenu>
                              <DropdownMenuTrigger asChild>
                                <Button 
                                  variant="ghost" 
                                  size="icon"
                                  onClick={(e) => e.stopPropagation()}
                                >
                                  <MoreVertical className="h-4 w-4" />
                                </Button>
                              </DropdownMenuTrigger>
                              <DropdownMenuContent align="end">
                                <DropdownMenuItem 
                                  disabled={!canUpdate}
                                  onClick={(e) => {
                                    e.stopPropagation()
                                    setEditUser(user)
                                  }}
                                >
                                  <Edit2 className="h-4 w-4 mr-2" />
                                  Edit
                                </DropdownMenuItem>
                                <DropdownMenuSeparator />
                                <DropdownMenuItem 
                                  className="text-destructive focus:text-destructive"
                                  disabled={!canDelete}
                                  onClick={(e) => {
                                    e.stopPropagation()
                                    setDeleteUser(user)
                                  }}
                                >
                                  <Trash2 className="h-4 w-4 mr-2" />
                                  Delete
                                </DropdownMenuItem>
                              </DropdownMenuContent>
                            </DropdownMenu>
                          </TableCell>
                        </TableRow>
                      )
                    })}
                  </TableBody>
                </Table>
              )}
            </PanelBody>
          </PanelShell>
        </div>

        {/* User Details Sidebar - Takes 1 column */}
        <div className="lg:col-span-1">
          <PanelShell className="sticky top-6">
            {selectedUser ? (
              <>
                <PanelToolbar>
                  <p className="text-sm font-medium">User Details</p>
                  <Button 
                    variant="ghost" 
                    size="icon" 
                    className="h-8 w-8"
                    onClick={() => setSelectedUser(null)}
                  >
                    <X className="h-4 w-4" />
                  </Button>
                </PanelToolbar>
                <PanelBody className="space-y-4">
                  {/* User Avatar & Name */}
                  {(() => {
                    const selectedRoleBadge = getRoleBadgePresentation(selectedUser)
                    return (
                      <div className="flex flex-col items-center text-center">
                        <Avatar className="h-20 w-20 mb-3">
                          {selectedUser.avatarUrl && <AvatarImage src={getAssetUrl(selectedUser.avatarUrl)} />}
                          <AvatarFallback 
                            className={cn('text-xl', selectedRoleBadge.avatarTextClass)}
                            style={{ backgroundColor: selectedRoleBadge.avatarBg }}
                          >
                            {getInitials(selectedUser)}
                          </AvatarFallback>
                        </Avatar>
                        <h3 className="font-semibold text-lg">{getDisplayName(selectedUser)}</h3>
                        <p className="text-sm text-muted-foreground">@{selectedUser.username}</p>
                        <div className="flex gap-2 mt-3">
                          <Badge 
                            variant="outline" 
                            className={cn('capitalize', selectedRoleBadge.className)}
                            style={selectedRoleBadge.style}
                          >
                            <Shield className="h-3 w-3 mr-1" />
                            {getUserRoleName(selectedUser)}
                          </Badge>
                          {selectedUser.isActive ? (
                            <Badge variant="default" className="bg-success hover:bg-success/90">Active</Badge>
                          ) : (
                            <Badge variant="secondary">Inactive</Badge>
                          )}
                        </div>
                      </div>
                    )
                  })()}

                  <Separator />

                  {/* User Info */}
                  <div className="space-y-4">
                    <div className="flex items-start gap-3">
                      <Mail className="h-4 w-4 mt-0.5 text-muted-foreground" />
                      <div>
                        <p className="text-xs text-muted-foreground">Email</p>
                        <p className="text-sm font-medium">{selectedUser.email}</p>
                      </div>
                    </div>

                    {(selectedUser.firstName || selectedUser.lastName) && (
                      <div className="flex items-start gap-3">
                        <UserIcon className="h-4 w-4 mt-0.5 text-muted-foreground" />
                        <div>
                          <p className="text-xs text-muted-foreground">Full Name</p>
                          <p className="text-sm font-medium">
                            {[selectedUser.firstName, selectedUser.lastName].filter(Boolean).join(' ')}
                          </p>
                        </div>
                      </div>
                    )}

                    <div className="flex items-start gap-3">
                      <Clock className="h-4 w-4 mt-0.5 text-muted-foreground" />
                      <div>
                        <p className="text-xs text-muted-foreground">Last Login</p>
                        <p className="text-sm font-medium">{formatDateTime(normalizeDate(selectedUser.lastLogin))}</p>
                      </div>
                    </div>

                    <div className="flex items-start gap-3">
                      <Calendar className="h-4 w-4 mt-0.5 text-muted-foreground" />
                      <div>
                        <p className="text-xs text-muted-foreground">Created</p>
                        <p className="text-sm font-medium">{formatDateTime(normalizeDate(selectedUser.createdAt))}</p>
                      </div>
                    </div>
                  </div>

                  <Separator />

                  {/* Actions */}
                  <div className="flex flex-col gap-2">
                    <Button 
                      variant="outline" 
                      className="w-full justify-start"
                      onClick={() => setEditUser(selectedUser)}
                      disabled={!canUpdate}
                    >
                      <Edit2 className="h-4 w-4 mr-2" />
                      Edit User
                    </Button>
                    <Button 
                      variant="outline" 
                      className="w-full justify-start text-destructive hover:text-destructive hover:bg-destructive/10"
                      onClick={() => setDeleteUser(selectedUser)}
                      disabled={!canDelete}
                    >
                      <Trash2 className="h-4 w-4 mr-2" />
                      Delete User
                    </Button>
                  </div>
                </PanelBody>
              </>
            ) : (
              <PanelBody>
                <PanelEmpty
                  icon={UserIcon}
                  title="Select a user to view details"
                />
              </PanelBody>
            )}
          </PanelShell>
        </div>
      </div>

      {/* Dialogs */}
      <CreateUserDialog open={createOpen} onOpenChange={setCreateOpen} />
      {editUser && (
        <EditUserDialog 
          user={editUser} 
          open={!!editUser} 
          onOpenChange={(open: boolean) => !open && setEditUser(null)} 
        />
      )}
      {deleteUser && (
        <DeleteUserDialog 
          user={deleteUser} 
          open={!!deleteUser} 
          onOpenChange={(open: boolean) => !open && setDeleteUser(null)} 
        />
      )}
    </div>
  )
}
