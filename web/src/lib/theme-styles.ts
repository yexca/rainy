/**
 * Style and accent presets (pure data, no DOM): read by lib/theme.ts, the pickers and tests.
 * Keep in sync with the `[data-style]` / `[data-accent]` / `[data-chrome]` rules in index.css and
 * the pre-paint script in index.html.
 */

export type ResolvedTheme = 'light' | 'dark'

/**
 * Style presets: surfaces, radius, fonts, the original accent (`<html data-style>`), the layout
 * of the app chrome (`STYLE_CHROME`, `STYLE_QUICK_ACTIONS`, `STYLE_RAIL`) and the colour the
 * style starts with (`STYLE_DEFAULT_ACCENT`). The pickers list them in this order.
 */
export const STYLES = ['apple', 'google-md', 'anthropic', 'openai'] as const
export type Style = (typeof STYLES)[number]
export const DEFAULT_STYLE: Style = 'apple'

/**
 * The app's colour. `cover` is immersive mode: the whole app — surfaces, highlight, light or
 * dark — takes its colours from the cover on screen or playing (the style's own, with its
 * `original` highlight, until there is one). The rest are highlights on the style's surfaces:
 * `original` is the style's own `--primary`; each style offers only the hues its design source
 * publishes (`STYLE_ACCENTS`), and a hue it lacks shows as `original`.
 */
export const ACCENTS = ['cover', 'original', 'blue', 'green', 'purple', 'pink', 'orange'] as const
export type Accent = (typeof ACCENTS)[number]

/** Accent values stored before the per-style palettes, read as their closest hue. */
export const RETIRED_ACCENTS: Readonly<Record<string, Accent>> = {
  rain: 'blue',
  rose: 'pink',
  violet: 'purple',
  emerald: 'green',
  amber: 'orange',
  graphite: 'original',
}

/** A highlight in one theme: `--primary` and the text on it (`--primary-foreground`). */
export interface AccentColors {
  primary: string
  foreground: string
}

export type AccentSwatch = Readonly<Record<ResolvedTheme, AccentColors>>

const WHITE = '#ffffff'

/**
 * Each style's highlights, light and dark, as the `[data-style][data-accent]` rules in index.css
 * set them (the swatches show the current theme's value). Sources, read 2026-11-27:
 * - apple: Human Interface Guidelines system colours (June 2025 values), white text.
 * - google-md: Material 3 tones of Google palette seeds (material-color-utilities 0.3.0):
 *   primary tone 40 / on-primary 100 light, tone 80 / 20 dark.
 * - openai: Apps SDK (`@openai/apps-sdk-ui` 0.2.2): the gray primary solid with inverse text,
 *   and the info, discovery and warning solids with white text in both themes.
 * - anthropic: the brand Orange, Blue and Green with the brand Dark text in dark; in light the
 *   brand hue and chroma (OKLCH) at the lightness that reaches 4.6:1 on the page, with the brand
 *   Light text (the brand colours are too light for text on a pale page).
 */
