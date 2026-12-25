'use client'

import { useState } from 'react'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import type { NodeApiResponse } from '@/types/api-responses'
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
import { toast } from 'sonner'

interface EditNodeDialogProps {
  node: Pick<NodeApiResponse, 'id' | 'name' | 'hostname' | 'location' | 'resources' | 'tags' | 'reservedPorts'> | null
  open: boolean
  onOpenChange: (open: boolean) => void
}

interface EditNodeFormData {
  name: string
  hostname: string
  location: string
  memory: number
  disk: number
}

function safeParseInt(raw: string, fallback: number): number {
  const parsed = Number.parseInt(raw, 10)
  return Number.isNaN(parsed) ? fallback : parsed
}

function getInitialNodeFormData(node: EditNodeDialogProps['node']): EditNodeFormData {
  return {
    name: node?.name || '',
    hostname: node?.hostname || '',
    location: node?.location || '',
    memory: node?.resources?.memory || 8192,
    disk: node?.resources?.disk || 102400,
  }
}

export function EditNodeDialog({ node, open, onOpenChange }: EditNodeDialogProps) {
  const dialogKey = `${node?.id ?? 'none'}-${open ? 'open' : 'closed'}`

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <EditNodeDialogContent key={dialogKey} node={node} onOpenChange={onOpenChange} />
    </Dialog>
  )
}

function EditNodeDialogContent({ node, onOpenChange }: Pick<EditNodeDialogProps, 'node' | 'onOpenChange'>) {
  const queryClient = useQueryClient()
  const [formData, setFormData] = useState<EditNodeFormData>(() => getInitialNodeFormData(node))

  const updateMutation = useMutation({
    mutationFn: async (data: typeof formData) => {
      if (!node) {
        throw new Error('No node selected')
      }

      const payload = {
        name: data.name,
        hostname: data.hostname,
        location: data.location || undefined,
        resources: {
          memory: data.memory,
          disk: data.disk,
        },
        tags: node.tags,
        reservedPorts: node.reservedPorts,
      }
      const response = await api.put(`/api/nodes/${node.id}`, {
        ...payload,
      })
      return response.data
    },
    onSuccess: () => {
      toast.success('Node updated successfully')
      void queryClient.invalidateQueries({ queryKey: ['nodes'] })
      onOpenChange(false)
    },
    onError: (error: unknown) => {
      toast.error(getApiErrorMessage(error, 'Failed to update node'))
    },
  })

  const handleSubmit = (e: React.FormEvent) => {
    e.preventDefault()
    updateMutation.mutate(formData)
  }

  return (
      <DialogContent className="sm:max-w-[600px]">
        <form onSubmit={handleSubmit}>
          <DialogHeader>
            <DialogTitle>Edit Node</DialogTitle>
            <DialogDescription>
              Update node configuration.
            </DialogDescription>
          </DialogHeader>
          
          <div className="grid gap-3 py-3">
            <div className="grid gap-2">
              <Label htmlFor="name">Node Name</Label>
              <Input
                id="name"
                value={formData.name}
                onChange={(e) => setFormData({ ...formData, name: e.target.value })}
                required
              />
            </div>

            <div className="grid gap-2">
              <Label htmlFor="hostname">Hostname / IP</Label>
              <Input
                id="hostname"
                value={formData.hostname}
                onChange={(e) => setFormData({ ...formData, hostname: e.target.value })}
                required
              />
            </div>

            <div className="grid gap-2">
              <Label htmlFor="location">Location</Label>
              <Input
                id="location"
                value={formData.location}
                onChange={(e) => setFormData({ ...formData, location: e.target.value })}
              />
            </div>

            <div className="border-t pt-4 mt-2">
              <Label className="text-sm font-medium">Available Resources</Label>
              <p className="text-xs text-muted-foreground mt-1 mb-4">
                CPU core count is reported by the daemon and cannot be edited here.
              </p>
              
              <div className="grid gap-2 mb-4">
                <Label>CPU Cores (detected)</Label>
                <Input
                  value={node?.resources?.cpu ? String(node.resources.cpu) : 'Pending daemon connection'}
                  disabled
                  readOnly
                />
              </div>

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
