'use client'

import { useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { api, getApiErrorMessage } from '@/lib/api'
import type { ApiResponse, Role, User as ManagedUser } from '@aelion/shared'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import { Switch } from '@/components/ui/switch'
import { Separator } from '@/components/ui/separator'
import { toast } from 'sonner'
import { User, Shield, Lock, UserCircle } from 'lucide-react'
import { getUserRoleId, getUserRoleSlug } from '@/lib/user-role'

interface UpdateUserPayload {
  username: string
  email: string
  firstName: string | null
  lastName: string | null
  roleId: string
  isActive: boolean
  password?: string
}

interface EditUserDialogProps {
  user: ManagedUser | null
  open: boolean
  onOpenChange: (open: boolean) => void
}

interface EditUserFormData {
  username: string
  email: string
  firstName: string
  lastName: string
  roleId: string
  isActive: boolean
  newPassword: string
}

function getInitialUserFormData(user: ManagedUser | null): EditUserFormData {
  return {
    username: user?.username || '',
    email: user?.email || '',
    firstName: user?.firstName || '',
    lastName: user?.lastName || '',
    roleId: '',
    isActive: user?.isActive ?? true,
    newPassword: '',
  }
}

export function EditUserDialog({ user, open, onOpenChange }: EditUserDialogProps) {
  const dialogKey = `${user?.id ?? 'none'}-${open ? 'open' : 'closed'}`

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <EditUserDialogContent key={dialogKey} user={user} open={open} onOpenChange={onOpenChange} />
    </Dialog>
  )
}

