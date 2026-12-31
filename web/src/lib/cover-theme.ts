import type { CoverColors, Oklch } from './api/types.ts'

export type CoverSeeds = Pick<CoverColors, 'main' | 'vivid'>

export interface CoverTheme {
  dark: boolean
  vars: Record<string, string>
  themeColor: string
  backdrop: string[]
}

type Rgb = [number, number, number]

function clamp(n: number, min: number, max: number): number {
  return Math.min(max, Math.max(min, n))
}

function fromLinear(c: number): number {
  return c <= 0.0031308 ? 12.92 * c : 1.055 * c ** (1 / 2.4) - 0.055
}

function oklabToLinear(L: number, a: number, b: number): Rgb {
  const l = (L + 0.3963377774 * a + 0.2158037573 * b) ** 3
  const m = (L - 0.1055613458 * a - 0.0638541728 * b) ** 3
  const s = (L - 0.0894841775 * a - 1.291485548 * b) ** 3
  return [
    4.0767416621 * l - 3.3077115913 * m + 0.2309699292 * s,
    -1.2684380046 * l + 2.6097574011 * m - 0.3413193965 * s,
    -0.0041960863 * l - 0.7034186147 * m + 1.707612701 * s,
  ]
}

function lchToLinear({ l, c, h }: Oklch): Rgb {
  const rad = (h * Math.PI) / 180
  return oklabToLinear(l, c * Math.cos(rad), c * Math.sin(rad))
}

function inGamut(rgb: Rgb): boolean {
  return rgb.every((v) => v >= -1e-4 && v <= 1 + 1e-4)
}

function toGamutLinear(color: Oklch): Rgb {
  const l = clamp(color.l, 0, 1)
  let rgb = lchToLinear({ ...color, l })
  if (inGamut(rgb)) return rgb
  let lo = 0
  let hi = color.c
  for (let i = 0; i < 20; i++) {
    const mid = (lo + hi) / 2
    const candidate = lchToLinear({ l, c: mid, h: color.h })
    if (inGamut(candidate)) {
      lo = mid
      rgb = candidate
    } else {
      hi = mid
    }
  }
  return lo === 0 ? lchToLinear({ l, c: 0, h: color.h }) : rgb
}

export function luminance(color: Oklch): number {
  const [r, g, b] = toGamutLinear(color).map((v) => clamp(v, 0, 1))
  return 0.2126 * r + 0.7152 * g + 0.0722 * b
}

export function contrast(a: Oklch, b: Oklch): number {
  const la = luminance(a)
  const lb = luminance(b)
  return (Math.max(la, lb) + 0.05) / (Math.min(la, lb) + 0.05)
}

export function toHex(color: Oklch): string {
  return `#${toGamutLinear(color)
    .map((v) => Math.round(clamp(fromLinear(clamp(v, 0, 1)), 0, 1) * 255).toString(16).padStart(2, '0'))
    .join('')}`
}

export const TEXT_CONTRAST = 4.5

function withContrast(color: Oklch, bg: Oklch, ratio: number, direction: 1 | -1): Oklch {
  let current = color
  for (let i = 0; i < 60 && contrast(current, bg) < ratio; i++) {
    const l = current.l + direction * 0.01
    if (l < 0 || l > 1) break
    current = { ...current, l }
  }
  return current
}

const DARK_COVER_LIGHTNESS = 0.6

function backdropFields(seeds: CoverSeeds, bg: Oklch, dark: boolean): Oklch[] {
  const seed = seeds.main
  const vivid = seeds.vivid ?? { ...seed, h: seed.h + 40 }
  return dark
    ? [
        { l: bg.l + 0.16, c: Math.min(seed.c * 1.4, 0.15), h: seed.h },
        { l: bg.l + 0.14, c: Math.min(vivid.c, 0.14), h: vivid.h },
        { l: bg.l + 0.08, c: Math.min(seed.c * 1.4, 0.13), h: seed.h - 40 },
      ]
    : [
        { l: bg.l - 0.08, c: Math.min(seed.c, 0.1), h: seed.h },
        { l: bg.l - 0.07, c: Math.min(vivid.c * 0.7, 0.1), h: vivid.h },
        { l: bg.l - 0.04, c: Math.min(seed.c, 0.08), h: seed.h - 40 },
      ]
}

