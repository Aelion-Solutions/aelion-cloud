import { create } from 'zustand'

interface UnsavedChangesState {
  // Whether there are unsaved changes
  hasUnsavedChanges: boolean
  // Categories with changes (for display)
  changedCategories: string[]
  setUnsavedChanges: (hasChanges: boolean, categories?: string[]) => void
  clearUnsavedChanges: () => void
  // Navigation blocking
  pendingNavigation: string | null
  showWarning: boolean
  // Try to navigate - returns true if allowed
  tryNavigate: (href: string) => boolean
  // Confirm/cancel navigation
  confirmNavigation: () => void
  cancelNavigation: () => void
}

export const useUnsavedChangesStore = create<UnsavedChangesState>((set, get) => ({
  hasUnsavedChanges: false,
  changedCategories: [],
  pendingNavigation: null,
  showWarning: false,
  
  setUnsavedChanges: (hasChanges, categories = []) => {
    set({ hasUnsavedChanges: hasChanges, changedCategories: categories })
  },
  
  clearUnsavedChanges: () => {
    set({ hasUnsavedChanges: false, changedCategories: [], pendingNavigation: null, showWarning: false })
  },
  
  tryNavigate: (href) => {
    const { hasUnsavedChanges } = get()
    if (!hasUnsavedChanges) {
      return true
    }
    set({ pendingNavigation: href, showWarning: true })
    return false
  },
  
  confirmNavigation: () => {
    set({ 
      hasUnsavedChanges: false, 
      changedCategories: [], 
      pendingNavigation: null, 
      showWarning: false 
    })
  },
  
  cancelNavigation: () => {
    set({ pendingNavigation: null, showWarning: false })
  },
}))
