import { createContext, useContext } from 'react'

import type { Accent, ResolvedTheme, Style, Theme, ThemeOverride } from '@/lib/theme'

export interface ThemeContextValue {
  theme: Theme
  resolvedTheme: ResolvedTheme
  style: Style
  accent: Accent
  savedAccent: Accent
  immersive: boolean
  setTheme: (theme: Theme) => void
  setStyle: (style: Style) => void
  setAccent: (accent: Accent) => void
  setOverride: (override: ThemeOverride | null) => void
}

export const ThemeContext = createContext<ThemeContextValue | null>(null)

export function useTheme(): ThemeContextValue {
  const context = useContext(ThemeContext)
  if (!context) throw new Error('useTheme must be used within <ThemeProvider>')
  return context
}
