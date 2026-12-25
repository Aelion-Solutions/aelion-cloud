'use client'

import { useEffect } from 'react'
import { useParams, usePathname, useRouter } from 'next/navigation'
import { resolveDynamicRouteParam } from '@/lib/route-param'

export default function LegacyNodeDetailRedirect() {
  const params = useParams<{ id: string }>()
  const pathname = usePathname()
  const router = useRouter()
  const id = resolveDynamicRouteParam(params.id, pathname, 'node')

  useEffect(() => {
    if (id) {
      router.replace(`/nodes/${encodeURIComponent(id)}`)
    }
  }, [id, router])

  return null
}
