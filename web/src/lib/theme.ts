/**
 * Theme, style + accent model shared by the ThemeProvider, the pre-paint script in `index.html`
 * (keep the storage keys in sync) and the settings UI.
 */

import {
  DEFAULT_STYLE,
  STYLE_CHROME,
  accentAttribute,
  accentNeedsMigration,
  isStyle,
  storedAccent,
  themeColor,
  type Accent,
  type ResolvedTheme,
  type Style,
} from '@/lib/theme-styles'
import { morphColors, registerColorTokens, stopMorph } from '@/lib/theme-morph'

export * from '@/lib/theme-styles'

export const THEMES = ['light', 'dark', 'system'] as const
export type Theme = (typeof THEMES)[number]

export const THEME_STORAGE_KEY = 'rainy.theme'
export const STYLE_STORAGE_KEY = 'rainy.style'
/** The colour (`Accent`; `cover` is immersive mode). Unset: the style decides (`STYLE_DEFAULT_ACCENT`). */
export const ACCENT_STORAGE_KEY = 'rainy.accent'
/**
 * Immersive mode's own switch before it became the `cover` colour (`'1'` on, `'0'` off): still
 * read while set, removed when a colour is stored.
 */
export const LEGACY_IMMERSIVE_STORAGE_KEY = 'rainy.immersive'
/**
 * `'2'` marks `rainy.accent` as stored since immersive mode became the `cover` colour; without it
 * a saved colour is read the old way (`storedAccent`) once and stored again, marked.
 */
export const ACCENT_MODEL_STORAGE_KEY = 'rainy.accent.model'
const ACCENT_MODEL = '2'

/** Tokens that replace the theme on `<html>` (immersive mode; a `CoverTheme` from the library). */
export interface ThemeOverride {
  /** Render dark (`.dark` on `<html>`) whatever the user's theme. */
  dark: boolean
  /** Custom properties set inline on `<html>`. */
  vars: Readonly<Record<string, string>>
  /** Browser chrome colour (`<meta name="theme-color">`). */
  themeColor: string
}

export function isTheme(value: unknown): value is Theme {
  return typeof value === 'string' && (THEMES as readonly string[]).includes(value)
}

function readStorage(key: string): string | null {
  try {
    return localStorage.getItem(key)
  } catch {
    return null
  }
}

function writeStorage(key: string, value: string): void {
  try {
    localStorage.setItem(key, value)
  } catch {
    // storage unavailable (private mode): the choice lasts for this session only
  }
}

function removeStorage(key: string): void {
  try {
    localStorage.removeItem(key)
  } catch {
    // storage unavailable
  }
}

export function readTheme(): Theme {
  const value = readStorage(THEME_STORAGE_KEY)
  return isTheme(value) ? value : 'system'
}

export function readStyle(): Style {
  const value = readStorage(STYLE_STORAGE_KEY)
  return isStyle(value) ? value : DEFAULT_STYLE
}

/**
 * The saved colour (`storedAccent`: or the style's, or what a colour saved before immersive mode
 * became the `cover` colour meant, stored again the first time it is read); `resolveAccent` gives
 * what a style shows for it.
 */
export function readAccent(style: Style = readStyle()): Accent {
  const saved = readStorage(ACCENT_STORAGE_KEY)
  const legacy = readStorage(LEGACY_IMMERSIVE_STORAGE_KEY)
  const current = readStorage(ACCENT_MODEL_STORAGE_KEY) === ACCENT_MODEL
  const accent = storedAccent(saved, legacy, style, current)
  if (accentNeedsMigration(saved, legacy, current)) storeAccent(accent)
  return accent
}

export function storeTheme(theme: Theme): void {
  writeStorage(THEME_STORAGE_KEY, theme)
}

export function storeStyle(style: Style): void {
  writeStorage(STYLE_STORAGE_KEY, style)
}

export function storeAccent(accent: Accent): void {
  writeStorage(ACCENT_MODEL_STORAGE_KEY, ACCENT_MODEL)
  writeStorage(ACCENT_STORAGE_KEY, accent)
  removeStorage(LEGACY_IMMERSIVE_STORAGE_KEY)
}

/**
 * Run `fn` with CSS transitions disabled so a theme switch doesn't animate every surface. Elements
 * marked `data-chrome-motion` keep theirs, so the app chrome slides to its new place when a style
 * moves it; they must not transition colours.
 */
function withoutTransitions(fn: () => void): void {
  const style = document.createElement('style')
  style.textContent = '*:not([data-chrome-motion]),*::before,*::after{transition:none!important}'
  document.head.appendChild(style)
  fn()
  // Force a style flush before re-enabling transitions.
  void window.getComputedStyle(document.body).opacity
  requestAnimationFrame(() => style.remove())
}

/** The override applied to `<html>` by the last applyTheme() (its inline properties to remove later). */
let applied: ThemeOverride | null = null

/**
 * Apply the resolved theme, style (with its chrome layout) and colour (`resolveAccent`) to
 * `<html>` and the browser chrome colour. An `override` (immersive mode, the `cover` colour)
 * replaces the colour tokens and the light / dark choice, and marks `<html data-immersive>`. One
 * override giving way to another (the next cover) glides from the old colours to the new
 * (`morphColors`, lib/theme-morph.ts); other changes are instant.
 */
export function applyTheme(resolved: ResolvedTheme, style: Style, colour: Accent, override: ThemeOverride | null = null): void {
  const root = document.documentElement
  const accent = accentAttribute(colour)
  const dark = override ? override.dark : resolved === 'dark'
  const changed =
    root.classList.contains('dark') !== dark ||
    root.dataset.style !== style ||
    root.dataset.accent !== accent ||
    applied !== override
  if (!changed) {
    paint(resolved, style, accent, override)
    return
  }
  if (applied && override) {
    const tokens = [...new Set([...Object.keys(applied.vars), ...Object.keys(override.vars)])]
    if (morphColors(tokens, () => paint(resolved, style, accent, override))) return
  }
  stopMorph()
  withoutTransitions(() => paint(resolved, style, accent, override))
}

function paint(resolved: ResolvedTheme, style: Style, accent: Accent, override: ThemeOverride | null): void {
  const root = document.documentElement
  const dark = override ? override.dark : resolved === 'dark'
  if (applied) for (const key of Object.keys(applied.vars)) root.style.removeProperty(key)
  if (override) {
    // Registered before the next cover arrives, so its colours can glide from these.
    registerColorTokens(Object.keys(override.vars))
    for (const [key, value] of Object.entries(override.vars)) root.style.setProperty(key, value)
  }
  // The pre-paint <style> in index.html paints <html> in the style's colour; follow the cover.
  root.style.backgroundColor = override ? 'var(--background)' : ''
  // The chrome and the page turn see-through over the cover's backdrop (index.css).
  root.toggleAttribute('data-immersive', !!override)
  applied = override
  root.classList.toggle('dark', dark)
  root.style.colorScheme = dark ? 'dark' : 'light'
  root.dataset.style = style
  root.dataset.chrome = STYLE_CHROME[style]
  root.dataset.accent = accent
  for (const meta of document.querySelectorAll<HTMLMetaElement>('meta[name="theme-color"]')) {
    meta.content = override ? override.themeColor : themeColor(style, resolved)
  }
}
