'use client'

import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import Link from 'next/link'
import { useState } from 'react'
import type { ApiResponse } from '@aelion/shared'
import { api, getApiErrorMessage } from '@/lib/api'
import { formatError } from '@/lib/format-error'
import { usePermission } from '@/hooks/use-permission'
import { ActionButton, ConfirmModal, SelectField, Tag } from '@/ui'
import { Trash2, UserPlus } from 'lucide-react'
import { toast } from 'sonner'
import {
  TabBody,
  TabEmpty,
  TabNotice,
  TabSectionTitle,
  TabShell,
  TabToolbar,
} from './tab-shell'

interface AccessTabProps {
  serverId: string
  inheritedFromGroup?: { id: string; name: string } | null
  isAutoscaledManaged?: boolean
}

interface ServerMemberRow {
  id: string
  userId: string
  level: 'viewer' | 'operator' | 'owner'
  username: string
  email: string
}

interface UserOption {
  id: string
  username: string
  email: string
}

const ACCESS_LEVEL_OPTIONS = [
  { value: 'viewer', label: 'viewer' },
  { value: 'operator', label: 'operator' },
  { value: 'owner', label: 'owner' },
] as const

export function AccessTab({
  serverId,
  inheritedFromGroup,
  isAutoscaledManaged = false,
}: AccessTabProps) {
  const queryClient = useQueryClient()
  const { checkPermission } = usePermission()
  const canUpdateServer = checkPermission('servers.update')
  const canReadUsers = checkPermission('users.read')
  const [selectedUserId, setSelectedUserId] = useState('')
  const [selectedLevel, setSelectedLevel] = useState<'viewer' | 'operator' | 'owner'>('viewer')
  const [removeUserId, setRemoveUserId] = useState<string | null>(null)
  const readOnly = isAutoscaledManaged || !canUpdateServer

  const { data: members = [], isLoading } = useQuery<ServerMemberRow[]>({
    queryKey: ['server-members', serverId],
    queryFn: async () => {
      const response = await api.get<ApiResponse<ServerMemberRow[]>>(
        `/api/servers/${serverId}/members`,
      )
      return response.data.data ?? []
    },
  })

  const { data: groupMembers = [] } = useQuery<ServerMemberRow[]>({
    queryKey: ['group-members', inheritedFromGroup?.id],
    queryFn: async () => {
      const response = await api.get<ApiResponse<ServerMemberRow[]>>(
        `/api/groups/${inheritedFromGroup!.id}/members`,
      )
      return response.data.data ?? []
    },
    enabled: !!inheritedFromGroup?.id,
  })

  const { data: users = [] } = useQuery<UserOption[]>({
    queryKey: ['users'],
    queryFn: async () => {
      const response = await api.get<ApiResponse<UserOption[]>>('/api/users')
      return response.data.data ?? []
    },
    enabled: !readOnly && canReadUsers,
  })

  const memberUserIds = new Set(members.map((m) => m.userId))
  const availableUsers = users.filter((u) => !memberUserIds.has(u.id))

  const addMemberMutation = useMutation({
    mutationFn: async () => {
      await api.put(`/api/servers/${serverId}/members/${selectedUserId}`, {
        level: selectedLevel,
      })
    },
    onSuccess: () => {
      toast.success('Member access updated')
      setSelectedUserId('')
      void queryClient.invalidateQueries({ queryKey: ['server-members', serverId] })
    },
    onError: (error: unknown) => {
      toast.error(formatError(getApiErrorMessage(error, 'Failed to add member'), 'Failed to add member'))
    },
  })

  const updateLevelMutation = useMutation({
    mutationFn: async ({ userId, level }: { userId: string; level: string }) => {
      await api.put(`/api/servers/${serverId}/members/${userId}`, { level })
    },
    onSuccess: () => {
      toast.success('Access level updated')
      void queryClient.invalidateQueries({ queryKey: ['server-members', serverId] })
    },
    onError: (error: unknown) => {
      toast.error(
        formatError(
          getApiErrorMessage(error, 'Failed to update access level'),
          'Failed to update access level',
        ),
      )
    },
  })

  const removeMemberMutation = useMutation({
    mutationFn: async (userId: string) => {
      await api.delete(`/api/servers/${serverId}/members/${userId}`)
    },
    onSuccess: () => {
      toast.success('Member removed')
      setRemoveUserId(null)
      void queryClient.invalidateQueries({ queryKey: ['server-members', serverId] })
    },
    onError: (error: unknown) => {
      toast.error(
        formatError(getApiErrorMessage(error, 'Failed to remove member'), 'Failed to remove member'),
      )
    },
  })

  return (
    <TabShell>
      <TabToolbar>
        <p className="text-[0.875rem] font-medium text-[var(--ae-text-primary)]">Access</p>
        {inheritedFromGroup ? (
          <p className="text-[0.75rem] text-[var(--ae-text-muted)]">
            Inherited from{' '}
            <Link
              href="/groups"
              className="text-[var(--ae-accent)] underline-offset-2 hover:underline"
            >
              {inheritedFromGroup.name}
            </Link>
          </p>
        ) : null}
      </TabToolbar>

      <TabBody className="space-y-5">
        {inheritedFromGroup && (
          <TabNotice>
            Access inherits from the group ACL
            {readOnly ? ' (read-only on autoscaled instances)' : ''}.
            {!readOnly && ' Server members below can grant additional access'}
          </TabNotice>
        )}

        {inheritedFromGroup && groupMembers.length > 0 && (
          <section className="space-y-2.5">
            <TabSectionTitle>Group members ({groupMembers.length})</TabSectionTitle>
            <MembersTable rows={groupMembers} />
          </section>
        )}

        {!readOnly && (
          <section className="space-y-2.5">
            <TabSectionTitle>Add server member</TabSectionTitle>
            <div className="flex flex-wrap items-end gap-2.5">
              <SelectField
                label="User"
                placeholder="Select user"
                value={selectedUserId || undefined}
                onValueChange={setSelectedUserId}
                options={availableUsers.map((user) => ({
                  value: user.id,
                  label: user.username,
                }))}
                className="w-56"
              />
              <SelectField
                label="Level"
                value={selectedLevel}
                onValueChange={(v) => setSelectedLevel(v as typeof selectedLevel)}
                options={ACCESS_LEVEL_OPTIONS}
                className="w-36"
              />
              <ActionButton
                variant="primary"
                size="md"
                leadingIcon={<UserPlus size={14} strokeWidth={1.5} />}
                onClick={() => addMemberMutation.mutate()}
                disabled={!selectedUserId || addMemberMutation.isPending}
              >
                Add
              </ActionButton>
            </div>
          </section>
        )}

        <section className="space-y-2.5">
          <TabSectionTitle>
            {readOnly ? 'Server-specific members' : 'Server members'} ({members.length})
          </TabSectionTitle>
          {isLoading ? (
            <p className="py-6 text-center text-[0.8125rem] text-[var(--ae-text-muted)]">
              Loading members
            </p>
          ) : members.length === 0 ? (
            <TabEmpty
              title="No explicit members"
              description={
                readOnly
                  ? 'Access comes from the group ACL'
                  : 'Server owners and admins retain full access'
              }
            />
          ) : (
            <MembersTable
              rows={members}
              editable={!readOnly}
              onLevelChange={(userId, level) => updateLevelMutation.mutate({ userId, level })}
              onRemove={(userId) => setRemoveUserId(userId)}
            />
          )}
        </section>
      </TabBody>

      {!readOnly && (
        <ConfirmModal
          open={removeUserId !== null}
          onOpenChange={(open) => !open && setRemoveUserId(null)}
          title="Remove member access?"
          description="This user will lose explicit access to this server unless they inherit access from the group or are an admin"
          confirmLabel="Remove"
          loading={removeMemberMutation.isPending}
          onConfirm={() => {
            if (removeUserId) removeMemberMutation.mutate(removeUserId)
          }}
        />
      )}
    </TabShell>
  )
}

