import { useCallback, useEffect, useLayoutEffect, useMemo, useState, type ReactNode } from 'react'

import { useMediaQuery } from '@/hooks/use-media-query'
import { ThemeContext, type ThemeContextValue } from '@/hooks/use-theme'
import {
  ACCENT_STORAGE_KEY,
  LEGACY_IMMERSIVE_STORAGE_KEY,
  STYLE_STORAGE_KEY,
  THEME_STORAGE_KEY,
  accentForStyle,
  applyTheme,
  readAccent,
  readStyle,
  readTheme,
  resolveAccent,
  storeAccent,
  storeStyle,
  storeTheme,
  type Accent,
  type ResolvedTheme,
  type Style,
  type Theme,
  type ThemeOverride,
} from '@/lib/theme'

/**
 * Light / dark / system theme, style preset and colour (an accent, or `cover` for immersive
 * mode). Persists the choice (localStorage), keeps `<html class="dark" data-style="…"
 * data-chrome="…" data-accent="…">` and `<meta name="theme-color">` in sync, follows OS changes
 * while on `system`, and syncs across tabs. A style brings its layout and its starting colour:
 * switching styles moves the colour along unless the user picked another (`accentForStyle`). In
 * immersive mode `<ImmersiveTheme/>` hands the cover's tokens over through `setOverride`; they
 * replace the theme on `<html>`. Read it with `useTheme()`.
 */
export function ThemeProvider({ children }: { children: ReactNode }) {
  const [theme, setThemeState] = useState<Theme>(readTheme)
  const [style, setStyleState] = useState<Style>(readStyle)
  const [storedAccent, setAccentState] = useState<Accent>(() => readAccent())
  // The saved hue stays when a style lacks it, so switching back restores it.
  const accent = resolveAccent(storedAccent, style)
  const immersive = accent === 'cover'
  const [override, setOverride] = useState<ThemeOverride | null>(null)
  const systemDark = useMediaQuery('(prefers-color-scheme: dark)')
  const resolvedTheme: ResolvedTheme = theme === 'system' ? (systemDark ? 'dark' : 'light') : theme

  useLayoutEffect(() => {
    applyTheme(resolvedTheme, style, accent, override)
  }, [resolvedTheme, style, accent, override])

  // Another tab changed the preference (an unset colour follows the style).
  useEffect(() => {
    const onStorage = (event: StorageEvent) => {
      if (event.key === THEME_STORAGE_KEY) setThemeState(readTheme())
      if (event.key === STYLE_STORAGE_KEY) setStyleState(readStyle())
      if (event.key === STYLE_STORAGE_KEY || event.key === ACCENT_STORAGE_KEY || event.key === LEGACY_IMMERSIVE_STORAGE_KEY) {
        setAccentState(readAccent())
      }
    }
    window.addEventListener('storage', onStorage)
    return () => window.removeEventListener('storage', onStorage)
  }, [])

  const setTheme = useCallback((next: Theme) => {
    storeTheme(next)
    setThemeState(next)
  }, [])

  const setAccent = useCallback((next: Accent) => {
    storeAccent(next)
    setAccentState(next)
  }, [])

  const setStyle = useCallback(
    (next: Style) => {
      storeStyle(next)
      setStyleState(next)
      setAccent(accentForStyle(storedAccent, style, next))
    },
    [storedAccent, style, setAccent],
  )

  const value = useMemo<ThemeContextValue>(
    () => ({
      theme,
      resolvedTheme,
      style,
      accent,
      savedAccent: storedAccent,
      immersive,
      setTheme,
      setStyle,
      setAccent,
      setOverride,
    }),
    [theme, resolvedTheme, style, accent, storedAccent, immersive, setTheme, setStyle, setAccent],
  )

  return <ThemeContext value={value}>{children}</ThemeContext>
}
