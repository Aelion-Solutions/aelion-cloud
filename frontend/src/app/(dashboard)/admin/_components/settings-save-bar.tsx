'use client'

import { useSettingsContext } from './settings-context'
import { Button } from '@/components/ui/button'
import { Save, Undo2, AlertCircle, Loader2 } from 'lucide-react'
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
    serverDefaults: 'Server Defaults',
  }
  
  const changedList = Array.from(dirtyCategories).map(c => categoryNames[c] || c).join(', ')
  
  return (
    <>
      {/* Unsaved Changes Warning Dialog */}
      <AlertDialog open={showUnsavedWarning} onOpenChange={(open) => !open && cancelNavigation()}>
        <AlertDialogContent>
          <AlertDialogHeader>
            <AlertDialogTitle>Unsaved Changes</AlertDialogTitle>
            <AlertDialogDescription>
              You have unsaved changes in: <span className="font-medium">{changedList}</span>
              <br />
              <br />
              If you leave this page, your changes will be lost. Do you want to continue?
            </AlertDialogDescription>
          </AlertDialogHeader>
          <AlertDialogFooter>
            <AlertDialogCancel onClick={cancelNavigation}>
              Stay on Page
            </AlertDialogCancel>
            <AlertDialogAction onClick={confirmNavigation} className="bg-destructive text-destructive-foreground hover:bg-destructive/90">
              Discard Changes
            </AlertDialogAction>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>

      {/* Save Bar */}
      {isDirty && (
        <div className="fixed bottom-0 left-0 right-0 z-50 border-t border-border/70 bg-card">
          <div className="container mx-auto flex items-center justify-between gap-3 px-4 py-2.5">
            <div className="flex items-center gap-2 text-sm">
              <AlertCircle className="h-3.5 w-3.5 text-warning" />
              <span className="text-xs text-muted-foreground">
                Unsaved changes in: <span className="font-medium text-foreground">{changedList}</span>
              </span>
            </div>
            
            <div className="flex items-center gap-2">
              <Button
                variant="outline"
                size="sm"
                className="h-7"
                onClick={discardChanges}
                disabled={isSaving}
              >
                <Undo2 className="mr-1.5 h-3.5 w-3.5" />
                Discard
              </Button>
              <Button
                size="sm"
                className="h-7"
                onClick={saveAllSettings}
                disabled={isSaving}
              >
                {isSaving ? (
                  <>
                    <Loader2 className="mr-1.5 h-3.5 w-3.5 animate-spin" />
                    Saving...
                  </>
                ) : (
                  <>
                    <Save className="mr-1.5 h-3.5 w-3.5" />
                    Save changes
                  </>
                )}
              </Button>
            </div>
          </div>
        </div>
      )}
    </>
  )
}
