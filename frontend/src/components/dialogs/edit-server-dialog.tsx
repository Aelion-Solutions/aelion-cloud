'use client'

import { ActionButton, VantageModal } from '@/ui'
import { EditServerFormFields } from './edit-server-form-fields'
import type { EditableServer } from './edit-server-types'
import { useEditServerDialogState } from './use-edit-server-dialog'

interface EditServerDialogProps {
  server: EditableServer | null
  open: boolean
  onOpenChange: (open: boolean) => void
}

export function EditServerDialog({ server, open, onOpenChange }: EditServerDialogProps) {
  if (!server) return null

  const dialogKey = `${server.id}-${open ? 'open' : 'closed'}`

  return (
    <EditServerDialogContent
      key={dialogKey}
      server={server}
      open={open}
      onOpenChange={onOpenChange}
    />
  )
}

function EditServerDialogContent({
  server,
  open,
  onOpenChange,
}: {
  server: EditableServer
  open: boolean
  onOpenChange: (open: boolean) => void
}) {
  const state = useEditServerDialogState(server)
  const formId = `edit-server-form-${server.id}`

  return (
    <VantageModal
      open={open}
      onOpenChange={onOpenChange}
      size="lg"
      title="Edit Server"
      description="Update server configuration. Changing version replaces the JAR only (world and plugins are kept)."
      footer={
        <>
          <ActionButton type="button" variant="outline" onClick={() => onOpenChange(false)}>
            Cancel
          </ActionButton>
          <ActionButton
            type="submit"
            form={formId}
            variant="primary"
            loading={state.updateMutation.isPending}
          >
            {state.updateMutation.isPending
              ? (state.versionChanged ? 'Changing version' : 'Saving')
              : (state.versionChanged ? 'Save & Change Version' : 'Save Changes')}
          </ActionButton>
        </>
      }
    >
      <form
        id={formId}
        onSubmit={(e) => {
          e.preventDefault()
          state.updateMutation.mutate(state.formData, {
            onSuccess: () => onOpenChange(false),
          })
        }}
      >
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
      </form>
    </VantageModal>
  )
}
