// Run with `pnpm test` (node --test).
import assert from 'node:assert/strict'
import { describe, it } from 'node:test'

import { nextCoverArt, type CoverQueueItem } from '../src/features/player/lib/cover-prefetch.ts'

const q = (...covers: (string | undefined)[]): CoverQueueItem[] => covers.map((coverArt) => ({ coverArt }))

describe('nextCoverArt', () => {
  it('picks the cover of the entry "next" would play', () => {
    const queue = q('al-a_1', 'tr-b_1', 'al-c_1')
    assert.equal(nextCoverArt({ queue, index: 0, repeat: 'off' }), 'tr-b_1')
    assert.equal(nextCoverArt({ queue, index: 1, repeat: 'one' }), 'al-c_1')
    assert.equal(nextCoverArt({ queue, index: 2, repeat: 'all' }), 'al-a_1')
  })

  it('returns nothing at the end of the queue, without a current entry, or without a cover', () => {
    const queue = q('al-a_1', undefined)
    assert.equal(nextCoverArt({ queue, index: 1, repeat: 'off' }), '')
    assert.equal(nextCoverArt({ queue: q('al-a_1'), index: 0, repeat: 'all' }), '')
    assert.equal(nextCoverArt({ queue, index: -1, repeat: 'off' }), '')
    assert.equal(nextCoverArt({ queue, index: 0, repeat: 'off' }), '')
  })

  it('skips a cover that is already on screen (same album)', () => {
    assert.equal(nextCoverArt({ queue: q('al-a_1', 'al-a_1'), index: 0, repeat: 'off' }), '')
  })
})
