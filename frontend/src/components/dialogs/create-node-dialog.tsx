'use client'

import { useCallback, useState } from 'react'
import { useRouter } from 'next/navigation'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { formatMemory } from '@aelion/shared'
import type { NodeApiResponse } from '@/types/api-responses'
import { api, getApiErrorMessage } from '@/lib/api'
import { formatDateTime } from '@/lib/format-date'
import { usePanelSubscription } from '@/lib/rpc'
import { ActionButton, Divider, Field, InlineNotice, VantageModal } from '@/ui'
import { toast } from 'sonner'
import {
  ArrowLeft,
  ArrowRight,
  Check,
  CheckCircle2,
  ShieldCheck,
  Terminal,
} from 'lucide-react'
import { RegistrationTokenPicker } from '@/components/registration-token-picker'

interface CreateNodeDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
}

type Step = 'details' | 'register'

type CreatedNode = Pick<NodeApiResponse, 'id' | 'name' | 'hostname'>

export interface DetectedHardware {
  cores?: number
  memoryMb?: number
}

function safeParseInt(raw: string, fallback: number): number {
  const parsed = Number.parseInt(raw, 10)
  return Number.isNaN(parsed) ? fallback : parsed
}

export function readHardwareSummary(
  source:
    | {
        hardware?: { cpu?: { cores?: number }; memory?: { total?: number } } | null
        resources?: { cpu?: number; memory?: number } | null
      }
    | null
    | undefined,
): DetectedHardware | null {
  if (!source) return null
  const coresRaw = source.hardware?.cpu?.cores ?? source.resources?.cpu
  const memoryRaw = source.hardware?.memory?.total ?? source.resources?.memory
  const cores = typeof coresRaw === 'number' && coresRaw > 0 ? coresRaw : undefined
  const memoryMb = typeof memoryRaw === 'number' && memoryRaw > 0 ? memoryRaw : undefined
  if (cores === undefined && memoryMb === undefined) return null
  return { cores, memoryMb }
}

export function formatDetectedHardware(hw: DetectedHardware | null): string | null {
  if (!hw) return null
  const parts: string[] = []
  if (hw.cores !== undefined) {
    parts.push(`${hw.cores} CPU core${hw.cores === 1 ? '' : 's'}`)
  }
  if (hw.memoryMb !== undefined) {
    parts.push(`${formatMemory(hw.memoryMb)} RAM`)
  }
  return parts.length > 0 ? parts.join(' · ') : null
}