export const STYLE_ACCENTS: Readonly<Record<Style, Readonly<{ original: AccentSwatch } & Partial<Record<Accent, AccentSwatch>>>>> = {
  anthropic: {
    original: { light: { primary: '#b15333', foreground: '#faf9f5' }, dark: { primary: '#d97757', foreground: '#141413' } },
    blue: { light: { primary: '#4272a0', foreground: '#faf9f5' }, dark: { primary: '#6a9bcc', foreground: '#141413' } },
    green: { light: { primary: '#627547', foreground: '#faf9f5' }, dark: { primary: '#788c5d', foreground: '#141413' } },
  },
  openai: {
    original: { light: { primary: '#181818', foreground: WHITE }, dark: { primary: '#f3f3f3', foreground: '#0d0d0d' } },
    blue: { light: { primary: '#0285ff', foreground: WHITE }, dark: { primary: '#0285ff', foreground: WHITE } },
    purple: { light: { primary: '#924ff7', foreground: WHITE }, dark: { primary: '#924ff7', foreground: WHITE } },
    orange: { light: { primary: '#e25507', foreground: WHITE }, dark: { primary: '#e25507', foreground: WHITE } },
  },
  apple: {
    original: { light: { primary: '#0088ff', foreground: WHITE }, dark: { primary: '#0091ff', foreground: WHITE } },
    purple: { light: { primary: '#cb30e0', foreground: WHITE }, dark: { primary: '#db34f2', foreground: WHITE } },
    pink: { light: { primary: '#ff2d55', foreground: WHITE }, dark: { primary: '#ff375f', foreground: WHITE } },
    orange: { light: { primary: '#ff8d28', foreground: WHITE }, dark: { primary: '#ff9230', foreground: WHITE } },
  },
  'google-md': {
    original: { light: { primary: '#005bc0', foreground: WHITE }, dark: { primary: '#adc7ff', foreground: '#002e68' } },
    green: { light: { primary: '#006e2a', foreground: WHITE }, dark: { primary: '#73dc82', foreground: '#003912' } },
    purple: { light: { primary: '#8622d9', foreground: WHITE }, dark: { primary: '#deb7ff', foreground: '#4a0080' } },
    orange: { light: { primary: '#994700', foreground: WHITE }, dark: { primary: '#ffb68a', foreground: '#522300' } },
  },
}

/** The highlights a style offers (the `[data-accent]` rules in index.css), `original` first. */
export function styleAccents(style: Style): Accent[] {
  return ACCENTS.filter((accent) => accent in STYLE_ACCENTS[style])
}

/** What a colour picker lists for a style: the cover (immersive mode), then its highlights. */
export function accentChoices(style: Style): Accent[] {
  return ['cover', ...styleAccents(style)]
}

/** What the style shows for the chosen colour: `original` for a hue it does not offer (the choice itself is kept). */
export function resolveAccent(accent: Accent, style: Style): Accent {
  return accent === 'cover' || accent in STYLE_ACCENTS[style] ? accent : 'original'
}

/** `<html data-accent>` for a resolved colour: under the cover the style's `original` stays until a cover's tokens replace it. */
export function accentAttribute(accent: Accent): Accent {
  return accent === 'cover' ? 'original' : accent
}

/** A stored colour: current, retired (read as its hue), or `null` when unset or unknown (the style decides). */
export function parseAccent(value: unknown): Accent | null {
  if (isAccent(value)) return value
  return typeof value === 'string' && Object.hasOwn(RETIRED_ACCENTS, value) ? RETIRED_ACCENTS[value] : null
}

/** The colour each style starts with until the user picks one: only `apple` starts immersive. */
export const STYLE_DEFAULT_ACCENT: Readonly<Record<Style, Accent>> = {
  anthropic: 'original',
  openai: 'original',
  apple: 'cover',
  'google-md': 'original',
}

/**
 * The colour from storage: the saved one, or what `style` starts with. `current` says the saved
 * colour was stored since immersive mode became the `cover` colour (`storeAccent` marks it).
 *
 * Before that, immersive mode was its own switch and the colour only a highlight. Read the old
 * way: `legacyImmersive` is that switch (`'1'` / `'0'`), and while it is set it decides — on is
 * the cover, off keeps the saved highlight. Unset, the style decided, and only `apple` started
 * immersive: a highlight saved there (`original` was the cover's own; another one kept its hue on
 * the cover's surfaces, which the `cover` colour no longer offers) showed the app in the cover's
 * colours, so it is the cover now.
 */
export function storedAccent(saved: unknown, legacyImmersive: unknown, style: Style, current = false): Accent {
  const accent = parseAccent(saved)
  if (!current) {
    if (legacyImmersive === '1') return 'cover'
    if (legacyImmersive === '0') return accent && accent !== 'cover' ? accent : 'original'
    if (accent && STYLE_DEFAULT_ACCENT[style] === 'cover') return 'cover'
  }
  return accent ?? STYLE_DEFAULT_ACCENT[style]
}

