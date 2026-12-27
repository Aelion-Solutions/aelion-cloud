'use client'

import { Save, Undo2 } from 'lucide-react'
import { ActionButton, ConfirmModal, StatusMark } from '@/ui'
import { useSettingsContext } from './settings-context'

export function SettingsSaveBar() {
  const {
    isDirty,
    dirtyCategories,
    isSaving,
    saveAllSettings,
    discardChanges,
    showUnsavedWarning,
    confirmNavigation,
    cancelNavigation,
  } = useSettingsContext()

  const categoryNames: Record<string, string> = {
    branding: 'Branding',
    mail: 'Mail',
    security: 'Security',
    serverDefaults: 'Server defaults',
    nodes: 'Node defaults',
  }

  const changedList = Array.from(dirtyCategories)
    .map((c) => categoryNames[c] || c)
    .join(', ')

  return (
    <>
      <ConfirmModal
        open={showUnsavedWarning}
        onOpenChange={(open) => {
          if (!open) cancelNavigation()
        }}
        title="Unsaved changes"
        description={
          <span>
            You have unsaved changes in <span className="font-medium text-[var(--ae-text-primary)]">{changedList}</span>.
            Leaving this page will discard them.
          </span>
        }
        cancelLabel="Stay on page"
        confirmLabel="Discard changes"
        destructive
        onConfirm={confirmNavigation}
      />

      {isDirty ? (
        <div
          role="region"
          aria-label="Unsaved settings"
          className="fixed bottom-0 left-0 right-0 z-40 border-t border-[var(--ae-border-control)] bg-[var(--ae-bg-overlay)] shadow-lg"
        >
          <div className="mx-auto flex max-w-[1440px] flex-wrap items-center justify-between gap-3 px-4 py-2.5 lg:px-6">
            <div className="flex min-w-0 items-center gap-2 text-[0.8125rem]">
              <StatusMark tone="warn" />
              <span className="truncate text-[var(--ae-text-secondary)]">
                Unsaved changes in:{' '}
                <span className="font-medium text-[var(--ae-text-primary)]">{changedList}</span>
              </span>
            </div>

            <div className="flex shrink-0 items-center gap-2">
              <ActionButton
                variant="outline"
                size="sm"
                onClick={discardChanges}
                disabled={isSaving}
                leadingIcon={<Undo2 size={14} strokeWidth={1.5} />}
              >
                Discard
              </ActionButton>
              <ActionButton
                variant="primary"
                size="sm"
                loading={isSaving}
                onClick={() => void saveAllSettings()}
                leadingIcon={<Save size={14} strokeWidth={1.5} />}
              >
                {isSaving ? 'Saving' : 'Save changes'}
              </ActionButton>
            </div>
          </div>
        </div>
      ) : null}
    </>
  )
}
