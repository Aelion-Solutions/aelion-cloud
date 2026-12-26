'use client'

import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'
import type { ApiResponse } from '@aelion/shared'
import { api, getApiErrorMessage } from '@/lib/api'
import {
  ActionButton,
  ConfirmModal,
  SelectField,
  VantageModal,
  type SelectOption,
} from '@/ui'
import { Shield, Trash2, UserPlus } from 'lucide-react'
import { toast } from 'sonner'

interface GroupAccessDialogProps {
  groupId: string | null
  groupName: string
  open: boolean
  onOpenChange: (open: boolean) => void
}

interface GroupMemberRow {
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

const ACCESS_LEVELS = ['viewer', 'operator', 'owner'] as const

const ACCESS_LEVEL_OPTIONS: readonly SelectOption[] = ACCESS_LEVELS.map((level) => ({
  value: level,
  label: level,
}))

export function GroupAccessDialog({
  groupId,
  groupName,
  open,
  onOpenChange,
}: GroupAccessDialogProps) {
  const queryClient = useQueryClient()
  const [selectedUserId, setSelectedUserId] = useState('')
  const [selectedLevel, setSelectedLevel] = useState<'viewer' | 'operator' | 'owner'>('viewer')
  const [removeUserId, setRemoveUserId] = useState<string | null>(null)

  const { data: members = [], isLoading } = useQuery<GroupMemberRow[]>({
    queryKey: ['group-members', groupId],
    queryFn: async () => {
      const response = await api.get<ApiResponse<GroupMemberRow[]>>(
        `/api/groups/${groupId}/members`,
      )
      return response.data.data ?? []
    },
    enabled: open && !!groupId,
  })

  const { data: users = [] } = useQuery<UserOption[]>({
    queryKey: ['users'],
    queryFn: async () => {
      const response = await api.get<ApiResponse<UserOption[]>>('/api/users')
      return response.data.data ?? []
    },
    enabled: open,
  })

  const memberUserIds = new Set(members.map((m) => m.userId))
  const availableUsers = users.filter((u) => !memberUserIds.has(u.id))
  const availableUserOptions: SelectOption[] = availableUsers.map((user) => ({
    value: user.id,
    label: `${user.username} (${user.email})`,
  }))

  const addMemberMutation = useMutation({
    mutationFn: async () => {
      await api.put(`/api/groups/${groupId}/members/${selectedUserId}`, { level: selectedLevel })
    },
    onSuccess: () => {
      toast.success('Member access updated')
      setSelectedUserId('')
      void queryClient.invalidateQueries({ queryKey: ['group-members', groupId] })
    },
    onError: (error: unknown) => {
      toast.error(getApiErrorMessage(error, 'Failed to add member'))
    },
  })

  const updateLevelMutation = useMutation({
    mutationFn: async ({ userId, level }: { userId: string; level: string }) => {
      await api.put(`/api/groups/${groupId}/members/${userId}`, { level })
    },
    onSuccess: () => {
      toast.success('Access level updated')
      void queryClient.invalidateQueries({ queryKey: ['group-members', groupId] })
    },
    onError: (error: unknown) => {
      toast.error(getApiErrorMessage(error, 'Failed to update access level'))
    },
  })

  const removeMemberMutation = useMutation({
    mutationFn: async (userId: string) => {
      await api.delete(`/api/groups/${groupId}/members/${userId}`)
    },
    onSuccess: () => {
      toast.success('Member removed')
      setRemoveUserId(null)
      void queryClient.invalidateQueries({ queryKey: ['group-members', groupId] })
    },
    onError: (error: unknown) => {
      toast.error(getApiErrorMessage(error, 'Failed to remove member'))
    },
  })

  return (
    <>
      <VantageModal
        open={open}
        onOpenChange={onOpenChange}
        size="lg"
        title={`Group access - ${groupName}`}
        description="Members inherit access to all servers in this group."
        footer={
          <ActionButton type="button" variant="outline" onClick={() => onOpenChange(false)}>
            Done
          </ActionButton>
        }
      >
        <div className="space-y-4">
          <div className="flex flex-wrap items-end gap-3 rounded-[var(--ae-radius-md)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)] p-4">
            <div className="min-w-[200px] flex-1 space-y-1.5">
              <div className="flex items-center gap-1.5 text-[0.8125rem] font-medium text-[var(--ae-text-primary)]">
                <UserPlus
                  size={15}
                  strokeWidth={1.5}
                  className="text-[var(--ae-text-secondary)]"
                  aria-hidden="true"
                />
                <span>Add member</span>
              </div>
              <SelectField
                value={selectedUserId}
                onValueChange={setSelectedUserId}
                placeholder="Select user"
                aria-label="Select user"
                options={availableUserOptions}
              />
            </div>

            <div className="min-w-[140px]">
              <SelectField
                label="Access level"
                value={selectedLevel}
                onValueChange={(v) => setSelectedLevel(v as typeof selectedLevel)}
                options={ACCESS_LEVEL_OPTIONS}
              />
            </div>

            <ActionButton
              type="button"
              variant="primary"
              loading={addMemberMutation.isPending}
              disabled={!selectedUserId}
              onClick={() => addMemberMutation.mutate()}
            >
              Add
            </ActionButton>
          </div>

          <div className="overflow-hidden rounded-[var(--ae-radius-md)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)]">
            <div className="flex items-center gap-2 border-b border-[var(--ae-border-subtle)] bg-[var(--ae-bg-recessed)] px-4 py-2.5">
              <Shield
                size={15}
                strokeWidth={1.5}
                className="text-[var(--ae-text-secondary)]"
                aria-hidden="true"
              />
              <span className="text-[0.8125rem] font-medium tabular-nums text-[var(--ae-text-primary)]">
                Members ({members.length})
              </span>
            </div>

            {isLoading ? (
              <p className="py-6 text-center text-[0.8125rem] text-[var(--ae-text-muted)]">
                Loading members
              </p>
            ) : members.length === 0 ? (
              <p className="py-6 text-center text-[0.8125rem] text-[var(--ae-text-muted)]">
                No explicit members. Group owners and admins retain full access.
              </p>
            ) : (
              <div className="overflow-x-auto">
                <table className="w-full border-collapse text-left">
                  <thead>
                    <tr className="border-b border-[var(--ae-border-subtle)] bg-[var(--ae-bg-recessed)]">
                      <th
                        scope="col"
                        className="px-4 py-2.5 text-[0.75rem] font-medium leading-4 text-[var(--ae-text-muted)]"
                      >
                        User
                      </th>
                      <th
                        scope="col"
                        className="px-4 py-2.5 text-[0.75rem] font-medium leading-4 text-[var(--ae-text-muted)]"
                      >
                        Access
                      </th>
                      <th
                        scope="col"
                        className="px-4 py-2.5 text-right text-[0.75rem] font-medium leading-4 text-[var(--ae-text-muted)]"
                      >
                        Actions
                      </th>
                    </tr>
                  </thead>
                  <tbody className="divide-y divide-[var(--ae-border-subtle)]">
                    {members.map((member) => (
                      <tr
                        key={member.id}
                        className="transition-[background-color] duration-[var(--ae-duration-fast)] ease-[var(--ae-ease)] hover:bg-[var(--ae-bg-hover)]"
                      >
                        <td className="px-4 py-2.5 align-middle">
                          <div className="text-[0.8125rem] font-medium text-[var(--ae-text-primary)]">
                            {member.username}
                          </div>
                          <div className="text-[0.75rem] text-[var(--ae-text-muted)]">
                            {member.email}
                          </div>
                        </td>
                        <td className="px-4 py-2.5 align-middle">
                          <SelectField
                            value={member.level}
                            onValueChange={(level) =>
                              updateLevelMutation.mutate({ userId: member.userId, level })
                            }
                            aria-label={`Access level for ${member.username}`}
                            options={ACCESS_LEVEL_OPTIONS}
                            className="w-[132px]"
                            triggerClassName="h-8 text-[0.8125rem]"
                          />
                        </td>
                        <td className="px-4 py-2.5 text-right align-middle">
                          <ActionButton
                            type="button"
                            variant="ghost"
                            size="icon"
                            aria-label={`Remove ${member.username}`}
                            className="h-8 w-8"
                            onClick={() => setRemoveUserId(member.userId)}
                          >
                            <Trash2 size={15} strokeWidth={1.5} aria-hidden="true" />
                          </ActionButton>
                        </td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            )}
          </div>
        </div>
      </VantageModal>

      <ConfirmModal
        open={removeUserId !== null}
        onOpenChange={(openState) => {
          if (!openState) setRemoveUserId(null)
        }}
        title="Remove member access?"
        description="This user will lose explicit access to this group unless they are an admin."
        confirmLabel="Remove"
        destructive
        loading={removeMemberMutation.isPending}
        onConfirm={() => {
          if (removeUserId) {
            removeMemberMutation.mutate(removeUserId)
          }
        }}
      />
    </>
  )
}
