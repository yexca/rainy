// Run with `pnpm test` (node --test).
import assert from 'node:assert/strict'
import { describe, it } from 'node:test'

import {
  LABEL_RADIUS,
  RECORD_CENTER,
  RECORD_RADIUS,
  sheetRecordSize,
  stylusAt,
  TONEARM_REST,
  tonearmAngle,
  TURNTABLE_AROUND,
  TURNTABLE_REACH,
} from '../src/features/player/lib/turntable.ts'

describe('sheetRecordSize', () => {
  it('keeps the centred turntable inside the phone sheet', () => {
    for (const area of [
      { width: 319, height: 368, reach: 176 },
      { width: 319, height: 230, reach: 176 },
      { width: 357, height: 260, reach: 166 },
    ]) {
      const record = sheetRecordSize(area)
      assert.ok(record <= area.width, `wider than the area: ${record}`)
      assert.ok(record * TURNTABLE_REACH <= area.reach + 1e-9, `arm past the edge: ${record}`)
      assert.ok(record * TURNTABLE_AROUND.height <= area.height + 1e-9, `taller than the area: ${record}`)
    }
  })

  it('is never negative', () => {
    assert.equal(sheetRecordSize({ width: 0, height: -68, reach: -12 }), 0)
  })
})

const fromCentre = (degrees: number) => {
  const { x, y } = stylusAt(degrees)
  return Math.hypot(x - RECORD_CENTER.x, y - RECORD_CENTER.y)
}

describe('tonearmAngle', () => {
  it('keeps the stylus on the grooves from the start of a song to its end', () => {
    for (const progress of [0, 0.25, 0.5, 0.75, 1]) {
      const r = fromCentre(tonearmAngle(progress))
      assert.ok(r < RECORD_RADIUS - 1 && r > LABEL_RADIUS + 1, `progress ${progress}: radius ${r}`)
    }
  })

  it('moves the stylus inwards as the song plays', () => {
    let last = Number.POSITIVE_INFINITY
    for (let progress = 0; progress <= 1; progress += 0.1) {
      const r = fromCentre(tonearmAngle(progress))
      assert.ok(r < last)
      last = r
    }
  })

  it('treats a missing or out-of-range position as the nearest end', () => {
    assert.equal(tonearmAngle(Number.NaN), tonearmAngle(0))
    assert.equal(tonearmAngle(-1), tonearmAngle(0))
    assert.equal(tonearmAngle(2), tonearmAngle(1))
  })

  it('rests clear of the record', () => {
    assert.ok(fromCentre(TONEARM_REST) > RECORD_RADIUS + 2)
  })
})
