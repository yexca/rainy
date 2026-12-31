export type ResolvedTheme = 'light' | 'dark'

// Every value here has its counterpart in the `[data-*]` rules of index.css and the pre-paint script of index.html.
export const STYLES = ['apple', 'google-md', 'anthropic', 'openai'] as const
export type Style = (typeof STYLES)[number]
export const DEFAULT_STYLE: Style = 'apple'

export const ACCENTS = ['cover', 'original', 'blue', 'green', 'purple', 'pink', 'orange'] as const
export type Accent = (typeof ACCENTS)[number]

export const RETIRED_ACCENTS: Readonly<Record<string, Accent>> = {
  rain: 'blue',
  rose: 'pink',
  violet: 'purple',
  emerald: 'green',
  amber: 'orange',
  graphite: 'original',
}

export interface AccentColors {
  primary: string
  foreground: string
}

export type AccentSwatch = Readonly<Record<ResolvedTheme, AccentColors>>

const WHITE = '#ffffff'

// Sources: Apple's system colours (HIG, June 2025), material-color-utilities 0.3.0, @openai/apps-sdk-ui 0.2.2,
// Anthropic's brand colours; in light these are darkened to 4.6:1 on the page at the brand hue and chroma (OKLCH).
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

export function styleAccents(style: Style): Accent[] {
  return ACCENTS.filter((accent) => accent in STYLE_ACCENTS[style])
}

export function accentChoices(style: Style): Accent[] {
  return ['cover', ...styleAccents(style)]
}

export function resolveAccent(accent: Accent, style: Style): Accent {
  return accent === 'cover' || accent in STYLE_ACCENTS[style] ? accent : 'original'
}

export function accentAttribute(accent: Accent): Accent {
  return accent === 'cover' ? 'original' : accent
}

export function parseAccent(value: unknown): Accent | null {
  if (isAccent(value)) return value
  return typeof value === 'string' && Object.hasOwn(RETIRED_ACCENTS, value) ? RETIRED_ACCENTS[value] : null
}

export const STYLE_DEFAULT_ACCENT: Readonly<Record<Style, Accent>> = {
  anthropic: 'original',
  openai: 'original',
  apple: 'cover',
  'google-md': 'original',
}

export function storedAccent(saved: unknown, legacyImmersive: unknown, style: Style, current = false): Accent {
  const accent = parseAccent(saved)
  if (!current) {
    if (legacyImmersive === '1') return 'cover'
    if (legacyImmersive === '0') return accent && accent !== 'cover' ? accent : 'original'
    if (accent && STYLE_DEFAULT_ACCENT[style] === 'cover') return 'cover'
  }
  return accent ?? STYLE_DEFAULT_ACCENT[style]
}

export function accentNeedsMigration(saved: unknown, legacyImmersive: unknown, current: boolean): boolean {
  return !current && (parseAccent(saved) !== null || legacyImmersive === '1' || legacyImmersive === '0')
}

export const CHROMES = ['header', 'sidebar'] as const
export type Chrome = (typeof CHROMES)[number]

export const STYLE_CHROME: Readonly<Record<Style, Chrome>> = {
  anthropic: 'header',
  openai: 'sidebar',
  apple: 'sidebar',
  'google-md': 'header',
}

export type QuickActionsEntry = 'icon' | 'field' | 'none'

export const STYLE_QUICK_ACTIONS: Readonly<Record<Style, QuickActionsEntry>> = {
  anthropic: 'icon',
  openai: 'field',
  apple: 'none',
  'google-md': 'field',
}

export type Rail = 'icons' | 'labels'

export const STYLE_RAIL: Readonly<Record<Style, Rail>> = {
  anthropic: 'icons',
  openai: 'icons',
  apple: 'icons',
  'google-md': 'labels',
}

export interface StylePreview {
  background: Readonly<Record<ResolvedTheme, string>>
}

export const STYLE_PREVIEWS: Readonly<Record<Style, StylePreview>> = {
  anthropic: { background: { light: '#faf9f5', dark: '#141413' } },
  openai: { background: { light: '#ffffff', dark: '#212121' } },
  apple: { background: { light: '#f2f2f7', dark: '#111113' } },
  'google-md': { background: { light: '#f9f9ff', dark: '#10131a' } },
}

export const IMMERSIVE_SWATCH = 'conic-gradient(from 200deg, #e8607a, #f0a24c, #58c08c, #4c9bea, #9a6cea, #e8607a)'

export function accentSwatch(accent: Accent, style: Style): AccentSwatch {
  return STYLE_ACCENTS[style][accentAttribute(resolveAccent(accent, style))] ?? STYLE_ACCENTS[style].original
}

export function accentForStyle(accent: Accent, from: Style, to: Style): Accent {
  return accent === STYLE_DEFAULT_ACCENT[from] ? STYLE_DEFAULT_ACCENT[to] : accent
}

export function themeColor(style: Style, resolved: ResolvedTheme): string {
  return STYLE_PREVIEWS[style].background[resolved]
}

export function isStyle(value: unknown): value is Style {
  return typeof value === 'string' && (STYLES as readonly string[]).includes(value)
}

export function isAccent(value: unknown): value is Accent {
  return typeof value === 'string' && (ACCENTS as readonly string[]).includes(value)
}
