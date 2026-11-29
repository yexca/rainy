// Run with `pnpm test` (node --test).
import assert from 'node:assert/strict'
import { describe, it } from 'node:test'

import { clampLongTrackMinutes, isLongTrack, MAX_LONG_TRACK_MINUTES, type LongTrackItem } from '../src/features/player/lib/long-tracks.ts'

type Item = LongTrackItem & { id: string }

const LIMIT = 600

function track(id: string, duration: number, extra: Partial<Item> = {}): Item {
  return { id, duration, ...extra }
}

describe('isLongTrack', () => {
  it('counts songs at or over the limit, never radio, program episodes, unknown durations, or a disabled filter', () => {
    assert.equal(isLongTrack(track('a', 599), LIMIT), false)
    assert.equal(isLongTrack(track('a', 600), LIMIT), true)
    assert.equal(isLongTrack(track('a', 0), LIMIT), false)
    assert.equal(isLongTrack(track('a', 3600, { isRadio: true }), LIMIT), false)
    assert.equal(isLongTrack(track('a', 1680, { program: true }), LIMIT), false)
    assert.equal(isLongTrack(track('a', 3600), 0), false)
  })
})

describe('clampLongTrackMinutes', () => {
  it('rounds to whole minutes within range and falls back for non-numbers', () => {
    assert.equal(clampLongTrackMinutes(12.4), 12)
    assert.equal(clampLongTrackMinutes(0), 1)
    assert.equal(clampLongTrackMinutes(100000), MAX_LONG_TRACK_MINUTES)
    assert.equal(clampLongTrackMinutes('15'), 10)
    assert.equal(clampLongTrackMinutes(Number.NaN, 7), 7)
  })
})
