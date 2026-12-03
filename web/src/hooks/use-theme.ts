import { createContext, useContext } from 'react'

import type { Accent, ResolvedTheme, Style, Theme, ThemeOverride } from '@/lib/theme'

export interface ThemeContextValue {
  /** The user's choice (`system` follows the OS). */
  theme: Theme
  /** What is actually shown. */
  resolvedTheme: ResolvedTheme
  /** Style preset (surfaces, radius, fonts, the `original` accent and the chrome layout). */
  style: Style
  /** The colour the style shows: `cover` (immersive mode), or the saved highlight (`original` for a hue the style lacks). */
  accent: Accent
  /** The colour the user chose, kept when a style lacks it (style cards preview it per style). */
  savedAccent: Accent
  /** Immersive mode (`accent === 'cover'`): the whole app takes its colours from the cover on screen or playing. */
  immersive: boolean
  setTheme: (theme: Theme) => void
  /** Also moves the colour to what the new style starts with, unless the user picked another (`accentForStyle`). */
  setStyle: (style: Style) => void
  /** `cover` turns immersive mode on; any other colour turns it off. */
  setAccent: (accent: Accent) => void
  /** Immersive mode: tokens that replace the theme on `<html>` (`null` restores it). */
  setOverride: (override: ThemeOverride | null) => void
}

export const ThemeContext = createContext<ThemeContextValue | null>(null)

/** Current theme, style + accent and their setters (persisted). Requires `<ThemeProvider>`. */
export function useTheme(): ThemeContextValue {
  const context = useContext(ThemeContext)
  if (!context) throw new Error('useTheme must be used within <ThemeProvider>')
  return context
}
