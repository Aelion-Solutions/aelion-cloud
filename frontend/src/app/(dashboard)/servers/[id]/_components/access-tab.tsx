'use client'

import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import Link from 'next/link'
import { useState } from 'react'
import type { ApiResponse } from '@aelion/shared'
import { api, getApiErrorMessage } from '@/lib/api'
import { Button } from '@/components/ui/button'
import { Badge } from '@/components/ui/badge'
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table'
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogTitle,
} from '@/components/ui/alert-dialog'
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

const ACCESS_LEVELS = ['viewer', 'operator', 'owner'] as const

export function AccessTab({
  serverId,
  inheritedFromGroup,
  isAutoscaledManaged = false,
}: AccessTabProps) {
  const queryClient = useQueryClient()
  const [selectedUserId, setSelectedUserId] = useState('')
  const [selectedLevel, setSelectedLevel] = useState<'viewer' | 'operator' | 'owner'>('viewer')
  const [removeUserId, setRemoveUserId] = useState<string | null>(null)
  const readOnly = isAutoscaledManaged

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
    enabled: !readOnly,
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
      toast.error(getApiErrorMessage(error, 'Failed to add member'))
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
      toast.error(getApiErrorMessage(error, 'Failed to update access level'))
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
      toast.error(getApiErrorMessage(error, 'Failed to remove member'))
    },
  })

  return (
    <TabShell>
      <TabToolbar>
        <p className="text-sm font-medium">Access</p>
        {inheritedFromGroup ? (
          <p className="text-xs text-muted-foreground">
            Inherited from{' '}
            <Link href="/groups" className="text-primary underline-offset-2 hover:underline">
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
            {!readOnly && ' Server members below can grant additional access.'}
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
            <div className="flex flex-wrap items-end gap-2">
              <div className="space-y-1">
                <p className="text-xs text-muted-foreground">User</p>
                <Select value={selectedUserId} onValueChange={setSelectedUserId}>
                  <SelectTrigger className="h-8 w-56">
                    <SelectValue placeholder="Select user" />
                  </SelectTrigger>
                  <SelectContent>
                    {availableUsers.map((user) => (
                      <SelectItem key={user.id} value={user.id}>
                        {user.username}
                      </SelectItem>
                    ))}
                  </SelectContent>
                </Select>
              </div>
              <div className="space-y-1">
                <p className="text-xs text-muted-foreground">Level</p>
                <Select
                  value={selectedLevel}
                  onValueChange={(v) => setSelectedLevel(v as typeof selectedLevel)}
                >
                  <SelectTrigger className="h-8 w-32">
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent>
                    {ACCESS_LEVELS.map((level) => (
                      <SelectItem key={level} value={level}>
                        {level}
                      </SelectItem>
                    ))}
                  </SelectContent>
                </Select>
              </div>
              <Button
                size="sm"
                className="h-8"
                onClick={() => addMemberMutation.mutate()}
                disabled={!selectedUserId || addMemberMutation.isPending}
              >
                <UserPlus className="h-3.5 w-3.5 mr-1.5" />
                Add
              </Button>
            </div>
          </section>
        )}

        <section className="space-y-2.5">
          <TabSectionTitle>
            {readOnly ? 'Server-specific members' : 'Server members'} ({members.length})
          </TabSectionTitle>
          {isLoading ? (
            <p className="py-6 text-center text-sm text-muted-foreground">Loading members…</p>
          ) : members.length === 0 ? (
            <TabEmpty
              title="No explicit members"
              description={
                readOnly
                  ? 'Access comes from the group ACL.'
                  : 'Server owners and admins retain full access.'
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
        <AlertDialog
          open={removeUserId !== null}
          onOpenChange={(open) => !open && setRemoveUserId(null)}
        >
          <AlertDialogContent>
            <AlertDialogTitle>Remove member access?</AlertDialogTitle>
            <AlertDialogDescription>
              This user will lose explicit access to this server unless they inherit access from the
              group or are an admin.
            </AlertDialogDescription>
            <div className="flex gap-3 justify-end pt-4">
              <AlertDialogCancel>Cancel</AlertDialogCancel>
              <AlertDialogAction
                onClick={() => removeUserId && removeMemberMutation.mutate(removeUserId)}
                className="bg-destructive text-destructive-foreground hover:bg-destructive/90"
              >
                Remove
              </AlertDialogAction>
            </div>
          </AlertDialogContent>
        </AlertDialog>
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
    <div className="ae-panel overflow-hidden">
      <Table>
        <TableHeader>
          <TableRow>
            <TableHead>User</TableHead>
            <TableHead className="w-36">Access</TableHead>
            {editable && <TableHead className="w-12" />}
          </TableRow>
        </TableHeader>
        <TableBody>
          {rows.map((member) => (
            <TableRow key={member.id}>
              <TableCell>
                <div className="font-medium text-sm">{member.username}</div>
                <div className="text-xs text-muted-foreground">{member.email}</div>
              </TableCell>
              <TableCell>
                {editable && onLevelChange ? (
                  <Select
                    value={member.level}
                    onValueChange={(level) => onLevelChange(member.userId, level)}
                  >
                    <SelectTrigger className="h-8 w-[120px]">
                      <SelectValue />
                    </SelectTrigger>
                    <SelectContent>
                      {ACCESS_LEVELS.map((level) => (
                        <SelectItem key={level} value={level}>
                          {level}
                        </SelectItem>
                      ))}
                    </SelectContent>
                  </Select>
                ) : (
                  <Badge variant="secondary">{member.level}</Badge>
                )}
              </TableCell>
              {editable && onRemove && (
                <TableCell>
                  <Button
                    variant="ghost"
                    size="icon"
                    className="h-7 w-7"
                    onClick={() => onRemove(member.userId)}
                  >
                    <Trash2 className="h-4 w-4" />
                  </Button>
                </TableCell>
              )}
            </TableRow>
          ))}
        </TableBody>
      </Table>
    </div>
  )
}
