// Run with `pnpm test` (node --test).
import assert from 'node:assert/strict'
import { describe, it } from 'node:test'

import { newShuffleSeed, parseShuffleSeed } from '../src/features/library/lib/shuffle-seed.ts'

describe('shuffle seeds', () => {
  it('draws seeds that survive the URL', () => {
    const seeds = Array.from({ length: 50 }, newShuffleSeed)
    for (const seed of seeds) assert.equal(parseShuffleSeed(String(seed)), seed)
    assert.ok(new Set(seeds).size > 40)
  })

  it('takes only what the server takes', () => {
    assert.equal(parseShuffleSeed('1'), 1)
    assert.equal(parseShuffleSeed('4294967295'), 4294967295)
    for (const value of [null, '', '0', '-1', '1.5', '1e3', ' 7', '007', '4294967296', '99999999999', 'abc']) {
      assert.equal(parseShuffleSeed(value), undefined, String(value))
    }
  })
})