function MembersTable({
  rows,
  editable = false,
  onLevelChange,
  onRemove,
}: {
  rows: ServerMemberRow[]
  editable?: boolean
  onLevelChange?: (userId: string, level: string) => void
  onRemove?: (userId: string) => void
}) {
  return (
    <div className="overflow-hidden rounded-[var(--ae-radius-md)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)]">
      <div className="overflow-x-auto">
        <table className="w-full border-collapse text-left">
          <thead>
            <tr className="border-b border-[var(--ae-border-subtle)] bg-[var(--ae-bg-recessed)]">
              <th className="px-4 py-2 text-[0.75rem] font-medium text-[var(--ae-text-muted)]">
                User
              </th>
              <th className="w-36 px-4 py-2 text-[0.75rem] font-medium text-[var(--ae-text-muted)]">
                Access
              </th>
              {editable && <th className="w-12 px-4 py-2" />}
            </tr>
          </thead>
          <tbody className="divide-y divide-[var(--ae-border-subtle)]">
            {rows.map((member) => (
              <tr
                key={member.id}
                className="transition-[background-color] duration-[var(--ae-duration-fast)] ease-[var(--ae-ease)] hover:bg-[var(--ae-bg-hover)]"
              >
                <td className="px-4 py-2.5">
                  <div className="text-[0.8125rem] font-medium text-[var(--ae-text-primary)]">
                    {member.username}
                  </div>
                  <div className="text-[0.75rem] text-[var(--ae-text-muted)]">{member.email}</div>
                </td>
                <td className="px-4 py-2.5">
                  {editable && onLevelChange ? (
                    <SelectField
                      aria-label={`Access level for ${member.username}`}
                      value={member.level}
                      onValueChange={(level) => onLevelChange(member.userId, level)}
                      options={ACCESS_LEVEL_OPTIONS}
                      className="w-[124px]"
                      triggerClassName="h-8 text-[0.8125rem]"
                    />
                  ) : (
                    <Tag tone="neutral">{member.level}</Tag>
                  )}
                </td>
                {editable && onRemove && (
                  <td className="px-4 py-2.5 text-right">
                    <ActionButton
                      variant="ghost"
                      size="sm"
                      className="h-7 w-7 p-0"
                      aria-label={`Remove ${member.username}`}
                      onClick={() => onRemove(member.userId)}
                    >
                      <Trash2 size={14} strokeWidth={1.5} aria-hidden="true" />
                    </ActionButton>
                  </td>
                )}
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </div>
  )
}
