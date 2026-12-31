import { useCallback, useSyncExternalStore } from 'react'

export const MOBILE_QUERY = '(width < 48rem)'
export const DESKTOP_QUERY = '(width >= 64rem)'

export function useMediaQuery(query: string): boolean {
  const subscribe = useCallback(
    (onChange: () => void) => {
      const mql = window.matchMedia(query)
      mql.addEventListener('change', onChange)
      return () => mql.removeEventListener('change', onChange)
    },
    [query],
  )
  const getSnapshot = useCallback(() => window.matchMedia(query).matches, [query])
  return useSyncExternalStore(subscribe, getSnapshot, () => false)
}

export function useIsMobile(): boolean {
  return useMediaQuery(MOBILE_QUERY)
}

export function useIsDesktop(): boolean {
  return useMediaQuery(DESKTOP_QUERY)
}