/** Whether `storedAccent` read the old model from what is saved: then it is stored again, marked current, once. */
export function accentNeedsMigration(saved: unknown, legacyImmersive: unknown, current: boolean): boolean {
  return !current && (parseAccent(saved) !== null || legacyImmersive === '1' || legacyImmersive === '0')
}

/**
 * Where the logo, quick controls and account menu sit from 768px up (`<html data-chrome>`; phones
 * always keep the app header): `header` is a bar across the top, `sidebar` drops the bar and puts
 * them in the sidebar, with the account at its bottom.
 */
export const CHROMES = ['header', 'sidebar'] as const
export type Chrome = (typeof CHROMES)[number]

export const STYLE_CHROME: Readonly<Record<Style, Chrome>> = {
  anthropic: 'header',
  openai: 'sidebar',
  apple: 'sidebar',
  'google-md': 'header',
}

/**
 * How Quick actions shows in the chrome from 768px up: the search `icon` among the quick
 * controls, a search-like `field` — centred in the app header, or under the logo in the
 * sidebar — or `none` (only Home's field and Ctrl/⌘K). All open the same palette; phones always
 * get the icon.
 */
export type QuickActionsEntry = 'icon' | 'field' | 'none'

export const STYLE_QUICK_ACTIONS: Readonly<Record<Style, QuickActionsEntry>> = {
  anthropic: 'icon',
  openai: 'field',
  apple: 'none',
  'google-md': 'field',
}

/**
 * The collapsed sidebar: `icons` only, or a wider navigation rail with a `labels` line under each
 * icon and a pill behind the active one (Material).
 */
export type Rail = 'icons' | 'labels'

export const STYLE_RAIL: Readonly<Record<Style, Rail>> = {
  anthropic: 'icons',
  openai: 'icons',
  apple: 'icons',
  'google-md': 'labels',
}

export interface StylePreview {
  /** Light and dark page backgrounds = browser chrome colour (`<meta name="theme-color">`). */
  background: Readonly<Record<ResolvedTheme, string>>
}

export const STYLE_PREVIEWS: Readonly<Record<Style, StylePreview>> = {
  anthropic: { background: { light: '#faf9f5', dark: '#141413' } },
  openai: { background: { light: '#ffffff', dark: '#212121' } },
  apple: { background: { light: '#f2f2f7', dark: '#111113' } },
  'google-md': { background: { light: '#f9f9ff', dark: '#10131a' } },
}

/** Picker fill for `cover` (immersive mode): the colours come from the cover, so a wheel of cover-like hues. */
export const IMMERSIVE_SWATCH = 'conic-gradient(from 200deg, #e8607a, #f0a24c, #58c08c, #4c9bea, #9a6cea, #e8607a)'

/** The colour's swatch under a style: its `original` for a hue the style does not offer and under the `cover` wheel. */
export function accentSwatch(accent: Accent, style: Style): AccentSwatch {
  return STYLE_ACCENTS[style][accentAttribute(resolveAccent(accent, style))] ?? STYLE_ACCENTS[style].original
}

/**
 * The colour after switching styles: the old style's starting colour becomes the new style's (so
 * entering `apple` turns immersive mode on and leaving it turns it off), and a colour the user
 * picked against it stays.
 */
export function accentForStyle(accent: Accent, from: Style, to: Style): Accent {
  return accent === STYLE_DEFAULT_ACCENT[from] ? STYLE_DEFAULT_ACCENT[to] : accent
}

/** Browser chrome colour (`<meta name="theme-color">`) = the page background. */
export function themeColor(style: Style, resolved: ResolvedTheme): string {
  return STYLE_PREVIEWS[style].background[resolved]
}

export function isStyle(value: unknown): value is Style {
  return typeof value === 'string' && (STYLES as readonly string[]).includes(value)
}

export function isAccent(value: unknown): value is Accent {
  return typeof value === 'string' && (ACCENTS as readonly string[]).includes(value)
}
