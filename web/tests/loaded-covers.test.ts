// Run with `pnpm test` (node --test).
import assert from 'node:assert/strict'
import { describe, it } from 'node:test'

import { coverStandIn, forgetCover, isCoverLoaded, rememberCover } from '../src/lib/loaded-covers.ts'

const image = (size: number, x2 = size * 2) => ({
  src: `/api/v1/cover/c?size=${size}`,
  srcSet: `/api/v1/cover/c?size=${size} 1x, /api/v1/cover/c?size=${x2} 2x`,
})

describe('loaded covers', () => {
  it('knows a cover once it has loaded, by src and srcset', () => {
    rememberCover('tr-known_1', 64, image(64))
    assert.equal(isCoverLoaded('tr-known_1', image(64)), true)
    assert.equal(isCoverLoaded('tr-known_1', image(64, 64)), false)
    assert.equal(isCoverLoaded('tr-known_1', image(512)), false)
    assert.equal(isCoverLoaded('tr-other_1', image(64)), false)
  })

  it('stands in the largest other loaded size while a new size loads', () => {
    rememberCover('tr-stand_1', 64, image(64))
    rememberCover('tr-stand_1', 256, image(256))
    assert.deepEqual(coverStandIn('tr-stand_1', image(512)), { ...image(256), px: 256 })
    // A larger size stands in for a smaller one too.
    assert.equal(coverStandIn('tr-stand_1', image(128))?.px, 256)
  })

  it('has no stand-in when the size itself has loaded or nothing has', () => {
    rememberCover('tr-none_1', 64, image(64))
    rememberCover('tr-none_1', 512, image(512))
    assert.equal(coverStandIn('tr-none_1', image(512)), null)
    assert.equal(coverStandIn('tr-unseen_1', image(512)), null)
    // The same URL with another srcset is not a stand-in (it would share the <img> key).
    rememberCover('tr-same_1', 64, image(64, 64))
    assert.equal(coverStandIn('tr-same_1', image(64)), null)
  })

  it('forgets a size that failed', () => {
    rememberCover('tr-fail_1', 64, image(64))
    rememberCover('tr-fail_1', 512, image(512))
    forgetCover('tr-fail_1', image(512))
    assert.equal(isCoverLoaded('tr-fail_1', image(512)), false)
    assert.equal(coverStandIn('tr-fail_1', image(512))?.px, 64)
    forgetCover('tr-fail_1', image(64))
    assert.equal(coverStandIn('tr-fail_1', image(512)), null)
  })
})
