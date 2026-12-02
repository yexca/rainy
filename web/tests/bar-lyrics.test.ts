// Run with `pnpm test` (node --test). Synthetic values only.
import assert from 'node:assert/strict'
import { describe, it } from 'node:test'

import { barLyricIndex } from '../src/features/player/lib/bar-lyrics.ts'

const lines = [
  { start: 10_000, text: 'first' },
  { start: 14_000, text: '' },
  { start: 17_000, text: 'second' },
  { start: 20_000, text: '' },
  { start: 24_000, text: '' },
  { start: 30_000, text: 'third' },
]

describe('barLyricIndex', () => {
  it('shows the song before the first line and without lines', () => {
    assert.equal(barLyricIndex(lines, 9_999), -1)
    assert.equal(barLyricIndex([], 5_000), -1)
  })
  it('follows the line being sung', () => {
    assert.equal(barLyricIndex(lines, 10_000), 0)
    assert.equal(barLyricIndex(lines, 17_500), 2)
  })
  it('keeps the line through a short gap and shows the song in a long one', () => {
    assert.equal(barLyricIndex(lines, 15_000), 0)
    assert.equal(barLyricIndex(lines, 20_000), -1)
    assert.equal(barLyricIndex(lines, 29_000), -1)
  })
  it('shows the song once the last line is over', () => {
    assert.equal(barLyricIndex(lines, 38_000), 5)
    assert.equal(barLyricIndex(lines, 38_001), -1)
    assert.equal(barLyricIndex([...lines, { start: 33_000, text: '' }], 33_000), -1)
  })
})
