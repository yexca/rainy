// Run with `pnpm test` (node --test).
import assert from 'node:assert/strict'
import { describe, it } from 'node:test'

import type { Oklch } from '../src/lib/api/types.ts'
import {
  TEXT_CONTRAST,
  contrast,
  coverTheme,
  nowPlayingPalette,
  nowPlayingTint,
  type CoverSeeds,
} from '../src/lib/cover-theme.ts'

/** The inverse of `toHex` before its rounding. */
function rgbToOklch(r: number, g: number, b: number): Oklch {
  const [lr, lg, lb] = [r, g, b].map((v) => (v / 255 <= 0.04045 ? v / 255 / 12.92 : ((v / 255 + 0.055) / 1.055) ** 2.4))
  const l = Math.cbrt(0.4122214708 * lr + 0.5363325363 * lg + 0.0514459929 * lb)
  const m = Math.cbrt(0.2119034982 * lr + 0.6806995451 * lg + 0.1073969566 * lb)
  const s = Math.cbrt(0.0883024619 * lr + 0.2817188376 * lg + 0.6299787005 * lb)
  const a = 1.9779984951 * l - 2.428592205 * m + 0.4505937099 * s
  const bb = 0.0259040371 * l + 0.7827717662 * m - 0.808675766 * s
  const h = (Math.atan2(bb, a) * 180) / Math.PI
  return { l: 0.2104542553 * l + 0.793617785 * m - 0.0040720468 * s, c: Math.hypot(a, bb), h: h < 0 ? h + 360 : h }
}

function hueDistance(a: number, b: number): number {
  const d = Math.abs(a - b) % 360
  return d > 180 ? 360 - d : d
}

const BLUE_HUE = rgbToOklch(20, 40, 110).h
const RED_HUE = rgbToOklch(230, 40, 40).h

/** Parse `#rrggbb` back to OKLCH. */
function fromHex(hex: string): Oklch {
  const n = Number.parseInt(hex.slice(1), 16)
  return rgbToOklch((n >> 16) & 255, (n >> 8) & 255, n & 255)
}

