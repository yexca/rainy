import { useCallback } from 'react'
import { useSearchParams } from 'react-router'

export const SETTINGS_PARAM = 'settings'

export function useSettingsSheet(allowed: boolean): [boolean, (open: boolean) => void] {
  const [params, setParams] = useSearchParams()
  const open = allowed && params.get(SETTINGS_PARAM) === '1'
  const setOpen = useCallback(
    (next: boolean) =>
      setParams(
        (prev) => {
          const out = new URLSearchParams(prev)
          if (next) out.set(SETTINGS_PARAM, '1')
          else out.delete(SETTINGS_PARAM)
          return out
        },
        { replace: true },
      ),
    [setParams],
  )
  return [open, setOpen]
}
