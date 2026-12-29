'use client'

import { useMemo, useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import type { ApiResponse, Role } from '@aelion/shared'
import { api, getApiErrorMessage } from '@/lib/api'
import {
  ActionButton,
  Field,
  SelectField,
  VantageModal,
  type SelectOption,
} from '@/ui'
import { toast } from 'sonner'
import { cn } from '@/lib/utils'
import { CheckCircle2, XCircle } from 'lucide-react'

interface CreateUserDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
}

interface ValidationErrors {
  username?: string
  email?: string
  password?: string
  confirmPassword?: string
}

const validateUsername = (username: string): string | undefined => {
  if (!username) return 'Username is required'
  if (username.length < 3) return 'Username must be at least 3 characters'
  if (username.length > 50) return 'Username must be less than 50 characters'
  if (!/^[a-zA-Z0-9_]+$/.test(username)) {
    return 'Username must contain only letters, numbers, and underscores'
  }
  return undefined
}

const isValidEmail = (email: string): boolean => {
  if (/\s/.test(email)) return false
  const atIndex = email.indexOf('@')
  if (atIndex <= 0 || atIndex !== email.lastIndexOf('@')) return false
  const domain = email.slice(atIndex + 1)
  const dotIndex = domain.indexOf('.')
  return dotIndex > 0 && domain.lastIndexOf('.') < domain.length - 1
}

const validateEmail = (email: string): string | undefined => {
  if (!email) return 'Email is required'
  if (!isValidEmail(email)) return 'Invalid email address'
  return undefined
}

const validatePassword = (password: string): string | undefined => {
  if (!password) return 'Password is required'
  if (password.length < 8) return 'Password must be at least 8 characters'
  if (!/[A-Z]/.test(password)) return 'Password must contain at least one uppercase letter'
  if (!/[a-z]/.test(password)) return 'Password must contain at least one lowercase letter'
  if (!/[0-9]/.test(password)) return 'Password must contain at least one number'
  return undefined
}

function ValidationIndicator({
  error,
  touched: isTouched,
  value,
}: {
  error?: string
  touched: boolean
  value: string
}) {
  if (!value && !isTouched) return null
  if (error && isTouched) {
    return (
      <XCircle
        size={15}
        strokeWidth={1.5}
        className="text-[var(--ae-status-fault)]"
        aria-hidden="true"
      />
    )
  }
  if (!error && value) {
    return (
      <CheckCircle2
        size={15}
        strokeWidth={1.5}
        className="text-[var(--ae-status-live)]"
        aria-hidden="true"
      />
    )
  }
  return null
}

