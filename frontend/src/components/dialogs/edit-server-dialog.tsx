'use client'

import { Button } from '@/components/ui/button'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import { EditServerFormFields } from './edit-server-form-fields'
import type { EditableServer } from './edit-server-types'
import { useEditServerDialogState } from './use-edit-server-dialog'

interface EditServerDialogProps {
  server: EditableServer | null
  open: boolean
  onOpenChange: (open: boolean) => void
}

export function EditServerDialog({ server, open, onOpenChange }: EditServerDialogProps) {
  const dialogKey = `${server?.id ?? 'none'}-${open ? 'open' : 'closed'}`

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <EditServerDialogContent key={dialogKey} server={server} onOpenChange={onOpenChange} />
    </Dialog>
  )
}

function EditServerDialogContent({ server, onOpenChange }: Pick<EditServerDialogProps, 'server' | 'onOpenChange'>) {
  const state = useEditServerDialogState(server)

  if (!server) return null

  return (
    <DialogContent size="wide" className="max-h-[90vh] overflow-y-auto">
      <form
        onSubmit={(e) => {
          e.preventDefault()
          state.updateMutation.mutate(state.formData, {
            onSuccess: () => onOpenChange(false),
          })
        }}
      >
        <DialogHeader>
          <DialogTitle>Edit Server</DialogTitle>
          <DialogDescription>
            Update server configuration. Changing version replaces the JAR only (world and plugins are kept).
          </DialogDescription>
        </DialogHeader>

        <EditServerFormFields
          server={server}
          formData={state.formData}
          setFormData={state.setFormData}
          software={state.software}
          groupManaged={state.groupManaged}
          isCustom={state.isCustom}
          nodes={state.nodes}
          availableVersions={state.availableVersions}
          versionsLoading={state.versionsLoading}
          selectedNode={state.selectedNode}
          currentGroupName={state.currentGroupName}
          versionChanged={state.versionChanged}
        />

        <DialogFooter>
          <Button type="button" variant="outline" onClick={() => onOpenChange(false)}>
            Cancel
          </Button>
          <Button type="submit" disabled={state.updateMutation.isPending}>
            {state.updateMutation.isPending
              ? (state.versionChanged ? 'Changing version…' : 'Saving...')
              : (state.versionChanged ? 'Save & Change Version' : 'Save Changes')}
          </Button>
        </DialogFooter>
      </form>
    </DialogContent>
  )
}
