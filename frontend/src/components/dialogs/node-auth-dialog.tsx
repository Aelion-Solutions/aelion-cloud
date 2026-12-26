'use client'

import { useCallback, useState } from 'react'
import { useRouter } from 'next/navigation'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import * as TabsPrimitive from '@radix-ui/react-tabs'
import { formatRelativeTime, type ApiResponse, type Node } from '@aelion/shared'
import type { NodeApiResponse } from '@/types/api-responses'
import { api, getApiErrorMessage } from '@/lib/api'
import { formatDateTime } from '@/lib/format-date'
import { usePanelSubscription } from '@/lib/rpc'
import {
  formatDetectedHardware,
  readHardwareSummary,
  type DetectedHardware,
} from '@/components/dialogs/create-node-dialog'
import {
  ActionButton,
  ConfirmModal,
  Divider,
  InlineNotice,
  KeyValueRow,
  StatusMark,
  VantageModal,
} from '@/ui'
import { toast } from 'sonner'
import {
  AlertTriangle,
  ArrowRight,
  CheckCircle2,
  Clock,
  Key,
  Lock,
  RefreshCw,
  RotateCcw,
  Shield,
  ShieldAlert,
  ShieldCheck,
} from 'lucide-react'
import { cn } from '@/lib/utils'
import { RegistrationTokenPicker } from '@/components/registration-token-picker'

interface NodeAuthDialogProps {
  node: Pick<Node, 'id' | 'name' | 'hostname'>
  open: boolean
  onOpenChange: (open: boolean) => void
}

interface AuthStatus {
  nodeId: string
  nodeName: string
  isRegistered: boolean
  keyFingerprint: string | null
  keyCreatedAt: string | null
  keyRotationDue: string | null
  keyRotationOverdue: boolean
  lastAuthAt: string | null
  authFailures: number
  isLocked: boolean
  lockedUntil: string | null
  hasPendingToken: boolean
  tokenExpiresAt: string | null
}

interface RegistrationToken {
  token: string
  expiresAt: string
}

const TAB_TRIGGER_CLASS = cn(
  'inline-flex h-8 flex-1 items-center justify-center rounded-[var(--ae-radius-sm)] px-3 text-[0.8125rem] font-medium text-[var(--ae-text-secondary)]',
  'transition-[background-color,color] duration-[var(--ae-duration-fast)] ease-[var(--ae-ease)]',
  'hover:text-[var(--ae-text-primary)]',
  'data-[state=active]:bg-[var(--ae-bg-surface)] data-[state=active]:text-[var(--ae-text-primary)] data-[state=active]:shadow-xs',
)

