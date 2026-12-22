// Run with `pnpm test` (node --test).
import assert from 'node:assert/strict'
import { describe, it } from 'node:test'

import { coversControl } from '../src/features/player/lib/mascot.ts'

const box = (left: number, top: number, width: number, height: number) => ({ left, top, right: left + width, bottom: top + height })

describe('coversControl', () => {
  const her = box(1000, 600, 130, 128)

  it('is true for a control she hides, wholly or by half', () => {
    assert.equal(coversControl(her, [box(100, 100, 32, 32), box(1050, 650, 32, 32)]), true)
    assert.equal(coversControl(her, [box(984, 650, 32, 32)]), true)
  })

  it('is false for controls beside her or mostly in the open', () => {
    assert.equal(coversControl(her, []), false)
    assert.equal(coversControl(her, [box(968, 650, 32, 32), box(1050, 728, 32, 32)]), false)
    assert.equal(coversControl(her, [box(980, 650, 32, 32)]), false)
    // A whole-row link reaches well past her.
    assert.equal(coversControl(her, [box(300, 640, 800, 48)]), false)
  })

  it('ignores controls without a box', () => {
    assert.equal(coversControl(her, [box(1050, 650, 0, 0)]), false)
  })
})