export function CreateNodeDialog({ open, onOpenChange }: CreateNodeDialogProps) {
  const router = useRouter()
  const queryClient = useQueryClient()
  const [step, setStep] = useState<Step>('details')
  const [createdNode, setCreatedNode] = useState<CreatedNode | null>(null)
  const [registrationToken, setRegistrationToken] = useState<string | null>(null)
  const [tokenExpiry, setTokenExpiry] = useState<string | null>(null)
  const [liveRegistered, setLiveRegistered] = useState(false)
  const [liveConnected, setLiveConnected] = useState(false)
  const [detectedHardware, setDetectedHardware] = useState<DetectedHardware | null>(null)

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
        prev ? { ...prev, name: variables.data.name, hostname: variables.data.hostname } : prev,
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
      setStep('register')
      toast.error(`Failed to generate token: ${getApiErrorMessage(error, 'Unknown error')}`)
    },
  })

  const syncHardwareFromCache = useCallback(
    (nodeId: string) => {
      const detail = queryClient.getQueryData<NodeApiResponse>(['node', nodeId])
      const list = queryClient.getQueryData<NodeApiResponse[]>(['nodes'])
      const match = detail ?? list?.find((entry) => entry.id === nodeId)
      const hw = readHardwareSummary(match)
      if (hw) {
        setDetectedHardware((prev) => ({
          cores: hw.cores ?? prev?.cores,
          memoryMb: hw.memoryMb ?? prev?.memoryMb,
        }))
      }
    },
    [queryClient],
  )

  const nodeId = createdNode?.id ?? ''

  usePanelSubscription(
    { nodeIds: nodeId ? [nodeId] : [], enabled: Boolean(open && step === 'register' && nodeId) },
    {
      onNodeRegistered: (data) => {
        if (data.nodeId !== nodeId) return
        setLiveRegistered(true)
        void queryClient.invalidateQueries({ queryKey: ['nodes'] })
        void queryClient.invalidateQueries({ queryKey: ['node', nodeId] })
      },
      onNodeConnected: (connectedNodeId) => {
        if (connectedNodeId !== nodeId) return
        setLiveRegistered(true)
        setLiveConnected(true)
        syncHardwareFromCache(nodeId)
        void queryClient.invalidateQueries({ queryKey: ['nodes'] })
        void queryClient.invalidateQueries({ queryKey: ['node', nodeId] })
      },
      onNodeDisconnected: (disconnectedNodeId) => {
        if (disconnectedNodeId !== nodeId) return
        setLiveConnected(false)
      },
      onNodeHardware: () => {
        if (!nodeId) return
        syncHardwareFromCache(nodeId)
        void queryClient.invalidateQueries({ queryKey: ['nodes'] })
        void queryClient.invalidateQueries({ queryKey: ['node', nodeId] })
      },
      onNodeUpdated: (protoNode) => {
        if (protoNode.id !== nodeId) return
        if (protoNode.isRegistered) setLiveRegistered(true)
        if (protoNode.isConnected) setLiveConnected(true)
        const hw = readHardwareSummary(protoNode)
        if (hw) {
          setDetectedHardware((prev) => ({
            cores: hw.cores ?? prev?.cores,
            memoryMb: hw.memoryMb ?? prev?.memoryMb,
          }))
        }
      },
      onNodeHeartbeat: (heartbeat) => {
        if (heartbeat.nodeId !== nodeId) return
        setLiveRegistered(true)
        setLiveConnected(true)
        const hw = readHardwareSummary(heartbeat)
        if (hw) {
          setDetectedHardware((prev) => ({
            cores: hw.cores ?? prev?.cores,
            memoryMb: hw.memoryMb ?? prev?.memoryMb,
          }))
        }
      },
    },
  )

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
    setLiveRegistered(false)
    setLiveConnected(false)
    setDetectedHardware(null)
  }

  const handleClose = () => {
    onOpenChange(false)
    setTimeout(resetForm, 200)
  }

  const handleGoToNode = () => {
    if (!createdNode) return
    const targetId = createdNode.id
    handleClose()
    router.push(`/nodes/${targetId}`)
  }

  const hardwareSummaryText = formatDetectedHardware(detectedHardware)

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

  const isDetails = step === 'details'

  return (
    <VantageModal
      open={open}
      onOpenChange={(next) => {
        if (!next) handleClose()
      }}
      size="md"
      className="sm:max-w-[600px]"
      title={isDetails ? 'Add Node' : 'Register Daemon'}
      icon={
        !isDetails ? (
          <ShieldCheck
            size={18}
            strokeWidth={1.5}
            className="text-[var(--ae-status-live)]"
            aria-hidden="true"
          />
        ) : undefined
      }
      description={
        isDetails ? (
          'Register a new daemon node to your cloud infrastructure.'
        ) : (
          <>
            Node{' '}
            <span className="font-medium text-[var(--ae-text-primary)]">{createdNode?.name}</span>{' '}
            created. Now register the daemon to establish secure communication.
          </>
        )
      }
      footer={
        isDetails ? (
          <>
            <ActionButton type="button" variant="secondary" onClick={handleClose}>
              Cancel
            </ActionButton>
            <ActionButton
              type="submit"
              form="create-node-form"
              variant="primary"
              loading={isSubmitting}
              trailingIcon={<ArrowRight size={16} strokeWidth={1.5} />}
            >
              {submitLabel}
            </ActionButton>
          </>
        ) : (
          <>
            <ActionButton
              type="button"
              variant="secondary"
              leadingIcon={<ArrowLeft size={16} strokeWidth={1.5} />}
              onClick={() => setStep('details')}
            >
              Back
            </ActionButton>
            <ActionButton type="button" variant="primary" onClick={handleClose}>
              Done
            </ActionButton>
          </>
        )
      }
    >
      {isDetails ? (
        <form id="create-node-form" onSubmit={handleSubmit}>
          <div className="space-y-4">
            {/* Step indicator */}
            <div className="flex items-center gap-2 text-[0.8125rem]">
              <div className="flex items-center gap-2">
                <div className="flex h-6 w-6 items-center justify-center rounded-full bg-[var(--ae-action-primary-bg)] text-[0.75rem] font-medium text-[var(--ae-action-primary-fg)]">
                  1
                </div>
                <span className="font-medium text-[var(--ae-text-primary)]">Node Details</span>
              </div>
              <ArrowRight
                size={14}
                strokeWidth={1.5}
                className="text-[var(--ae-text-muted)]"
                aria-hidden="true"
              />
              <div className="flex items-center gap-2 text-[var(--ae-text-muted)]">
                <div className="flex h-6 w-6 items-center justify-center rounded-full border border-[var(--ae-border-control)] text-[0.75rem]">
                  2
                </div>
                <span>Register Daemon</span>
              </div>
            </div>

            <Field
              id="name"
              label="Node Name"
              value={formData.name}
              onChange={(e) => setFormData({ ...formData, name: e.target.value })}
              placeholder="node-01"
              required
            />

            <Field
              id="hostname"
              label="Hostname / IP"
              value={formData.hostname}
              onChange={(e) => setFormData({ ...formData, hostname: e.target.value })}
              placeholder="node-01.example.com"
              hint="IP address or hostname of this machine. Proxies use it to reach the servers on this node."
              required
            />

            <Field
              id="location"
              label="Location (Optional)"
              value={formData.location}
              onChange={(e) => setFormData({ ...formData, location: e.target.value })}
              placeholder="US East, Europe West, etc."
            />

            <Divider />

            <div className="space-y-3">
              <div>
                <p className="text-[0.875rem] font-medium text-[var(--ae-text-primary)]">
                  Available Resources
                </p>
                <p className="mt-0.5 text-[0.75rem] text-[var(--ae-text-muted)]">
                  Only used until the node connects, then it reports its own CPU cores, memory and disk
                  size. You can limit what servers may use later in the resources of the node.
                </p>
              </div>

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
      ) : (
        <div className="min-w-0 space-y-4">
          {/* Step indicator */}
          <div className="flex items-center gap-2 text-[0.8125rem]">
            <div className="flex items-center gap-2 text-[var(--ae-text-muted)]">
              <div className="flex h-6 w-6 items-center justify-center rounded-full bg-[var(--ae-status-live-soft)] text-[var(--ae-status-live-soft-fg)]">
                <Check size={14} strokeWidth={1.5} aria-hidden="true" />
              </div>
              <span>Node Created</span>
            </div>
            <ArrowRight
              size={14}
              strokeWidth={1.5}
              className="text-[var(--ae-text-muted)]"
              aria-hidden="true"
            />
            <div className="flex items-center gap-2">
              <div className="flex h-6 w-6 items-center justify-center rounded-full bg-[var(--ae-action-primary-bg)] text-[0.75rem] font-medium text-[var(--ae-action-primary-fg)]">
                2
              </div>
              <span className="font-medium text-[var(--ae-text-primary)]">Register Daemon</span>
            </div>
          </div>

          {/* Live Onboarding Status Card */}
          <div
            data-testid="node-onboarding-status"
            className={
              liveConnected
                ? 'flex items-center justify-between gap-3 rounded-[var(--ae-radius-md)] border border-[var(--ae-status-live)] bg-[var(--ae-status-live-soft)] p-3 text-[var(--ae-status-live-soft-fg)]'
                : 'flex items-center justify-between gap-3 rounded-[var(--ae-radius-md)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-recessed)] p-3'
            }
          >
            <div className="flex min-w-0 items-center gap-2.5">
              {liveConnected ? (
                <CheckCircle2
                  size={18}
                  strokeWidth={1.5}
                  className="shrink-0 text-[var(--ae-status-live)]"
                  aria-hidden="true"
                />
              ) : (
                <span
                  aria-hidden="true"
                  className="h-2.5 w-2.5 shrink-0 animate-pulse rounded-full bg-[var(--ae-status-active)]"
                />
              )}
              <div className="min-w-0">
                <p className="text-[0.875rem] font-medium text-[var(--ae-text-primary)]">
                  {liveConnected
                    ? 'Registered & Connected!'
                    : liveRegistered
                      ? 'Registered — waiting for daemon connection...'
                      : 'Waiting for daemon connection...'}
                </p>
                <p className="truncate text-[0.75rem] text-[var(--ae-text-secondary)]">
                  {liveConnected
                    ? hardwareSummaryText
                      ? `Detected: ${hardwareSummaryText}`
                      : 'Daemon is online and ready to host servers.'
                    : 'Status updates automatically as soon as the daemon connects.'}
                </p>
              </div>
            </div>
            {liveConnected && createdNode && (
              <ActionButton
                type="button"
                size="sm"
                variant="primary"
                onClick={handleGoToNode}
                className="shrink-0"
                trailingIcon={<ArrowRight size={14} strokeWidth={1.5} />}
              >
                Go to Node
              </ActionButton>
            )}
          </div>

          {registrationToken ? (
            <>
              <div className="flex items-start gap-2.5 rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-recessed)] px-3 py-2.5 text-[0.8125rem] text-[var(--ae-text-secondary)]">
                <Terminal
                  size={16}
                  strokeWidth={1.5}
                  className="mt-0.5 shrink-0 text-[var(--ae-text-muted)]"
                  aria-hidden="true"
                />
                <span>
                  Run this on the machine that should become the node. It installs everything that is
                  missing and connects to this panel.
                </span>
              </div>

              <RegistrationTokenPicker token={registrationToken} />

              {tokenExpiry && (
                <p className="text-[0.75rem] tabular-nums text-[var(--ae-text-muted)]">
                  Token expires: {formatDateTime(tokenExpiry)}
                </p>
              )}

              <InlineNotice
                tone="warn"
                title="One-time registration token"
                description="This token can only be used once. Store it securely and do not share it."
              />
            </>
          ) : (
            <InlineNotice
              tone="fault"
              title="Registration token unavailable"
              description="Failed to generate registration token. You can generate one later from the node's Authentication menu."
            />
          )}
        </div>
      )}
    </VantageModal>
  )
}
