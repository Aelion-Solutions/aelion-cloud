'use client'

import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'
import type { ApiResponse } from '@aelion/shared'
import { api, getApiErrorMessage } from '@/lib/api'
import { DataTableFrame, PanelToolbar } from '@/components/shell'
import { Button } from '@/components/ui/button'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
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

export function GroupAccessDialog({ groupId, groupName, open, onOpenChange }: GroupAccessDialogProps) {
  const queryClient = useQueryClient()
  const [selectedUserId, setSelectedUserId] = useState('')
  const [selectedLevel, setSelectedLevel] = useState<'viewer' | 'operator' | 'owner'>('viewer')
  const [removeUserId, setRemoveUserId] = useState<string | null>(null)

  const { data: members = [], isLoading } = useQuery<GroupMemberRow[]>({
    queryKey: ['group-members', groupId],
    queryFn: async () => {
      const response = await api.get<ApiResponse<GroupMemberRow[]>>(`/api/groups/${groupId}/members`)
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
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="sm:max-w-[640px] max-h-[90vh] overflow-y-auto">
        <DialogHeader>
          <DialogTitle>Group access - {groupName}</DialogTitle>
          <DialogDescription>
            Members inherit access to all servers in this group.
          </DialogDescription>
        </DialogHeader>

        <div className="space-y-3">
          <div className="flex flex-wrap items-end gap-3 rounded-lg border p-4">
            <div className="space-y-1 min-w-[200px] flex-1">
              <p className="text-sm font-medium flex items-center gap-2">
                <UserPlus className="h-4 w-4" />
                Add member
              </p>
              <Select value={selectedUserId} onValueChange={setSelectedUserId}>
                <SelectTrigger>
                  <SelectValue placeholder="Select user" />
                </SelectTrigger>
                <SelectContent>
                  {availableUsers.map((user) => (
                    <SelectItem key={user.id} value={user.id}>
                      {user.username} ({user.email})
                    </SelectItem>
                  ))}
                </SelectContent>
              </Select>
            </div>
            <div className="space-y-1 min-w-[140px]">
              <p className="text-sm font-medium">Access level</p>
              <Select value={selectedLevel} onValueChange={(v) => setSelectedLevel(v as typeof selectedLevel)}>
                <SelectTrigger>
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
              onClick={() => addMemberMutation.mutate()}
              disabled={!selectedUserId || addMemberMutation.isPending}
            >
              Add
            </Button>
          </div>

          <DataTableFrame
            toolbar={
              <PanelToolbar className="py-2.5">
                <div className="flex items-center gap-2">
                  <Shield className="h-4 w-4" />
                  <span className="text-sm font-medium">Members ({members.length})</span>
                </div>
              </PanelToolbar>
            }
          >
            {isLoading ? (
              <p className="text-sm text-muted-foreground py-6 text-center">Loading members…</p>
            ) : members.length === 0 ? (
              <p className="text-sm text-muted-foreground py-6 text-center">
                No explicit members. Group owners and admins retain full access.
              </p>
            ) : (
              <Table>
                <TableHeader>
                  <TableRow>
                    <TableHead>User</TableHead>
                    <TableHead>Access</TableHead>
                    <TableHead className="text-right">Actions</TableHead>
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {members.map((member) => (
                    <TableRow key={member.id}>
                      <TableCell>
                        <div className="font-medium">{member.username}</div>
                        <div className="text-xs text-muted-foreground">{member.email}</div>
                      </TableCell>
                      <TableCell>
                        <Select
                          value={member.level}
                          onValueChange={(level) => updateLevelMutation.mutate({ userId: member.userId, level })}
                        >
                          <SelectTrigger className="w-[120px] h-8">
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
                      </TableCell>
                      <TableCell className="text-right">
                        <Button
                          variant="ghost"
                          size="icon"
                          className="h-7 w-7"
                          onClick={() => setRemoveUserId(member.userId)}
                        >
                          <Trash2 className="h-4 w-4" />
                        </Button>
                      </TableCell>
                    </TableRow>
                  ))}
                </TableBody>
              </Table>
            )}
          </DataTableFrame>
        </div>

        <AlertDialog open={removeUserId !== null} onOpenChange={(openState) => !openState && setRemoveUserId(null)}>
          <AlertDialogContent>
            <AlertDialogTitle>Remove member access?</AlertDialogTitle>
            <AlertDialogDescription>
              This user will lose explicit access to this group unless they are an admin.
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
      </DialogContent>
    </Dialog>
  )
}
