'use client'

import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Button } from '@/components/ui/button'
import { api, getApiErrorMessage } from '@/lib/api'
import type { ApiResponse } from '@aelion/shared'
import { toast } from 'sonner'
import { Copy, FolderOpen, KeyRound, Power, PowerOff } from 'lucide-react'
import { useState } from 'react'
import { PanelShell, PanelToolbar, PanelBody } from '@/components/shell'
import { Badge } from '@/components/ui/badge'
import { AppLoader } from '@/components/app-loader'
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
  AlertDialogTrigger,
} from '@/components/ui/alert-dialog'

export interface SftpJailInfo {
  id: string
  name: string
  folder: string
  writable: boolean
}

export interface SftpNodeConnection {
  nodeId: string
  nodeName: string
  host: string
  port: number
  username: string
  listening: boolean
  fingerprint?: string
  servers: SftpJailInfo[]
}

export interface SftpAccountInfo {
  enabled: boolean
  nodes: SftpNodeConnection[]
}

interface SftpCredentialResult extends SftpAccountInfo {
  password: string
}

export function SftpTab() {
  const queryClient = useQueryClient()
  const [revealedPassword, setRevealedPassword] = useState<string | null>(null)

  const { data, isLoading, isError, error } = useQuery({
    queryKey: ['account-sftp'],
    queryFn: async () => {
      const res = await api.get<ApiResponse<SftpAccountInfo>>('/api/users/me/sftp')
      return res.data.data as SftpAccountInfo
    },
  })

  const invalidate = () => {
    void queryClient.invalidateQueries({ queryKey: ['account-sftp'] })
  }

  const enableMutation = useMutation({
    mutationFn: async () => {
      const res = await api.post<ApiResponse<SftpCredentialResult>>('/api/users/me/sftp')
      return res.data.data as SftpCredentialResult
    },
    onSuccess: (result) => {
      setRevealedPassword(result.password)
      toast.success('SFTP enabled. Copy the password now.')
      invalidate()
    },
    onError: (err) => toast.error(getApiErrorMessage(err, 'Failed to enable SFTP')),
  })

  const rotateMutation = useMutation({
    mutationFn: async () => {
      const res = await api.post<ApiResponse<SftpCredentialResult>>('/api/users/me/sftp/rotate')
      return res.data.data as SftpCredentialResult
    },
    onSuccess: (result) => {
      setRevealedPassword(result.password)
      toast.success('Password rotated. Copy it now.')
      invalidate()
    },
    onError: (err) => toast.error(getApiErrorMessage(err, 'Failed to rotate SFTP password')),
  })

  const revokeMutation = useMutation({
    mutationFn: async () => {
      await api.delete('/api/users/me/sftp')
    },
    onSuccess: () => {
      setRevealedPassword(null)
      toast.success('SFTP access revoked')
      invalidate()
    },
    onError: (err) => toast.error(getApiErrorMessage(err, 'Failed to revoke SFTP')),
  })

  const copy = async (label: string, value: string) => {
    try {
      await navigator.clipboard.writeText(value)
      toast.success(`Copied ${label}`)
    } catch {
      toast.error('Could not copy to clipboard')
    }
  }

  if (isLoading) {
    return (
      <PanelShell>
        <PanelToolbar>
          <div>
            <p className="text-sm font-medium">SFTP access</p>
            <p className="text-xs text-muted-foreground">Per-node credentials.</p>
          </div>
        </PanelToolbar>
        <PanelBody>
          <div className="flex items-center justify-center py-12">
            <AppLoader size="md" label="Loading SFTP" />
          </div>
        </PanelBody>
      </PanelShell>
    )
  }

  if (isError) {
    return (
      <PanelShell>
        <PanelToolbar>
          <div>
            <p className="text-sm font-medium">SFTP access</p>
            <p className="text-xs text-muted-foreground">Could not load your SFTP account.</p>
          </div>
        </PanelToolbar>
        <PanelBody>
          <p className="py-6 text-center text-sm text-destructive">
            {getApiErrorMessage(error, 'Failed to load SFTP')}
          </p>
        </PanelBody>
      </PanelShell>
    )
  }

  const enabled = data?.enabled ?? false
  const nodes = data?.nodes ?? []

  return (
    <div className="space-y-4">
      <PanelShell>
        <PanelToolbar>
          <div>
            <p className="text-sm font-medium">SFTP access</p>
            <p className="text-xs text-muted-foreground">Per-node credentials.</p>
          </div>
          <div className="flex gap-2">
            {!enabled ? (
              <Button
                size="sm"
                variant="outline"
                disabled={enableMutation.isPending}
                onClick={() => enableMutation.mutate()}
              >
                <Power className="size-3.5" />
                Enable
              </Button>
            ) : (
              <>
                <Button
                  size="sm"
                  variant="outline"
                  disabled={rotateMutation.isPending}
                  onClick={() => rotateMutation.mutate()}
                >
                  <KeyRound className="size-3.5" />
                  Rotate
                </Button>
                <AlertDialog>
                  <AlertDialogTrigger asChild>
                    <Button size="sm" variant="outline" disabled={revokeMutation.isPending}>
                      <PowerOff className="size-3.5" />
                      Revoke
                    </Button>
                  </AlertDialogTrigger>
                  <AlertDialogContent>
                    <AlertDialogHeader>
                      <AlertDialogTitle>Revoke SFTP access?</AlertDialogTitle>
                      <AlertDialogDescription>
                        Saved connections will stop working until you enable SFTP again.
                      </AlertDialogDescription>
                    </AlertDialogHeader>
                    <AlertDialogFooter>
                      <AlertDialogCancel>Cancel</AlertDialogCancel>
                      <AlertDialogAction onClick={() => revokeMutation.mutate()}>Revoke</AlertDialogAction>
                    </AlertDialogFooter>
                  </AlertDialogContent>
                </AlertDialog>
              </>
            )}
          </div>
        </PanelToolbar>
        <PanelBody className="space-y-3">
          {revealedPassword ? (
            <CopyField label="Password" value={revealedPassword} onCopy={() => void copy('password', revealedPassword)} />
          ) : enabled ? (
            <p className="text-xs text-muted-foreground">Password is only shown when you enable or rotate.</p>
          ) : (
            <p className="text-xs text-muted-foreground">Enable SFTP to create a password.</p>
          )}
        </PanelBody>
      </PanelShell>

      {enabled && nodes.length === 0 ? (
        <PanelShell>
          <PanelBody>
            <p className="text-sm text-muted-foreground">No servers assigned yet.</p>
          </PanelBody>
        </PanelShell>
      ) : null}

      {nodes.map((node) => (
        <PanelShell key={node.nodeId}>
          <PanelToolbar>
            <p className="text-sm font-medium">{node.nodeName}</p>
            <Badge variant={node.listening ? 'secondary' : 'outline'}>
              {node.listening ? 'Online' : 'Offline'}
            </Badge>
          </PanelToolbar>
          <PanelBody className="space-y-3">
            <div className="grid gap-2 text-xs sm:grid-cols-2">
              <CopyField label="Host" value={node.host} onCopy={() => void copy('host', node.host)} />
              <CopyField label="Port" value={String(node.port)} onCopy={() => void copy('port', String(node.port))} />
              <CopyField label="Username" value={node.username} onCopy={() => void copy('username', node.username)} />
              {node.fingerprint ? (
                <CopyField
                  label="Host key (SHA-256)"
                  value={node.fingerprint}
                  onCopy={() => void copy('fingerprint', node.fingerprint!)}
                />
              ) : null}
            </div>
            {node.servers.length > 0 ? (
              <div className="space-y-1">
                <p className="text-[10px] uppercase tracking-wide text-muted-foreground">Servers on this node</p>
                <ul className="space-y-1">
                  {node.servers.map((srv) => (
                    <li key={srv.id} className="flex items-center gap-2 text-xs">
                      <FolderOpen className="size-3.5 text-muted-foreground" />
                      <code className="truncate">{srv.folder}</code>
                      <span className="text-muted-foreground truncate">({srv.name})</span>
                      <span className="ml-auto text-muted-foreground">{srv.writable ? 'read/write' : 'read-only'}</span>
                    </li>
                  ))}
                </ul>
              </div>
            ) : null}
          </PanelBody>
        </PanelShell>
      ))}
    </div>
  )
}

function CopyField({
  label,
  value,
  onCopy,
}: {
  label: string
  value: string
  onCopy: () => void
}) {
  return (
    <div className="flex items-center gap-2 rounded border border-border/50 bg-background/40 px-2 py-1.5">
      <div className="min-w-0 flex-1">
        <div className="text-[10px] uppercase tracking-wide text-muted-foreground">{label}</div>
        <code className="block truncate">{value}</code>
      </div>
      <Button type="button" size="icon" variant="ghost" className="size-7 shrink-0" onClick={onCopy}>
        <Copy className="size-3.5" />
      </Button>
    </div>
  )
}