export function coverTheme(seeds: CoverSeeds, siteDark: boolean): CoverTheme {
  const seed = seeds.main
  const hue = seed.h
  const dark = siteDark || seed.l < DARK_COVER_LIGHTNESS

  // Light covers fall back towards the app's own dark background instead of a washed-out grey.
  const deep = seed.l <= 0.45 ? seed.l * 0.62 : 0.28 - (seed.l - 0.45) * 0.2
  const bg: Oklch = dark
    ? { l: clamp(deep, 0.18, 0.28), c: Math.min(seed.c * 0.85, 0.1), h: hue }
    : { l: clamp(seed.l + 0.25, 0.92, 0.965), c: Math.min(seed.c * 0.35, 0.045), h: hue }

  const fields = backdropFields(seeds, bg, dark)
  const surface = fields.reduce((hardest, field) => (luminance(field) > luminance(hardest) === dark ? field : hardest), bg)

  const fg: Oklch = dark ? { l: 0.98, c: Math.min(bg.c, 0.015), h: hue } : { l: 0.2, c: Math.min(bg.c, 0.02), h: hue }
  const muted = withContrast(
    dark ? { l: 0.8, c: Math.min(bg.c * 0.5, 0.03), h: hue } : { l: 0.48, c: Math.min(bg.c, 0.04), h: hue },
    surface,
    TEXT_CONTRAST,
    dark ? 1 : -1,
  )
  const popover: Oklch = dark ? { ...bg, l: bg.l + 0.035 } : { l: Math.min(bg.l + 0.025, 0.99), c: bg.c * 0.6, h: hue }
  const veil = dark ? 'rgb(255 255 255 / 9%)' : 'rgb(0 0 0 / 6%)'

  const vars: Record<string, string> = {
    '--background': toHex(bg),
    '--foreground': toHex(fg),
    '--card': dark ? 'rgb(255 255 255 / 5%)' : 'rgb(255 255 255 / 45%)',
    '--card-foreground': toHex(fg),
    '--popover': toHex(popover),
    '--popover-foreground': toHex(fg),
    '--secondary': veil,
    '--secondary-foreground': toHex(fg),
    '--muted': veil,
    '--muted-foreground': toHex(muted),
    '--accent': veil,
    '--accent-foreground': toHex(fg),
    '--border': dark ? 'rgb(255 255 255 / 12%)' : 'rgb(0 0 0 / 10%)',
    '--input': dark ? 'rgb(255 255 255 / 16%)' : 'rgb(0 0 0 / 12%)',
  }

  const vivid = seeds.vivid
  if (vivid) {
    const start: Oklch = dark
      ? { l: Math.max(vivid.l, 0.72), c: clamp(vivid.c, 0.08, 0.17), h: vivid.h }
      : { l: Math.min(vivid.l, 0.56), c: clamp(vivid.c, 0.08, 0.19), h: vivid.h }
    const primary = withContrast(start, surface, TEXT_CONTRAST, dark ? 1 : -1)
    const white: Oklch = { l: 1, c: 0, h: 0 }
    const ink: Oklch = { l: 0.2, c: 0.02, h: vivid.h }
    const onPrimary = contrast(white, primary) >= contrast(ink, primary) ? white : ink
    vars['--primary'] = toHex(primary)
    vars['--primary-foreground'] = toHex(onPrimary)
    vars['--ring'] = toHex(primary)
  }

  return { dark, vars, themeColor: toHex(bg), backdrop: fields.map(toHex) }
}

const GREY_CHROMA = 0.05

function playerTone(seeds: CoverSeeds): Oklch {
  return seeds.main.c < GREY_CHROMA && seeds.vivid ? seeds.vivid : seeds.main
}

const TINT_LIGHTNESS = 0.55
const TINT_MAX_CHROMA = 0.16

export function nowPlayingTint(seeds: CoverSeeds): string {
  const tone = playerTone(seeds)
  return toHex({ l: TINT_LIGHTNESS, c: Math.min(tone.c, TINT_MAX_CHROMA), h: tone.h })
}

export interface NowPlayingPalette {
  top: string
  bottom: string
}

const PALETTE_TOP_MIN = 0.36
const PALETTE_TOP_MAX = 0.5
const PALETTE_MAX_CHROMA = 0.16
const PALETTE_BOTTOM_DEPTH = 0.55

export function nowPlayingPalette(seeds: CoverSeeds): NowPlayingPalette {
  const tone = playerTone(seeds)
  const white: Oklch = { l: 1, c: 0, h: 0 }
  const start: Oklch = {
    l: clamp(tone.l, PALETTE_TOP_MIN, PALETTE_TOP_MAX),
    c: Math.min(tone.c * 1.25, PALETTE_MAX_CHROMA),
    h: tone.h,
  }
  const top = withContrast(start, white, TEXT_CONTRAST, -1)
  const bottom: Oklch = { l: top.l * PALETTE_BOTTOM_DEPTH, c: Math.min(top.c * 0.85, 0.1), h: tone.h }
  return { top: toHex(top), bottom: toHex(bottom) }
}