function EditUserDialogContent({ user, open, onOpenChange }: EditUserDialogProps) {
  const queryClient = useQueryClient()
  
  const rolesQuery = useQuery<Role[]>({
    queryKey: ['roles'],
    queryFn: async () => {
      const response = await api.get<ApiResponse<Role[]>>('/api/roles')
      return response.data.data || []
    },
    enabled: open,
  })
  const [formData, setFormData] = useState<EditUserFormData>(() => getInitialUserFormData(user))
  const currentRoleId = rolesQuery.data?.find((role) => role.id === getUserRoleId(user) || role.slug === getUserRoleSlug(user))?.id || ''
  const fallbackRoleId = rolesQuery.data?.find((role) => role.slug === 'viewer')?.id || ''
  const effectiveRoleId = formData.roleId || currentRoleId || fallbackRoleId

  const updateMutation = useMutation({
    mutationFn: async (data: typeof formData) => {
      if (!user) {
        throw new Error('No user selected')
      }

      const payload: UpdateUserPayload = {
        username: data.username,
        email: data.email,
        firstName: data.firstName || null,
        lastName: data.lastName || null,
        roleId: data.roleId || effectiveRoleId,
        isActive: data.isActive,
      }
      if (data.newPassword) {
        payload.password = data.newPassword
      }
      const response = await api.put(`/api/users/${user.id}`, payload)
      return response.data
    },
    onSuccess: () => {
      toast.success('User updated successfully')
      void queryClient.invalidateQueries({ queryKey: ['users'] })
      onOpenChange(false)
    },
    onError: (error: unknown) => {
      toast.error(getApiErrorMessage(error, 'Failed to update user'))
    },
  })

  const handleSubmit = (e: React.FormEvent) => {
    e.preventDefault()
    if (formData.newPassword && formData.newPassword.length < 8) {
      toast.error('Password must be at least 8 characters')
      return
    }
    updateMutation.mutate(formData)
  }

  return (
      <DialogContent className="sm:max-w-[500px]">
        <form onSubmit={handleSubmit}>
          <DialogHeader>
            <DialogTitle>Edit User</DialogTitle>
            <DialogDescription>
              Update user account settings and profile information.
            </DialogDescription>
          </DialogHeader>
          
          <div className="grid gap-3 py-3">
            {/* Account Section */}
            <div className="space-y-3">
              <div className="flex items-center gap-2 text-sm font-medium text-muted-foreground">
                <User className="h-4 w-4" />
                Account
              </div>
              
              <div className="grid gap-3 pl-6">
                <div className="grid gap-2">
                  <Label htmlFor="username">Username</Label>
                  <Input
                    id="username"
                    value={formData.username}
                    onChange={(e) => setFormData({ ...formData, username: e.target.value })}
                    placeholder="johndoe"
                    required
                  />
                </div>

                <div className="grid gap-2">
                  <Label htmlFor="email">Email</Label>
                  <Input
                    id="email"
                    type="email"
                    value={formData.email}
                    onChange={(e) => setFormData({ ...formData, email: e.target.value })}
                    placeholder="john@example.com"
                    required
                  />
                </div>
              </div>
            </div>

            <Separator />

            {/* Profile Section */}
            <div className="space-y-3">
              <div className="flex items-center gap-2 text-sm font-medium text-muted-foreground">
                <UserCircle className="h-4 w-4" />
                Profile (Optional)
              </div>
              
              <div className="grid gap-3 pl-6">
                <div className="grid grid-cols-2 gap-3">
                  <div className="grid gap-2">
                    <Label htmlFor="firstName">First Name</Label>
                    <Input
                      id="firstName"
                      value={formData.firstName}
                      onChange={(e) => setFormData({ ...formData, firstName: e.target.value })}
                      placeholder="John"
                    />
                  </div>
                  <div className="grid gap-2">
                    <Label htmlFor="lastName">Last Name</Label>
                    <Input
                      id="lastName"
                      value={formData.lastName}
                      onChange={(e) => setFormData({ ...formData, lastName: e.target.value })}
                      placeholder="Doe"
                    />
                  </div>
                </div>
              </div>
            </div>

            <Separator />

            {/* Role & Status Section */}
            <div className="space-y-3">
              <div className="flex items-center gap-2 text-sm font-medium text-muted-foreground">
                <Shield className="h-4 w-4" />
                Role & Status
              </div>
              
              <div className="grid gap-3 pl-6">
                <div className="grid gap-2">
                  <Label htmlFor="role">Role</Label>
                  <Select
                    value={effectiveRoleId}
                    onValueChange={(value) => setFormData({ ...formData, roleId: value })}
                    disabled={rolesQuery.isLoading}
                  >
                    <SelectTrigger>
                      <SelectValue placeholder={rolesQuery.isLoading ? 'Loading roles...' : 'Select role'} />
                    </SelectTrigger>
                    <SelectContent>
                      {rolesQuery.data?.sort((a, b) => b.hierarchy - a.hierarchy).map((role) => (
                        <SelectItem key={role.id} value={role.id}>
                          <div className="flex items-center gap-2">
                            <div 
                              className="w-3 h-3 rounded-full" 
                              style={{ backgroundColor: role.color }}
                            />
                            {role.name}
                          </div>
                        </SelectItem>
                      ))}
                    </SelectContent>
                  </Select>
                </div>

                <div className="flex items-center justify-between rounded-lg border p-3 dark:border-border/50">
                  <div className="space-y-0.5">
                    <Label htmlFor="isActive" className="cursor-pointer">Account Active</Label>
                    <p className="text-xs text-muted-foreground">Disable to prevent user from logging in</p>
                  </div>
                  <Switch
                    id="isActive"
                    checked={formData.isActive}
                    onCheckedChange={(checked) => setFormData({ ...formData, isActive: checked })}
                  />
                </div>
              </div>
            </div>

            <Separator />

            {/* Security Section */}
            <div className="space-y-3">
              <div className="flex items-center gap-2 text-sm font-medium text-muted-foreground">
                <Lock className="h-4 w-4" />
                Security
              </div>
              
              <div className="grid gap-3 pl-6">
                <div className="grid gap-2">
                  <Label htmlFor="newPassword">New Password</Label>
                  <Input
                    id="newPassword"
                    type="password"
                    value={formData.newPassword}
                    onChange={(e) => setFormData({ ...formData, newPassword: e.target.value })}
                    placeholder="Leave blank to keep current"
                  />
                  <p className="text-xs text-muted-foreground">
                    Minimum 8 characters. Leave blank to keep current password.
                  </p>
                </div>
              </div>
            </div>
          </div>

          <DialogFooter>
            <Button type="button" variant="outline" onClick={() => onOpenChange(false)}>
              Cancel
            </Button>
            <Button type="submit" disabled={updateMutation.isPending}>
              {updateMutation.isPending ? 'Saving...' : 'Save Changes'}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
  )
}
