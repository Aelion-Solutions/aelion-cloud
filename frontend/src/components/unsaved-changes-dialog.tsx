'use client'

import { useRouter } from 'next/navigation'
import { useUnsavedChangesStore } from '@/stores/unsaved-changes'
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from '@/components/ui/alert-dialog'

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
    cancelNavigation 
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
    <AlertDialog open={showWarning} onOpenChange={(open) => !open && cancelNavigation()}>
      <AlertDialogContent>
        <AlertDialogHeader>
          <AlertDialogTitle>Unsaved Changes</AlertDialogTitle>
          <AlertDialogDescription>
            You have unsaved changes{changedList && (
              <> in: <span className="font-medium">{changedList}</span></>
            )}
            <br />
            <br />
            If you leave this page, your changes will be lost. Do you want to continue?
          </AlertDialogDescription>
        </AlertDialogHeader>
        <AlertDialogFooter>
          <AlertDialogCancel onClick={cancelNavigation}>
            Stay on Page
          </AlertDialogCancel>
          <AlertDialogAction 
            onClick={handleConfirm} 
            className="bg-destructive text-destructive-foreground hover:bg-destructive/90"
          >
            Discard Changes
          </AlertDialogAction>
        </AlertDialogFooter>
      </AlertDialogContent>
    </AlertDialog>
  )
}
