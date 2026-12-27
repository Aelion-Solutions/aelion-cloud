'use client'

import { useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import type { ApiResponse } from '@aelion/shared'
import { api, getApiErrorMessage } from '@/lib/api'
import { formatError } from '@/lib/format-error'
import {
  ActionButton,
  ConfirmModal,
  Divider,
  EmptyView,
  SkeletonBlock,
  StatusMark,
} from '@/ui'
import { toast } from 'sonner'
import { AlertCircle, Copy, FolderOpen, KeyRound, Power, PowerOff } from 'lucide-react'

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
  const [revokeConfirmOpen, setRevokeConfirmOpen] = useState(false)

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
      toast.success('SFTP enabled — copy the password now')
      invalidate()
    },
    onError: (err) => {
      toast.error(
        formatError(getApiErrorMessage(err, 'Failed to enable SFTP'), 'Failed to enable SFTP'),
      )
    },
  })

  const rotateMutation = useMutation({
    mutationFn: async () => {
      const res = await api.post<ApiResponse<SftpCredentialResult>>('/api/users/me/sftp/rotate')
      return res.data.data as SftpCredentialResult
    },
    onSuccess: (result) => {
      setRevealedPassword(result.password)
      toast.success('Password rotated — copy it now')
      invalidate()
    },
    onError: (err) => {
      toast.error(
        formatError(
          getApiErrorMessage(err, 'Failed to rotate SFTP password'),
          'Failed to rotate SFTP password',
        ),
      )
    },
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
    onError: (err) => {
      toast.error(
        formatError(getApiErrorMessage(err, 'Failed to revoke SFTP'), 'Failed to revoke SFTP'),
      )
    },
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
      <section
        aria-label="SFTP access"
        className="overflow-hidden rounded-[var(--ae-radius-md)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)]"
      >
        <div className="border-b border-[var(--ae-border-subtle)] px-5 py-3.5">
          <h2 className="text-[0.9375rem] font-medium text-[var(--ae-text-primary)]">SFTP access</h2>
          <p className="mt-0.5 text-[0.75rem] text-[var(--ae-text-muted)]">Per-node credentials</p>
        </div>
        <div className="space-y-2.5 p-5">
          <SkeletonBlock className="h-10 w-full" />
          <SkeletonBlock className="h-24 w-full" />
        </div>
      </section>
    )
  }

  if (isError) {
    return (
      <EmptyView
        icon={AlertCircle}
        title="Could not load SFTP account"
        description={formatError(
          getApiErrorMessage(error, 'Failed to load SFTP'),
          'Failed to load SFTP',
        )}
      />
    )
  }

  const enabled = data?.enabled ?? false
  const nodes = data?.nodes ?? []

  return (
    <div className="space-y-4">
      <section
        aria-label="SFTP access"
        className="overflow-hidden rounded-[var(--ae-radius-md)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)]"
      >
        <div className="flex flex-wrap items-center justify-between gap-3 border-b border-[var(--ae-border-subtle)] px-5 py-3.5">
          <div>
            <h2 className="text-[0.9375rem] font-medium text-[var(--ae-text-primary)]">
              SFTP access
            </h2>
            <p className="mt-0.5 text-[0.75rem] text-[var(--ae-text-muted)]">
              Per-node credentials
            </p>
          </div>

          <div className="flex flex-wrap items-center gap-2">
            {!enabled ? (
              <ActionButton
                variant="primary"
                size="sm"
                loading={enableMutation.isPending}
                leadingIcon={<Power size={14} strokeWidth={1.5} />}
                onClick={() => enableMutation.mutate()}
              >
                Enable
              </ActionButton>
            ) : (
              <>
                <ActionButton
                  variant="secondary"
                  size="sm"
                  loading={rotateMutation.isPending}
                  leadingIcon={<KeyRound size={14} strokeWidth={1.5} />}
                  onClick={() => rotateMutation.mutate()}
                >
                  Rotate
                </ActionButton>
                <ActionButton
                  variant="danger-outline"
                  size="sm"
                  disabled={revokeMutation.isPending}
                  leadingIcon={<PowerOff size={14} strokeWidth={1.5} />}
                  onClick={() => setRevokeConfirmOpen(true)}
                >
                  Revoke
                </ActionButton>
              </>
            )}
          </div>
        </div>

        <div className="p-5">
          {revealedPassword ? (
            <CopyField
              label="Password"
              value={revealedPassword}
              onCopy={() => void copy('password', revealedPassword)}
            />
          ) : enabled ? (
            <p className="text-[0.8125rem] text-[var(--ae-text-muted)]">
              Password is only shown when you enable or rotate
            </p>
          ) : (
            <p className="text-[0.8125rem] text-[var(--ae-text-muted)]">
              Enable SFTP to create a password
            </p>
          )}
        </div>
      </section>

      {enabled && nodes.length === 0 ? (
        <EmptyView title="No servers assigned yet" />
      ) : null}

      {nodes.map((node) => (
        <section
          key={node.nodeId}
          aria-label={node.nodeName}
          className="overflow-hidden rounded-[var(--ae-radius-md)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)]"
        >
          <div className="flex items-center justify-between gap-3 border-b border-[var(--ae-border-subtle)] px-5 py-3.5">
            <h3 className="text-[0.9375rem] font-medium text-[var(--ae-text-primary)]">
              {node.nodeName}
            </h3>
            <StatusMark
              tone={node.listening ? 'live' : 'neutral'}
              variant="tag"
              label={node.listening ? 'Online' : 'Offline'}
            />
          </div>

          <div className="space-y-4 p-5">
            <div className="grid gap-2.5 sm:grid-cols-2">
              <CopyField
                label="Host"
                value={node.host}
                onCopy={() => void copy('host', node.host)}
              />
              <CopyField
                label="Port"
                value={String(node.port)}
                onCopy={() => void copy('port', String(node.port))}
              />
              <CopyField
                label="Username"
                value={node.username}
                onCopy={() => void copy('username', node.username)}
              />
              {node.fingerprint ? (
                <CopyField
                  label="Host key (SHA-256)"
                  value={node.fingerprint}
                  onCopy={() => void copy('fingerprint', node.fingerprint!)}
                />
              ) : null}
            </div>

            {node.servers.length > 0 ? (
              <>
                <Divider />
                <div className="space-y-2">
                  <p className="text-[0.75rem] font-medium text-[var(--ae-text-muted)]">
                    Servers on this node
                  </p>
                  <ul className="space-y-1.5">
                    {node.servers.map((srv) => (
                      <li
                        key={srv.id}
                        className="flex items-center gap-2 text-[0.8125rem] text-[var(--ae-text-primary)]"
                      >
                        <FolderOpen
                          size={14}
                          strokeWidth={1.5}
                          className="shrink-0 text-[var(--ae-text-muted)]"
                          aria-hidden="true"
                        />
                        <code className="truncate font-mono text-[0.75rem]">{srv.folder}</code>
                        <span className="truncate text-[var(--ae-text-secondary)]">
                          ({srv.name})
                        </span>
                        <span className="ml-auto shrink-0 font-mono text-[0.75rem] text-[var(--ae-text-muted)]">
                          {srv.writable ? 'read/write' : 'read-only'}
                        </span>
                      </li>
                    ))}
                  </ul>
                </div>
              </>
            ) : null}
          </div>
        </section>
      ))}

      <ConfirmModal
        open={revokeConfirmOpen}
        onOpenChange={setRevokeConfirmOpen}
        title="Revoke SFTP access?"
        description="Saved connections will stop working until you enable SFTP again."
        confirmLabel="Revoke"
        loading={revokeMutation.isPending}
        onConfirm={() => {
          setRevokeConfirmOpen(false)
          revokeMutation.mutate()
        }}
      />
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
    <div className="flex items-center gap-2 rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-recessed)]/60 px-3 py-2">
      <div className="min-w-0 flex-1">
        <div className="text-[0.75rem] text-[var(--ae-text-muted)]">{label}</div>
        <code className="block truncate font-mono text-[0.8125rem] text-[var(--ae-text-primary)]">
          {value}
        </code>
      </div>
      <ActionButton
        type="button"
        size="icon"
        variant="ghost"
        aria-label={`Copy ${label}`}
        className="h-7 w-7 shrink-0"
        onClick={onCopy}
      >
        <Copy size={13} strokeWidth={1.5} aria-hidden="true" />
      </ActionButton>
    </div>
  )
}
