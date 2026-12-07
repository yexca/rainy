import { useCallback } from 'react'
import { useSearchParams } from 'react-router'

/**
 * `?settings=1`: the page's settings sheet is open. Add › Links (yt-dlp) and Add › Online (music
 * sources) show it to administrators only; the old `/admin/settings/ytdlp` and `/sources` paths
 * redirect here with it.
 */
export const SETTINGS_PARAM = 'settings'

/** Open state of the page's settings sheet, kept in the URL; always closed when `allowed` is false. */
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