export function CreateUserDialog({ open, onOpenChange }: CreateUserDialogProps) {
  const queryClient = useQueryClient()

  const { data: roles } = useQuery<Role[]>({
    queryKey: ['roles'],
    queryFn: async () => {
      const response = await api.get<ApiResponse<Role[]>>('/api/roles')
      return response.data.data || []
    },
    enabled: open,
  })

  const defaultRoleId = useMemo(() => {
    const defaultRole = roles?.find((r) => r.isDefault)
    return defaultRole?.id || roles?.find((r) => r.slug === 'viewer')?.id || ''
  }, [roles])

  const roleOptions: SelectOption[] = useMemo(
    () =>
      (roles ?? []).map((role) => ({
        value: role.id,
        label: role.description ? `${role.name} - ${role.description}` : role.name,
      })),
    [roles],
  )

  const [formData, setFormData] = useState({
    username: '',
    email: '',
    firstName: '',
    lastName: '',
    password: '',
    confirmPassword: '',
    roleId: '',
  })

  const [touched, setTouched] = useState<Record<string, boolean>>({})

  const errors = useMemo((): ValidationErrors => {
    return {
      username: validateUsername(formData.username),
      email: validateEmail(formData.email),
      password: validatePassword(formData.password),
      confirmPassword:
        formData.confirmPassword !== formData.password ? 'Passwords do not match' : undefined,
    }
  }, [formData])

  const isValid = useMemo(() => {
    return (
      !errors.username &&
      !errors.email &&
      !errors.password &&
      !errors.confirmPassword &&
      Boolean(formData.username) &&
      Boolean(formData.email) &&
      Boolean(formData.password) &&
      Boolean(formData.confirmPassword)
    )
  }, [errors, formData])

  const passwordStrength = useMemo(() => {
    const password = formData.password
    if (!password) return { score: 0, label: '', color: '' }

    let score = 0
    if (password.length >= 8) score++
    if (password.length >= 12) score++
    if (/[A-Z]/.test(password)) score++
    if (/[a-z]/.test(password)) score++
    if (/[0-9]/.test(password)) score++
    if (/[^A-Za-z0-9]/.test(password)) score++

    if (score <= 2) return { score, label: 'Weak', color: 'bg-[var(--ae-status-fault)]' }
    if (score <= 4) return { score, label: 'Medium', color: 'bg-[var(--ae-status-warn)]' }
    return { score, label: 'Strong', color: 'bg-[var(--ae-status-live)]' }
  }, [formData.password])

  const resetForm = () => {
    setFormData({
      username: '',
      email: '',
      firstName: '',
      lastName: '',
      password: '',
      confirmPassword: '',
      roleId: '',
    })
    setTouched({})
  }

  const createMutation = useMutation({
    mutationFn: async (data: typeof formData) => {
      const response = await api.post('/api/users', {
        username: data.username,
        email: data.email,
        firstName: data.firstName || undefined,
        lastName: data.lastName || undefined,
        password: data.password,
        roleId: data.roleId || defaultRoleId,
      })
      return response.data
    },
    onSuccess: () => {
      toast.success('User created successfully')
      void queryClient.invalidateQueries({ queryKey: ['users'] })
      void queryClient.invalidateQueries({ queryKey: ['roles'] })
      onOpenChange(false)
      resetForm()
    },
    onError: (error: unknown) => {
      toast.error(getApiErrorMessage(error, 'Failed to create user'))
    },
  })

  const handleBlur = (field: string) => {
    setTouched((prev) => ({ ...prev, [field]: true }))
  }

  const handleSubmit = (e: React.FormEvent) => {
    e.preventDefault()

    setTouched({
      username: true,
      email: true,
      password: true,
      confirmPassword: true,
    })

    if (errors.username) {
      toast.error(errors.username)
      return
    }
    if (errors.email) {
      toast.error(errors.email)
      return
    }
    if (errors.password) {
      toast.error(errors.password)
      return
    }
    if (errors.confirmPassword) {
      toast.error(errors.confirmPassword)
      return
    }

    createMutation.mutate(formData)
  }

  const formId = 'create-user-form'

  return (
    <VantageModal
      open={open}
      onOpenChange={(isOpen) => {
        if (!isOpen) resetForm()
        onOpenChange(isOpen)
      }}
      size="sm"
      title="Create User"
      description="Add a new user to the system."
      footer={
        <>
          <ActionButton type="button" variant="outline" onClick={() => onOpenChange(false)}>
            Cancel
          </ActionButton>
          <ActionButton
            type="submit"
            form={formId}
            variant="primary"
            loading={createMutation.isPending}
            disabled={!isValid}
          >
            {createMutation.isPending ? 'Creating' : 'Create User'}
          </ActionButton>
        </>
      }
    >
      <form id={formId} onSubmit={handleSubmit}>
        <div className="space-y-4">
          <Field
            id="username"
            label="Username"
            value={formData.username}
            onChange={(e) => setFormData({ ...formData, username: e.target.value })}
            onBlur={() => handleBlur('username')}
            placeholder="johndoe"
            error={touched.username ? errors.username : undefined}
            trailingAdornment={
              <ValidationIndicator
                error={errors.username}
                touched={touched.username || false}
                value={formData.username}
              />
            }
          />

          <Field
            id="email"
            label="Email"
            type="email"
            value={formData.email}
            onChange={(e) => setFormData({ ...formData, email: e.target.value })}
            onBlur={() => handleBlur('email')}
            placeholder="john@example.com"
            error={touched.email ? errors.email : undefined}
            trailingAdornment={
              <ValidationIndicator
                error={errors.email}
                touched={touched.email || false}
                value={formData.email}
              />
            }
          />

          <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
            <Field
              id="firstName"
              label="First Name (optional)"
              value={formData.firstName}
              onChange={(e) => setFormData({ ...formData, firstName: e.target.value })}
              placeholder="John"
            />
            <Field
              id="lastName"
              label="Last Name (optional)"
              value={formData.lastName}
              onChange={(e) => setFormData({ ...formData, lastName: e.target.value })}
              placeholder="Doe"
            />
          </div>

          <SelectField
            id="role"
            label="Role"
            value={formData.roleId || defaultRoleId}
            onValueChange={(value) => setFormData({ ...formData, roleId: value })}
            placeholder="Select a role"
            options={roleOptions}
          />

          <div className="space-y-2">
            <Field
              id="password"
              label="Password"
              type="password"
              value={formData.password}
              onChange={(e) => setFormData({ ...formData, password: e.target.value })}
              onBlur={() => handleBlur('password')}
              error={touched.password ? errors.password : undefined}
              trailingAdornment={
                <ValidationIndicator
                  error={errors.password}
                  touched={touched.password || false}
                  value={formData.password}
                />
              }
            />
            {formData.password && (
              <div className="space-y-1">
                <div className="flex gap-1">
                  {Array.from({ length: 6 }, (_, i) => (
                    <div
                      key={i}
                      className={cn(
                        'h-1 flex-1 rounded-full bg-[var(--ae-bg-recessed)]',
                        i < passwordStrength.score && passwordStrength.color,
                      )}
                    />
                  ))}
                </div>
                <p className="text-[0.75rem] text-[var(--ae-text-muted)]">
                  Password strength: {passwordStrength.label}
                </p>
              </div>
            )}
          </div>

          <Field
            id="confirmPassword"
            label="Confirm Password"
            type="password"
            value={formData.confirmPassword}
            onChange={(e) => setFormData({ ...formData, confirmPassword: e.target.value })}
            onBlur={() => handleBlur('confirmPassword')}
            error={touched.confirmPassword ? errors.confirmPassword : undefined}
            trailingAdornment={
              <ValidationIndicator
                error={errors.confirmPassword}
                touched={touched.confirmPassword || false}
                value={formData.confirmPassword}
              />
            }
          />
        </div>
      </form>
    </VantageModal>
  )
}
