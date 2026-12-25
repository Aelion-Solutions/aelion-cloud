'use client'

import { useState, useMemo } from 'react'
import { useMutation, useQueryClient, useQuery } from '@tanstack/react-query'
import type { ApiResponse, Role } from '@aelion/shared'
import { api, getApiErrorMessage } from '@/lib/api'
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
import { toast } from 'sonner'
import { cn } from '@/lib/utils'
import { CheckCircle2, XCircle, AlertCircle } from 'lucide-react'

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

// Validation helper functions
const validateUsername = (username: string): string | undefined => {
  if (!username) return 'Username is required'
  if (username.length < 3) return 'Username must be at least 3 characters'
  if (username.length > 50) return 'Username must be less than 50 characters'
  if (!/^[a-zA-Z0-9_-]+$/.test(username)) return 'Username can only contain letters, numbers, underscores, and hyphens'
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

// Validation indicator component - defined outside to prevent re-creation on each render
function ValidationIndicator({ error, touched: isTouched, value }: { error?: string, touched: boolean, value: string }) {
  if (!value && !isTouched) return null
  if (error && isTouched) {
    return <XCircle className="h-4 w-4 text-destructive" />
  }
  if (!error && value) {
    return <CheckCircle2 className="h-4 w-4 text-success" />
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
    enabled: open, // Only fetch when dialog is open
  })
  
  // Find default role (or use 'viewer' as fallback)
  const defaultRoleId = useMemo(() => {
    const defaultRole = roles?.find(r => r.isDefault)
    return defaultRole?.id || roles?.find(r => r.slug === 'viewer')?.id || ''
  }, [roles])
  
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

  // Real-time validation
  const errors = useMemo((): ValidationErrors => {
    return {
      username: validateUsername(formData.username),
      email: validateEmail(formData.email),
      password: validatePassword(formData.password),
      confirmPassword: formData.confirmPassword !== formData.password 
        ? 'Passwords do not match' 
        : undefined,
    }
  }, [formData])
  
  const isValid = useMemo(() => {
    return !errors.username && !errors.email && !errors.password && !errors.confirmPassword &&
           formData.username && formData.email && formData.password && formData.confirmPassword
  }, [errors, formData])

  // Password strength indicator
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
    
    if (score <= 2) return { score, label: 'Weak', color: 'bg-destructive' }
    if (score <= 4) return { score, label: 'Medium', color: 'bg-warning' }
    return { score, label: 'Strong', color: 'bg-success' }
  }, [formData])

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
      onOpenChange(false)
      resetForm()
    },
    onError: (error: unknown) => {
      toast.error(getApiErrorMessage(error, 'Failed to create user'))
    },
  })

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

  const handleBlur = (field: string) => {
    setTouched(prev => ({ ...prev, [field]: true }))
  }

  const handleSubmit = (e: React.FormEvent) => {
    e.preventDefault()
    
    // Mark all fields as touched
    setTouched({
      username: true,
      email: true,
      password: true,
      confirmPassword: true,
    })
    
    // Show specific error messages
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

  return (
    <Dialog open={open} onOpenChange={(isOpen) => {
      if (!isOpen) resetForm()
      onOpenChange(isOpen)
    }}>
      <DialogContent className="sm:max-w-[425px]">
        <form onSubmit={handleSubmit}>
          <DialogHeader>
            <DialogTitle>Create User</DialogTitle>
            <DialogDescription>
              Add a new user to the system.
            </DialogDescription>
          </DialogHeader>
          
          <div className="grid gap-3 py-3">
            <div className="grid gap-2">
              <Label htmlFor="username" className="flex items-center justify-between">
                Username
                <ValidationIndicator 
                  error={errors.username} 
                  touched={touched.username || false} 
                  value={formData.username} 
                />
              </Label>
              <Input
                id="username"
                value={formData.username}
                onChange={(e) => setFormData({ ...formData, username: e.target.value })}
                onBlur={() => handleBlur('username')}
                placeholder="johndoe"
                className={cn(
                  touched.username && errors.username && 'border-destructive focus-visible:ring-destructive'
                )}
              />
              {touched.username && errors.username && (
                <p className="text-sm text-destructive flex items-center gap-1">
                  <AlertCircle className="h-3 w-3" />
                  {errors.username}
                </p>
              )}
            </div>

            <div className="grid gap-2">
              <Label htmlFor="email" className="flex items-center justify-between">
                Email
                <ValidationIndicator 
                  error={errors.email} 
                  touched={touched.email || false} 
                  value={formData.email} 
                />
              </Label>
              <Input
                id="email"
                type="email"
                value={formData.email}
                onChange={(e) => setFormData({ ...formData, email: e.target.value })}
                onBlur={() => handleBlur('email')}
                placeholder="john@example.com"
                className={cn(
                  touched.email && errors.email && 'border-destructive focus-visible:ring-destructive'
                )}
              />
              {touched.email && errors.email && (
                <p className="text-sm text-destructive flex items-center gap-1">
                  <AlertCircle className="h-3 w-3" />
                  {errors.email}
                </p>
              )}
            </div>

            {/* Optional Name Fields */}
            <div className="grid grid-cols-2 gap-3">
              <div className="grid gap-2">
                <Label htmlFor="firstName">First Name <span className="text-muted-foreground text-xs">(optional)</span></Label>
                <Input
                  id="firstName"
                  value={formData.firstName}
                  onChange={(e) => setFormData({ ...formData, firstName: e.target.value })}
                  placeholder="John"
                />
              </div>
              <div className="grid gap-2">
                <Label htmlFor="lastName">Last Name <span className="text-muted-foreground text-xs">(optional)</span></Label>
                <Input
                  id="lastName"
                  value={formData.lastName}
                  onChange={(e) => setFormData({ ...formData, lastName: e.target.value })}
                  placeholder="Doe"
                />
              </div>
            </div>

            <div className="grid gap-2">
              <Label htmlFor="role">Role</Label>
              <Select
                value={formData.roleId || defaultRoleId}
                onValueChange={(value) => setFormData({ ...formData, roleId: value })}
              >
                <SelectTrigger>
                  <SelectValue placeholder="Select a role">
                    {/* Custom render for selected value - only show dot and name */}
                    {(() => {
                      const selectedRole = roles?.find(r => r.id === (formData.roleId || defaultRoleId))
                      if (!selectedRole) return 'Select a role'
                      return (
                        <div className="flex items-center gap-2">
                          <div
                            className="w-2 h-2 rounded-full shrink-0"
                            style={{ backgroundColor: selectedRole.color }}
                          />
                          <span className="truncate">{selectedRole.name}</span>
                        </div>
                      )
                    })()}
                  </SelectValue>
                </SelectTrigger>
                <SelectContent>
                  {roles?.map((role) => (
                    <SelectItem key={role.id} value={role.id}>
                      <div className="flex items-center gap-2">
                        <div
                          className="w-2 h-2 rounded-full shrink-0"
                          style={{ backgroundColor: role.color }}
                        />
                        <span>{role.name}</span>
                        {role.description && (
                          <span className="text-muted-foreground text-xs ml-1">- {role.description}</span>
                        )}
                      </div>
                    </SelectItem>
                  ))}
                </SelectContent>
              </Select>
            </div>

            <div className="grid gap-2">
              <Label htmlFor="password" className="flex items-center justify-between">
                Password
                <ValidationIndicator 
                  error={errors.password} 
                  touched={touched.password || false} 
                  value={formData.password} 
                />
              </Label>
              <Input
                id="password"
                type="password"
                value={formData.password}
                onChange={(e) => setFormData({ ...formData, password: e.target.value })}
                onBlur={() => handleBlur('password')}
                className={cn(
                  touched.password && errors.password && 'border-destructive focus-visible:ring-destructive'
                )}
              />
              {formData.password && (
                <div className="space-y-1">
                  <div className="flex gap-1">
                    {[...Array(6)].map((_, i) => (
                      <div 
                        key={i} 
                        className={cn(
                          'h-1 flex-1 rounded-full bg-muted',
                          i < passwordStrength.score && passwordStrength.color
                        )} 
                      />
                    ))}
                  </div>
                  <p className="text-xs text-muted-foreground">
                    Password strength: {passwordStrength.label}
                  </p>
                </div>
              )}
              {touched.password && errors.password && (
                <p className="text-sm text-destructive flex items-center gap-1">
                  <AlertCircle className="h-3 w-3" />
                  {errors.password}
                </p>
              )}
            </div>

            <div className="grid gap-2">
              <Label htmlFor="confirmPassword" className="flex items-center justify-between">
                Confirm Password
                <ValidationIndicator 
                  error={errors.confirmPassword} 
                  touched={touched.confirmPassword || false} 
                  value={formData.confirmPassword} 
                />
              </Label>
              <Input
                id="confirmPassword"
                type="password"
                value={formData.confirmPassword}
                onChange={(e) => setFormData({ ...formData, confirmPassword: e.target.value })}
                onBlur={() => handleBlur('confirmPassword')}
                className={cn(
                  touched.confirmPassword && errors.confirmPassword && 'border-destructive focus-visible:ring-destructive'
                )}
              />
              {touched.confirmPassword && errors.confirmPassword && (
                <p className="text-sm text-destructive flex items-center gap-1">
                  <AlertCircle className="h-3 w-3" />
                  {errors.confirmPassword}
                </p>
              )}
            </div>
          </div>

          <DialogFooter>
            <Button type="button" variant="outline" onClick={() => onOpenChange(false)}>
              Cancel
            </Button>
            <Button type="submit" disabled={createMutation.isPending || !isValid}>
              {createMutation.isPending ? 'Creating...' : 'Create User'}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  )
}