describe('coverTheme', () => {
  const seeds = (main: Oklch, vivid: Oklch | null = null): CoverSeeds => ({ main, vivid })

  it('follows the app theme, but a dark cover makes a deep page in the light theme', () => {
    const light = { l: 0.85, c: 0.08, h: 90 }
    const dark = { l: 0.3, c: 0.1, h: 260 }
    assert.equal(coverTheme(seeds(light), false).dark, false)
    assert.equal(coverTheme(seeds(light), true).dark, true)
    assert.equal(coverTheme(seeds(dark), false).dark, true)
    assert.equal(coverTheme(seeds(dark), true).dark, true)
  })

  it('keeps the user accent for a greyscale cover', () => {
    const theme = coverTheme(seeds({ l: 0.5, c: 0, h: 0 }), false)
    assert.equal(theme.vars['--primary'], undefined)
    assert.equal(theme.themeColor, theme.vars['--background'])
  })

  it('keeps text and accent readable on the page and on every colour field behind it (WCAG AA)', () => {
    for (const siteDark of [false, true]) {
      for (let l = 0.05; l <= 1; l += 0.15) {
        for (let c = 0; c <= 0.3; c += 0.1) {
          for (let h = 0; h < 360; h += 30) {
            const color = { l, c, h }
            // The cover's own colour as the accent, and a contrasting one.
            for (const accent of c > 0 ? [color, { l: 1 - l, c, h: h + 150 }] : [null]) {
              const theme = coverTheme(seeds(color, accent), siteDark)
              const label = `l=${l.toFixed(2)} c=${c.toFixed(1)} h=${h} accent=${accent?.h} dark=${siteDark}`
              assert.equal(theme.backdrop.length, 3, `fields ${label}`)
              for (const hex of [theme.vars['--background'], ...theme.backdrop]) {
                const surface = fromHex(hex)
                assert.ok(contrast(fromHex(theme.vars['--foreground']), surface) >= 7, `foreground on ${hex} ${label}`)
                // Hex rounding may cost a hair of contrast.
                assert.ok(contrast(fromHex(theme.vars['--muted-foreground']), surface) >= TEXT_CONTRAST - 0.1, `muted on ${hex} ${label}`)
                if (theme.vars['--primary']) {
                  assert.ok(contrast(fromHex(theme.vars['--primary']), surface) >= TEXT_CONTRAST - 0.1, `primary on ${hex} ${label}`)
                }
              }
              if (theme.vars['--primary']) {
                const primary = fromHex(theme.vars['--primary'])
                assert.ok(contrast(fromHex(theme.vars['--primary-foreground']), primary) >= 3, `on primary ${label}`)
              }
            }
          }
        }
      }
    }
  })

  it('draws colour fields behind see-through cards and fills, and keeps menus opaque', () => {
    const theme = coverTheme(seeds({ l: 0.6, c: 0.35, h: 145 }, { l: 0.7, c: 0.4, h: 330 }), true)
    for (const hex of theme.backdrop) assert.match(hex, /^#[0-9a-f]{6}$/)
    for (const key of ['--card', '--secondary', '--muted', '--accent']) assert.match(theme.vars[key], /^rgb\(.+ \/ \d+%\)$/, key)
    for (const key of ['--background', '--popover']) assert.match(theme.vars[key], /^#[0-9a-f]{6}$/, key)
  })

  it('emits valid hex colours', () => {
    const theme = coverTheme(seeds({ l: 0.6, c: 0.35, h: 145 }, { l: 0.7, c: 0.4, h: 330 }), false)
    for (const key of ['--background', '--foreground', '--primary', '--muted-foreground', '--popover']) {
      assert.match(theme.vars[key], /^#[0-9a-f]{6}$/, key)
    }
  })
})

describe('nowPlayingTint', () => {
  const seeds = (main: Oklch, vivid: Oklch | null = null): CoverSeeds => ({ main, vivid })

  /** `a` mixed into `b` in OKLab, `share` of `a` (CSS `color-mix(in oklab, a share, b)`). */
  function mix(a: Oklch, b: Oklch, share: number): Oklch {
    const lab = (c: Oklch) => [c.l, c.c * Math.cos((c.h * Math.PI) / 180), c.c * Math.sin((c.h * Math.PI) / 180)]
    const [la, aa, ba] = lab(a)
    const [lb, ab, bb] = lab(b)
    const A = aa * share + ab * (1 - share)
    const B = ba * share + bb * (1 - share)
    return { l: la * share + lb * (1 - share), c: Math.hypot(A, B), h: (Math.atan2(B, A) * 180) / Math.PI }
  }

  it("takes the cover's hue, or its accent's when the cover is grey", () => {
    assert.ok(hueDistance(fromHex(nowPlayingTint(seeds({ l: 0.3, c: 0.12, h: BLUE_HUE }))).h, BLUE_HUE) < 8)
    const grey = seeds({ l: 0.5, c: 0.01, h: 0 }, { l: 0.6, c: 0.2, h: RED_HUE })
    assert.ok(hueDistance(fromHex(nowPlayingTint(grey)).h, RED_HUE) < 8)
  })

  it('keeps the page text readable once mixed into a light or a dark page (the mini player)', () => {
    const covers = [
      seeds({ l: 0.3, c: 0.12, h: 260 }),
      seeds({ l: 0.85, c: 0.15, h: 95 }),
      seeds({ l: 0.6, c: 0.3, h: 145 }),
      seeds({ l: 0.5, c: 0, h: 0 }),
    ]
    for (const cover of covers) {
      const tint = fromHex(nowPlayingTint(cover))
      for (const siteDark of [false, true]) {
        const theme = coverTheme(cover, siteDark)
        const pill = mix(tint, fromHex(theme.vars['--background']), 0.4)
        const fg = fromHex(theme.vars['--foreground'])
        const label = `${nowPlayingTint(cover)}, dark ${siteDark}`
        assert.ok(contrast(fg, pill) >= TEXT_CONTRAST, `title on ${label}`)
        // The artist line is the foreground at 75%.
        assert.ok(contrast(mix(fg, pill, 0.75), pill) >= TEXT_CONTRAST, `artist on ${label}`)
      }
    }
  })
})

describe('nowPlayingPalette', () => {
  const seeds = (main: Oklch, vivid: Oklch | null = null): CoverSeeds => ({ main, vivid })
  const WHITE: Oklch = { l: 1, c: 0, h: 0 }
  const covers = [
    seeds({ l: 0.3, c: 0.12, h: BLUE_HUE }),
    seeds({ l: 0.92, c: 0.18, h: 95 }),
    seeds({ l: 0.6, c: 0.3, h: 145 }),
    seeds({ l: 0.05, c: 0, h: 0 }),
    seeds({ l: 0.97, c: 0.01, h: 0 }, { l: 0.5, c: 0.2, h: RED_HUE }),
  ]

  it("takes the same tone as the mini player tint: the cover's hue, or its accent's when the cover is grey", () => {
    const blue = fromHex(nowPlayingPalette(seeds({ l: 0.3, c: 0.12, h: BLUE_HUE })).top)
    assert.ok(hueDistance(blue.h, BLUE_HUE) < 8)
    const greyWithRed = seeds({ l: 0.97, c: 0.01, h: 0 }, { l: 0.5, c: 0.2, h: RED_HUE })
    const top = fromHex(nowPlayingPalette(greyWithRed).top)
    assert.ok(hueDistance(top.h, RED_HUE) < 8)
    assert.ok(hueDistance(top.h, fromHex(nowPlayingTint(greyWithRed)).h) < 8)
  })

  it('keeps white text readable on the top and goes deeper towards the bottom', () => {
    for (const cover of covers) {
      const { top, bottom } = nowPlayingPalette(cover)
      assert.match(top, /^#[0-9a-f]{6}$/)
      assert.match(bottom, /^#[0-9a-f]{6}$/)
      assert.ok(contrast(WHITE, fromHex(top)) >= TEXT_CONTRAST, `white on ${top}`)
      assert.ok(fromHex(bottom).l < fromHex(top).l, `${bottom} below ${top}`)
    }
  })
})
