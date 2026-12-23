import { useState, useEffect } from 'react'

/**
 * A hook that returns true once the component has mounted on the client.
 * This is useful for:
 * - Rendering client-only content
 * - Preventing hydration mismatches with dynamic content
 * - Conditionally showing content that depends on browser APIs
 * 
 * Uses useEffect with an empty dependency array, which is the standard
 * pattern for detecting client-side mounting. The ESLint react-hooks rule
 * is intentionally suppressed as this is a legitimate use case.
 */
export function useMounted(): boolean {
  const [mounted, setMounted] = useState(false)
  
  useEffect(() => {
    // eslint-disable-next-line react-hooks/set-state-in-effect -- Intentional: mounting detection pattern
    setMounted(true)
  }, [])
  
  return mounted
}
