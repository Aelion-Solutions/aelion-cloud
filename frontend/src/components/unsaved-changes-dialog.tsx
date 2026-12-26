'use client'

import { useRouter } from 'next/navigation'
import { useUnsavedChangesStore } from '@/stores/unsaved-changes'
import { ConfirmModal } from '@/ui'

/**
 * Global dialog for unsaved changes warning.
 * Include this in the root layout to handle navigation blocking.
 */
export function UnsavedChangesDialog() {
  const router = useRouter()
  const {
    showWarning,
    changedCategories,
    pendingNavigation,
    confirmNavigation,
    cancelNavigation,
  } = useUnsavedChangesStore()

  const changedList = changedCategories.join(', ')

  const handleConfirm = () => {
    const target = pendingNavigation
    confirmNavigation()
    if (target) {
      router.push(target)
    }
  }

  return (
    <ConfirmModal
      open={showWarning}
      onOpenChange={(open) => {
        if (!open) cancelNavigation()
      }}
      title="Unsaved Changes"
      description={
        <div className="space-y-2">
          <p>
            You have unsaved changes
            {changedList ? (
              <>
                {' '}
                in:{' '}
                <span className="font-medium text-[var(--ae-text-primary)]">{changedList}</span>
              </>
            ) : null}
          </p>
          <p>If you leave this page, your changes will be lost. Do you want to continue?</p>
        </div>
      }
      cancelLabel="Stay on Page"
      confirmLabel="Discard Changes"
      destructive
      onConfirm={handleConfirm}
    />
  )
}
