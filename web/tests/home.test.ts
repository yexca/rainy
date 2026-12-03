// Run with `pnpm test` (node --test).
import assert from 'node:assert/strict'
import { describe, it } from 'node:test'

import { availablePickModes, resolvePickMode } from '../src/features/library/lib/home.ts'

describe('song pick modes', () => {
  it('lists only modes with songs in display order', () => {
    assert.deepEqual(availablePickModes(undefined), [])
    assert.deepEqual(availablePickModes({ quick: [1], tryNew: [], onRepeat: [], rediscover: [2] }), ['quick', 'rediscover'])
    assert.deepEqual(availablePickModes({ quick: [1], tryNew: [3], onRepeat: [4], rediscover: [] }), [
      'quick',
      'tryNew',
      'onRepeat',
    ])
  })

  it('falls back to the first available mode when the chosen one has no songs', () => {
    assert.equal(resolvePickMode('onRepeat', ['quick', 'rediscover']), 'quick')
    assert.equal(resolvePickMode('rediscover', ['quick', 'rediscover']), 'rediscover')
    assert.equal(resolvePickMode('quick', []), null)
  })
})
