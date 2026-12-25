'use client'

import { Suspense, useEffect, useState } from 'react'
import { useRouter, usePathname } from 'next/navigation'
import { useAuthStore } from '@/stores/auth'
import { useAuthReady } from '@/components/providers'
import { LayoutSidebar } from '@/components/layout/layout-sidebar'
import { CommandPalette } from '@/components/layout/command-palette'
import { useDocumentTitle, getPageTitle } from '@/hooks/use-document-title'
import { useMounted } from '@/hooks'
import { DashboardShellSkeleton } from '@/components/layout/dashboard-shell-skeleton'
import { GlobalJobsDrawer } from '@/components/layout/global-jobs-drawer'
import { useDashboardPanelSync } from '@/hooks/use-dashboard-panel-sync'
import { useJobsPanelSync } from '@/hooks/use-jobs-panel-sync'
import { api } from '@/lib/api'

export default function DashboardLayout({
  children,
}: {
  children: React.ReactNode
}) {
  const router = useRouter()
  const pathname = usePathname()
  const { isReady } = useAuthReady()
  const isAuthenticated = useAuthStore((state) => state.isAuthenticated)
  const isHydrated = useAuthStore((state) => state.isHydrated)
  const requiresTwoFactorSetup = useAuthStore((state) => state.requiresTwoFactorSetup)
  const mounted = useMounted()
  const [setupChecked, setSetupChecked] = useState(false)
  const panelSyncEnabled = isAuthenticated && isReady && setupChecked
  useDashboardPanelSync(panelSyncEnabled)
  useJobsPanelSync(panelSyncEnabled)

  // Dynamic page title based on current route
  useDocumentTitle(getPageTitle(pathname))

  useEffect(() => {
    let cancelled = false
    const checkSetup = async () => {
      try {
        const response = await api.get('/api/setup/status')
        if (cancelled) return
        if (response.data.data?.setupRequired) {
          router.replace('/setup')
          return
        }
      } catch {
        // Continue; auth guard still applies
      }
      if (!cancelled) setSetupChecked(true)
    }
    void checkSetup()
    return () => {
      cancelled = true
    }
  }, [router])

  useEffect(() => {
    // Only redirect after hydration is complete and auth state is ready
    if (!setupChecked) return
    if (isHydrated && isReady && !isAuthenticated) {
      // Redirect to login with the current path as redirect destination
      const redirectPath = pathname !== '/dashboard' ? pathname : ''
      const loginUrl = redirectPath 
        ? `/login?redirect=${encodeURIComponent(redirectPath)}&reason=unauthorized`
        : '/login?reason=unauthorized'
      router.push(loginUrl)
    }
  }, [isAuthenticated, isHydrated, isReady, router, pathname, setupChecked])

  // Enforce 2FA setup if required (admin has enabled enforcement)
  // Allow access to account page so user can set up 2FA
  useEffect(() => {
    if (!setupChecked) return
    if (isHydrated && isReady && isAuthenticated && requiresTwoFactorSetup) {
      // Only redirect if not already on account page
      if (!pathname.startsWith('/account')) {
        router.push('/account?tab=security&setup2fa=true')
      }
    }
  }, [isAuthenticated, isHydrated, isReady, requiresTwoFactorSetup, router, pathname, setupChecked])

  // Show loading state while hydrating
  if (!setupChecked || !isHydrated || !isReady || !mounted) {
    return <DashboardShellSkeleton />
  }

  if (!isAuthenticated) {
    return null
  }

  return (
    <>
      <LayoutSidebar>
        <Suspense fallback={null}>{children}</Suspense>
      </LayoutSidebar>
      <CommandPalette />
      <GlobalJobsDrawer />
    </>
  )
}
