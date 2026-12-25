'use client'

import { useState } from 'react'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import type { NodeApiResponse } from '@/types/api-responses'
import { api, getApiErrorMessage } from '@/lib/api'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Alert, AlertDescription } from '@/components/ui/alert'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import { toast } from 'sonner'
import { ArrowRight, ArrowLeft, ShieldCheck, AlertTriangle, Terminal, Check } from 'lucide-react'
import { RegistrationTokenPicker } from '@/components/registration-token-picker'

interface CreateNodeDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
}

type Step = 'details' | 'register'

type CreatedNode = Pick<NodeApiResponse, 'id' | 'name' | 'hostname'>

function safeParseInt(raw: string, fallback: number): number {
  const parsed = Number.parseInt(raw, 10)
  return Number.isNaN(parsed) ? fallback : parsed
}

export function CreateNodeDialog({ open, onOpenChange }: CreateNodeDialogProps) {
  const queryClient = useQueryClient()
  const [step, setStep] = useState<Step>('details')
  const [createdNode, setCreatedNode] = useState<CreatedNode | null>(null)
  const [registrationToken, setRegistrationToken] = useState<string | null>(null)
  const [tokenExpiry, setTokenExpiry] = useState<string | null>(null)
  
  const [formData, setFormData] = useState({
    name: '',
    hostname: '',
    location: '',
    memory: 8192,
    disk: 102400,
  })

  const createMutation = useMutation({
    mutationFn: async (data: typeof formData) => {
      const payload = {
        name: data.name,
        hostname: data.hostname,
        location: data.location || undefined,
        resources: {
          memory: data.memory,
          disk: data.disk,
        },
        tags: [],
        reservedPorts: [],
      }
      const response = await api.post('/api/nodes', payload)
      return response.data
    },
    onSuccess: (response) => {
      toast.success('Node created successfully')
      void queryClient.invalidateQueries({ queryKey: ['nodes'] })
      setCreatedNode(response.data)
      // Auto-generate registration token
      generateToken.mutate(response.data.id)
    },
    onError: (error: unknown) => {
      toast.error(getApiErrorMessage(error, 'Failed to create node'))
    },
  })

  const updateCreatedMutation = useMutation({
    mutationFn: async ({ nodeId, data }: { nodeId: string; data: typeof formData }) => {
      const payload = {
        name: data.name,
        hostname: data.hostname,
        location: data.location || undefined,
        resources: {
          memory: data.memory,
          disk: data.disk,
        },
        tags: [],
        reservedPorts: [],
      }
      const response = await api.put(`/api/nodes/${nodeId}`, payload)
      return response.data
    },
    onSuccess: (_response, variables) => {
      toast.success('Node details updated')
      void queryClient.invalidateQueries({ queryKey: ['nodes'] })
      setCreatedNode((prev) =>
        prev
          ? { ...prev, name: variables.data.name, hostname: variables.data.hostname }
          : prev,
      )
      setStep('register')
    },
    onError: (error: unknown) => {
      toast.error(getApiErrorMessage(error, 'Failed to update node'))
    },
  })

  const generateToken = useMutation({
    mutationFn: async (nodeId: string) => {
      const response = await api.post(`/api/nodes/${nodeId}/registration-token`)
      return response.data
    },
    onSuccess: (response) => {
      setRegistrationToken(response.data.token)
      setTokenExpiry(response.data.expiresAt)
      setStep('register')
    },
    onError: (error: unknown) => {
      // Still move to register step but show error
      setStep('register')
      toast.error(`Failed to generate token: ${getApiErrorMessage(error, 'Unknown error')}`)
    },
  })

  const resetForm = () => {
    setFormData({
      name: '',
      hostname: '',
      location: '',
      memory: 8192,
      disk: 102400,
    })
    setStep('details')
    setCreatedNode(null)
    setRegistrationToken(null)
    setTokenExpiry(null)
  }

  const handleClose = () => {
    onOpenChange(false)
    setTimeout(resetForm, 200)
  }

  const handleSubmit = (e: React.FormEvent) => {
    e.preventDefault()
    if (createMutation.isPending || updateCreatedMutation.isPending || generateToken.isPending) {
      return
    }
    if (createdNode) {
      updateCreatedMutation.mutate({ nodeId: createdNode.id, data: formData })
      return
    }
    createMutation.mutate(formData)
  }

  const isSubmitting =
    createMutation.isPending || updateCreatedMutation.isPending || generateToken.isPending

  let submitLabel = createdNode ? 'Save & Continue' : 'Create & Continue'
  if (isSubmitting) {
    submitLabel = createdNode ? 'Saving...' : 'Creating...'
  }

  return (
    <Dialog open={open} onOpenChange={handleClose}>
      <DialogContent className="min-w-0 overflow-hidden sm:max-w-[600px]">
        {step === 'details' ? (
          <form onSubmit={handleSubmit}>
            <DialogHeader>
              <DialogTitle>Add Node</DialogTitle>
              <DialogDescription>
                Register a new daemon node to your cloud infrastructure.
              </DialogDescription>
            </DialogHeader>
            
            {/* Step indicator */}
            <div className="flex items-center gap-2 py-4 text-sm">
              <div className="flex items-center gap-2">
                <div className="flex h-6 w-6 items-center justify-center rounded-full bg-primary text-primary-foreground text-xs font-medium">
                  1
                </div>
                <span className="font-medium">Node Details</span>
              </div>
              <ArrowRight className="h-4 w-4 text-muted-foreground" />
              <div className="flex items-center gap-2 text-muted-foreground">
                <div className="flex h-6 w-6 items-center justify-center rounded-full border text-xs">
                  2
                </div>
                <span>Register Daemon</span>
              </div>
            </div>
            
            <div className="grid gap-3">
              <div className="grid gap-2">
                <Label htmlFor="name">Node Name</Label>
                <Input
                  id="name"
                  value={formData.name}
                  onChange={(e) => setFormData({ ...formData, name: e.target.value })}
                  placeholder="node-01"
                  required
                />
              </div>

              <div className="grid gap-2">
                <Label htmlFor="hostname">Hostname / IP</Label>
                <Input
                  id="hostname"
                  value={formData.hostname}
                  onChange={(e) => setFormData({ ...formData, hostname: e.target.value })}
                  placeholder="node-01.example.com"
                  required
                />
                <p className="text-xs text-muted-foreground">
                  Used for display and registration instructions. The daemon connects outbound to the panel.
                </p>
              </div>

              <div className="grid gap-2">
                <Label htmlFor="location">Location (Optional)</Label>
                <Input
                  id="location"
                  value={formData.location}
                  onChange={(e) => setFormData({ ...formData, location: e.target.value })}
                  placeholder="US East, Europe West, etc."
                />
              </div>

              <div className="border-t pt-4 mt-2">
                <Label className="text-sm font-medium">Available Resources</Label>
                <p className="text-xs text-muted-foreground mb-4">
                  Set memory and disk limits for this node. CPU core count is detected automatically when the daemon connects.
                </p>
                
                <div className="grid grid-cols-2 gap-4">
                  <div className="grid gap-2">
                    <Label htmlFor="memory">Memory (MB)</Label>
                    <Input
                      id="memory"
                      type="number"
                      min={512}
                      value={formData.memory}
                      onChange={(e) =>
                        setFormData({ ...formData, memory: safeParseInt(e.target.value, 512) })
                      }
                    />
                  </div>

                  <div className="grid gap-2">
                    <Label htmlFor="disk">Disk (MB)</Label>
                    <Input
                      id="disk"
                      type="number"
                      min={1024}
                      value={formData.disk}
                      onChange={(e) =>
                        setFormData({ ...formData, disk: safeParseInt(e.target.value, 1024) })
                      }
                    />
                  </div>
                </div>
              </div>
            </div>

            <DialogFooter className="mt-6">
              <Button type="button" variant="outline" onClick={handleClose}>
                Cancel
              </Button>
              <Button type="submit" disabled={isSubmitting}>
                {submitLabel}
                <ArrowRight className="h-4 w-4 ml-2" />
              </Button>
            </DialogFooter>
          </form>
        ) : (
          <>
            <DialogHeader>
              <DialogTitle className="flex items-center gap-2">
                <ShieldCheck className="h-5 w-5 text-success" />
                Register Daemon
              </DialogTitle>
              <DialogDescription>
                Node <span className="font-medium">{createdNode?.name}</span> created. Now register the daemon to establish secure communication.
              </DialogDescription>
            </DialogHeader>

            {/* Step indicator */}
            <div className="flex items-center gap-2 py-4 text-sm">
              <div className="flex items-center gap-2 text-muted-foreground">
                <div className="flex h-6 w-6 items-center justify-center rounded-full bg-success text-success-foreground text-xs">
                  <Check className="h-3.5 w-3.5" />
                </div>
                <span>Node Created</span>
              </div>
              <ArrowRight className="h-4 w-4 text-muted-foreground" />
              <div className="flex items-center gap-2">
                <div className="flex h-6 w-6 items-center justify-center rounded-full bg-primary text-primary-foreground text-xs font-medium">
                  2
                </div>
                <span className="font-medium">Register Daemon</span>
              </div>
            </div>

            <div className="min-w-0 space-y-3">
              {registrationToken ? (
                <>
                  <Alert>
                    <Terminal className="h-4 w-4" />
                    <AlertDescription>
                      Run the following on the node machine to complete registration.
                    </AlertDescription>
                  </Alert>

                  <RegistrationTokenPicker token={registrationToken} />

                  {tokenExpiry && (
                    <p className="text-xs text-muted-foreground">
                      Token expires: {new Date(tokenExpiry).toLocaleString()}
                    </p>
                  )}

                  <Alert variant="default" className="bg-warning/10 border-warning/20">
                    <AlertTriangle className="h-4 w-4 text-warning" />
                    <AlertDescription className="text-warning">
                      This token can only be used once. Store it securely and do not share it.
                    </AlertDescription>
                  </Alert>
                </>
              ) : (
                <Alert variant="destructive">
                  <AlertTriangle className="h-4 w-4" />
                  <AlertDescription>
                    Failed to generate registration token. You can generate one later from the node&apos;s Authentication menu.
                  </AlertDescription>
                </Alert>
              )}
            </div>

            <DialogFooter className="mt-6">
              <Button type="button" variant="outline" onClick={() => setStep('details')}>
                <ArrowLeft className="h-4 w-4 mr-2" />
                Back
              </Button>
              <Button type="button" onClick={handleClose}>
                Done
              </Button>
            </DialogFooter>
          </>
        )}
      </DialogContent>
    </Dialog>
  )
}
