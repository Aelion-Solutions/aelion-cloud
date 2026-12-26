'use client'

import { useCallback, useState } from 'react'
import { useRouter } from 'next/navigation'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { formatRelativeTime, type ApiResponse, type Node } from '@aelion/shared'
import type { NodeApiResponse } from '@/types/api-responses'
import { api, getApiErrorMessage } from '@/lib/api'
import { usePanelSubscription } from '@/lib/rpc'
import {
  formatDetectedHardware,
  readHardwareSummary,
  type DetectedHardware,
} from '@/components/dialogs/create-node-dialog'
import { Button } from '@/components/ui/button'
import { Badge } from '@/components/ui/badge'
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from '@/components/ui/alert-dialog'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import {
  Alert,
  AlertDescription,
  AlertTitle,
} from '@/components/ui/alert'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { toast } from 'sonner'
import { 
  Key, 
  Shield, 
  ShieldAlert, 
  ShieldCheck,
  RefreshCw,
  Clock,
  AlertTriangle,
  Lock,
  RotateCcw,
  ArrowRight,
  CheckCircle2,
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

  const { data: authStatus, isLoading: statusLoading, refetch: refetchStatus } = useQuery({
    queryKey: ['node-auth-status', node.id],
    queryFn: async () => {
      const response = await api.get<ApiResponse<AuthStatus>>(`/api/nodes/${node.id}/auth-status`)
      return response.data.data as AuthStatus
    },
    enabled: open,
  })

  const generateTokenMutation = useMutation({
    mutationFn: async () => {
      const response = await api.post<ApiResponse<RegistrationToken>>(`/api/nodes/${node.id}/registration-token`)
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
    return new Date(dateStr).toLocaleString()
  }

  const hardwareSummaryText = formatDetectedHardware(detectedHardware)

  const handleGoToNode = () => {
    onOpenChange(false)
    router.push(`/nodes/${node.id}`)
  }

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="sm:max-w-[600px] min-w-0 overflow-hidden">
        <DialogHeader>
          <DialogTitle className="flex items-center gap-2">
            <Shield className="h-5 w-5" />
            Node Authentication
          </DialogTitle>
          <DialogDescription>
            Manage authentication for <span className="font-medium">{node.name}</span>
          </DialogDescription>
        </DialogHeader>

        <Tabs defaultValue="status" className="w-full">
          <TabsList className="grid w-full grid-cols-2">
            <TabsTrigger value="status">Status</TabsTrigger>
            <TabsTrigger value="register">Register</TabsTrigger>
          </TabsList>

          <TabsContent value="status" className="space-y-3 mt-4">
            {statusLoading ? (
              <div className="flex items-center justify-center py-8">
                <RefreshCw className="h-6 w-6 animate-spin text-muted-foreground" />
              </div>
            ) : authStatus ? (
              <>
                {/* Registration Status */}
                <div className="flex items-center justify-between p-4 rounded-lg border bg-muted/50">
                  <div className="flex items-center gap-3">
                    {authStatus.isRegistered ? (
                      <ShieldCheck className="h-8 w-8 text-success" />
                    ) : (
                      <ShieldAlert className="h-8 w-8 text-warning" />
                    )}
                    <div>
                      <p className="font-medium">
                        {authStatus.isRegistered ? 'Registered' : 'Not Registered'}
                      </p>
                      <p className="text-sm text-muted-foreground">
                        {authStatus.isRegistered 
                          ? 'Node is authenticated and can connect'
                          : 'Node needs to be registered to connect'
                        }
                      </p>
                    </div>
                  </div>
                  <Badge variant={authStatus.isRegistered ? 'default' : 'secondary'}>
                    {authStatus.isRegistered ? 'Active' : 'Pending'}
                  </Badge>
                </div>

                {/* Key Information */}
                {authStatus.isRegistered && (
                  <div className="space-y-3">
                    <h4 className="text-sm font-medium flex items-center gap-2">
                      <Key className="h-4 w-4" />
                      Key Information
                    </h4>
                    <div className="grid gap-2 text-sm">
                      <div className="flex justify-between py-1 border-b">
                        <span className="text-muted-foreground">Fingerprint</span>
                        <code className="text-xs bg-muted px-2 py-0.5 rounded">
                          {authStatus.keyFingerprint?.substring(0, 16) || 'N/A'}...
                        </code>
                      </div>
                      <div className="flex justify-between py-1 border-b">
                        <span className="text-muted-foreground">Created</span>
                        <span>{formatDate(authStatus.keyCreatedAt)}</span>
                      </div>
                      <div className="flex justify-between py-1 border-b">
                        <span className="text-muted-foreground">Rotation Due</span>
                        <span className={cn(
                          authStatus.keyRotationOverdue && 'text-warning'
                        )}>
                          {formatDate(authStatus.keyRotationDue)}
                          {authStatus.keyRotationOverdue && (
                            <AlertTriangle className="h-3 w-3 inline ml-1" />
                          )}
                        </span>
                      </div>
                      <div className="flex justify-between py-1 border-b">
                        <span className="text-muted-foreground">Last Auth</span>
                        <span>{formatDate(authStatus.lastAuthAt)}</span>
                      </div>
                    </div>
                  </div>
                )}

                {/* Security Status */}
                <div className="space-y-3">
                  <h4 className="text-sm font-medium flex items-center gap-2">
                    <Lock className="h-4 w-4" />
                    Security Status
                  </h4>
                  <div className="grid gap-2 text-sm">
                    <div className="flex justify-between py-1 border-b">
                      <span className="text-muted-foreground">Failed Attempts</span>
                      <span className={cn(
                        authStatus.authFailures > 0 && 'text-warning',
                        authStatus.authFailures >= 3 && 'text-destructive'
                      )}>
                        {authStatus.authFailures}
                      </span>
                    </div>
                    {authStatus.isLocked && (
                      <Alert variant="destructive" className="mt-2">
                        <Lock className="h-4 w-4" />
                        <AlertTitle>Node Locked</AlertTitle>
                        <AlertDescription>
                          This node is locked until {formatDate(authStatus.lockedUntil)} 
                          ({formatRelativeTime(authStatus.lockedUntil)}) due to too many failed attempts.
                        </AlertDescription>
                      </Alert>
                    )}
                  </div>
                </div>

                {/* Key Rotation Warning */}
                {authStatus.keyRotationOverdue && (
                  <Alert variant="default" className="border-warning/50 bg-warning/10">
                    <AlertTriangle className="h-4 w-4 text-warning" />
                    <AlertTitle className="text-warning">Key Rotation Recommended</AlertTitle>
                    <AlertDescription>
                      The authentication keys for this node are overdue for rotation.
                      Consider rotating keys for better security.
                    </AlertDescription>
                  </Alert>
                )}

                {/* Actions */}
                {authStatus.isRegistered && (
                  <div className="flex justify-end gap-2 pt-4 border-t">
                    <Button
                      variant="outline"
                      size="sm"
                      onClick={() => void refetchStatus()}
                    >
                      <RefreshCw className="h-4 w-4 mr-2" />
                      Refresh
                    </Button>
                    <Button
                      variant="destructive"
                      size="sm"
                      onClick={() => setRevokeConfirmOpen(true)}
                      disabled={revokeMutation.isPending}
                    >
                      <RotateCcw className="h-4 w-4 mr-2" />
                      Revoke Registration
                    </Button>
                  </div>
                )}
              </>
            ) : (
              <p className="text-center text-muted-foreground py-8">
                Failed to load authentication status
              </p>
            )}
          </TabsContent>

          <TabsContent value="register" className="mt-4 min-w-0 space-y-3">
            {generatedToken ? (
              <>
                <div
                  data-testid="node-auth-onboarding-status"
                  className={cn(
                    'flex items-center justify-between gap-3 rounded-lg border p-3',
                    liveConnected ? 'border-success/40 bg-success/10' : 'bg-muted/40',
                  )}
                >
                  <div className="flex items-center gap-2.5 min-w-0">
                    {liveConnected ? (
                      <CheckCircle2 className="h-5 w-5 shrink-0 text-success" />
                    ) : (
                      <span
                        aria-hidden="true"
                        className="h-2.5 w-2.5 shrink-0 rounded-full bg-primary animate-pulse"
                      />
                    )}
                    <div className="min-w-0">
                      <p className="text-sm font-medium">
                        {liveConnected
                          ? 'Registered & Connected!'
                          : liveRegistered
                            ? 'Registered — waiting for daemon connection...'
                            : 'Waiting for daemon connection...'}
                      </p>
                      <p className="text-xs text-muted-foreground truncate">
                        {liveConnected
                          ? hardwareSummaryText
                            ? `Detected: ${hardwareSummaryText}`
                            : 'Daemon is online and connected to the panel.'
                          : 'Status updates automatically as soon as the daemon connects.'}
                      </p>
                    </div>
                  </div>
                  {liveConnected && (
                    <Button type="button" size="sm" onClick={handleGoToNode} className="shrink-0">
                      Go to Node
                      <ArrowRight className="h-3.5 w-3.5 ml-1.5" />
                    </Button>
                  )}
                </div>

                <Alert>
                  <Key className="h-4 w-4" />
                  <AlertTitle>Registration Token Generated</AlertTitle>
                  <AlertDescription>
                    This token expires {formatRelativeTime(generatedToken.expiresAt)}.
                    Use it only once to register the daemon.
                  </AlertDescription>
                </Alert>

                <RegistrationTokenPicker token={generatedToken.token} />

                <div className="flex items-center gap-2 text-sm text-muted-foreground">
                  <Clock className="h-4 w-4 shrink-0" />
                  <span>Expires: {formatDate(generatedToken.expiresAt)}</span>
                </div>

                <Button
                  variant="outline"
                  className="w-full"
                  onClick={() => setGeneratedToken(null)}
                >
                  Generate New Token
                </Button>
              </>
            ) : (
              <>
                <div className="text-center py-6 space-y-3">
                  <div className="mx-auto w-12 h-12 rounded-full bg-muted flex items-center justify-center">
                    <Key className="h-6 w-6 text-muted-foreground" />
                  </div>
                  <div>
                    <h3 className="font-medium">Generate Registration Token</h3>
                    <p className="text-sm text-muted-foreground mt-1">
                      Create a one-time token to register the daemon on this node.
                      The token will expire after 1 hour.
                    </p>
                  </div>
                </div>

                {authStatus?.isRegistered && (
                  <Alert variant="default" className="border-warning/50 bg-warning/10">
                    <AlertTriangle className="h-4 w-4 text-warning" />
                    <AlertTitle className="text-warning">Node Already Registered</AlertTitle>
                    <AlertDescription>
                      This node is already registered. Generating a new token will
                      invalidate the current registration when used.
                    </AlertDescription>
                  </Alert>
                )}

                {authStatus?.hasPendingToken && (
                  <Alert>
                    <Clock className="h-4 w-4" />
                    <AlertTitle>Pending Token</AlertTitle>
                    <AlertDescription>
                      A registration token was already generated and expires{' '}
                      {formatRelativeTime(authStatus.tokenExpiresAt)}.
                      Generating a new token will invalidate the previous one.
                    </AlertDescription>
                  </Alert>
                )}

                <Button
                  className="w-full"
                  onClick={() => generateTokenMutation.mutate()}
                  disabled={generateTokenMutation.isPending}
                >
                  {generateTokenMutation.isPending ? (
                    <>
                      <RefreshCw className="h-4 w-4 mr-2 animate-spin" />
                      Generating...
                    </>
                  ) : (
                    <>
                      <Key className="h-4 w-4 mr-2" />
                      Generate Registration Token
                    </>
                  )}
                </Button>
              </>
            )}
          </TabsContent>
        </Tabs>

        <DialogFooter>
          <Button variant="outline" onClick={() => onOpenChange(false)}>
            Close
          </Button>
        </DialogFooter>
      </DialogContent>

      <AlertDialog
        open={revokeConfirmOpen}
        onOpenChange={(next) => {
          if (!revokeMutation.isPending) setRevokeConfirmOpen(next)
        }}
      >
        <AlertDialogContent>
          <AlertDialogHeader>
            <AlertDialogTitle>Revoke node registration?</AlertDialogTitle>
            <AlertDialogDescription>
              Revoking registration for <span className="font-medium text-foreground">{node.name}</span> will
              disconnect the daemon and invalidate its current credentials. You will need to generate
              a new registration token to reconnect this node.
            </AlertDialogDescription>
          </AlertDialogHeader>
          <AlertDialogFooter>
            <AlertDialogCancel disabled={revokeMutation.isPending}>Cancel</AlertDialogCancel>
            <AlertDialogAction
              disabled={revokeMutation.isPending}
              className="bg-destructive text-destructive-foreground hover:bg-destructive/90"
              onClick={(e) => {
                e.preventDefault()
                revokeMutation.mutate()
              }}
            >
              {revokeMutation.isPending ? 'Revoking…' : 'Confirm Revoke'}
            </AlertDialogAction>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>
    </Dialog>
  )
}
