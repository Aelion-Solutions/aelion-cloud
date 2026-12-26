'use client'

import { useState } from 'react'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import type { NodeApiResponse } from '@/types/api-responses'
import { api, getApiErrorMessage } from '@/lib/api'
import { ActionButton, Divider, Field, VantageModal } from '@/ui'
import { toast } from 'sonner'

interface EditNodeDialogProps {
  node: Pick<
    NodeApiResponse,
    'id' | 'name' | 'hostname' | 'location' | 'resources' | 'tags' | 'reservedPorts'
  > | null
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
    <EditNodeDialogContent
      key={dialogKey}
      node={node}
      open={open}
      onOpenChange={onOpenChange}
    />
  )
}

function EditNodeDialogContent({ node, open, onOpenChange }: EditNodeDialogProps) {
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
    <VantageModal
      open={open}
      onOpenChange={onOpenChange}
      size="md"
      className="sm:max-w-[600px]"
      title="Edit Node"
      description="Update node configuration."
      footer={
        <>
          <ActionButton type="button" variant="secondary" onClick={() => onOpenChange(false)}>
            Cancel
          </ActionButton>
          <ActionButton
            type="submit"
            form="edit-node-form"
            variant="primary"
            loading={updateMutation.isPending}
          >
            {updateMutation.isPending ? 'Saving...' : 'Save Changes'}
          </ActionButton>
        </>
      }
    >
      <form id="edit-node-form" onSubmit={handleSubmit}>
        <div className="space-y-4">
          <Field
            id="name"
            label="Node Name"
            value={formData.name}
            onChange={(e) => setFormData({ ...formData, name: e.target.value })}
            required
          />

          <Field
            id="hostname"
            label="Hostname / IP"
            value={formData.hostname}
            onChange={(e) => setFormData({ ...formData, hostname: e.target.value })}
            required
          />

          <Field
            id="location"
            label="Location"
            value={formData.location}
            onChange={(e) => setFormData({ ...formData, location: e.target.value })}
          />

          <Divider />

          <div className="space-y-3">
            <div>
              <p className="text-[0.875rem] font-medium text-[var(--ae-text-primary)]">
                Available Resources
              </p>
              <p className="mt-0.5 text-[0.75rem] text-[var(--ae-text-muted)]">
                CPU core count is reported by the daemon and cannot be edited here.
              </p>
            </div>

            <Field
              label="CPU Cores (detected)"
              value={
                node?.resources?.cpu ? String(node.resources.cpu) : 'Pending daemon connection'
              }
              disabled
              readOnly
            />

            <div className="grid grid-cols-2 gap-4">
              <Field
                id="memory"
                label="Memory (MB)"
                type="number"
                min={512}
                value={formData.memory}
                onChange={(e) =>
                  setFormData({ ...formData, memory: safeParseInt(e.target.value, 512) })
                }
              />

              <Field
                id="disk"
                label="Disk (MB)"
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
      </form>
    </VantageModal>
  )
}