export function NodeAuthDialog({ node, open, onOpenChange }: NodeAuthDialogProps) {
  const router = useRouter()
  const queryClient = useQueryClient()
  const [generatedToken, setGeneratedToken] = useState<RegistrationToken | null>(null)
  const [revokeConfirmOpen, setRevokeConfirmOpen] = useState(false)
  const [liveRegistered, setLiveRegistered] = useState(false)
  const [liveConnected, setLiveConnected] = useState(false)
  const [detectedHardware, setDetectedHardware] = useState<DetectedHardware | null>(null)

  const syncHardwareFromCache = useCallback(() => {
    const detail = queryClient.getQueryData<NodeApiResponse>(['node', node.id])
    const list = queryClient.getQueryData<NodeApiResponse[]>(['nodes'])
    const match = detail ?? list?.find((entry) => entry.id === node.id)
    const hw = readHardwareSummary(match)
    if (hw) {
      setDetectedHardware((prev) => ({
        cores: hw.cores ?? prev?.cores,
        memoryMb: hw.memoryMb ?? prev?.memoryMb,
      }))
    }
  }, [queryClient, node.id])

  usePanelSubscription(
    { nodeIds: node.id ? [node.id] : [], enabled: Boolean(open && node.id) },
    {
      onNodeRegistered: (data) => {
        if (data.nodeId !== node.id) return
        setLiveRegistered(true)
        void queryClient.invalidateQueries({ queryKey: ['node-auth-status', node.id] })
        void queryClient.invalidateQueries({ queryKey: ['node', node.id] })
        void queryClient.invalidateQueries({ queryKey: ['nodes'] })
      },
      onNodeConnected: (connectedNodeId) => {
        if (connectedNodeId !== node.id) return
        setLiveRegistered(true)
        setLiveConnected(true)
        syncHardwareFromCache()
        void queryClient.invalidateQueries({ queryKey: ['node-auth-status', node.id] })
        void queryClient.invalidateQueries({ queryKey: ['node', node.id] })
        void queryClient.invalidateQueries({ queryKey: ['nodes'] })
      },
      onNodeDisconnected: (disconnectedNodeId) => {
        if (disconnectedNodeId !== node.id) return
        setLiveConnected(false)
      },
      onNodeHardware: () => {
        syncHardwareFromCache()
        void queryClient.invalidateQueries({ queryKey: ['node', node.id] })
        void queryClient.invalidateQueries({ queryKey: ['nodes'] })
      },
      onNodeUpdated: (protoNode) => {
        if (protoNode.id !== node.id) return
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
        if (heartbeat.nodeId !== node.id) return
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

  const {
    data: authStatus,
    isLoading: statusLoading,
    refetch: refetchStatus,
  } = useQuery({
    queryKey: ['node-auth-status', node.id],
    queryFn: async () => {
      const response = await api.get<ApiResponse<AuthStatus>>(`/api/nodes/${node.id}/auth-status`)
      return response.data.data as AuthStatus
    },
    enabled: open,
  })

  const generateTokenMutation = useMutation({
    mutationFn: async () => {
      const response = await api.post<ApiResponse<RegistrationToken>>(
        `/api/nodes/${node.id}/registration-token`,
      )
      return response.data.data as RegistrationToken
    },
    onSuccess: (data) => {
      setGeneratedToken(data)
      setLiveRegistered(false)
      setLiveConnected(false)
      setDetectedHardware(null)
      toast.success('Registration token generated')
      void refetchStatus()
    },
    onError: (error: unknown) => {
      toast.error(getApiErrorMessage(error, 'Failed to generate token'))
    },
  })

  const revokeMutation = useMutation({
    mutationFn: async () => {
      const response = await api.post(`/api/nodes/${node.id}/revoke`)
      return response.data
    },
    onSuccess: () => {
      toast.success('Node registration revoked')
      setGeneratedToken(null)
      setLiveRegistered(false)
      setLiveConnected(false)
      setDetectedHardware(null)
      setRevokeConfirmOpen(false)
      void queryClient.invalidateQueries({ queryKey: ['nodes'] })
      void refetchStatus()
    },
    onError: (error: unknown) => {
      setRevokeConfirmOpen(false)
      toast.error(getApiErrorMessage(error, 'Failed to revoke registration'))
    },
  })

  const formatDate = (dateStr: string | null) => {
    if (!dateStr) return 'Never'
    return formatDateTime(dateStr)
  }

  const hardwareSummaryText = formatDetectedHardware(detectedHardware)

  const handleGoToNode = () => {
    onOpenChange(false)
    router.push(`/nodes/${node.id}`)
  }

  return (
    <>
      <VantageModal
        open={open}
        onOpenChange={onOpenChange}
        size="md"
        className="sm:max-w-[600px]"
        title="Node Authentication"
        icon={
          <Shield
            size={18}
            strokeWidth={1.5}
            className="text-[var(--ae-text-secondary)]"
            aria-hidden="true"
          />
        }
        description={
          <>
            Manage authentication for{' '}
            <span className="font-medium text-[var(--ae-text-primary)]">{node.name}</span>
          </>
        }
        footer={
          <ActionButton variant="secondary" onClick={() => onOpenChange(false)}>
            Close
          </ActionButton>
        }
      >
        <TabsPrimitive.Root defaultValue="status" className="w-full">
          <TabsPrimitive.List className="grid w-full grid-cols-2 gap-1 rounded-[var(--ae-radius-seg)] bg-[var(--ae-bg-recessed)] p-1">
            <TabsPrimitive.Trigger value="status" className={TAB_TRIGGER_CLASS}>
              Status
            </TabsPrimitive.Trigger>
            <TabsPrimitive.Trigger value="register" className={TAB_TRIGGER_CLASS}>
              Register
            </TabsPrimitive.Trigger>
          </TabsPrimitive.List>

          <TabsPrimitive.Content value="status" className="mt-4 space-y-4">
            {statusLoading ? (
              <div className="flex items-center justify-center py-8">
                <RefreshCw
                  size={20}
                  strokeWidth={1.5}
                  className="animate-spin text-[var(--ae-text-muted)]"
                  aria-hidden="true"
                />
              </div>
            ) : authStatus ? (
              <>
                {/* Registration Status */}
                <div className="flex items-center justify-between gap-3 rounded-[var(--ae-radius-md)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-recessed)] p-4">
                  <div className="flex items-center gap-3">
                    {authStatus.isRegistered ? (
                      <ShieldCheck
                        size={28}
                        strokeWidth={1.5}
                        className="shrink-0 text-[var(--ae-status-live)]"
                        aria-hidden="true"
                      />
                    ) : (
                      <ShieldAlert
                        size={28}
                        strokeWidth={1.5}
                        className="shrink-0 text-[var(--ae-status-warn)]"
                        aria-hidden="true"
                      />
                    )}
                    <div>
                      <p className="text-[0.875rem] font-medium text-[var(--ae-text-primary)]">
                        {authStatus.isRegistered ? 'Registered' : 'Not Registered'}
                      </p>
                      <p className="text-[0.8125rem] text-[var(--ae-text-secondary)]">
                        {authStatus.isRegistered
                          ? 'Node is authenticated and can connect'
                          : 'Node needs to be registered to connect'}
                      </p>
                    </div>
                  </div>
                  <StatusMark
                    variant="tag"
                    tone={authStatus.isRegistered ? 'live' : 'neutral'}
                    label={authStatus.isRegistered ? 'Active' : 'Pending'}
                  />
                </div>

                {/* Key Information */}
                {authStatus.isRegistered && (
                  <div className="space-y-2">
                    <h4 className="flex items-center gap-2 text-[0.8125rem] font-medium text-[var(--ae-text-primary)]">
                      <Key
                        size={15}
                        strokeWidth={1.5}
                        className="text-[var(--ae-text-muted)]"
                        aria-hidden="true"
                      />
                      Key Information
                    </h4>
                    <div className="rounded-[var(--ae-radius-md)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)] px-3.5">
                      <KeyValueRow
                        label="Fingerprint"
                        mono
                        value={`${authStatus.keyFingerprint?.substring(0, 16) || 'N/A'}...`}
                      />
                      <KeyValueRow
                        label="Created"
                        mono
                        value={formatDate(authStatus.keyCreatedAt)}
                      />
                      <KeyValueRow
                        label="Rotation Due"
                        mono
                        value={
                          <span
                            className={cn(
                              'inline-flex items-center gap-1',
                              authStatus.keyRotationOverdue && 'text-[var(--ae-status-warn)]',
                            )}
                          >
                            {formatDate(authStatus.keyRotationDue)}
                            {authStatus.keyRotationOverdue && (
                              <AlertTriangle size={12} strokeWidth={1.5} aria-hidden="true" />
                            )}
                          </span>
                        }
                      />
                      <KeyValueRow
                        label="Last Auth"
                        mono
                        value={formatDate(authStatus.lastAuthAt)}
                      />
                    </div>
                  </div>
                )}

                {/* Security Status */}
                <div className="space-y-2">
                  <h4 className="flex items-center gap-2 text-[0.8125rem] font-medium text-[var(--ae-text-primary)]">
                    <Lock
                      size={15}
                      strokeWidth={1.5}
                      className="text-[var(--ae-text-muted)]"
                      aria-hidden="true"
                    />
                    Security Status
                  </h4>
                  <div className="rounded-[var(--ae-radius-md)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)] px-3.5">
                    <KeyValueRow
                      label="Failed Attempts"
                      mono
                      value={
                        <span
                          className={cn(
                            authStatus.authFailures > 0 && 'text-[var(--ae-status-warn)]',
                            authStatus.authFailures >= 3 && 'text-[var(--ae-status-fault)]',
                          )}
                        >
                          {authStatus.authFailures}
                        </span>
                      }
                    />
                  </div>
                  {authStatus.isLocked && (
                    <InlineNotice
                      tone="fault"
                      title="Node Locked"
                      description={`This node is locked until ${formatDate(authStatus.lockedUntil)} (${formatRelativeTime(authStatus.lockedUntil)}) due to too many failed attempts.`}
                    />
                  )}
                </div>

                {/* Key Rotation Warning */}
                {authStatus.keyRotationOverdue && (
                  <InlineNotice
                    tone="warn"
                    title="Key Rotation Recommended"
                    description="The authentication keys for this node are overdue for rotation. Consider rotating keys for better security."
                  />
                )}

                {/* Actions */}
                {authStatus.isRegistered && (
                  <>
                    <Divider />
                    <div className="flex justify-end gap-2">
                      <ActionButton
                        variant="secondary"
                        size="sm"
                        leadingIcon={<RefreshCw size={14} strokeWidth={1.5} />}
                        onClick={() => void refetchStatus()}
                      >
                        Refresh
                      </ActionButton>
                      <ActionButton
                        variant="danger-outline"
                        size="sm"
                        leadingIcon={<RotateCcw size={14} strokeWidth={1.5} />}
                        onClick={() => setRevokeConfirmOpen(true)}
                        disabled={revokeMutation.isPending}
                      >
                        Revoke Registration
                      </ActionButton>
                    </div>
                  </>
                )}
              </>
            ) : (
              <p className="py-8 text-center text-[0.875rem] text-[var(--ae-text-muted)]">
                Failed to load authentication status
              </p>
            )}
          </TabsPrimitive.Content>

          <TabsPrimitive.Content value="register" className="mt-4 min-w-0 space-y-4">
            {generatedToken ? (
              <>
                <div
                  data-testid="node-auth-onboarding-status"
                  className={cn(
                    'flex items-center justify-between gap-3 rounded-[var(--ae-radius-md)] border p-3',
                    liveConnected
                      ? 'border-[var(--ae-status-live)] bg-[var(--ae-status-live-soft)] text-[var(--ae-status-live-soft-fg)]'
                      : 'border-[var(--ae-border-subtle)] bg-[var(--ae-bg-recessed)]',
                  )}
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
                            : 'Daemon is online and connected to the panel.'
                          : 'Status updates automatically as soon as the daemon connects.'}
                      </p>
                    </div>
                  </div>
                  {liveConnected && (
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

                <InlineNotice
                  tone="active"
                  title="Registration Token Generated"
                  description={`This token expires ${formatRelativeTime(generatedToken.expiresAt)}. Use it only once to register the daemon.`}
                />

                <RegistrationTokenPicker token={generatedToken.token} />

                <div className="flex items-center gap-2 text-[0.8125rem] tabular-nums text-[var(--ae-text-muted)]">
                  <Clock size={14} strokeWidth={1.5} className="shrink-0" aria-hidden="true" />
                  <span>Expires: {formatDate(generatedToken.expiresAt)}</span>
                </div>

                <ActionButton
                  variant="secondary"
                  className="w-full"
                  onClick={() => setGeneratedToken(null)}
                >
                  Generate New Token
                </ActionButton>
              </>
            ) : (
              <>
                <div className="space-y-3 py-5 text-center">
                  <div className="mx-auto flex h-12 w-12 items-center justify-center rounded-[var(--ae-radius-md)] bg-[var(--ae-bg-recessed)]">
                    <Key
                      size={22}
                      strokeWidth={1.5}
                      className="text-[var(--ae-text-muted)]"
                      aria-hidden="true"
                    />
                  </div>
                  <div>
                    <h3 className="text-[0.9375rem] font-medium text-[var(--ae-text-primary)]">
                      Generate Registration Token
                    </h3>
                    <p className="mt-1 text-[0.8125rem] text-[var(--ae-text-secondary)]">
                      Create a one-time token to register the daemon on this node. The token will
                      expire after 1 hour.
                    </p>
                  </div>
                </div>

                {authStatus?.isRegistered && (
                  <InlineNotice
                    tone="warn"
                    title="Node Already Registered"
                    description="This node is already registered. Generating a new token will invalidate the current registration when used."
                  />
                )}

                {authStatus?.hasPendingToken && (
                  <InlineNotice
                    tone="active"
                    title="Pending Token"
                    description={`A registration token was already generated and expires ${formatRelativeTime(authStatus.tokenExpiresAt)}. Generating a new token will invalidate the previous one.`}
                  />
                )}

                <ActionButton
                  variant="primary"
                  className="w-full"
                  onClick={() => generateTokenMutation.mutate()}
                  loading={generateTokenMutation.isPending}
                  leadingIcon={<Key size={16} strokeWidth={1.5} />}
                >
                  {generateTokenMutation.isPending
                    ? 'Generating...'
                    : 'Generate Registration Token'}
                </ActionButton>
              </>
            )}
          </TabsPrimitive.Content>
        </TabsPrimitive.Root>
      </VantageModal>

      <ConfirmModal
        open={revokeConfirmOpen}
        onOpenChange={(next) => {
          if (!revokeMutation.isPending) setRevokeConfirmOpen(next)
        }}
        title="Revoke node registration?"
        description={
          <>
            Revoking registration for{' '}
            <span className="font-medium text-[var(--ae-text-primary)]">{node.name}</span> will
            disconnect the daemon and invalidate its current credentials. You will need to generate
            a new registration token to reconnect this node.
          </>
        }
        destructive
        loading={revokeMutation.isPending}
        confirmLabel={revokeMutation.isPending ? 'Revoking…' : 'Confirm Revoke'}
        onConfirm={() => revokeMutation.mutate()}
      />
    </>
  )
}
