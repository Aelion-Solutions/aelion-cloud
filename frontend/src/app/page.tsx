'use client'

import { useEffect, useState } from 'react'
import { useRouter } from 'next/navigation'
import { useAuthStore } from '@/stores/auth'
import { useAuthReady } from '@/components/providers'
import { api } from '@/lib/api'
import { AppLoader } from '@/components/app-loader'

export default function HomePage() {
  const router = useRouter()
  const isAuthenticated = useAuthStore((state) => state.isAuthenticated)
  const isHydrated = useAuthStore((state) => state.isHydrated)
  const { isReady } = useAuthReady()
  const [checked, setChecked] = useState(false)

  useEffect(() => {
    if (!isHydrated || !isReady) return
    let cancelled = false

    const route = async () => {
      try {
        const response = await api.get('/api/setup/status')
        if (cancelled) return
        if (response.data.data?.setupRequired) {
          router.replace('/setup')
          return
        }
      } catch {
        // Panel down or status unavailable: fall through to login/dashboard
      }
      if (cancelled) return
      setChecked(true)
      if (isAuthenticated) {
        router.replace('/dashboard')
      } else {
        router.replace('/login')
      }
    }

    void route()
    return () => {
      cancelled = true
    }
  }, [isAuthenticated, isHydrated, isReady, router])

  if (!checked) {
    return (
      <div className="flex min-h-screen items-center justify-center bg-[var(--ae-bg-canvas)]">
        <AppLoader size="md" />
      </div>
    )
  }

  return (
    <div className="flex min-h-screen items-center justify-center bg-[var(--ae-bg-canvas)]">
      <AppLoader size="md" />
    </div>
  )
}
