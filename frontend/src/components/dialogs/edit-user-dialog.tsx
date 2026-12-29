'use client'

import { useMemo, useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { api, getApiErrorMessage } from '@/lib/api'
import type { ApiResponse, Role, User as ManagedUser } from '@aelion/shared'
import {
  ActionButton,
  Divider,
  Field,
  SelectField,
  SwitchControl,
  VantageModal,
  type SelectOption,
} from '@/ui'
import { toast } from 'sonner'
import { Lock, Shield, User, UserCircle } from 'lucide-react'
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
    <EditUserDialogContent
      key={dialogKey}
      user={user}
      open={open}
      onOpenChange={onOpenChange}
    />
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

  const currentRoleId =
    rolesQuery.data?.find(
      (role) => role.id === getUserRoleId(user) || role.slug === getUserRoleSlug(user),
    )?.id || ''
  const fallbackRoleId = rolesQuery.data?.find((role) => role.slug === 'viewer')?.id || ''
  const effectiveRoleId = formData.roleId || currentRoleId || fallbackRoleId

  const roleOptions: SelectOption[] = useMemo(
    () =>
      [...(rolesQuery.data ?? [])]
        .sort((a, b) => b.hierarchy - a.hierarchy)
        .map((role) => ({
          value: role.id,
          label: role.name,
        })),
    [rolesQuery.data],
  )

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
      void queryClient.invalidateQueries({ queryKey: ['roles'] })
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

  const formId = `edit-user-form-${user?.id ?? 'none'}`

  return (
    <VantageModal
      open={open}
      onOpenChange={onOpenChange}
      size="md"
      title="Edit User"
      description="Update user account settings and profile information."
      footer={
        <>
          <ActionButton type="button" variant="outline" onClick={() => onOpenChange(false)}>
            Cancel
          </ActionButton>
          <ActionButton
            type="submit"
            form={formId}
            variant="primary"
            loading={updateMutation.isPending}
          >
            {updateMutation.isPending ? 'Saving' : 'Save Changes'}
          </ActionButton>
        </>
      }
    >
      <form id={formId} onSubmit={handleSubmit}>
        <div className="space-y-4">
          <div className="space-y-3">
            <div className="flex items-center gap-2 text-[0.8125rem] font-medium text-[var(--ae-text-secondary)]">
              <User size={15} strokeWidth={1.5} aria-hidden="true" />
              <span>Account</span>
            </div>

            <div className="space-y-3 pl-5">
              <Field
                id="username"
                label="Username"
                value={formData.username}
                onChange={(e) => setFormData({ ...formData, username: e.target.value })}
                placeholder="johndoe"
                required
              />

              <Field
                id="email"
                label="Email"
                type="email"
                value={formData.email}
                onChange={(e) => setFormData({ ...formData, email: e.target.value })}
                placeholder="john@example.com"
                required
              />
            </div>
          </div>

          <Divider />

          <div className="space-y-3">
            <div className="flex items-center gap-2 text-[0.8125rem] font-medium text-[var(--ae-text-secondary)]">
              <UserCircle size={15} strokeWidth={1.5} aria-hidden="true" />
              <span>Profile (Optional)</span>
            </div>

            <div className="grid grid-cols-1 gap-3 pl-5 sm:grid-cols-2">
              <Field
                id="firstName"
                label="First Name"
                value={formData.firstName}
                onChange={(e) => setFormData({ ...formData, firstName: e.target.value })}
                placeholder="John"
              />
              <Field
                id="lastName"
                label="Last Name"
                value={formData.lastName}
                onChange={(e) => setFormData({ ...formData, lastName: e.target.value })}
                placeholder="Doe"
              />
            </div>
          </div>

          <Divider />

          <div className="space-y-3">
            <div className="flex items-center gap-2 text-[0.8125rem] font-medium text-[var(--ae-text-secondary)]">
              <Shield size={15} strokeWidth={1.5} aria-hidden="true" />
              <span>Role &amp; Status</span>
            </div>

            <div className="space-y-3 pl-5">
              <SelectField
                id="role"
                label="Role"
                value={effectiveRoleId}
                onValueChange={(value) => setFormData({ ...formData, roleId: value })}
                disabled={rolesQuery.isLoading}
                placeholder={rolesQuery.isLoading ? 'Loading roles' : 'Select role'}
                options={roleOptions}
              />

              <div className="rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-recessed)] p-3">
                <SwitchControl
                  id="isActive"
                  label="Account Active"
                  description="Disable to prevent user from logging in"
                  checked={formData.isActive}
                  onCheckedChange={(checked) => setFormData({ ...formData, isActive: checked })}
                />
              </div>
            </div>
          </div>

          <Divider />

          <div className="space-y-3">
            <div className="flex items-center gap-2 text-[0.8125rem] font-medium text-[var(--ae-text-secondary)]">
              <Lock size={15} strokeWidth={1.5} aria-hidden="true" />
              <span>Security</span>
            </div>

            <div className="pl-5">
              <Field
                id="newPassword"
                label="New Password"
                type="password"
                value={formData.newPassword}
                onChange={(e) => setFormData({ ...formData, newPassword: e.target.value })}
                placeholder="Leave blank to keep current"
                hint="Minimum 8 characters. Leave blank to keep current password."
              />
            </div>
          </div>
        </div>
      </form>
    </VantageModal>
  )
}
