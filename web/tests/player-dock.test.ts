// Run with `pnpm test` (node --test).
import assert from 'node:assert/strict'
import { describe, it } from 'node:test'

import { DOCK_MODES, FULL_CLIP_PATH, dockAttribute, insetClipPath, pointerRatio, rectCentreIn, sanitizeDockPrefs } from '../src/features/player/lib/dock.ts'

describe('DOCK_MODES', () => {
  it('lists the layouts in menu order, below full screen', () => {
    assert.deepEqual([...DOCK_MODES], ['window', 'bar'])
  })
})

describe('sanitizeDockPrefs', () => {
  it('keeps valid layouts and falls back to the bottom bar otherwise', () => {
    const saved = { mode: 'window', barAutoHide: true, barLyrics: true } as const
    assert.deepEqual(sanitizeDockPrefs(saved), saved)
    const defaults = { mode: 'bar', barAutoHide: false, barLyrics: false }
    assert.deepEqual(
      sanitizeDockPrefs({ mode: 'mini' as never, barAutoHide: 'yes' as never, barLyrics: 'yes' as never }),
      defaults,
    )
    assert.deepEqual(sanitizeDockPrefs(null), defaults)
  })

  it('moves the retired floating mini bar to the bottom bar and keeps its pin', () => {
    assert.deepEqual(sanitizeDockPrefs({ mode: 'compact' as never, barAutoHide: true }), {
      mode: 'bar',
      barAutoHide: true,
      barLyrics: false,
    })
  })
})

describe('dockAttribute', () => {
  it('reserves the bar unless it auto-hides, and nothing for an idle floating window', () => {
    assert.equal(dockAttribute({ mode: 'bar', barAutoHide: false }, false), 'bar')
    assert.equal(dockAttribute({ mode: 'bar', barAutoHide: true }, true), 'collapsed')
    assert.equal(dockAttribute({ mode: 'window', barAutoHide: false }, true), 'window')
    assert.equal(dockAttribute({ mode: 'window', barAutoHide: false }, false), 'idle')
  })
})

describe('pointerRatio', () => {
  it('maps the pointer to its position along the track', () => {
    assert.equal(pointerRatio(150, 100, 200), 0.25)
    assert.equal(pointerRatio(300, 100, 200), 1)
  })

  it('clamps outside the track and ignores an empty one', () => {
    assert.equal(pointerRatio(40, 100, 200), 0)
    assert.equal(pointerRatio(400, 100, 200), 1)
    assert.equal(pointerRatio(150, 100, 0), 0)
  })
})

describe('insetClipPath', () => {
  // A full-window layer beside a classic 10px scrollbar's reserved gutter.
  const box = { top: 0, right: 1270, bottom: 800, left: 0 }

  it("cuts the layer down to the docked player, measured from the layer's own edges", () => {
    // The floating window: 400×640 in the bottom-right corner, 24px corners.
    assert.equal(
      insetClipPath({ top: 136, right: 1246, bottom: 776, left: 846 }, box, 24),
      'inset(136px 24px 24px 846px round 24px)',
    )
  })

  it('caps a fully rounded radius so the pill opens into a rectangle', () => {
    const pill = { top: 724, right: 1070, bottom: 780, left: 200 }
    assert.equal(insetClipPath(pill, box, 33554432), 'inset(724px 200px 20px 200px round 28px)')
  })

  it('interpolates with the uncut layer', () => {
    const shape = (clip: string) => clip.replace(/-?\d+(\.\d+)?/g, '#')
    assert.equal(shape(insetClipPath({ top: 1.25, right: 10, bottom: 20, left: 0 }, box, 4)), shape(FULL_CLIP_PATH))
  })
})

describe('rectCentreIn', () => {
  it("gives the docked player's centre as a fraction of the layer", () => {
    assert.deepEqual(rectCentreIn({ top: 700, right: 1270, bottom: 800, left: 635 }, { top: 0, right: 1270, bottom: 800, left: 0 }), {
      x: 0.75,
      y: 0.9375,
    })
  })
})
